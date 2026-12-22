package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func TestVersionDoesNotReadState(t *testing.T) {
	var out, stderr bytes.Buffer
	code := Run(context.Background(), Options{
		Args: []string{"--version"}, Version: "1.2.3", Stdout: &out, Stderr: &stderr,
		Paths: func() (localstate.Paths, error) {
			t.Fatal("version attempted to read state")
			return localstate.Paths{}, nil
		},
	})
	if code != 0 || out.String() != "ml 1.2.3\n" || stderr.Len() != 0 {
		t.Fatalf("version: %d %s %s", code, &out, &stderr)
	}
}

func TestContextAndTree(t *testing.T) {
	paths := localstate.Paths{Dir: t.TempDir()}
	paths = fixtureConfig(t, paths.Dir, "https://preview.example.test/path?private=value#secret", "https://permissions.example.test", true, "mlops", "")
	code, out, stderr := run(t, paths, "context", "-o", "json")
	if code != 0 || stderr != "" || !strings.Contains(out, "当前环境") ||
		strings.Contains(out, "preview.example.test") || strings.Contains(out, "平台地址") {
		t.Fatalf("context: %d %s %s", code, out, stderr)
	}
	if badCode, _, badStderr := run(t, paths, "context", "--json"); badCode != 2 || !strings.Contains(badStderr, "unknown flag") {
		t.Fatalf("expected --json to be rejected on context: %d %s", badCode, badStderr)
	}
	if badCode, _, badStderr := run(t, paths, "context", "-o", "yaml"); badCode != 2 || !strings.Contains(badStderr, "table 或 json") {
		t.Fatalf("expected invalid output to be rejected on context: %d %s", badCode, badStderr)
	}
	code, out, stderr = run(t, paths, "context")
	if code != 0 || stderr != "" || !strings.Contains(out, "┃ 字段") ||
		strings.Index(out, "运行模式") >= strings.Index(out, "CLI 版本") {
		t.Fatalf("context table: %d %s %s", code, out, stderr)
	}
	code, out, stderr = run(t, paths, "tree")
	if code != 0 || stderr != "" || strings.Contains(out, "查询当前登录用户信息") {
		t.Fatalf("filtered tree: %d %s %s", code, out, stderr)
	}
	code, out, stderr = run(t, paths, "tree", "--all")
	if code != 0 || stderr != "" || !strings.Contains(out, "查询当前登录用户信息  [当前环境禁用]") ||
		!strings.Contains(out, "├── login  ") || strings.Index(out, "├── login  ") >= strings.Index(out, "├── tree  ") {
		t.Fatalf("full tree: %d %s %s", code, out, stderr)
	}
	for _, manager := range []string{"wiserec", "mlops"} {
		paths := fixtureConfig(t, t.TempDir(), "https://preview.example.test", "https://permissions.example.test", true, manager, "")
		full := compactResult(t, paths, "tree", "--all", "--agent")
		filtered := compactResult(t, paths, "tree", "--agent")
		code, plain, stderr := run(t, paths, "tree", "--all", "-l", "0")
		if code != 0 || stderr != "" || full["platform"] != manager || filtered["platform"] != manager {
			t.Fatal(code, stderr, full["platform"], filtered["platform"])
		}
		var check func([]any)
		check = func(nodes []any) {
			for _, entry := range nodes {
				node := entry.(map[string]any)
				summary := node["summary"].(string)
				if !strings.Contains(plain, summary) {
					t.Errorf("%s: missing visible command %s", manager, summary)
				}
				if children, ok := node["children"].([]any); ok {
					check(children)
				}
			}
		}
		check(full["commands"].([]any))
		for _, node := range filtered["commands"].([]any) {
			name := node.(map[string]any)["name"]
			if name == "user" || (manager == "mlops" && name == "mtp") {
				t.Errorf("unexpected visible branch %s on %s", name, manager)
			}
		}
	}
}

func TestTreeLevelSubtreeAndSearch(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	paths := fixtureConfig(t, t.TempDir(), "https://preview.example.test", "https://permissions.example.test", true, "wiserec", "")

	// Default ml tree collapses at level 2 and guides users to subtree, -s, and -l 0.
	code, out, stderr := run(t, paths, "tree")
	if code != 0 || stderr != "" {
		t.Fatalf("default tree failed: %d %s", code, stderr)
	}
	for _, want := range []string{"[+1 个子命令]", "已展示前 2 层", "ml tree -s <关键词>", "ml tree -l 0"} {
		if !strings.Contains(out, want) {
			t.Fatalf("default tree missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "download  按作业状态自动下载训练日志") {
		t.Fatalf("default level-2 tree should fold level-3 commands:\n%s", out)
	}

	// Subtree view expands all levels under the selected command by default.
	code, out, stderr = run(t, paths, "tree", "train")
	if code != 0 || stderr != "" || !strings.Contains(out, "ml train  管理训练任务、执行实例与日志") ||
		!strings.Contains(out, "download  按作业状态自动下载训练日志") || strings.Contains(out, "├── env  ") {
		t.Fatalf("subtree ml tree train failed: %d %q\n%s", code, stderr, out)
	}

	// Multi-level subtree view.
	code, out, stderr = run(t, paths, "tree", "service", "host")
	if code != 0 || stderr != "" || !strings.Contains(out, "ml service host  ") || !strings.Contains(out, "log-search  ") {
		t.Fatalf("subtree ml tree service host failed: %d %q\n%s", code, stderr, out)
	}

	// Keyword search expands matched branches and omits unrelated top-level groups.
	code, out, stderr = run(t, paths, "tree", "-s", "日志")
	if code != 0 || stderr != "" || !strings.Contains(out, "download  按作业状态自动下载训练日志") ||
		!strings.Contains(out, "共匹配") || strings.Contains(out, "├── env  ") {
		t.Fatalf("search tree failed: %d %q\n%s", code, stderr, out)
	}

	// Empty search shows helpful hint.
	code, out, stderr = run(t, paths, "tree", "-s", "不存在的关键词xyz")
	if code != 0 || stderr != "" || !strings.Contains(out, "未找到匹配") {
		t.Fatalf("empty search tree failed: %d %q\n%s", code, stderr, out)
	}

	// Explicit -l 1 shows only top-level commands.
	code, out, stderr = run(t, paths, "tree", "-l", "1")
	if code != 0 || stderr != "" || !strings.Contains(out, "已展示前 1 层") || strings.Contains(out, "│   ├── list  ") {
		t.Fatalf("level-1 tree failed: %d %q\n%s", code, stderr, out)
	}

	// Invalid arguments and negative level return usage exit code 2.
	if badCode, _, badStderr := run(t, paths, "tree", "nonexistent"); badCode != 2 || !strings.Contains(badStderr, "未找到命令") {
		t.Fatalf("expected unknown command error: %d %s", badCode, badStderr)
	}
	if badCode, _, badStderr := run(t, paths, "tree", "-l", "-1"); badCode != 2 || !strings.Contains(badStderr, "--level") {
		t.Fatalf("expected negative level error: %d %s", badCode, badStderr)
	}
}

func TestMEPRemovedFromCLI(t *testing.T) {
	for _, manager := range []string{"wiserec", "mlops"} {
		paths := fixtureConfig(t, t.TempDir(), "https://preview.example.test", "", false, manager, "")
		for _, args := range [][]string{{"--help"}, {"tree"}, {"tree", "--all"}} {
			code, out, stderr := run(t, paths, args...)
			if code != 0 || stderr != "" || slices.Contains(strings.Fields(out), "mep") {
				t.Fatalf("%s %v: %d %s %s", manager, args, code, out, stderr)
			}
		}
	}
	var out, stderr bytes.Buffer
	code := Run(context.Background(), Options{
		Args: []string{"mep", "config", "get"}, Version: "1.2.3", Stdout: &out, Stderr: &stderr,
		Paths: func() (localstate.Paths, error) {
			t.Fatal("removed command attempted to read state")
			return localstate.Paths{}, nil
		},
	})
	if code == 0 || out.Len() != 0 || !strings.Contains(stderr.String(), `unknown command "mep"`) {
		t.Fatalf("removed command: %d %s %s", code, &out, &stderr)
	}
}

func runWithMEP(paths localstate.Paths, args ...string) (int, string, string) {
	var out, stderr bytes.Buffer
	options := Options{Args: args, Version: "1.2.3", Stdout: &out, Stderr: &stderr,
		Paths: func() (localstate.Paths, error) { return paths, nil }}
	root := newRoot(options)
	root.AddCommand(newMEP(options, func() (localstate.Paths, localstate.Config, error) {
		cfg, err := paths.LoadOrInitializeConfig()
		return paths, cfg, err
	}))
	if err := root.ExecuteContext(context.Background()); err != nil {
		return 1, out.String(), err.Error()
	}
	return 0, out.String(), stderr.String()
}

func TestMEPRequestBoundaries(t *testing.T) {
	paths := localstate.Paths{Dir: t.TempDir()}
	var mu sync.Mutex
	var serverOrigin string
	var events []string
	wantAudit := "ml mep config get test-key -o json"
	var accessReply string
	var accessID, accessRequestID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, r.URL.Path)
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || r.Method != "POST" {
			t.Errorf("invalid request: %s %v", r.Method, err)
		}
		if r.Header.Get("businessid") != "business-real" || r.Header.Get("X-CLI-Version") != "1.2.3" {
			t.Errorf("unexpected business identity or version")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			if r.Header.Get("Cookie") != "" || r.Header.Get("csrftoken") != "" {
				t.Error("access service received browser credentials")
			}
			if r.Header.Get("ai-request-source") != "" {
				t.Error("access service received the platform source header")
			}
			if body["environment"] != "preview" || body["username"] != "preview-user" ||
				body["platform_origin"] != serverOrigin || body["command"] != "ml mep config get" ||
				body["full_command"] != wantAudit {
				t.Errorf("unexpected access body: %v", body)
			}
			accessID, accessRequestID = r.Header.Get("X-CLI-Invocation-ID"), r.Header.Get("X-Request-ID")
			fmt.Fprintln(w, accessReply)
		case "/ai/backend/mep/config/queryConfig":
			if len(body) != 1 || body["key"] != "test-key" || r.Header.Get("Cookie") != "fixture=local" ||
				r.Header.Get("ai-request-source") != "wiserec-cli" ||
				r.Header.Get("csrftoken") != "test-csrf" || r.Header.Get("ai-businessId") != "business-real" {
				t.Error("incorrect platform request")
			}
			if accessID == "" || r.Header.Get("X-CLI-Invocation-ID") != accessID ||
				accessRequestID == r.Header.Get("X-Request-ID") {
				t.Error("incorrect invocation correlation")
			}
			fmt.Fprintln(w, `{"result":{"code":0},"additional":9223372036854775807}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer server.Close()
	mu.Lock()
	serverOrigin = server.URL
	accessReply = allowResponse("preview-user", "preview", serverOrigin)
	mu.Unlock()
	paths = fixtureConfig(t, paths.Dir, server.URL+"/ui?local=fixture", server.URL, false, "mlops", "")
	saveState(t, paths, server.URL)
	legacy := `{"current":"preview","profiles":[{"name":"preview","api_endpoint":"https://untrusted.example.test"}],"access_control":{"enable":false}}`
	if err := os.WriteFile(paths.Config(), []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	code, out, stderr := runWithMEP(paths, "mep", "config", "get", "test-key", "-o", "json")
	if code != 0 || stderr != "" || !strings.Contains(out, "9223372036854775807") {
		t.Fatalf("query: %d %s %s", code, out, stderr)
	}
	mu.Lock()
	sequence := strings.Join(events, ",")
	mu.Unlock()
	if sequence != "/cli-permission/api/v1/access/check,/ai/backend/mep/config/queryConfig" {
		t.Fatalf("request sequence: %s", sequence)
	}

	mu.Lock()
	wantAudit = "ml mep config get test-key -o table"
	mu.Unlock()
	code, out, stderr = runWithMEP(paths, "mep", "config", "get", "test-key", "-o", "table")
	if code != 0 || stderr != "" || !strings.Contains(out, "┃ 字段") ||
		!strings.Contains(out, `{"code": 0}`) || !strings.Contains(out, "9223372036854775807") {
		t.Fatalf("query table: %d %s %s", code, out, stderr)
	}

	for _, reply := range []string{
		`{"allowed":false,"reason":"DENIED"}`,
		`{"allowed":true,"username":"someone-else","environment":"preview"}`,
		`{"allowed":true,"username":"preview-user","environment":"different"}`,
		`{"allowed":"true","username":"preview-user","environment":"preview"}`,
		`{"allowed":false,"reason":"CLI_VERSION_TOO_OLD"}`,
	} {
		mu.Lock()
		accessReply, events = reply, nil
		wantAudit = "ml mep config get test-key"
		mu.Unlock()
		code, out, stderr = runWithMEP(paths, "mep", "config", "get", "test-key")
		if code == 0 || out != "" || stderr == "" {
			t.Fatalf("expected denial: %s %d %s %s", reply, code, out, stderr)
		}
		mu.Lock()
		sequence = strings.Join(events, ",")
		mu.Unlock()
		if sequence != "/cli-permission/api/v1/access/check" {
			t.Fatalf("request escaped denial: %s", sequence)
		}
	}

	mu.Lock()
	accessReply = fmt.Sprintf(`{"allowed":false,"reason":"COMMAND_DISABLED","username":"preview-user","environment":"preview",
		"command_policy":{"environment":"preview","platform_origin":%q,"revision":1,"deny":["ml mep config get"]}}`, server.URL)
	mu.Unlock()
	code, out, stderr = runWithMEP(paths, "mep", "config", "get", "test-key")
	if code == 0 || out != "" || !strings.Contains(stderr, "服务端拒绝命令") {
		t.Fatalf("server command policy: %d %s %s", code, out, stderr)
	}
	code, out, stderr = runWithMEP(paths, "tree")
	if code != 0 || stderr != "" || strings.Contains(out, "查询一个 MEP 配置项") {
		t.Fatalf("cached server policy: %d %s %s", code, out, stderr)
	}

	mu.Lock()
	events = nil
	mu.Unlock()
	paths = fixtureConfig(t, paths.Dir, "http://127.0.0.1:1/ui", server.URL, false, "mlops", "")
	code, out, stderr = runWithMEP(paths, "mep", "config", "get", "test-key")
	if code == 0 || out != "" || !strings.Contains(stderr, "登录缓存") {
		t.Fatalf("changed origin: %d %s %s", code, out, stderr)
	}
	paths = fixtureConfig(t, paths.Dir, server.URL, server.URL, false, "mlops", "")
	business, err := os.ReadFile(paths.Business())
	if err != nil {
		t.Fatal(err)
	}
	modified := strings.Replace(string(business), `"selected":{"department_id":"dept","tenant_id":"tenant","team_id":"team","businessId":"business-real"}`, `"selected":{"department_id":"dept","tenant_id":"tenant","team_id":"team","businessId":"business-other"}`, 1)
	if modified == string(business) {
		t.Fatal("did not modify the current selection")
	}
	if err := os.WriteFile(paths.Business(), []byte(modified), 0600); err != nil {
		t.Fatal(err)
	}
	code, out, stderr = runWithMEP(paths, "mep", "config", "get", "test-key")
	if code == 0 || out != "" || !strings.Contains(stderr, "selected.businessId") {
		t.Fatalf("invalid selection: %d %s %s", code, out, stderr)
	}
	mu.Lock()
	eventCount := len(events)
	mu.Unlock()
	if eventCount != 0 {
		t.Fatalf("invalid local session made %d requests", eventCount)
	}
}

func run(t *testing.T, paths localstate.Paths, args ...string) (int, string, string) {
	t.Helper()
	var out, stderr bytes.Buffer
	code := Run(context.Background(), Options{
		Args: args, Version: "1.2.3", Stdout: &out, Stderr: &stderr,
		Paths:      func() (localstate.Paths, error) { return paths, nil },
		KBSettings: paths.KBSettings,
	})
	return code, out.String(), stderr.String()
}

func fixtureConfig(t *testing.T, dir, endpoint, access string, deny bool, manager, jupyterURL string) localstate.Paths {
	t.Helper()
	rules := "[]"
	if deny {
		rules = `["ml user"]`
	}
	input := fmt.Sprintf(`{"current":"preview","profiles":[
		{"name":"other","api_endpoint":"https://other.example.test","platform_type":"wiserec"},
		{"name":"preview","api_endpoint":%q,"platform_type":%q,"command_policy":{"deny":%s},"jupyter":{"server_url":%q}}],
		"access_control":{"url":%q}}`, endpoint, manager, rules, jupyterURL, access)
	paths, err := localstate.NewPaths(dir, []byte(input))
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func saveState(t *testing.T, paths localstate.Paths, origin string) {
	t.Helper()
	expiry, err := json.Marshal(time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	credentials := localstate.Credentials{
		Profile: "preview", Origin: origin, Username: "preview-user",
		Cookie: "fixture=local", CSRFToken: "test-csrf", ExpiresAt: expiry,
	}
	catalog := []localstate.Department{{ID: "dept", Tenants: []localstate.Tenant{{
		ID: "tenant", Teams: []localstate.Team{{ID: "team", Key: "browser-alias", Status: "available", BusinessID: "business-real"}},
	}}}}
	id, err := paths.SaveLogin(credentials, catalog, "browser-alias", "")
	if err != nil || id != "business-real" {
		t.Fatalf("save login: %s %v", id, err)
	}
}
