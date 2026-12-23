package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func yamlFixture(t *testing.T, query func(map[string]any) (int, []any)) localstate.Paths {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			if !strings.HasPrefix(fmt.Sprint(readRequest(t, r)["command"]), "ml yaml ") {
				t.Error("wrong access command")
			}
			fmt.Fprint(w, allowPreview(r))
		case "/ai/user/info":
			fmt.Fprint(w, `{"result":{"code":0,"isSuperAdmin":false,"isAISupporter":true}}`)
		case "/ai/backend/mep/deployyaml/queryDeployYamlList":
			if r.Method != "POST" {
				t.Error(r.Method)
			}
			count, items := query(readRequest(t, r))
			json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"code": 0, "count": count, "deployYamlInfos": items}})
		default:
			t.Error(r.URL.Path)
		}
	}))
	t.Cleanup(s.Close)
	p, err := localstate.NewPaths(t.TempDir(), []byte(fmt.Sprintf(`{"current":"preview","profiles":[{"name":"preview","api_endpoint":%q,"platform_type":"mlops","mep_resource_cluster":{"region":{"华北":"north","华南":"south"}}}],"access_control":{"url":%q}}`, s.URL, s.URL)))
	if err != nil {
		t.Fatal(err)
	}
	saveState(t, p, s.URL)
	return p
}

func TestYAMLVisibilityAndPermissions(t *testing.T) {
	p := yamlFixture(t, func(b map[string]any) (int, []any) { t.Errorf("unexpected query %v", b); return 0, []any{} })
	setTestAdminRole(t, p, false, false)
	wise := fixtureConfig(t, t.TempDir(), "https://preview.example.test", "", false, "wiserec", "")
	for _, args := range []string{"yaml list", "yaml detail demo --business-id target", "yaml risk demo -A"} {
		for _, paths := range []localstate.Paths{p, wise} {
			code, out, stderr := run(t, paths, strings.Fields(args+" --agent")...)
			if code == 0 || !strings.Contains(out, "PERMISSION_DENIED") {
				t.Fatal(args, code, out, stderr)
			}
		}
	}
	for _, s := range []string{"list --page-size 201", "list --page 0", "list --run-type Java", "list --status 3", "list --region east", "list --risk-item true", "list --exact", "detail demo -A --business-id target", "risk demo --agent -o json", "list --business-id ''"} {
		args := strings.Fields("yaml " + s)
		if args[len(args)-1] == "''" {
			args[len(args)-1] = ""
		}
		if c, _, err := run(t, p, args...); c != 2 {
			t.Fatal(s, c, err)
		}
	}
	for _, width := range []string{"80", "160"} {
		t.Setenv("COLUMNS", width)
		t.Setenv("TERMINAL_WIDTH", width)
		for _, s := range []string{"--help", "tree --all -l 0"} {
			for _, paths := range []localstate.Paths{p, wise} {
				code, out, err := run(t, paths, strings.Fields(s)...)
				if code != 0 || strings.Contains(out, "管理部署 YAML 模板") != (paths.Dir == p.Dir) {
					t.Fatal(s, code, err, out)
				}
				if s != "--help" {
					for _, line := range strings.Split(out, "\n") {
						line = strings.TrimSuffix(line, "  [不支持]")
						if strings.ContainsAny(line, "├└") && unicode.IsPunct([]rune(line)[len([]rune(line))-1]) {
							t.Error(line)
						}
					}
				}
			}
		}
		for _, s := range []string{"yaml", "yaml list", "yaml detail", "yaml risk"} {
			code, out, err := run(t, p, strings.Fields(s+" --help")...)
			clean := strings.Join(strings.Fields(strings.ReplaceAll(out, "│", "")), "")
			if code != 0 || !strings.Contains(out, "WiseMLOps") || s != "yaml" && (!strings.Contains(clean, "north（华北）") || !strings.Contains(clean, "--all-business")) {
				t.Fatal(s, code, err, out)
			}

		}
	}
}

func TestYAMLList(t *testing.T) {
	t.Setenv("COLUMNS", "360")
	p := yamlFixture(t, func(b map[string]any) (int, []any) {
		want := map[string]any{"pageIndex": float64(1), "pageSize": float64(10), "domain": nil, "name": nil, "businessId": nil, "runType": nil, "status": nil, "riskItem": "", "region": nil, "version": nil}
		if b["name"] != nil {
			want["businessId"], want["name"], want["version"], want["runType"], want["region"], want["riskItem"], want["status"], want["pageSize"] = "target", "demo", "v", "python", "north", "0", float64(0), float64(200)
		}
		if !reflect.DeepEqual(b, want) {
			t.Error(b)
		}
		return 3, []any{map[string]any{"name": "demo", "version": "v", "yamlId": "id", "region": "north", "status": 2, "serviceCount": 0, "lmsCount": 3, "content": "private", "riskItem": `["{\"nested\":[1]}"]`, "createTime": "2026-09-08T06:54:36.000+00:00", "extra": "unknown"}, map[string]any{"riskItem": "[]"}, map[string]any{"riskItem": "bad"}}
	})
	code, out, err := run(t, p, "yaml", "list")
	for _, s := range []string{"优选", "华北", "1 项", "0 项", "解析异常", "2026-09-08 14:54:36", "ml yaml detail", "ml yaml risk", "共 3 条"} {
		if code != 0 || !strings.Contains(out, s) || strings.Contains(out, "private") {
			t.Fatal(s, out, err)
		}
	}
	setTestAdminRole(t, p, true, false)
	code, out, err = run(t, p, strings.Fields("yaml list --business-id target --name demo --version v --status 禁选 --region 华北 --run-type python --risk-item 否 --page-size 200 -o json")...)
	if code != 0 || !strings.Contains(out, "unknown") || !strings.Contains(out, "private") {
		t.Fatal(out, err)
	}
	result := compactResult(t, p, "yaml", "list", "-A", "--agent")
	items := result["items"].([]any)
	first := items[0].(map[string]any)
	if len(result["columns"].([]any)) != 12 || first["riskCount"] != float64(1) || first["hasContent"] != true || first["yamlId"] != "id" || first["content"] != nil || first["riskItem"] != nil || items[2].(map[string]any)["riskParseError"] != true || !strings.Contains(fmt.Sprint(result["fields"]), "2=优选") {
		t.Fatal(result)
	}
}

func TestYAMLDetailAndRisk(t *testing.T) {
	const content = "apiVersion: v1\nkind: Pod\n# keep \\n\n  field: value\n"
	encoded, _ := json.Marshal(content)
	p := yamlFixture(t, func(b map[string]any) (int, []any) {
		if b["name"] != "demo" {
			t.Error(b)
		}
		target := map[string]any{"name": "demo", "version": "v", "businessId": "target", "content": string(encoded), "riskItem": `["{\"nested\":[1234567890123456789]}",{"ok":true}]`}
		if b["pageIndex"] == float64(2) {
			return 11, []any{target}
		}
		rows := make([]any, 10)
		for i := range rows {
			rows[i] = map[string]any{"name": "demo-extra", "version": "v"}
		}
		rows[0] = map[string]any{"name": "demo", "version": "other", "content": "private"}
		return 11, rows
	})
	for _, s := range []string{"detail demo --agent", "risk demo --no-input"} {
		code, out, err := run(t, p, strings.Fields("yaml "+s)...)
		if code == 0 || !strings.Contains(out+err, "other") || strings.Contains(out+err, "private") || strings.Contains(s, "agent") && !strings.Contains(out, "YAML_TEMPLATE_AMBIGUOUS") {
			t.Fatal(out, err)
		}
	}
	args := strings.Fields("yaml detail demo --version v")
	if c, out, err := run(t, p, args...); c != 0 || out != content {
		t.Fatal(c, out, err)
	}
	file := filepath.Join(t.TempDir(), "demo.yaml")
	args = append(args, "--file", file, "--agent")
	if result := compactResult(t, p, args...); result["saved"] != true || result["content"] != nil {
		t.Fatal(result)
	}
	if c, _, _ := run(t, p, args...); c == 0 {
		t.Fatal("overwrote YAML")
	}
	if data, e := os.ReadFile(file); e != nil || string(data) != content {
		t.Fatal(string(data), e)
	}
	for _, format := range []string{"", "--agent"} {
		code, out, err := run(t, p, strings.Fields("yaml risk demo --version v "+format)...)
		if code != 0 || !strings.Contains(out, "1234567890123456789") || strings.Contains(out, `\"`) || strings.Contains(out, "apiVersion") {
			t.Fatal(code, out, err)
		}
	}
}

func TestYAMLRiskDecoding(t *testing.T) {
	for _, tc := range []struct {
		data  string
		count int
		bad   bool
	}{{`"[]"`, 0, false}, {`["bad",{"ok":1}]`, 2, true}, {`"broken"`, 1, true}, {`null`, 0, false}} {
		items, bad := parseYAMLRisks([]byte(tc.data))
		if len(items) != tc.count || bad != tc.bad || (tc.data == "null") != (items == nil) {
			t.Fatal(tc, items, bad)
		}
	}
}
