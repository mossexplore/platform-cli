package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const msgBlock = `{"gatewayId":"gw","blockId":"12345678-1234-1234-1234-123456789012","region":"north","domain":"site","clusterName":"alpha",
 "imageName":"repo","imageVersion":"tag","cpuLimit":"12","memoryLimit":48,"inferName":"java","inferVersion":"v","yamlId":"template",
 "createTime":1798077993000,"updateTime":"2026-12-03T09:23:44Z","extra":"raw-only",
 "deployYaml":"apiVersion: v1\nkind: Deployment\n  # secret-yaml\n",
 "envVars":[{"envKey":"KEY","envValue":"secret=env"},{"envKey":"KEY","envValue":""}],
 "hostIpNames":[{"hostIp":"192.0.2.1","hostName":"hidden.local"}]}`

func msgDeploymentFixture(t *testing.T, manager, result string) (localstate.Paths, *atomic.Int32) {
	t.Helper()
	t.Setenv("COLUMNS", "400")
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		if r.URL.Path == "/cli-permission/api/v1/access/check" {
			if !strings.HasPrefix(fmt.Sprint(readRequest(t, r)["command"]), "ml msg deployment ") {
				t.Error("wrong permission command")
			}
			fmt.Fprint(w, allowPreview(r))
			return
		}
		calls.Add(1)
		if r.Method != "POST" || r.URL.Path != "/ai/backend/mep/services/gateway/queryServiceByGatewayId" {
			t.Error(r.Method, r.URL.Path)
		}
		if body := readRequest(t, r); !reflect.DeepEqual(body, map[string]any{"gatewayId": "gw", "pageIndex": float64(1), "pageSize": float64(10)}) {
			t.Error(body)
		}
		fmt.Fprintf(w, `{"result":%s,"meta":{"uuid":"request-id"}}`, result)
	}))
	t.Cleanup(s.Close)
	p, err := localstate.NewPaths(t.TempDir(), []byte(fmt.Sprintf(`{"current":"preview","profiles":[{"name":"preview","api_endpoint":%q,"platform_type":%q,"mep_resource_cluster":{"region":{"华北":"north"}}}],"access_control":{"url":%q}}`, s.URL, manager, s.URL)))
	if err != nil {
		t.Fatal(err)
	}
	saveState(t, p, s.URL)
	setTestAdminRole(t, p, false, true)
	return p, &calls
}

func TestMSGDeploymentList(t *testing.T) {
	for _, manager := range []string{"wiserec", "mlops"} {
		p, calls := msgDeploymentFixture(t, manager, `{"code":0,"count":12,"data":[`+msgBlock+`]}`)
		code, out, err := run(t, p, "msg", "deployment", "list", "gw", "-A")
		for _, want := range []string{"12345678-1234-1234-1234-123456789012", "华北", "site", "alpha", "repo tag", "12C48G", "java@v", "template", "可查看", "2 项", "1 项", "2026-12-24 10:06:33", "2026-12-03 17:23:44", "共 12 条", "ml msg deployment yaml gw --block-id", "ml msg deployment env gw", "ml msg deployment hosts gw"} {
			if code != 0 || !strings.Contains(out, want) {
				t.Fatal(manager, want, code, out, err)
			}
		}
		data := compactResult(t, p, "msg", "deployment", "list", "gw", "--agent")
		row := data["items"].([]any)[0].(map[string]any)
		if data["pagination"] != "fixedFirstPage" || data["total"] != float64(12) || len(data["columns"].([]any)) != 13 || row["hasYaml"] != true || row["envCount"] != float64(2) || row["hostMappingCount"] != float64(1) || row["framework"] != "java@v" || !strings.Contains(fmt.Sprint(data["fields"]), "north=华北") {
			t.Fatal(data)
		}
		for _, secret := range []string{"secret-yaml", "secret=env", "hidden.local", "raw-only", "deployYaml", "envVars", "hostIpNames"} {
			if strings.Contains(out+err+fmt.Sprint(data), secret) {
				t.Fatal(secret)
			}
		}
		code, out, err = run(t, p, "msg", "deployment", "list", "gw", "-o", "json")
		if code != 0 || !json.Valid([]byte(out)) || !strings.Contains(out, "raw-only") || !strings.Contains(out, "request-id") || calls.Load() != 3 {
			t.Fatal(code, out, err, calls.Load())
		}
	}
}

func TestMSGDeploymentDetails(t *testing.T) {
	p, calls := msgDeploymentFixture(t, "mlops", `{"code":0,"data":[`+msgBlock+`,{"blockId":"b","clusterName":"beta","deployYaml":"apiVersion: v1\\nkind: Pod","envVars":[]}]}`)
	setTestAdminRole(t, p, true, false)
	for _, tc := range []struct{ args, want string }{
		{"env gw --cluster-name alpha", "KEY=secret=env\nKEY=\n"},
		{"hosts gw --cluster-name alpha", "192.0.2.1=hidden.local\n"},
		{"yaml gw --cluster-name alpha", "apiVersion: v1\nkind: Deployment\n  # secret-yaml\n"},
		{"yaml gw --block-id b", "apiVersion: v1\nkind: Pod"},
		{"env gw --block-id b", "该部署未配置环境变量\n"},
	} {
		code, out, err := run(t, p, strings.Fields("msg deployment "+tc.args)...)
		if code != 0 || out != tc.want {
			t.Fatal(tc.args, code, out, err)
		}
	}
	data := compactResult(t, p, "msg", "deployment", "env", "gw", "--cluster-name", "alpha", "--agent")
	if data["gatewayId"] != "gw" || data["serviceId"] != nil || data["returnedCount"] != float64(2) || strings.Contains(fmt.Sprint(data), "secret-yaml") {
		t.Fatal(data)
	}
	file := filepath.Join(t.TempDir(), "deploy.yaml")
	saved := compactResult(t, p, "msg", "deployment", "yaml", "gw", "--block-id", "b", "--file", file, "--agent")
	if saved["saved"] != true || saved["deployYaml"] != nil || saved["blockId"] != "b" {
		t.Fatal(saved)
	}
	if code, _, _ := run(t, p, "msg", "deployment", "yaml", "gw", "--cluster-name", "alpha", "--file", file); code == 0 {
		t.Fatal("overwrote existing file")
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "apiVersion: v1\nkind: Pod" || calls.Load() != 8 {
		t.Fatal(string(b), err, calls.Load())
	}
}

func TestMSGDeploymentGuard(t *testing.T) {
	p, calls := msgDeploymentFixture(t, "wiserec", `{"code":0,"data":[]}`)
	setTestAdminRole(t, p, false, false)
	for _, name := range []string{"list", "env", "hosts", "yaml"} {
		code, out, err := run(t, p, "msg", "deployment", name, "gw", "--agent")
		if code == 0 || !strings.Contains(out, "PERMISSION_DENIED") {
			t.Fatal(code, out, err)
		}
	}
	for _, s := range []string{"list", "list gw --page 2", "list gw --page-size 20", "yaml gw --block-id b --cluster-name a", "env gw -o json --agent", "hosts gw --file path"} {
		if code, out, err := run(t, p, strings.Fields("msg deployment "+s)...); code != 2 {
			t.Fatal(s, code, out, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal(calls.Load())
	}
}

func TestMSGDeploymentSelection(t *testing.T) {
	raw := `[` + msgBlock + `,{"blockId":"b","clusterName":"alpha","domain":"other","region":"unknown","cpuLimit":0,"inferVersion":"v","envVars":[]}]`
	p, _ := msgDeploymentFixture(t, "wiserec", `{"code":0,"data":`+raw+`}`)
	for _, mode := range []string{"--agent", "-o json", "-o text"} {
		code, out, err := run(t, p, strings.Fields("msg deployment env gw --cluster-name alpha "+mode)...)
		if code == 0 || !strings.Contains(out, "DEPLOYMENT_AMBIGUOUS") || strings.Contains(out+err, "secret") {
			t.Fatal(code, out, err)
		}
	}
	var rows []platform.Record
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		prepareGatewayDeployment(r)
	}
	if rows[1].Text("resourceSpec") != "0C" || rows[1].Text("framework") != "v" {
		t.Fatal(rows[1])
	}
	cmd := &cobra.Command{}
	cmd.SetIn(strings.NewReader("2\n"))
	var buf bytes.Buffer
	cmd.SetErr(&buf)
	row, err := selectGatewayDeployment(cmd, rows, nil, deploymentEnv, "", "alpha", true)
	if err != nil || row.Text("blockId") != "b" || strings.Contains(buf.String(), "secret") {
		t.Fatal(err, buf.String())
	}
}

func TestMSGDeploymentInvalid(t *testing.T) {
	for _, tc := range []struct{ rows, command string }{
		{`[]`, "yaml gw --block-id missing"},
		{`[{"blockId":"a"},{"blockId":"a"}]`, "env gw --block-id a"},
		{`[{"gatewayId":"other","deployYaml":"secret"}]`, "list gw -o json"},
		{`[{"blockId":"a","envVars":[{"envKey":"key","envValue":"secret"},{}]}]`, "env gw"},
		{`[{"blockId":"a","hostIpNames":[{}]}]`, "hosts gw --agent"},
	} {
		p, _ := msgDeploymentFixture(t, "mlops", `{"code":0,"data":`+tc.rows+`}`)
		code, out, err := run(t, p, strings.Fields("msg deployment "+tc.command)...)
		if code == 0 || strings.Contains(out+err, "secret") {
			t.Fatal(tc.command, code, out, err)
		}
	}
}

func TestMSGDeploymentFirstPage(t *testing.T) {
	var records []string
	for i := 0; i < 10; i++ {
		records = append(records, fmt.Sprintf(`{"blockId":"b%d","clusterName":"c%d","region":"unknown","deployYaml":"kind: Pod\n  # literal \\n stays\n"}`, i, i))
	}
	p, calls := msgDeploymentFixture(t, "wiserec", `{"code":0,"data":[`+strings.Join(records, ",")+`]}`)
	code, out, err := run(t, p, "msg", "deployment", "list", "gw")
	if code != 0 || !strings.Contains(out, "可能还有更多部署") || !strings.Contains(out, "unknown") || !strings.Contains(out, "--block-id BLOCK_ID") || strings.Contains(out, "literal") {
		t.Fatal(code, out, err)
	}
	result := compactResult(t, p, "msg", "deployment", "list", "gw", "--agent")
	if _, ok := result["total"]; ok || len(result["items"].([]any)) != 10 {
		t.Fatal(result)
	}
	code, out, err = run(t, p, "msg", "deployment", "yaml", "gw", "--cluster-name", "c1")
	if code != 0 || out != "kind: Pod\n  # literal \\n stays\n" || !strings.Contains(err, "第 1 页") {
		t.Fatal(code, out, err)
	}
	code, _, err = run(t, p, "msg", "deployment", "yaml", "gw", "--block-id", "b10")
	if code == 0 || !strings.Contains(err, "第 1 页") || calls.Load() != 4 {
		t.Fatal(code, err, calls.Load())
	}
	empty, _ := msgDeploymentFixture(t, "mlops", `{"code":0,"data":[],"count":0}`)
	code, out, err = run(t, empty, "msg", "deployment", "list", "gw")
	if code != 0 || !strings.Contains(out, "暂无模型网关部署记录") || strings.Contains(out, "--block-id") {
		t.Fatal(code, out, err)
	}
}
