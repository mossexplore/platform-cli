package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/edgelogin"
	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
)

func expectAgentError(t *testing.T, p localstate.Paths, want string, args ...string) map[string]any {
	t.Helper()
	code, out, stderr := run(t, p, append(args, "--agent")...)
	var result struct{ Error map[string]any }
	if code != 1 || json.Unmarshal([]byte(out), &result) != nil || result.Error["code"] != want || strings.Count(out, "\n") != 1 || stderr == "" {
		t.Fatalf("%v: %d %s %s", args, code, out, stderr)
	}
	return result.Error
}

func TestConnectSelectionAndLogin(t *testing.T) {
	paths, err := localstate.NewPaths(t.TempDir(), []byte(`{"current":"other","profiles":[{"name":"other","alias":"开发环境","api_endpoint":"https://other.example.test"},{"name":"preview","alias":"镜像环境","api_endpoint":"https://preview.example.test"},{"name":"alt","alias":"乌兰镜像环境","api_endpoint":"https://alt.example.test"}],"default_visible_environments":["preview","alt","other"]}`))
	if err != nil {
		t.Fatal(err)
	}
	detail := expectAgentError(t, paths, "ENV_AMBIGUOUS", "env", "connect", "镜像环境")
	if len(detail["candidates"].([]any)) != 2 {
		t.Fatal(detail)
	}
	expectAgentError(t, paths, "ENV_NOT_FOUND", "env", "connect", "未知")
	cfg, err := paths.LoadOrInitializeConfig()
	if err != nil || cfg.Current != "other" {
		t.Fatal(cfg.Current, err)
	}
	var out bytes.Buffer
	cmd := newConnect(Options{}, func() (localstate.Paths, localstate.Config, error) { return paths, cfg, nil }, func(_ context.Context, p localstate.Paths, c localstate.Config, skip bool, _ io.Writer) (edgelogin.Summary, error) {
		if !skip || c.Current != "alt" {
			t.Fatal(c.Current)
		}
		expiry, _ := json.Marshal(time.Now().Add(time.Hour))
		_, err := p.SaveLogin(localstate.Credentials{Profile: c.Current, Origin: c.Profile().Origin(), Username: "alice", Cookie: "c=1", CSRFToken: "token", ExpiresAt: expiry}, nil, "", "")
		return edgelogin.Summary{}, err
	})
	cmd.SetOut(&output.AgentWriter{Writer: &out})
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"乌兰镜像", "--skip-preflight"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"loginReused":false`) || !strings.Contains(out.String(), `"ready":false`) {
		t.Fatal(out.String())
	}
	saveState(t, paths, "https://preview.example.test")
	for i, args := range [][]string{{"env", "connect", "preview", "--agent"}, {"env", "connect", "--agent"}} {
		code, raw, stderr := run(t, paths, args...)
		var v map[string]any
		if code != 0 || json.Unmarshal([]byte(raw), &v) != nil || v["environment"] != "preview" || v["environmentChanged"] != (i == 0) || v["loginReused"] != true || v["ready"] != true || v["businessId"] != "business-real" {
			t.Fatalf("%d %s %s", code, raw, stderr)
		}
	}
	paths.Session = localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "dsh-connect"}
	expectAgentError(t, paths, "ENV_NOT_BOUND", "env", "connect")
	expectAgentError(t, paths, "ENV_NOT_BOUND", "service", "list")
	code, raw, stderr := run(t, paths, "env", "connect", "preview", "--agent")
	if code != 0 || !strings.Contains(raw, `"ready":false`) || !strings.Contains(raw, `"loginReused":true`) {
		t.Fatal(code, raw, stderr)
	}
}

func TestAgentOnDemand(t *testing.T) {
	for _, status := range []int{200, 401, 403} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assertBusinessHeader(t, r)
			if strings.HasSuffix(r.URL.Path, "/access/check") {
				assertAccess(t, w, r, "ml service list")
				return
			}
			w.WriteHeader(status)
			fmt.Fprint(w, `{"result":{"code":0,"count":1,"services":[{"serviceId":"abc","serviceName":"xx","env":"production"}]}}`)
		}))
		defer server.Close()
		p := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
		expectAgentError(t, p, "AUTH_REQUIRED", "service", "list")
		for _, ttl := range []time.Duration{-time.Hour, time.Hour} {
			expires, _ := json.Marshal(time.Now().Add(ttl))
			if _, err := p.SaveLogin(localstate.Credentials{Profile: "preview", Username: "preview-user", Origin: server.URL, Cookie: "fixture=local", CSRFToken: "test-csrf", ExpiresAt: expires}, nil, "", ""); err != nil {
				t.Fatal(err)
			}
			if ttl < 0 {
				expectAgentError(t, p, "AUTH_EXPIRED", "service", "list")
			} else {
				expectAgentError(t, p, "BUSINESS_NOT_BOUND", "service", "list")
			}
		}
		saveState(t, p, server.URL)
		switch status {
		case 200:
			v := compactResult(t, p, "service", "list", "--agent")
			ctx := v["context"].(map[string]any)
			if v["fields"].(map[string]any)["env"] != "服务环境" || ctx["environment"] != "preview" || ctx["businessId"] != "business-real" || v["items"].([]any)[0].(map[string]any)["env"] != "production" {
				t.Fatal(v)
			}
			code, out, stderr := run(t, p, "service", "list", "-o", "json")
			if code != 0 || strings.Contains(out, `"context"`) {
				t.Fatal(code, out, stderr)
			}
		case 401:
			if expectAgentError(t, p, "AUTH_EXPIRED", "service", "list")["refreshRequired"] != true {
				t.Fatal("stale credentials reused")
			}
		case 403:
			expectAgentError(t, p, "PERMISSION_DENIED", "service", "list")
		}
		server.Close()
		expectAgentError(t, p, "NETWORK_ERROR", "service", "list")
	}
}

func TestEdgeCommandsStopOnUnreachableEnvironment(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	port := server.Listener.Addr().(*net.TCPAddr).Port
	server.Close()
	paths, err := localstate.NewPaths(t.TempDir(), []byte(fmt.Sprintf(`{"current":"preview","profiles":[{"name":"preview","alias":"测试环境","api_endpoint":%q}]}`, server.URL)))
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"env", "connect", "preview"}, {"login"}, {"business", "refresh"}} {
		detail := expectAgentError(t, paths, "ENV_UNREACHABLE", args...)
		if detail["reason"] != "TCP_CONNECTION_REFUSED" || detail["port"] != fmt.Sprint(port) || detail["environment"] != "preview" || detail["retryable"] != false || !strings.Contains(fmt.Sprint(detail["message"]), fmt.Sprint(port)) {
			t.Fatalf("%v: %v", args, detail)
		}
	}
}

func TestEdgePreflightIsOptOut(t *testing.T) {
	root := newRoot(Options{Version: "test"})
	for _, path := range []string{"login", "env connect", "business refresh"} {
		cmd, _, err := root.Find(strings.Fields(path))
		if err != nil {
			t.Fatal(err)
		}
		if value, err := cmd.Flags().GetBool("skip-preflight"); err != nil || value {
			t.Fatalf("%s: %v %v", path, value, err)
		}
		if err := cmd.ParseFlags([]string{"--skip-preflight"}); err != nil {
			t.Fatal(err)
		}
		if value, err := cmd.Flags().GetBool("skip-preflight"); err != nil || !value {
			t.Fatalf("%s: %v %v", path, value, err)
		}
	}
}
