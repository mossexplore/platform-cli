package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func TestSessionEnvironmentSwitchReturnsWhilePingLockIsHeld(t *testing.T) {
	t.Setenv("ML_HISTORY", "0")
	base, err := localstate.NewPaths(t.TempDir(), []byte(`{
		"current":"dev",
		"profiles":[{"name":"dev","api_endpoint":"https://dev.example.test"},{"name":"uat","api_endpoint":"https://uat.example.test"}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	paths := base.WithSession(localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "switch-with-busy-ping"})
	if _, err := paths.UseEnvironment("dev"); err != nil {
		t.Fatal(err)
	}
	unlock, err := base.LockPing()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	started := time.Now()
	code, _, stderr := run(t, paths, "env", "use", "uat")
	if code != 0 || !strings.Contains(stderr, "当前环境已切换为: uat") || strings.Contains(stderr, "保活登记") {
		t.Fatalf("expected successful switch without a legacy registration, got %d: %s", code, stderr)
	}
	if elapsed := time.Since(started); elapsed >= localstate.DefaultLockWait {
		t.Fatalf("switch waited for the default lock timeout: %v", elapsed)
	}
	state, _, err := paths.LoadSessionState()
	if err != nil || state.Current != "uat" {
		t.Fatalf("target environment was not saved: %+v, %v", state, err)
	}
}

func multiEnvFixture(t *testing.T, endpoint, accessURL string) localstate.Paths {
	t.Helper()
	dir := t.TempDir()
	raw := fmt.Sprintf(`{
		"current":"dev",
		"default_visible_environments":["dev"],
		"profiles":[
			{"name":"dev","alias":"开发环境","api_endpoint":%q,"platform_type":"wiserec","output_format":"table"},
			{"name":"uat","alias":"测试环境","api_endpoint":%q,"platform_type":"mlops","output_format":"table"}
		],
		"auth":{"auto_ping":false},
		"access_control":{"url":%q,"enable":true}
	}`, endpoint, endpoint, accessURL)
	paths, err := localstate.NewPaths(dir, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func saveSharedEnvState(t *testing.T, paths localstate.Paths, profileName, origin, username string) {
	t.Helper()
	expiry, err := json.Marshal(time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	creds := localstate.Credentials{
		Origin: origin, Profile: profileName, Username: username,
		Cookie: "fixture=local", CSRFToken: "test-csrf", ExpiresAt: expiry,
	}
	catalog := []localstate.Department{{ID: "dept-1", Name: "部门一", Tenants: []localstate.Tenant{
		{ID: "tenant-global", Name: "全局租户"},
		{ID: "tenant-a", Name: "租户A"},
		{ID: "tenant-b", Name: "租户B"},
	}}}
	if _, err := paths.WithoutSession().SaveLogin(creds, catalog, "tenant-global", ""); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyContextJSONOnlyForDSHPluginInvocation(t *testing.T) {
	base := multiEnvFixture(t, "https://dev.example.test", "https://uat.example.test")
	for _, env := range []map[string]string{
		{},
		{"DSH_SESSION_ID": "unmanaged"},
		{"DSH_SHELL": "1"},
		{"DSH_SHELL": "1", "DSH_SESSION_ID": " invalid "},
		{"DSH_SHELL": "1", "DSH_SESSION_ID": "dsh", "ML_SESSION_ID": "override"},
	} {
		scope := localstate.DetectSessionScope(func(key string) (string, bool) {
			value, ok := env[key]
			return value, ok
		})
		code, out, stderr := run(t, base.WithSession(scope), "context", "--json")
		if code != 2 || out != "" || !strings.Contains(stderr, "unknown flag: --json") {
			t.Fatalf("unexpected legacy invocation for %v: %d %q %q", env, code, out, stderr)
		}
	}
	dsh := base.WithSession(localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "dsh"})
	for _, args := range [][]string{
		{"context", "--json", "--agent"}, {"--agent", "context", "--json"},
		{"context", "--json", "-o", "table"}, {"context", "--json=true"},
		{"context", "--json", "--json"}, {"tree", "--json"},
	} {
		if code, out, stderr := run(t, dsh, args...); code != 2 || out != "" || !strings.Contains(stderr, "unknown flag") {
			t.Fatalf("unexpected compatibility for %v: %d %q %q", args, code, out, stderr)
		}
	}
	if code, out, stderr := run(t, dsh, "context", "--help"); code != 0 || strings.Contains(out, "--json") || !strings.Contains(out, "--output") {
		t.Fatalf("unexpected help: %d %q %q", code, out, stderr)
	}
}

func TestContextReportsTenantNameForTeamWithoutInheritingAnotherSession(t *testing.T) {
	origin := "https://preview.example.test"
	base := multiEnvFixture(t, origin, origin)
	sess := base.WithSession(localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "title-session"})
	other := base.WithSession(localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "other-title-session"})
	catalog := []localstate.Department{{ID: "dept", Tenants: []localstate.Tenant{{
		ID: "tenant", Name: "推荐平台", Teams: []localstate.Team{{
			ID: "team", Name: "实验团队", Status: "available", BusinessID: "team-business",
		}},
	}}}}
	saveLogin := func(expires time.Time) localstate.Credentials {
		t.Helper()
		expiry, err := json.Marshal(expires)
		if err != nil {
			t.Fatal(err)
		}
		_, err = base.SaveLogin(localstate.Credentials{
			Origin: origin, Profile: "dev", Username: "alice",
			Cookie: "fixture=local", CSRFToken: "test-csrf", ExpiresAt: expiry,
		}, catalog, "", "")
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := base.LoadOrInitializeConfig()
		if err != nil {
			t.Fatal(err)
		}
		creds, err := base.CredentialsFor(cfg.Profile())
		if err != nil {
			t.Fatal(err)
		}
		return creds
	}
	var expectedExpiry string
	assertContext := func(paths localstate.Paths, login, tenant, business string) {
		t.Helper()
		code, out, stderr := run(t, paths, "context", "-o", "json")
		legacyCode, legacyOut, legacyErr := run(t, paths, "context", "--json")
		if legacyCode != code || legacyOut != out || legacyErr != stderr {
			t.Fatalf("DSH plugin context differs from -o json: %d %q %q", legacyCode, legacyOut, legacyErr)
		}
		var fields map[string]string
		if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &fields) != nil {
			t.Fatalf("context command failed: code=%d out=%s stderr=%s", code, out, stderr)
		}
		wantTeam := ""
		if business == "team-business" && login == "有效" {
			wantTeam = "实验团队"
		}
		if business == "tenant" && login == "有效" {
			wantTeam = "未选择（租户级）"
		}
		if fields["环境名称"] != "开发环境" || fields["管理台"] != "搜推广工程平台" ||
			fields["当前团队"] != wantTeam || fields["登录到期时间"] != expectedExpiry ||
			fields["会话 ID"] != paths.Session.ID || fields["登录状态"] != login ||
			fields["当前租户"] != tenant || fields["当前业务"] != business {
			t.Fatalf("unexpected context fields: %v", fields)
		}
	}

	expiry := time.Date(2099, 1, 2, 19, 4, 5, 0, time.UTC)
	expectedExpiry = "2099-01-03 03:04:05"
	creds := saveLogin(expiry)
	for _, paths := range []localstate.Paths{sess, other} {
		if _, err := paths.UseEnvironment("dev"); err != nil {
			t.Fatal(err)
		}
	}
	assertContext(sess, "有效", "", "未绑定")
	cfg, err := sess.LoadOrInitializeConfig()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sess.SelectBusiness(cfg.Profile(), creds, "dept", "tenant", "team"); err != nil {
		t.Fatal(err)
	}
	assertContext(sess, "有效", "推荐平台", "team-business")
	assertContext(other, "有效", "", "未绑定")
	if _, err := other.SelectBusiness(cfg.Profile(), creds, "dept", "tenant", ""); err != nil {
		t.Fatal(err)
	}
	assertContext(other, "有效", "推荐平台", "tenant")
	expectedExpiry = "2020-01-02 08:00:00"
	saveLogin(time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC))
	assertContext(sess, "已过期", "", "team-business")
}

func TestDSHSessionCommandMatrixAndFailClosed(t *testing.T) {
	base := multiEnvFixture(t, "https://preview.example.test", "https://permissions.example.test")
	if _, err := base.LoadOrInitializeConfig(); err != nil {
		t.Fatal(err)
	}

	// 1. DSH_SHELL=1 without DSH_SESSION_ID must fail closed on every state command.
	broken := base.WithSession(localstate.DetectSessionScope(func(key string) (string, bool) {
		if key == "DSH_SHELL" {
			return "1", true
		}
		return "", false
	}))
	for _, args := range [][]string{{"context", "-o", "json"}, {"env", "use", "dev"}, {"user", "info"}} {
		code, _, stderr := run(t, broken, args...)
		if code == 0 || !strings.Contains(stderr, "DSH_SESSION_ID") {
			t.Fatalf("expected fail-closed on %v: code=%d stderr=%s", args, code, stderr)
		}
	}

	// 2. Fresh DSH session (unbound env): allow bootstrap commands, reject env-dependent commands.
	sess := base.WithSession(localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "dsh-sess-1"})
	code, out, stderr := run(t, sess, "context", "-o", "json")
	if code != 0 || stderr != "" || !strings.Contains(out, "会话隔离 (dsh)") ||
		!strings.Contains(out, "dsh-sess-1") || !strings.Contains(out, "未绑定") {
		t.Fatalf("unbound context: code=%d out=%s stderr=%s", code, out, stderr)
	}
	code, out, stderr = run(t, sess, "env", "list", "-o", "json")
	if code != 0 || !strings.Contains(out, `"dev"`) || strings.Contains(out, `"uat"`) || stderr != "" {
		t.Fatalf("unbound env list: code=%d out=%s stderr=%s", code, out, stderr)
	}
	code, out, stderr = run(t, sess, "tree", "--all")
	if code != 0 || stderr != "" || !strings.Contains(out, "当前环境：未绑定（会话模式）") {
		t.Fatalf("unbound tree --all: code=%d out=%s stderr=%s", code, out, stderr)
	}
	for _, blocked := range [][]string{{"env", "show"}, {"auth", "status"}, {"business", "list"}, {"business", "show"}, {"business", "tenant-a"}, {"tree"}, {"user", "info"}} {
		code, _, stderr := run(t, sess, blocked...)
		if code == 0 || !strings.Contains(stderr, "尚未绑定环境") {
			t.Fatalf("expected unbound env block for %v: code=%d stderr=%s", blocked, code, stderr)
		}
	}

	// 3. Bind env only: allow env show, auth status, business list, tree; reject business show & user info.
	saveSharedEnvState(t, base, "dev", "https://preview.example.test", "alice")
	code, _, stderr = run(t, sess, "env", "use", "dev")
	if code != 0 || !strings.Contains(stderr, "尚未选择业务") {
		t.Fatalf("env use dev: code=%d stderr=%s", code, stderr)
	}
	code, out, stderr = run(t, sess, "env", "show")
	if code != 0 || stderr != "" || !strings.Contains(out, "dev") {
		t.Fatalf("env show: code=%d out=%s stderr=%s", code, out, stderr)
	}
	code, out, stderr = run(t, sess, "auth", "status")
	if code != 0 || stderr != "" || !strings.Contains(out, "alice") || !strings.Contains(out, "businessId") {
		t.Fatalf("auth status: code=%d out=%s stderr=%s", code, out, stderr)
	}
	code, out, stderr = run(t, sess, "business", "list")
	if code != 0 || stderr != "" || !strings.Contains(out, "tenant-a") || strings.Contains(out, "*当前") {
		t.Fatalf("business list unbound should have no current marker: code=%d out=%s stderr=%s", code, out, stderr)
	}
	for _, blocked := range [][]string{{"business", "show"}, {"user", "info"}} {
		code, _, stderr := run(t, sess, blocked...)
		if code == 0 || !strings.Contains(stderr, "尚未选择业务") {
			t.Fatalf("expected unbound business block for %v: code=%d stderr=%s", blocked, code, stderr)
		}
	}

	// 4. Bind tenant-a and confirm business list/show & context reflect it without altering global state.
	code, out, stderr = run(t, sess, "business", "tenant-a")
	if code != 0 || !strings.Contains(out, "tenant-a") || !strings.Contains(stderr, "已切换") {
		t.Fatalf("business TENANT_ID: code=%d out=%s stderr=%s", code, out, stderr)
	}
	code, _, stderr = run(t, sess, "business", "missing")
	if code == 0 || !strings.Contains(stderr, "业务不可选") {
		t.Fatalf("unknown tenant should fail: code=%d stderr=%s", code, stderr)
	}
	code, out, stderr = run(t, sess, "business", "list")
	if code != 0 || stderr != "" || !strings.Contains(out, "[tenant-a] *当前") || strings.Contains(out, "[tenant-global] *当前") {
		t.Fatalf("business list bound: code=%d out=%s stderr=%s", code, out, stderr)
	}
	code, out, stderr = run(t, base, "context", "-o", "json")
	if code != 0 || stderr != "" || !strings.Contains(out, "全局默认") || !strings.Contains(out, "tenant-global") {
		t.Fatalf("global context altered: code=%d out=%s stderr=%s", code, out, stderr)
	}
}

func TestConcurrentSessionsDoNotCrossTalkOrTriggerTargetChanged(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode access body: %v", err)
				return
			}
			fmt.Fprint(w, allowResponse(body["username"], body["environment"], body["platform_origin"]))
		case "/ai/user/info":
			biz := r.Header.Get("ai-businessId")
			if biz != r.Header.Get("businessid") {
				t.Errorf("mismatched business headers: %q vs %q", biz, r.Header.Get("businessid"))
			}
			fmt.Fprintf(w, `{"result":{"code":0,"data":{"businessId":%q}}}`, biz)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	base := multiEnvFixture(t, server.URL, server.URL)
	if _, err := base.LoadOrInitializeConfig(); err != nil {
		t.Fatal(err)
	}
	saveSharedEnvState(t, base, "dev", server.URL, "alice")
	saveSharedEnvState(t, base, "uat", server.URL, "alice")

	sessA := base.WithSession(localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "parallel-a"})
	sessB := base.WithSession(localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "parallel-b"})

	if code, _, stderr := run(t, sessA, "env", "use", "dev"); code != 0 {
		t.Fatalf("sessA env use: %s", stderr)
	}
	if code, _, stderr := run(t, sessA, "business", "use", "tenant-a"); code != 0 {
		t.Fatalf("sessA business use: %s", stderr)
	}
	if code, _, stderr := run(t, sessA, "business", "use", "tenant-b", "--tenant", "tenant-a"); code != 2 ||
		!strings.Contains(stderr, "租户 ID 只能通过位置参数或 --tenant 指定一次") {
		t.Fatalf("sessA accepted two tenant selectors: code=%d stderr=%s", code, stderr)
	}
	if code, _, stderr := run(t, sessB, "env", "use", "dev"); code != 0 {
		t.Fatalf("sessB env use: %s", stderr)
	}
	if code, _, stderr := run(t, sessB, "business", "use", "--tenant", "tenant-b"); code != 0 {
		t.Fatalf("sessB business use: %s", stderr)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 40)
	runLoop := func(paths localstate.Paths, expectedTenant string) {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			var out, stderr bytes.Buffer
			code := Run(context.Background(), Options{
				Args: []string{"user", "info", "-o", "json"}, Version: "1.2.3", Stdout: &out, Stderr: &stderr,
				Paths: func() (localstate.Paths, error) { return paths, nil },
			})
			if code != 0 || !strings.Contains(out.String(), expectedTenant) {
				errCh <- fmt.Errorf("tenant %s iter %d failed: code=%d out=%s stderr=%s", expectedTenant, i, code, out.String(), stderr.String())
				return
			}
		}
	}

	wg.Add(3)
	go runLoop(sessA, "tenant-a")
	go runLoop(sessB, "tenant-b")
	go func() {
		defer wg.Done()
		sessC := base.WithSession(localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "parallel-c"})
		for i := 0; i < 5; i++ {
			var out, stderr bytes.Buffer
			_ = Run(context.Background(), Options{
				Args: []string{"env", "use", "uat"}, Version: "1.2.3", Stdout: &out, Stderr: &stderr,
				Paths: func() (localstate.Paths, error) { return sessC, nil },
			})
			_ = Run(context.Background(), Options{
				Args: []string{"env", "use", "dev"}, Version: "1.2.3", Stdout: &out, Stderr: &stderr,
				Paths: func() (localstate.Paths, error) { return sessC, nil },
			})
		}
	}()
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}

	// Verify global config.json was never modified by parallel sessions.
	raw, err := os.ReadFile(base.Config())
	if err != nil || string(raw) != `{"current":"dev"}` {
		t.Fatalf("global config modified: %s %v", raw, err)
	}
}
