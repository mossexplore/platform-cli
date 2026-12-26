package command

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func fixtureWL(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "welink-cli")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", path, "testdata/welink.go").CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("DSH_SESSION_ID", "")
	t.Setenv("DSH_SHELL", "")
	t.Setenv("WL_EXIT", "0")
	t.Setenv("WL_LOG", filepath.Join(dir, "calls"))
	t.Setenv("WL_AUTH", "valid (expires in 29m48s)")
	t.Setenv("WL_SEARCH", `{"verify-sign":{"code":"200"},"search_cli_person":{"code":"200","data":[{"chineseName":"张三","welinkId":"00123","deptName":"研发","private":"secret"},{"chineseName":"同名"}]},"search_group_cli":{"code":200,"data":[{"groupName":"群","groupId":9876543210987654321,"ownerId":"00004"}]}}`)
	t.Setenv("WL_SEND", `{"resultCode":"0","respData":{"msgIds":[9876543210987654321,"00003"],"serverSendTime":"2026-09-08T06:54:36.000+00:00"}}`)
	return path
}

func TestWeLinkAgent(t *testing.T) {
	p := kbPaths(t)
	fixtureWL(t)
	call := func(status string, args ...string) wlResult {
		t.Helper()
		code, out, err := run(t, p, append([]string{"--agent", "welink"}, args...)...)
		var result wlResult
		if json.Unmarshal([]byte(out), &result) != nil || result.Status != status || strings.Contains(out+err, "secret") || len(result.Fields) == 0 {
			t.Fatal(code, out, err)
		}
		return result
	}
	if call("ready", "status").UID != "0001" {
		t.Fatal("uid")
	}
	if r := call("success", "search", "person", "张三"); len(r.Items) != 2 || r.Items[0].User != "00123" || r.Items[1].selectable() {
		t.Fatal(r)
	}
	if r := call("success", "search", "group", "项目组"); r.Items[0].Group != "9876543210987654321" {
		t.Fatal(r)
	}
	call("confirmation_required", "send", "group", "001", "--text", "通知", "--at-all")
	call("auth_unknown", "send", "user", "001", "--text", "通知", "--sender-uid", "other")
	t.Setenv("WL_AUTH", "EXPIRED")
	call("refresh_pending", "status")
	text := "a & b > c\n%PATH% 中文 \"测试\""
	r := call("sent", "send", "user", "001", "--text", text)
	if len(r.IDs) != 2 || r.IDs[0] != "9876543210987654321" || r.Time != "2026-09-08 14:54:36" {
		t.Fatal(r)
	}
	got, _ := os.ReadFile(os.Getenv("WL_LOG"))
	if string(got) != "im\nsend-to-user\n--receiver\n001\n--text\n"+text+"\n" {
		t.Fatalf("%q", got)
	}
	for _, c := range []struct{ raw, exit, status string }{{"garbage", "0", "send_unknown"}, {`{"resultCode":"0"}`, "1", "send_unknown"}, {`{"resultCode":"99"}`, "1", "send_failed"}} {
		t.Setenv("WL_SEND", c.raw)
		t.Setenv("WL_EXIT", c.exit)
		call(c.status, "send", "user", "001", "--text", "消息")
	}
	got, _ = os.ReadFile(os.Getenv("WL_LOG"))
	if bytes.Count(got, []byte("send-to-user")) != 4 {
		t.Fatal("retried")
	}
	t.Setenv("WL_SEARCH", `{"search_cli_person":{"code":200,"data":[]},"verify-sign":{"code":500}}`)
	call("query_failed", "search", "person", "x")
	t.Setenv("WL_SEARCH", `{"search_cli_person":{"code":200,"data":[]},"verify-sign":{"code":200}}`)
	call("not_found", "search", "person", "x")
}

func TestWeLinkStdin(t *testing.T) {
	p := kbPaths(t)
	fixtureWL(t)
	var b bytes.Buffer
	msg := "保留\n空格  \n"
	code := Run(context.Background(), Options{Args: []string{"welink", "send", "user", "0001", "--text-stdin", "--agent"}, Stdin: strings.NewReader(msg), Stdout: &b, Stderr: &b, Paths: func() (localstate.Paths, error) { return p, nil }})
	data, _ := os.ReadFile(os.Getenv("WL_LOG"))
	if code != 0 || !strings.HasSuffix(string(data), msg+"\n") || strings.Contains(b.String(), "保留") {
		t.Fatal(code, b.String(), string(data))
	}
}

func TestWeLinkGuards(t *testing.T) {
	p := kbPaths(t)
	t.Setenv("PATH", t.TempDir())
	for _, args := range []string{"send user X --text a --text-stdin", "send group G --text a --at A --at-all", "send user X --at-all --text y", "send group G", "pick --type other --text-stdin", "install --upgrade --reinstall"} {
		if code, _, _ := run(t, p, append([]string{"welink"}, strings.Fields(args)...)...); code == 0 {
			t.Fatal(args)
		}
	}
	if code, out, _ := run(t, p, "welink", "status", "--agent"); code == 0 || !strings.Contains(out, "not_installed") {
		t.Fatal(code, out)
	}
}
func TestWeLinkPicker(t *testing.T) {
	tool := wlTool{program: fixtureWL(t)}
	for _, stale := range []bool{true, false} {
		a, b := net.Pipe()
		_ = b.SetDeadline(time.Now().Add(4 * time.Second))
		r := wlResult{UID: "0001", Environment: "pro", Items: []wlContact{{Name: "张三", User: "0002"}}}
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer a.Close()
			exchangeWL(context.Background(), a, "S", tool, wlInput{action: "pick", kind: "person", text: "消息"}, &r)
		}()
		read, write := json.NewDecoder(b), json.NewEncoder(b)
		var f wlFrame
		if e := read.Decode(&f); e != nil {
			t.Fatal(e)
		}
		old := f.Rows[0].ID
		if e := write.Encode(wlAction{Protocol: wlProtocol, ConfirmationID: f.ID, Action: "search", Kind: "group", Keyword: "项目组"}); e != nil {
			t.Fatal(e)
		}
		if e := read.Decode(&f); e != nil || f.Kind != "group" || f.Revision != 1 || len(f.Rows) != 1 || f.Text != "消息" {
			t.Fatal(e, f)
		}
		choice := f.Rows[0].ID
		if stale {
			choice = old
		}
		if e := write.Encode(wlAction{Protocol: wlProtocol, ConfirmationID: f.ID, Revision: 1, Action: "select", ChoiceID: choice}); e != nil {
			t.Fatal(e)
		}
		<-done
		b.Close()
		if stale && r.Status != "cancelled" || !stale && (r.Status != "selected" || r.Selected.Group != "9876543210987654321") {
			t.Fatal(r)
		}
	}
}

func TestWeLinkGroupContract(t *testing.T) {
	tool := wlTool{program: fixtureWL(t)}
	ctx := context.Background()
	for _, in := range []wlInput{
		{kind: "group", target: "0005", text: "请确认", at: "0002"},
		{kind: "group", target: "0005", text: "通知", all: true},
	} {
		var r wlResult
		tool.send(ctx, in, &r)
		if r.Status != "sent" || r.Target != "0005" {
			t.Fatal(r)
		}
	}
	data, _ := os.ReadFile(os.Getenv("WL_LOG"))
	if string(data) != "im\nsend-to-group\n--group-id\n0005\n--text\n请确认\n--atuserList\n0002\nim\nsend-to-group\n--group-id\n0005\n--text\n通知\n--atAll\n" {
		t.Fatalf("%q", data)
	}
}
func TestWeLinkAuthAndInstallSettings(t *testing.T) {
	tool := wlTool{program: fixtureWL(t)}
	var r wlResult
	for token, status := range map[string]string{"MISSING": "not_authenticated", "unknown": "auth_unknown", "EXPIRED": "refresh_pending", "valid (expires in 29m48s)": "ready"} {
		t.Setenv("WL_AUTH", token)
		tool.auth(context.Background(), &r)
		if r.Status != status || status == "ready" && r.Expires != 1788 {
			t.Fatal(token, r)
		}
	}
	for source, enabled := range map[string]bool{"https://npm.corp.test": true, "http://npm.corp.test": false, "https://a:b@corp.test": false, "https://npm.internal.example.com/": false} {
		paths, err := localstate.NewPaths(t.TempDir(), []byte(`{"current":"preview","profiles":[{"name":"preview","api_endpoint":"https://platform.test"}],"access_control":{"url":"https://permission.test"},"welink":{"install":{"enabled":true,"registry":"`+source+`"}}}`))
		if err != nil {
			t.Fatal(err)
		}
		w := paths.WeLinkSettings()
		if w.Install.Enabled != enabled || w.LoginTimeout != 300 || w.Install.Timeout != 600 {
			t.Fatal(w)
		}
	}
}
