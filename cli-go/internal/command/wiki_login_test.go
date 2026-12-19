package command

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestWaitWikiLogin(t *testing.T) {
	for _, tc := range []struct {
		name  string
		polls []string
		final string
		want  string
	}{
		{"success while open", []string{"not_authenticated", "ready"}, "", "ready"},
		{"exit after success", nil, "ready", "ready"},
		{"closed before login", nil, "not_authenticated", "login_incomplete"},
		{"temporary failure", []string{"execution_error"}, "ready", "ready"},
		{"unknown on exit", nil, "auth_unknown", "auth_unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			exit := make(chan struct{})
			ticks := make(chan time.Time, len(tc.polls))
			for range tc.polls {
				ticks <- time.Time{}
			}
			if len(tc.polls) == 0 {
				close(exit)
			}
			var r wikiResult
			count := 0
			waitWikiLogin(ctx, exit, ticks, &r, func(context.Context) {
				count++
				if count > len(tc.polls) {
					r.Status = tc.final
					return
				}
				r.Status = tc.polls[count-1]
				if count == len(tc.polls) && tc.final != "" {
					close(exit)
				}
			})
			expected := len(tc.polls)
			if tc.final != "" {
				expected++
			}
			if r.Status != tc.want || count != expected {
				t.Fatal(r.Status, count)
			}
		})
	}
}

func TestWikiLoginLifecycle(t *testing.T) {
	ctx := context.Background()
	r := wikiResult{Status: "not_authenticated", LoginPerformed: new(bool)}
	runWikiLogin(ctx, "wiki", time.Second, &r, func(string) (wikiConsole, error) { return wikiConsole{}, errors.New("no desktop") })
	if r.Status != "login_unavailable" || *r.LoginPerformed {
		t.Fatal(r)
	}
	aborted := false
	runWikiLogin(ctx, "wiki", time.Millisecond, &r, func(string) (wikiConsole, error) {
		return wikiConsole{exited: make(chan struct{}), close: func(stop bool) { aborted = stop }}, nil
	})
	if !aborted || r.Status != "login_timeout" || *r.LoginPerformed || r.Authenticated != nil {
		t.Fatal(r, aborted)
	}
}

func TestWikiLoginCommand(t *testing.T) {
	p := kbPaths(t)
	bin := wikiStub(t)
	calls := filepath.Join(bin, "calls")
	t.Setenv("WIKI_CALLS", calls)
	t.Setenv("PATH", t.TempDir())
	check := func(want string) {
		t.Helper()
		code, out, stderr := run(t, p, "wiki", "login", "--agent")
		var r wikiResult
		if json.Unmarshal([]byte(out), &r) != nil || r.Status != want || r.LoginPerformed == nil || *r.LoginPerformed || (code == 0) != (want == "ready") || strings.Contains(out+stderr, "private_cookie") {
			t.Fatal(code, out, stderr)
		}
	}
	check("not_installed")
	t.Setenv("PATH", bin)
	t.Setenv("WIKI_VERSION", "wiki version 2.0.0")
	t.Setenv("WIKI_AUTH", "已认证")
	check("ready")
	t.Setenv("WIKI_AUTH", "未认证 已认证")
	check("auth_unknown")
	t.Setenv("WIKI_AUTH", "未认证")
	if runtime.GOOS != "windows" {
		check("login_unavailable")
	}
	if code, out, _ := run(t, p, "wiki", "status", "--agent"); code == 0 || !strings.Contains(out, "not_authenticated") {
		t.Fatal(out)
	}
	if code, _, _ := run(t, p, "wiki", "login", "extra"); code == 0 {
		t.Fatal("accepted credentials as arguments")
	}
	if code, _, _ := run(t, p, "wiki", "login", "-o", "json", "--agent"); code == 0 {
		t.Fatal("conflicting output")
	}
	t.Setenv("WIKI_AUTH", "已认证")
	r := wikiResult{Status: "not_authenticated", LoginPerformed: new(bool)}
	path := filepath.Join(bin, "wiki")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	closed := false
	runWikiLogin(context.Background(), path, time.Second, &r, func(string) (wikiConsole, error) {
		done := make(chan struct{})
		close(done)
		return wikiConsole{exited: done, close: func(abort bool) { closed = !abort }}, nil
	})
	if !closed || r.Status != "ready" || !*r.LoginPerformed || r.Authenticated == nil || !*r.Authenticated {
		t.Fatal(r)
	}
	if b, err := os.ReadFile(calls); err != nil || strings.Contains(string(b), "auth|login") {
		t.Fatal(err, string(b))
	}
}
