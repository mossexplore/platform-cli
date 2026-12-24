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

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func msgPageFixture(t *testing.T, manager, command string, reply func(map[string]any) string) localstate.Paths {
	t.Helper()
	t.Setenv("COLUMNS", "340")
	path := "/ai/backend/mep/services/gateway/queryDeployByBlockId"
	if command == "node list" {
		path = "/ai/backend/mep/services/gateway/queryInfraInfoByDeployId"
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		if r.URL.Path == "/cli-permission/api/v1/access/check" {
			assertAccess(t, w, r, "ml msg deployment "+command)
			return
		}
		if r.Method != "POST" || r.URL.Path != path {
			t.Error(r.Method, r.URL.Path)
			return
		}
		fmt.Fprintf(w, `{"meta":{"uuid":"request-id"},"result":%s}`, reply(readRequest(t, r)))
	}))
	t.Cleanup(s.Close)
	p := fixtureConfig(t, t.TempDir(), s.URL, s.URL, false, manager, "")
	saveState(t, p, s.URL)
	setTestAdminRole(t, p, false, true)
	return p
}

func TestMSGWorkloadList(t *testing.T) {
	p := msgPageFixture(t, "wiserec", "block list", func(b map[string]any) string {
		want := map[string]any{"pageIndex": float64(1), "pageSize": float64(10), "blockId": "b"}
		if !reflect.DeepEqual(b, want) {
			t.Error(b)
		}
		return `{"code":0,"data":[{"blockId":"b","deployId":"12345678-1234-1234-1234-123456789012","workLoadName":"first","replicas":0,"deploymentStatus":{"replicas":99},"associateUpstream":true,"deployYaml":"private-yaml","createTime":1782213706000,"updateTime":1782214134000},{"deployId":"d2","workLoadName":"second","associateUpstream":false,"deployYaml":" "}]}`
	})
	code, out, err := run(t, p, "msg", "deployment", "block", "list", "b", "-A")
	for _, v := range []string{"12345678-1234-1234-1234-123456789012", "first", "可查看", "是", "否", "2026-06-23 19:21:46", "2026-06-23 19:28:54", "本页 2 条", "ml msg deployment node list DEPLOY_ID", "ml msg deployment block yaml b --deploy-id 12345678"} {
		if code != 0 || !strings.Contains(out, v) || strings.Contains(out+err, "private-yaml") {
			t.Fatal(v, code, out, err)
		}
	}
	a := compactResult(t, p, "msg", "deployment", "block", "list", "b", "--agent")
	rows := a["items"].([]any)
	first, second := rows[0].(map[string]any), rows[1].(map[string]any)
	if a["total"] != nil || len(a["columns"].([]any)) != 7 || first["replicas"] != float64(0) || first["hasYaml"] != true || second["hasYaml"] != false || second["blockId"] != "b" || !strings.Contains(fmt.Sprint(a["fields"]), "true=是") || strings.Contains(fmt.Sprint(a), "private-yaml") {
		t.Fatal(a)
	}
	code, out, err = run(t, p, "msg", "deployment", "block", "list", "b", "-o", "json")
	if code != 0 || !json.Valid([]byte(out)) || !strings.Contains(out, "private-yaml") || !strings.Contains(out, "request-id") {
		t.Fatal(code, out, err)
	}
}

func TestMSGWorkloadYAML(t *testing.T) {
	p := msgPageFixture(t, "mlops", "block yaml", func(b map[string]any) string {
		if b["blockId"] != "b" || b["pageSize"] != float64(200) || len(b) != 3 {
			t.Error(b)
		}
		switch b["pageIndex"] {
		case float64(1):
			return `{"code":0,"count":2,"data":[{"deployId":"a","workLoadName":"same","deployYaml":"private-other"}]}`
		case float64(2):
			return `{"code":0,"count":2,"data":[{"deployId":"d","workLoadName":"same","deployYaml":"apiVersion: v1\\nkind: Pod\\n  # comment"}]}`
		default:
			t.Error(b)
			return "{}"
		}
	})
	setTestAdminRole(t, p, true, false)
	args := strings.Fields("msg deployment block yaml b --deploy-id d")
	want := "apiVersion: v1\nkind: Pod\n  # comment"
	code, out, err := run(t, p, args...)
	if code != 0 || out != want {
		t.Fatal(code, out, err)
	}
	a := compactResult(t, p, append(args, "--agent")...)
	if a["deployYaml"] != want || a["deployId"] != "d" || a["blockId"] != "b" || a["workLoadName"] != "same" || strings.Contains(fmt.Sprint(a), "private-other") {
		t.Fatal(a)
	}
	file := filepath.Join(t.TempDir(), "target.yaml")
	args = append(args, "--file", file, "--agent")
	saved := compactResult(t, p, args...)
	if saved["saved"] != true || saved["deployYaml"] != nil {
		t.Fatal(saved)
	}
	if code, _, _ := run(t, p, args...); code == 0 {
		t.Fatal("overwrote file")
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != want {
		t.Fatal(string(data), err)
	}
}

func TestMSGWorkloadErrors(t *testing.T) {
	for name, resp := range map[string]string{
		"other block": `{"code":0,"data":[{"blockId":"other","deployId":"d","deployYaml":"secret"}]}`,
		"duplicate":   `{"code":0,"data":[{"deployId":"d","deployYaml":"secret"},{"deployId":"d"}]}`,
		"empty":       `{"code":0,"data":[{"deployId":"d","deployYaml":"  "}]}`,
		"missing":     `{"code":0,"data":[{"workLoadName":"x"}]}`,
		"repeat page": `{"code":0,"count":2,"data":[{"deployId":"a"}]}`,
		"short":       `{"code":0,"data":[{"deployId":"a"}]}`,
		"incomplete":  `{"code":0,"count":2,"data":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			p := msgPageFixture(t, "mlops", "block yaml", func(b map[string]any) string {
				if b["pageIndex"].(float64) > 2 {
					t.Error("pagination loop")
					return "{}"
				}
				return resp
			})
			file := filepath.Join(t.TempDir(), "target.yaml")
			code, out, err := run(t, p, "msg", "deployment", "block", "yaml", "b", "--deploy-id", "d", "--file", file)
			if _, e := os.Stat(file); !os.IsNotExist(e) || code == 0 || strings.Contains(out+err, "secret") {
				t.Fatal(code, out, err)
			}
		})
	}
}

func TestMSGNodeList(t *testing.T) {
	for _, tc := range []struct {
		args, status, ip, host string
		page, size             int
	}{
		{"", "", "", "", 1, 10},
		{"--status 正常 --host a", "0", "a", "a", 1, 10},
		{"--status 1 --host a --host b --host a --page 2 --page-size 200 -A", "1", "a\nb", "a,b", 2, 200},
		{"--status 未发布", "2", "", "", 1, 10}, {"--status 已卸载", "3", "", "", 1, 10}, {"--status 不存在", "4", "", "", 1, 10},
	} {
		p := msgPageFixture(t, "mlops", "node list", func(b map[string]any) string {
			want := map[string]any{"pageIndex": float64(tc.page), "pageSize": float64(tc.size), "status": tc.status, "hostIp": tc.ip, "nodeHost": tc.host, "clusterName": "", "deployId": "d"}
			if !reflect.DeepEqual(b, want) {
				t.Error(want, b)
			}
			return `{"code":0,"count":201,"data":[{"nodeId":"n","nodeName":"pod-a","nodeHost":"10.1.1.1:8080","spec":"7C28G","cpuUsage":0.01,"memUsage":0.57,"health_status":0,"create_time":1782214138000,"update_time":1795435601000,"container_list":["extra"]}]}`
		})
		args := strings.Fields("msg deployment node list d " + tc.args)
		a := compactResult(t, p, append(args, "--agent")...)
		item := a["items"].([]any)[0].(map[string]any)
		if len(a["columns"].([]any)) != 8 || a["total"] != float64(201) || item["nodeId"] != "n" || item["deployId"] != "d" || item["container_list"] != nil || item["cpuUsage"] != 0.01 || !strings.Contains(fmt.Sprint(item["display"]), "57.00%") {
			t.Fatal(a)
		}
		if tc.args != "" {
			continue
		}
		code, out, err := run(t, p, args...)
		for _, v := range []string{"pod-a", "10.1.1.1:8080", "7C28G", "正常", "1.00%", "57.00%", "2026-06-23 19:28:58", "2026-11-23 20:06:41", "共 201 条", "ml msg deployment node log-search d --pod pod-a --block-id BLOCK_ID"} {
			if code != 0 || !strings.Contains(out, v) || strings.Contains(out, "集群") {
				t.Fatal(v, code, out, err)
			}
		}
		code, out, err = run(t, p, append(args, "-o", "json")...)
		if code != 0 || !strings.Contains(out, "extra") {
			t.Fatal(code, out, err)
		}
	}
}

func TestMSGDeploymentChildGuards(t *testing.T) {
	for _, tc := range []struct{ cmd, args, invalid string }{
		{"block list", "b", "b --page 0"}, {"block yaml", "b --deploy-id d", "b"}, {"node list", "d", "d --host a,b"},
	} {
		p := msgPageFixture(t, "wiserec", tc.cmd, func(b map[string]any) string { t.Error(b); return "{}" })
		setTestAdminRole(t, p, false, false)
		base := "msg deployment " + tc.cmd + " "
		for _, args := range []string{tc.invalid, tc.args + " --agent -o json", tc.args + " --page-size 201"} {
			if code, out, err := run(t, p, strings.Fields(base+args)...); code != 2 {
				t.Error(args, code, out, err)
			}
		}
		for _, mode := range []string{"--agent", "-A --agent"} {
			code, out, err := run(t, p, strings.Fields(base+tc.args+" "+mode)...)
			if code == 0 || !strings.Contains(out, "PERMISSION_DENIED") {
				t.Error(code, out, err)
			}
		}
	}
}

func TestMSGWorkloadPageBoundaries(t *testing.T) {
	p := msgPageFixture(t, "wiserec", "block list", func(b map[string]any) string {
		if b["pageIndex"] != float64(2) || b["pageSize"] != float64(20) {
			t.Error(b)
		}
		return `{"code":0,"count":1,"data":[{"deployId":"d","associateUpstream":"true"}]}`
	})
	a := compactResult(t, p, "msg", "deployment", "block", "list", "b", "--page", "2", "--page-size", "20", "--agent")
	row := a["items"].([]any)[0].(map[string]any)
	if a["total"] != nil || a["pageIndex"] != float64(2) || row["associateUpstream"] != false || row["hasYaml"] != false {
		t.Fatal(a)
	}
	var first []string
	for n := 0; n < 200; n++ {
		first = append(first, fmt.Sprintf(`{"deployId":"id%d"}`, n))
	}
	for _, changed := range []bool{false, true} {
		p := msgPageFixture(t, "mlops", "block yaml", func(b map[string]any) string {
			if b["pageIndex"] == float64(1) {
				count := ""
				if changed {
					count = `"count":201,`
				}
				return `{"code":0,` + count + `"data":[` + strings.Join(first, ",") + `]}`
			}
			if b["pageIndex"] != float64(2) {
				t.Error(b)
				return "{}"
			}
			if changed {
				return `{"code":0,"count":202,"data":[{"deployId":"d","deployYaml":"secret"}]}`
			}
			return `{"code":0,"data":[{"deployId":"d","deployYaml":"kind: Pod"}]}`
		})
		code, out, err := run(t, p, "msg", "deployment", "block", "yaml", "b", "--deploy-id", "d")
		if changed && (code == 0 || strings.Contains(out+err, "secret")) || !changed && (code != 0 || out != "kind: Pod") {
			t.Fatal(changed, code, out, err)
		}
	}
}

func TestMSGNodeOwnershipAndEmpty(t *testing.T) {
	for _, tc := range []struct {
		resp    string
		success bool
	}{
		{`{"code":0,"count":0,"data":[]}`, true},
		{`{"code":0,"data":[{"deployId":"other","nodeName":"private-node"}]}`, false},
		{`{"code":1,"data":[]}`, false},
	} {
		p := msgPageFixture(t, "wiserec", "node list", func(map[string]any) string { return tc.resp })
		code, out, err := run(t, p, "msg", "deployment", "node", "list", "d")
		if (code == 0) != tc.success || strings.Contains(out+err, "private-node") || tc.success && !strings.Contains(out, "暂无部署节点") {
			t.Fatal(code, out, err)
		}
	}
}
