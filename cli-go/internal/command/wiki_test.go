package command

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func TestWikiCommands(t *testing.T) {
	p, err := localstate.NewPaths(t.TempDir(), []byte(`{"current":"dev","profiles":[{"name":"dev","api_endpoint":"https://platform.test"}],"access_control":{"url":"https://permission.test"},"wiki":{"url_prefixes":["https://one.test/docs/","https://two.test/domains"],"cli_install_url":"https://tools.test/install"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, out, _ := run(t, p, "wiki", "--help"); strings.Contains(out, "config") || !strings.Contains(out, "status") || !strings.Contains(out, "get") {
		t.Fatal(out)
	}
	bin := wikiStub(t)
	exe := filepath.Join(bin, "wiki")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	calls := filepath.Join(bin, "calls")
	t.Setenv("WIKI_CALLS", calls)
	t.Setenv("PATH", t.TempDir())
	const target = "https://two.test/domains/42?a=1&b=2#title"
	check := func(want string, args ...string) wikiResult {
		t.Helper()
		code, out, stderr := run(t, p, append([]string{"wiki", "--agent"}, args...)...)
		var r wikiResult
		if json.Unmarshal([]byte(out), &r) != nil || r.Status != want || (code == 0) != (want == "ready" || want == "success") || strings.Contains(out+stderr, "private_cookie") || strings.Contains(out, "one.test") || (r.InstallURL != "") != (want == "not_installed") || !strings.Contains(r.Fields["status"], want+"=") {
			t.Fatalf("%s: %d %s %s", want, code, out, stderr)
		}
		return r
	}
	if r := check("not_installed", "status"); r.Installed == nil || *r.Installed || r.Authenticated != nil || r.InstallURL != "https://tools.test/install" {
		t.Fatal(r)
	}
	check("not_installed", "get", target)
	t.Setenv("PATH", bin)
	if _, err := wikiRun(context.Background(), exe, 0, "-v"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	check("unsupported_url", "get", "https://two.test/domains-other/42")
	if _, e := os.Stat(calls); !os.IsNotExist(e) {
		t.Fatal("unexpected subprocess")
	}
	t.Setenv("WIKI_VERSION", "notice wiki version 9.0-beta")
	t.Setenv("WIKI_AUTH", "notice\n✓ 已认证")
	t.Setenv("WIKI_DOC", `{"title":"说明","content":"# 标题\n正文","document_type":"Markdown","last_update_time":"2026-09-08T06:54:36.000+00:00","unknown":"private_cookie"}`)
	r := check("success", "get", target)
	if r.Content != "# 标题\n正文" || r.Updated != "2026-09-08 14:54:36" || r.URL != "https://two.test/domains/42" {
		t.Fatal(r)
	}
	if b, _ := os.ReadFile(calls); string(b) != "-v\nauth|status\ndoc|get|"+target+"\n" {
		t.Fatalf("calls: %q", b)
	}
	check("ready", "status")
	for _, args := range [][]string{{"status", "-o", "table"}, {"get", target}, {"get", target, "-o", "json"}} {
		if code, out, e := run(t, p, append([]string{"wiki"}, args...)...); code != 0 || out == "" || strings.Contains(out, "private_cookie") {
			t.Fatal(args, code, out, e)
		}
	}
	for _, bad := range []string{"{}", "bad", `{"content":" "}`, `{"content":42}`} {
		t.Setenv("WIKI_DOC", bad)
		check("invalid_content", "get", target)
	}
	t.Setenv("WIKI_DOC", `{"document_type":"富文本","content":"纯文本"}`)
	if r := check("success", "get", target); r.Content != "纯文本" || r.Updated != "" {
		t.Fatal(r)
	}
	t.Setenv("WIKI_DOC", "error")
	check("read_failed", "get", target)
	for _, a := range []string{"未知", "未认证 已认证"} {
		t.Setenv("WIKI_AUTH", a)
		check("auth_unknown", "get", target)
	}
	t.Setenv("WIKI_AUTH", "未认证")
	if r := check("not_authenticated", "get", target); r.Authenticated == nil || *r.Authenticated {
		t.Fatal(r)
	}
	t.Setenv("WIKI_VERSION", "other")
	check("invalid_cli", "status")
	for _, args := range [][]string{{"get"}, {"status", "--agent", "-o", "json"}, {"get", target, "-o", "table"}, {"get", "http://two.test/domains/42"}} {
		if code, _, _ := run(t, p, append([]string{"wiki"}, args...)...); code == 0 {
			t.Fatal(args)
		}
	}
}

func wikiStub(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	exe := filepath.Join(bin, "wiki")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if b, err := exec.Command("go", "build", "-o", exe, "testdata/wiki.go").CombinedOutput(); err != nil {
		t.Fatal(string(b), err)
	}
	return bin
}

func TestWikiLogout(t *testing.T) {
	p := kbPaths(t)
	bin := wikiStub(t)
	t.Setenv("PATH", t.TempDir())
	if code, out, _ := run(t, p, "wiki", "logout", "--agent"); code == 0 || !strings.Contains(out, "not_installed") {
		t.Fatal(code, out)
	}
	t.Setenv("PATH", bin)
	t.Setenv("WIKI_VERSION", "wiki version 1.1.4")
	const cleared = "✓ 已清除：cookie、auth_token_source、sso_account、sso_password"
	for _, tc := range []struct {
		name                        string
		flags                       []string
		message, stderr, fail, want string
	}{
		{"table", nil, cleared, "", "", "logged_out"},
		{"json", []string{"-o", "json"}, "已清除", "", "", "logged_out"},
		{"agent", []string{"--agent"}, "提示\n" + cleared, "1", "", "logged_out"},
		{"missing marker", []string{"--agent"}, "private_cookie", "", "", "logout_unconfirmed"},
		{"nonzero exit", []string{"--agent"}, cleared, "1", "1", "execution_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := filepath.Join(t.TempDir(), "calls")
			t.Setenv("WIKI_CALLS", calls)
			t.Setenv("WIKI_LOGOUT", tc.message)
			t.Setenv("WIKI_LOGOUT_STDERR", tc.stderr)
			t.Setenv("WIKI_LOGOUT_ERROR", tc.fail)
			code, out, stderr := run(t, p, append([]string{"wiki", "logout"}, tc.flags...)...)
			if (code == 0) != (tc.want == "logged_out") {
				t.Fatal(code, out, stderr)
			}
			for _, secret := range []string{"cookie", "auth_token_source", "sso_account", "sso_password"} {
				if strings.Contains(out+stderr, secret) {
					t.Fatal("raw logout output exposed")
				}
			}
			if b, err := os.ReadFile(calls); err != nil || string(b) != "-v\nauth|logout\n" {
				t.Fatalf("calls: %q %v", b, err)
			}
			if len(tc.flags) == 0 {
				if !strings.Contains(out, "已清除") {
					t.Fatal(out)
				}
				return
			}
			var r wikiResult
			if err := json.Unmarshal([]byte(out), &r); err != nil || r.Status != tc.want {
				t.Fatal(err, out)
			}
			if tc.flags[0] == "--agent" && !strings.Contains(r.Fields["status"], tc.want+"=") {
				t.Fatal(r.Fields)
			}
			if code == 0 {
				if r.Authenticated == nil || *r.Authenticated {
					t.Fatal(out)
				}
			} else if r.Authenticated != nil {
				t.Fatal(out)
			}
		})
	}
	calls := filepath.Join(t.TempDir(), "calls")
	t.Setenv("WIKI_CALLS", calls)
	for _, args := range [][]string{{"extra"}, {"-o", "text"}, {"-o", "json", "--agent"}} {
		if code, _, _ := run(t, p, append([]string{"wiki", "logout"}, args...)...); code == 0 {
			t.Fatal(args)
		}
	}
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Fatal("invalid arguments invoked wiki")
	}
}
