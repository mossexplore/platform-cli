package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/spf13/cobra"
)

type wlTool struct{ path, program, script string }

// Run npm's declared JS entry point directly. A .cmd shim would interpret
// message content as shell syntax, even with quoting on some Windows hosts.
func locateWL() (wlTool, string) {
	path, e := exec.LookPath("welink-cli")
	if errors.Is(e, exec.ErrNotFound) {
		return wlTool{}, "not_installed"
	}
	if e != nil || !filepath.IsAbs(path) {
		return wlTool{}, "invalid_cli"
	}
	t := wlTool{path: path, program: path}
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(path), ".exe") {
		dir := filepath.Join(filepath.Dir(path), "node_modules", "@welink", "welink-cli")
		data, e := os.ReadFile(filepath.Join(dir, "package.json"))
		var pkg struct {
			Name string
			Bin  json.RawMessage
		}
		if e != nil || json.Unmarshal(data, &pkg) != nil || pkg.Name != "@welink/welink-cli" {
			return t, "invalid_cli"
		}
		var bin string
		if json.Unmarshal(pkg.Bin, &bin) != nil {
			var bins map[string]string
			if json.Unmarshal(pkg.Bin, &bins) != nil {
				return t, "invalid_cli"
			}
			bin = bins["welink-cli"]
		}
		t.program, e = exec.LookPath("node.exe")
		if e != nil || !filepath.IsLocal(bin) {
			return t, "invalid_cli"
		}
		t.script = filepath.Join(dir, bin)
	}
	return t, ""
}
func (t wlTool) run(ctx context.Context, args ...string) (string, error) {
	child, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if t.script != "" {
		args = append([]string{t.script}, args...)
	}
	cmd := exec.CommandContext(child, t.program, args...)
	hideWikiProbe(cmd)
	cmd.WaitDelay = time.Second
	var b bytes.Buffer
	cmd.Stdout = &b
	err := cmd.Run()
	if child.Err() != nil {
		return "", child.Err()
	}
	return strings.TrimSpace(b.String()), err
}
func probeWL(ctx context.Context) (wlTool, wlResult) {
	t, status := locateWL()
	if status != "" {
		return t, wlResult{Status: status}
	}
	v, e := t.run(ctx, "--version")
	if e != nil || !localstate.ValidWikiVersion(v) {
		return t, wlResult{Status: "invalid_cli"}
	}
	return t, wlResult{Status: "installed", Version: v}
}

var wlValidToken = regexp.MustCompile(`^valid(?:\s+\(expires in [^)]+\))?$`)

func (t wlTool) auth(ctx context.Context, r *wlResult) {
	raw, e := t.run(ctx, "auth", "status")
	r.Expires = 0
	r.UID, r.Environment, r.Status = "", "", "auth_unknown"
	var token, hint string
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "UID":
			if wlValidID(value) {
				r.UID = value
			}
		case "Environment":
			if wlValidID(value) {
				r.Environment = value
			}
		case "User Token":
			token = strings.ToLower(value)
		case "Hint":
			hint = strings.ToLower(value)
		}
	}
	switch token {
	case "not logged in", "not authenticated", "missing", "not set", "none", "invalid":
		r.Status = "not_authenticated"
		return
	}
	if e != nil {
		r.Status = "execution_error"
		return
	}
	if token == "expired" {
		if strings.Contains(hint, "auto-refresh") {
			r.Status = "refresh_pending"
		} else {
			r.Status = "not_authenticated"
		}
	} else if wlValidToken.MatchString(token) && r.UID != "" && r.Environment != "" {
		r.Status = "ready"
		if _, v, ok := strings.Cut(token, "expires in "); ok {
			if d, e := time.ParseDuration(strings.TrimSuffix(v, ")")); e == nil && d >= 0 {
				r.Expires = int64(d.Seconds())
			}
		}
	}
}
func (t wlTool) login(ctx context.Context, r *wlResult, seconds int) {
	win, e := startWLLogin(t.path)
	if e != nil {
		r.Status = "login_unavailable"
		return
	}
	wait, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	defer cancel()
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	defer func() { win.close(wait.Err() != nil) }()
	for {
		closed := false
		select {
		case <-wait.Done():
			r.Status = "login_timeout"
			return
		case <-win.exited:
			closed = true
		case <-tick.C:
		}
		t.auth(wait, r)
		if wait.Err() != nil {
			r.Status = "login_timeout"
			return
		}
		if r.Status == "ready" {
			r.Status = "login_success"
			return
		}
		if closed {
			r.Status = "login_cancelled"
			return
		}
	}
}
func runWL(cmd *cobra.Command, in wlInput, cfg localstate.WeLinkSettings) wlResult {
	ctx := cmd.Context()
	t, r := probeWL(ctx)
	if in.action == "install" || r.Status == "not_installed" {
		i := cfg.Install
		r.InstallAvailable = i.Enabled && runtime.GOOS == "windows"
		r.InstallURL = i.URL
		if i.Enabled {
			r.Registry = i.Registry
			r.Insecure = i.StrictSSL != nil && !*i.StrictSSL
		}
		if in.action != "install" || r.Status == "invalid_cli" {
			return r
		}
		if r.Version != "" && !in.upgrade && !in.reinstall {
			r.Status = "already_installed"
			return r
		}
		if !r.InstallAvailable {
			r.Status = "install_failed"
			return r
		}
		if !in.yes {
			r.Status = "confirmation_required"
			return r
		}
		if in.upgrade && i.Version != "" && r.Version != "" {
			if cmp, _ := localstate.CompareWikiVersions(r.Version, i.Version); cmp >= 0 {
				r.Status = "already_installed"
				return r
			}
		}
		r.Status = "install_failed"
		if installWL(ctx, cfg, in.reinstall) {
			_, after := probeWL(ctx)
			if after.Version != "" && (i.Version == "" || i.Version == after.Version) {
				r.Version = after.Version
				r.Status = "install_success"
			}
		}
		return r
	}
	if r.Status != "installed" {
		return r
	}
	t.auth(ctx, &r)
	if in.action == "status" {
		return r
	}
	if in.action == "login" {
		if r.Status == "not_authenticated" || r.Status == "refresh_pending" || r.Status == "auth_unknown" {
			t.login(ctx, &r, cfg.LoginTimeout)
		}
		return r
	}
	if r.Status == "refresh_pending" {
		uid, env := r.UID, r.Environment
		_, err := t.run(ctx, "im", "query-recent-conversation")
		t.auth(ctx, &r)
		if r.Status == "refresh_pending" {
			r.Status = "auth_unknown"
		}
		if r.Status == "ready" && (uid != r.UID || env != r.Environment) {
			r.Status = "auth_unknown"
		}
		if r.Status == "ready" && err != nil {
			r.Status = "execution_error"
		}
	}
	if r.Status != "ready" {
		return r
	}
	if in.uid != "" && r.UID != in.uid {
		r.Status = "auth_unknown"
		return r
	}
	if in.action == "send" {
		if in.confirm {
			interactWL(cmd, t, in, &r)
			if r.Status != "confirmed" {
				return r
			}
		}
		if !t.sameIdentity(ctx, &r) {
			return r
		}
		t.send(ctx, in, &r)
		return r
	}
	r.Kind = in.kind
	if in.keyword != "" {
		t.search(ctx, in.keyword, &r)
	}
	if in.action == "pick" || in.choose {
		if r.Status == "success" || r.Status == "not_found" || r.Status == "ready" {
			interactWL(cmd, t, in, &r)
			if r.Status == "selected" && !t.sameIdentity(ctx, &r) {
				r.Selected = nil
			}
		}
	}
	return r
}
func (t wlTool) sameIdentity(ctx context.Context, r *wlResult) bool {
	var now wlResult
	t.auth(ctx, &now)
	if now.Status != "ready" || now.UID != r.UID || now.Environment != r.Environment {
		r.Status = "auth_unknown"
		r.Items = nil
		return false
	}
	return true
}
func wlString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	}
	return ""
}
func wlJSON(raw string) map[string]any {
	var m map[string]any
	if !json.Valid([]byte(raw)) {
		return nil
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	if d.Decode(&m) != nil {
		return nil
	}
	return m
}
func (t wlTool) search(ctx context.Context, keyword string, r *wlResult) {
	r.Items = nil
	r.More = false
	r.Status = "query_failed"
	raw, err := t.run(ctx, "search", r.Kind, "--text", keyword)
	m := wlJSON(raw)
	key := "search_cli_person"
	if r.Kind == "group" {
		key = "search_group_cli"
	}
	body, _ := m[key].(map[string]any)
	sig, _ := m["verify-sign"].(map[string]any)
	rows, ok := body["data"].([]any)
	if err != nil || !ok || wlString(body["code"]) != "200" || wlString(sig["code"]) != "200" {
		return
	}
	page, _ := body["pagination"].(map[string]any)
	total, _ := strconv.Atoi(wlString(page["totalRows"]))
	r.More = total > len(rows)
	if len(rows) == 0 {
		r.Status = "not_found"
		return
	}
	valid := false
	for _, row := range rows {
		obj, _ := row.(map[string]any)
		get := func(k string) string { return strings.Join(strings.Fields(wikiText(wlString(obj[k]))), " ") }
		var c wlContact
		if r.Kind == "person" {
			c.Name, c.Dept = get("chineseName"), get("deptName")
			if id := wlString(obj["welinkId"]); wlValidID(id) {
				c.User = id
				valid = true
			}
		} else {
			c.Title, c.Owner = get("groupName"), get("ownerId")
			if id := wlString(obj["groupId"]); wlValidID(id) {
				c.Group = id
				valid = true
			}
		}
		r.Items = append(r.Items, c)
	}
	if valid {
		r.Status = "success"
	} else {
		r.Items = nil
	}
}
func (t wlTool) send(ctx context.Context, in wlInput, r *wlResult) {
	targetFlag := "--receiver"
	if in.kind == "group" {
		targetFlag = "--group-id"
	}
	args := []string{"im", "send-to-" + in.kind, targetFlag, in.target, "--text", in.text}
	if in.at != "" {
		args = append(args, "--atuserList", in.at)
	}
	if in.all {
		args = append(args, "--atAll")
	}
	r.Target, r.TargetType, r.Status = in.target, in.kind, "send_unknown"
	raw, err := t.run(ctx, args...)
	m := wlJSON(raw)
	r.Code = wlString(m["resultCode"])
	if r.Code == "" || len(r.Code) > 64 || !wlValidID(r.Code) {
		r.Code = ""
		return
	}
	if r.Code != "0" {
		r.Status = "send_failed"
		return
	}
	if err != nil {
		return
	}
	r.Status = "sent"
	r.MessageType = "text"
	data, _ := m["respData"].(map[string]any)
	ids, _ := data["msgIds"].([]any)
	for _, v := range ids {
		if id := wlString(v); id != "" {
			r.IDs = append(r.IDs, id)
		}
	}
	stamp := wlString(data["serverSendTime"])
	var at time.Time
	if n, e := strconv.ParseInt(stamp, 10, 64); e == nil && n > 0 {
		switch len(stamp) {
		case 13:
			at = time.UnixMilli(n)
		case 10:
			at = time.Unix(n, 0)
		}
	} else {
		at, _ = time.Parse(time.RFC3339, stamp)
	}
	if !at.IsZero() {
		r.Time = at.In(beijing).Format("2006-01-02 15:04:05")
	}
}
