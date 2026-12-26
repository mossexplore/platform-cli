package command

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

type msgTool struct{ path, program, script, accountField string }

// Run npm's declared JS entry point directly. A .cmd shim would interpret
// message content as shell syntax, even with quoting on some Windows hosts.
func locateMessage(cfg localstate.MessageSettings) (msgTool, string) {
	path, e := exec.LookPath(cfg.CLI)
	if errors.Is(e, exec.ErrNotFound) {
		return msgTool{}, "not_installed"
	}
	if e != nil || !filepath.IsAbs(path) {
		return msgTool{}, "invalid_cli"
	}
	t := msgTool{path: path, program: path, accountField: cfg.AccountField}
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(path), ".exe") {
		name := cfg.Install.Package
		if name == "" {
			name = cfg.CLI
		}
		dir := filepath.Join(filepath.Dir(path), "node_modules", filepath.FromSlash(name))
		data, e := os.ReadFile(filepath.Join(dir, "package.json"))
		var pkg struct {
			Name string
			Bin  json.RawMessage
		}
		if e != nil || json.Unmarshal(data, &pkg) != nil || pkg.Name != name {
			return t, "invalid_cli"
		}
		var bin string
		if json.Unmarshal(pkg.Bin, &bin) != nil {
			var bins map[string]string
			if json.Unmarshal(pkg.Bin, &bins) != nil {
				return t, "invalid_cli"
			}
			bin = bins[cfg.CLI]
		}
		t.program, e = exec.LookPath("node.exe")
		if e != nil || !filepath.IsLocal(bin) {
			return t, "invalid_cli"
		}
		t.script = filepath.Join(dir, bin)
	}
	return t, ""
}
func (t msgTool) run(ctx context.Context, args ...string) (string, error) {
	child, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if t.script != "" {
		args = append([]string{t.script}, args...)
	}
	cmd := exec.CommandContext(child, t.program, args...)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(entry), "ML_MESSAGE_") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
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

// Only reuse the version probe for the same executable and npm entry point.
func (t msgTool) stamp() string {
	h := sha256.New()
	for _, path := range []string{t.path, t.program, t.script} {
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return ""
		}
		fmt.Fprintf(h, "%q:%d:%d;", path, info.Size(), info.ModTime().UnixNano())
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func probeMessage(ctx context.Context, cfg localstate.MessageSettings, expected string) (msgTool, msgResult) {
	t, status := locateMessage(cfg)
	if status != "" {
		return t, msgResult{Status: status}
	}
	stamp := t.stamp()
	if stamp != "" && expected == stamp {
		return t, msgResult{Status: "installed", ToolStamp: stamp}
	}
	v, e := t.run(ctx, "--version")
	if e != nil || !localstate.ValidWikiVersion(v) {
		return t, msgResult{Status: "invalid_cli"}
	}
	return t, msgResult{Status: "installed", Version: v, ToolStamp: stamp}
}

var msgValidToken = regexp.MustCompile(`^valid(?:\s+\(expires in [^)]+\))?$`)

func (t msgTool) auth(ctx context.Context, r *msgResult) {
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
			if msgValidID(value) {
				r.UID = value
			}
		case "Environment":
			if msgValidID(value) {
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
	} else if msgValidToken.MatchString(token) && r.UID != "" && r.Environment != "" {
		r.Status = "ready"
		if _, v, ok := strings.Cut(token, "expires in "); ok {
			if d, e := time.ParseDuration(strings.TrimSuffix(v, ")")); e == nil && d >= 0 {
				r.Expires = int64(d.Seconds())
			}
		}
	}
}
func (t msgTool) login(ctx context.Context, r *msgResult, seconds int) {
	win, e := startMessageLogin(t.path)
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
func previewAttachment(cmd *cobra.Command, r *msgResult) {
	kind := os.Getenv("ML_MESSAGE_PREVIEW")
	raw, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), 128*1024))
	if err != nil || !filepath.IsAbs(string(raw)) {
		r.Status = "invalid_attachment"
		return
	}
	a, ok := inspectAttachment(kind, string(raw))
	if !ok {
		r.Status = "invalid_attachment"
		return
	}
	r.AttachmentName, r.AttachmentKey = a.name, a.key
}

func runMessage(cmd *cobra.Command, in msgInput, cfg localstate.MessageSettings) msgResult {
	ctx := cmd.Context()
	if !cfg.Configured() {
		return msgResult{Status: "not_configured"}
	}
	raw, _ := json.Marshal(cfg)
	configID := fmt.Sprintf("%x", sha256.Sum256(raw))
	if want := os.Getenv("ML_MESSAGE_NAME"); want != "" && !strings.EqualFold(want, cfg.Name) {
		return msgResult{Status: "tool_mismatch", Tool: cfg.Name}
	}
	if want := os.Getenv("ML_MESSAGE_CONFIG"); want != "" && want != configID {
		return msgResult{Status: "tool_mismatch", Tool: cfg.Name}
	}
	bound := os.Getenv("DSH_SHELL") == "1" && agentMode(cmd) && os.Getenv("ML_MESSAGE_CONFIG") == configID
	if bound && in.action == "status" && os.Getenv("ML_MESSAGE_PREVIEW_ONLY") == "1" {
		r := msgResult{Tool: cfg.Name, ConfigID: configID, Status: "attachment_ready"}
		previewAttachment(cmd, &r)
		return r
	}
	expected := ""
	if bound && (in.action == "send" || in.action == "search") {
		expected = os.Getenv("ML_MESSAGE_TOOL_STAMP")
	}
	t, r := probeMessage(ctx, cfg, expected)
	r.Tool, r.CLI, r.ConfigID = cfg.Name, cfg.CLI, configID
	if in.action == "install" || r.Status == "not_installed" {
		i := cfg.Install
		r.InstallAvailable = i.Enabled && runtime.GOOS == "windows"
		r.InstallURL = i.URL
		if i.Enabled {
			r.Package, r.InstallVersion = i.Package, i.Version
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
		if installMessage(ctx, cfg, in.reinstall) {
			_, after := probeMessage(ctx, cfg, "")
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
		// The plugin supplies a private stdin path on the first status call. The
		// subsequent send challenge must match this draft, even after login.
		if kind := os.Getenv("ML_MESSAGE_PREVIEW"); kind != "" && os.Getenv("DSH_SHELL") == "1" && agentMode(cmd) {
			previewAttachment(cmd, &r)
		}
		return r
	}
	if in.action == "login" {
		if r.Status == "not_authenticated" || r.Status == "refresh_pending" || r.Status == "auth_unknown" {
			t.login(ctx, &r, cfg.LoginTimeout)
		}
		return r
	}
	if in.action == "send" {
		if !sendableIdentity(&r) {
			return r
		}
		if in.uid != "" && in.uid != r.UID || bound && os.Getenv("ML_MESSAGE_ENVIRONMENT") != "" && os.Getenv("ML_MESSAGE_ENVIRONMENT") != r.Environment {
			r.Status = "auth_unknown"
			return r
		}
		if in.confirm {
			interactMessage(cmd, t, in, &r)
			if r.Status != "confirmed" {
				return r
			}
			// An interactive prompt can stay open for minutes. A DSH ticket is issued
			// after the user's click and binds the live identity in the pipe exchange.
			if !bound || os.Getenv("ML_MESSAGE_TICKET") == "" {
				var now msgResult
				t.auth(ctx, &now)
				if !sendableIdentity(&now) || now.UID != r.UID || now.Environment != r.Environment {
					r.Status = "auth_unknown"
					return r
				}
			}
		}
		t.send(ctx, in, &r)
		return r
	}
	refreshedSearch := false
	if r.Status == "refresh_pending" {
		uid, env := r.UID, r.Environment
		var err error
		if in.keyword != "" {
			r.Kind = in.kind
			t.search(ctx, in.keyword, &r)
			refreshedSearch = true
		} else {
			_, err = t.run(ctx, "im", "query-recent-conversation")
		}
		searchStatus := r.Status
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
		if r.Status != "ready" {
			r.Items = nil
			return r
		}
		if refreshedSearch {
			r.Status = searchStatus
		}
	} else if r.Status != "ready" {
		return r
	}
	r.Kind = in.kind
	if in.keyword != "" && !refreshedSearch {
		t.search(ctx, in.keyword, &r)
	}
	if in.action == "pick" || in.choose {
		if r.Status == "success" || r.Status == "not_found" || r.Status == "ready" || os.Getenv("DSH_SHELL") == "1" {
			if r.Status != "success" && r.Status != "ready" {
				r.Message = messageStates.Label(r.Status)
			}
			interactMessage(cmd, t, in, &r)
			if r.Status == "selected" && !t.sameIdentity(ctx, &r) {
				r.Selected = nil
			}
		}
	}
	return r
}

// The transport refreshes an expired token on the send itself. Missing
// identity fields or an expired token without that hint never authorize it.
func sendableIdentity(r *msgResult) bool {
	if r.Status != "ready" && r.Status != "refresh_pending" {
		return false
	}
	if r.UID == "" || r.Environment == "" {
		r.Status = "auth_unknown"
		return false
	}
	return true
}
func (t msgTool) sameIdentity(ctx context.Context, r *msgResult) bool {
	var now msgResult
	t.auth(ctx, &now)
	if now.Status != "ready" || now.UID != r.UID || now.Environment != r.Environment {
		r.Status = "auth_unknown"
		r.Items = nil
		return false
	}
	return true
}
func msgString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	}
	return ""
}
func msgJSON(raw string) map[string]any {
	var m map[string]any
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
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
func (t msgTool) search(ctx context.Context, keyword string, r *msgResult) {
	r.Items = nil
	r.More = false
	r.Status = "search_failed"
	raw, err := t.run(ctx, "search", r.Kind, "--text", keyword)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			r.Status = "search_timeout"
		}
		return
	}
	m := msgJSON(raw)
	if m == nil {
		r.Status = "invalid_response"
		return
	}
	key := "search_cli_person"
	if r.Kind == "group" {
		key = "search_group_cli"
	}
	body, _ := m[key].(map[string]any)
	sig, _ := m["verify-sign"].(map[string]any)
	rows, ok := body["data"].([]any)
	if body == nil || msgString(body["code"]) == "" {
		r.Status = "invalid_response"
		return
	}
	if msgString(body["code"]) != "200" {
		return
	}
	if msgString(sig["code"]) != "200" {
		r.Status = "verification_failed"
		return
	}
	if !ok {
		r.Status = "invalid_response"
		return
	}
	r.Status = "missing_field"
	page, _ := body["pagination"].(map[string]any)
	total, _ := strconv.Atoi(msgString(page["totalRows"]))
	r.More = total > len(rows)
	if len(rows) == 0 {
		r.Status = "not_found"
		return
	}
	valid := false
	for _, row := range rows {
		obj, _ := row.(map[string]any)
		get := func(k string) string { return strings.Join(strings.Fields(wikiText(msgString(obj[k]))), " ") }
		var c msgContact
		if r.Kind == "person" {
			c.Name, c.Dept = get("chineseName"), get("deptName")
			if id := msgString(obj[t.accountField]); msgValidID(id) {
				c.ID = id
				valid = true
			}
		} else {
			c.Name, c.Owner = get("groupName"), get("ownerId")
			if id := msgString(obj["groupId"]); msgValidID(id) {
				c.ID = id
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
func (t msgTool) send(ctx context.Context, in msgInput, r *msgResult) {
	targetFlag := "--receiver"
	if in.kind == "group" {
		targetFlag = "--group-id"
	}
	kind, value := "text", in.text
	if a := in.attachment; a.kind != "" {
		if key, err := a.fingerprint(); err != nil || key != a.key {
			r.Status = "attachment_changed"
			return
		}
		kind, value = a.kind, a.path
	}
	args := []string{"im", "send-to-" + in.kind, targetFlag, in.target, "--" + kind, value}
	if in.at != "" {
		args = append(args, "--atuserList", in.at)
	}
	if in.all {
		args = append(args, "--atAll")
	}
	r.Target, r.TargetType, r.Status = in.target, in.kind, "send_unknown"
	raw, err := t.run(ctx, args...)
	m := msgJSON(raw)
	r.Code = msgString(m["resultCode"])
	if r.Code == "" || len(r.Code) > 64 || !msgValidID(r.Code) {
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

	r.MessageType = kind
	data, _ := m["respData"].(map[string]any)
	ids, _ := data["msgIds"].([]any)
	for _, v := range ids {
		if id := msgString(v); msgValidID(id) {
			r.IDs = append(r.IDs, id)
		}
	}
	if len(r.IDs) == 0 {
		return
	}
	r.Status = "sent"
	stamp := msgString(data["serverSendTime"])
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
