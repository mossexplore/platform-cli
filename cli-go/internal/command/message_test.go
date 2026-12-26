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

func fixtureMessage(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "example-cli")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", path, "testdata/message.go").CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("DSH_SESSION_ID", "")
	t.Setenv("DSH_SHELL", "")
	t.Setenv("MSG_EXIT", "0")
	t.Setenv("MSG_LOG", filepath.Join(dir, "calls"))
	t.Setenv("MSG_AUTH", "valid (expires in 29m48s)")
	t.Setenv("MSG_SEARCH", `{"verify-sign":{"code":"200"},"search_cli_person":{"code":"200","data":[{"chineseName":"张三","accountId":"00123","deptName":"研发","private":"secret"},{"chineseName":"同名"}]},"search_group_cli":{"code":200,"data":[{"groupName":"群","groupId":9876543210987654321,"ownerId":"00004"}]}}`)
	t.Setenv("MSG_SEND", `{"resultCode":"0","respData":{"msgIds":[9876543210987654321,"00003"],"serverSendTime":"2026-09-08T06:54:36.000+00:00"}}`)
	return path
}

func TestMessageAgent(t *testing.T) {
	p := messagePaths(t)
	fixtureMessage(t)
	call := func(status string, args ...string) msgResult {
		t.Helper()
		code, out, err := run(t, p, append([]string{"--agent", "message"}, args...)...)
		var result msgResult
		if json.Unmarshal([]byte(out), &result) != nil || result.Status != status || strings.Contains(out+err, "secret") || len(result.Fields) == 0 {
			t.Fatal(code, out, err)
		}
		return result
	}
	if call("ready", "status").UID != "0001" {
		t.Fatal("uid")
	}
	if r := call("success", "search", "person", "张三"); len(r.Items) != 2 || r.Items[0].ID != "00123" || r.Items[1].selectable() {
		t.Fatal(r)
	}
	if r := call("success", "search", "group", "项目组"); r.Items[0].ID != "9876543210987654321" {
		t.Fatal(r)
	}
	call("confirmation_required", "send", "group", "001", "--text", "通知", "--at-all")
	call("auth_unknown", "send", "user", "001", "--text", "通知", "--sender-uid", "other")
	t.Setenv("MSG_AUTH", "EXPIRED")
	call("refresh_pending", "status")
	text := "a & b > c\n%PATH% 中文 \"测试\""
	r := call("sent", "send", "user", "001", "--text", text)
	if len(r.IDs) != 2 || r.IDs[0] != "9876543210987654321" || r.Time != "2026-09-08 14:54:36" {
		t.Fatal(r)
	}
	got, _ := os.ReadFile(os.Getenv("MSG_LOG"))
	if string(got) != "im\nsend-to-user\n--receiver\n001\n--text\n"+text+"\n" {
		t.Fatalf("%q", got)
	}
	for _, c := range []struct{ raw, exit, status string }{{"garbage", "0", "send_unknown"}, {`{"resultCode":"0"}`, "1", "send_unknown"}, {`{"resultCode":"99"}`, "1", "send_failed"}} {
		t.Setenv("MSG_SEND", c.raw)
		t.Setenv("MSG_EXIT", c.exit)
		call(c.status, "send", "user", "001", "--text", "消息")
	}
	got, _ = os.ReadFile(os.Getenv("MSG_LOG"))
	if bytes.Count(got, []byte("send-to-user")) != 4 {
		t.Fatal("retried")
	}
	t.Setenv("MSG_SEARCH", `{"search_cli_person":{"code":200,"data":[]},"verify-sign":{"code":500}}`)
	call("verification_failed", "search", "person", "x")
	t.Setenv("MSG_SEARCH", `{"search_cli_person":{"code":200,"data":[]},"verify-sign":{"code":200}}`)
	call("not_found", "search", "person", "x")
}

func TestMessageStdin(t *testing.T) {
	p := messagePaths(t)
	fixtureMessage(t)
	var b bytes.Buffer
	msg := "保留\n空格  \n"
	code := Run(context.Background(), Options{Args: []string{"message", "send", "user", "0001", "--text-stdin", "--agent"}, Stdin: strings.NewReader(msg), Stdout: &b, Stderr: &b, Paths: func() (localstate.Paths, error) { return p, nil }})
	data, _ := os.ReadFile(os.Getenv("MSG_LOG"))
	if code != 0 || !strings.HasSuffix(string(data), msg+"\n") || strings.Contains(b.String(), "保留") {
		t.Fatal(code, b.String(), string(data))
	}
}

func TestMessageGuards(t *testing.T) {
	p := messagePaths(t)
	t.Setenv("PATH", t.TempDir())
	for _, args := range []string{"send user X --text a --text-stdin", "send group G --text a --at A --at-all", "send user X --at-all --text y", "send group G", "pick --type other --text-stdin", "install --upgrade --reinstall"} {
		if code, _, _ := run(t, p, append([]string{"message"}, strings.Fields(args)...)...); code == 0 {
			t.Fatal(args)
		}
	}
	if code, out, _ := run(t, p, "message", "status", "--agent"); code == 0 || !strings.Contains(out, "not_installed") {
		t.Fatal(code, out)
	}
}
func TestMessagePicker(t *testing.T) {
	tool := msgTool{program: fixtureMessage(t)}
	for _, stale := range []bool{true, false} {
		a, b := net.Pipe()
		_ = b.SetDeadline(time.Now().Add(4 * time.Second))
		r := msgResult{UID: "0001", Environment: "pro", Items: []msgContact{{Name: "张三", ID: "0002"}}}
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer a.Close()
			exchangeMessage(context.Background(), a, "S", tool, msgInput{action: "pick", kind: "person", text: "消息"}, &r)
		}()
		read, write := json.NewDecoder(b), json.NewEncoder(b)
		var f msgFrame
		if e := read.Decode(&f); e != nil {
			t.Fatal(e)
		}
		old := f.Rows[0].ID
		if e := write.Encode(msgAction{Protocol: msgProtocol, ConfirmationID: f.ID, Action: "search", Kind: "group", Keyword: "项目组"}); e != nil {
			t.Fatal(e)
		}
		if e := read.Decode(&f); e != nil || f.Kind != "group" || f.Revision != 1 || len(f.Rows) != 1 || f.Text != "消息" {
			t.Fatal(e, f)
		}
		choice := f.Rows[0].ID
		if stale {
			choice = old
		}
		if e := write.Encode(msgAction{Protocol: msgProtocol, ConfirmationID: f.ID, Revision: 1, Action: "select", ChoiceID: choice}); e != nil {
			t.Fatal(e)
		}
		<-done
		b.Close()
		if stale && r.Status != "cancelled" || !stale && (r.Status != "selected" || r.Selected.ID != "9876543210987654321") {
			t.Fatal(r)
		}
	}
}

func TestMessageGroupContract(t *testing.T) {
	tool := msgTool{program: fixtureMessage(t)}
	ctx := context.Background()
	for _, in := range []msgInput{
		{kind: "group", target: "0005", text: "请确认", at: "0002"},
		{kind: "group", target: "0005", text: "通知", all: true},
	} {
		var r msgResult
		tool.send(ctx, in, &r)
		if r.Status != "sent" || r.Target != "0005" {
			t.Fatal(r)
		}
	}
	data, _ := os.ReadFile(os.Getenv("MSG_LOG"))
	if string(data) != "im\nsend-to-group\n--group-id\n0005\n--text\n请确认\n--atuserList\n0002\nim\nsend-to-group\n--group-id\n0005\n--text\n通知\n--atAll\n" {
		t.Fatalf("%q", data)
	}
}
func TestMessageAuthAndInstallSettings(t *testing.T) {
	tool := msgTool{program: fixtureMessage(t)}
	var r msgResult
	for token, status := range map[string]string{"MISSING": "not_authenticated", "unknown": "auth_unknown", "EXPIRED": "refresh_pending", "valid (expires in 29m48s)": "ready"} {
		t.Setenv("MSG_AUTH", token)
		tool.auth(context.Background(), &r)
		if r.Status != status || status == "ready" && r.Expires != 1788 {
			t.Fatal(token, r)
		}
	}
	for source, enabled := range map[string]bool{"https://npm.corp.test": true, "http://npm.corp.test": false, "https://a:b@corp.test": false, "https://npm.internal.example.com/": false} {
		paths, err := localstate.NewPaths(t.TempDir(), []byte(`{"current":"preview","profiles":[{"name":"preview","api_endpoint":"https://platform.test"}],"access_control":{"url":"https://permission.test"},"message":{"install":{"package":"@example/tool","enabled":true,"registry":"`+source+`"}}}`))
		if err != nil {
			t.Fatal(err)
		}
		w := paths.MessageSettings()
		if w.Install.Enabled != enabled || w.LoginTimeout != 300 || w.Install.Timeout != 600 {
			t.Fatal(w)
		}
	}
}

func messagePaths(t *testing.T) localstate.Paths {
	t.Helper()
	p, err := localstate.NewPaths(t.TempDir(), []byte(`{"current":"preview","profiles":[{"name":"preview","api_endpoint":"https://platform.test"}],"access_control":{"url":"https://permission.test"},"message":{"name":"Demo","cli":"example-cli"}}`))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMessageConfiguredSearch(t *testing.T) {
	p := messagePaths(t)
	fixtureMessage(t)
	t.Setenv("MSG_SEARCH", "\ufeff"+`{"search_cli_person":{"code":200,"data":[{"accountId":"001","otherId":"0002","chineseName":"甲"}]},"verify-sign":{"code":"200"}}`)
	invoke := func(p localstate.Paths, want string, args ...string) msgResult {
		t.Helper()
		_, out, _ := run(t, p, append([]string{"message", "--agent"}, args...)...)
		var r msgResult
		if json.Unmarshal([]byte(out), &r) != nil || r.Status != want {
			t.Fatalf("want %s, got %s", want, out)
		}
		return r
	}
	t.Setenv("ML_MESSAGE_NAME", "demo")
	t.Setenv("MSG_AUTH", "EXPIRED")
	if r := invoke(p, "success", "search", "person", "甲"); r.Items[0].ID != "001" || r.Tool != "Demo" {
		t.Fatal(r)
	}
	t.Setenv("ML_MESSAGE_NAME", "Other")
	invoke(p, "tool_mismatch", "status")
	custom, err := localstate.NewPaths(t.TempDir(), []byte(`{"current":"preview","profiles":[{"name":"preview","api_endpoint":"https://platform.test"}],"access_control":{"url":"https://permission.test"},"message":{"name":"Other","cli":"example-cli","account_field":"otherId"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if r := invoke(custom, "success", "search", "person", "甲"); r.Items[0].ID != "0002" {
		t.Fatal(r)
	}
	t.Setenv("ML_MESSAGE_CONFIG", "old")
	invoke(custom, "tool_mismatch", "status")
	t.Setenv("ML_MESSAGE_CONFIG", "")
	invoke(kbPaths(t), "not_configured", "status")
	for raw, status := range map[string]string{
		"banner\n{}": "invalid_response",
		`{"search_cli_person":{"code":200,"data":[]}}`:                                             "verification_failed",
		`{"search_cli_person":{"code":200,"data":[{"accountId":"1"}]},"verify-sign":{"code":200}}`: "missing_field",
		`{"search_cli_person":{"code":"500"}}`:                                                     "search_failed",
	} {
		t.Setenv("MSG_SEARCH", raw)
		invoke(custom, status, "search", "person", "甲")
	}
	t.Setenv("MSG_SEND", `{"resultCode":0,"respData":{"msgIds":[]}}`)
	invoke(custom, "send_unknown", "send", "user", "001", "--text", "a")
	t.Setenv("DSH_SHELL", "1")
	invoke(custom, "confirmation_required", "send", "user", "001", "--text", "b")
	data, _ := os.ReadFile(os.Getenv("MSG_LOG"))
	if bytes.Count(data, []byte("send-to-user")) != 1 {
		t.Fatal("send without confirmation")
	}
}

func TestMessageChildConfirmation(t *testing.T) {
	t.Setenv("ML_MESSAGE_TICKET", "one-use")
	r := msgResult{Tool: "Demo", ConfigID: "config", UID: "0001", Environment: "pro"}
	a, b := net.Pipe()
	defer b.Close()
	_ = b.SetDeadline(time.Now().Add(3 * time.Second))
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer a.Close()
		exchangeMessage(context.Background(), a, "S", msgTool{}, msgInput{confirm: true, action: "send", kind: "group", target: "012", at: "007", text: "会议\n通知"}, &r)
	}()
	var f msgFrame
	if err := json.NewDecoder(b).Decode(&f); err != nil {
		t.Fatal(err)
	}
	if f.UID != "0001" || f.Environment != "pro" || f.Tool != "Demo" || f.ConfigID != "config" || f.Ticket != "one-use" || f.Text != "会议\n通知" || f.Target != "012" || f.At != "007" || f.Rows == nil {
		t.Fatal(f)
	}
	if err := json.NewEncoder(b).Encode(msgAction{Protocol: msgProtocol, ConfirmationID: f.ID, Action: "confirm"}); err != nil {
		t.Fatal(err)
	}
	<-done
	if r.Status != "confirmed" {
		t.Fatal(r)
	}
}

func TestMessageAttachmentDispatch(t *testing.T) {
	p := messagePaths(t)
	tool := msgTool{program: fixtureMessage(t)}
	dir := t.TempDir()
	var expected strings.Builder
	for _, kind := range []string{"image", "file"} {
		name := map[string]string{"file": "计划 A&B.pdf", "image": "设计图 (2).png"}[kind]
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("private-data"), 0600); err != nil {
			t.Fatal(err)
		}
		a, ok := inspectAttachment(kind, path)
		if !ok {
			t.Fatal("inspect failed")
		}
		code, out, diag := run(t, p, "message", "send", "user", "0001", "--"+kind, path, "--agent")
		var r msgResult
		if code != 0 || json.Unmarshal([]byte(out), &r) != nil || r.Status != "sent" || r.MessageType != kind || strings.Contains(out+diag, dir) {
			t.Fatal(out, diag)
		}
		expected.WriteString("im\nsend-to-user\n--receiver\n0001\n--" + kind + "\n" + path + "\n")
		code, out, diag = run(t, p, "message", "send", "group", "002", "--"+kind, path, "--agent")
		if code == 0 || !strings.Contains(out, "confirmation_required") || strings.Contains(out+diag, dir) {
			t.Fatal(out, diag)
		}
		in := msgInput{action: "send", kind: "group", target: "002", confirm: true, attachment: a}
		t.Setenv("ML_MESSAGE_TICKET", "one-use")
		left, right := net.Pipe()
		_ = right.SetDeadline(time.Now().Add(3 * time.Second))
		done := make(chan struct{})
		var result msgResult
		go func() {
			defer close(done)
			defer left.Close()
			exchangeMessage(context.Background(), left, "test", tool, in, &result)
		}()
		var frame msgFrame
		if err := json.NewDecoder(right).Decode(&frame); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(frame)
		if frame.AttachmentName != name || frame.AttachmentType != kind || frame.AttachmentKey != a.key || frame.Text != "" || bytes.Contains(raw, []byte("private-data")) || bytes.Contains(raw, []byte(filepath.Base(dir)+"/")) {
			t.Fatal(string(raw))
		}
		if err := json.NewEncoder(right).Encode(msgAction{Protocol: msgProtocol, ConfirmationID: frame.ID, Action: "confirm"}); err != nil {
			t.Fatal(err)
		}
		<-done
		right.Close()
		if result.Status != "confirmed" {
			t.Fatal(result)
		}
		tool.send(context.Background(), in, &result)
		if result.Status != "sent" || result.MessageType != kind {
			t.Fatal(result)
		}
		expected.WriteString("im\nsend-to-group\n--group-id\n002\n--" + kind + "\n" + path + "\n")
		if err := os.WriteFile(path, []byte("private-edit"), 0600); err != nil {
			t.Fatal(err)
		}
		tool.send(context.Background(), in, &result)
		if result.Status != "attachment_changed" {
			t.Fatal(result)
		}
	}
	got, err := os.ReadFile(os.Getenv("MSG_LOG"))
	if err != nil || string(got) != expected.String() {
		t.Fatal(string(got), err)
	}
}

func TestMessageAttachmentValidation(t *testing.T) {
	p := messagePaths(t)
	fixtureMessage(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "报告.pdf")
	if err := os.WriteFile(path, []byte("file contents"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"send", "user", "A", "--file", path, "--text", "x"},
		{"send", "group", "G", "--image", path, "--at", "U"},
		{"send", "group", "G", "--file", path, "--at-all"},
		{"pick", "--image", path, "--text-stdin"},
		{"send", "user", "A", "--image", path, "--file", path},
		{"send", "user", "A", "--file", dir},
		{"send", "user", "A", "--image", path + ".missing"},
		{"send", "user", "A", "--file", ""},
	} {
		code, out, diag := run(t, p, append([]string{"message", "--agent"}, args...)...)
		if code == 0 || strings.Contains(out+diag, dir) {
			t.Fatal(args, code, out, diag)
		}
	}
	if _, err := os.Stat(os.Getenv("MSG_LOG")); !os.IsNotExist(err) {
		t.Fatal("unexpected send")
	}
	t.Setenv("DSH_SHELL", "1")
	t.Setenv("ML_MESSAGE_PREVIEW", "file")
	var out bytes.Buffer
	code := Run(context.Background(), Options{Args: []string{"message", "status", "--agent"}, Stdin: strings.NewReader(path), Stdout: &out, Stderr: &out, Paths: func() (localstate.Paths, error) { return p, nil }})
	var status msgResult
	a, _ := inspectAttachment("file", path)
	if code != 0 || json.Unmarshal(out.Bytes(), &status) != nil || status.AttachmentName != "报告.pdf" || status.AttachmentKey != a.key || strings.Contains(out.String(), "file contents") || strings.Contains(out.String(), dir) {
		t.Fatal(code, out.String())
	}
}

func TestMessageCachedSendProbe(t *testing.T) {
	p := messagePaths(t)
	fixtureMessage(t)
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("MSG_TRACE", trace)
	invoke := func(want string, args ...string) msgResult {
		t.Helper()
		_, out, _ := run(t, p, append([]string{"message", "--agent"}, args...)...)
		var r msgResult
		if json.Unmarshal([]byte(out), &r) != nil || r.Status != want {
			t.Fatal(want, out)
		}
		return r
	}
	calls := func(want string) {
		t.Helper()
		b, _ := os.ReadFile(trace)
		if got := strings.Join(strings.Fields(string(b)), ","); got != want {
			t.Fatalf("want %q got %q", want, got)
		}
		if err := os.WriteFile(trace, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("MSG_AUTH", "EXPIRED")
	r := invoke("refresh_pending", "status")
	if r.ToolStamp == "" {
		t.Fatal("missing stamp")
	}
	calls("--version,auth")
	invoke("sent", "send", "user", "001", "--text", "hello")
	calls("--version,auth,im")
	t.Setenv("DSH_SHELL", "1")
	t.Setenv("ML_MESSAGE_TICKET", "ticket")
	t.Setenv("ML_MESSAGE_CONFIG", r.ConfigID)
	t.Setenv("ML_MESSAGE_TOOL_STAMP", r.ToolStamp)
	t.Setenv("ML_MESSAGE_ENVIRONMENT", "other")
	args := []string{"send", "group", "01", "--text", "hello", "--sender-uid", "0001"}
	invoke("auth_unknown", args...)
	calls("auth")
	t.Setenv("ML_MESSAGE_ENVIRONMENT", "pro")
	invoke("confirmation_required", args...)
	calls("auth")
	t.Setenv("ML_MESSAGE_TOOL_STAMP", "changed")
	invoke("confirmation_required", args...)
	calls("--version,auth")
	t.Setenv("ML_MESSAGE_TOOL_STAMP", r.ToolStamp)
	t.Setenv("MSG_AUTH", "invalid")
	invoke("not_authenticated", args...)
	calls("auth")
	t.Setenv("ML_MESSAGE_PREVIEW", "file")
	t.Setenv("ML_MESSAGE_PREVIEW_ONLY", "1")
	var out bytes.Buffer
	code := Run(context.Background(), Options{Args: []string{"message", "status", "--agent"}, Stdin: strings.NewReader(trace), Stdout: &out, Stderr: &out, Paths: func() (localstate.Paths, error) { return p, nil }})
	var preview msgResult
	if code != 0 || json.Unmarshal(out.Bytes(), &preview) != nil || preview.Status != "attachment_ready" || preview.AttachmentKey == "" || preview.UID != "" {
		t.Fatal(out.String())
	}
	calls("")
	for _, invalid := range []msgResult{{Status: "refresh_pending", UID: "001"}, {Status: "ready", Environment: "test"}, {Status: "not_authenticated", UID: "001", Environment: "test"}} {
		if sendableIdentity(&invalid) {
			t.Fatal("missing identity or login accepted")
		}
	}
}
