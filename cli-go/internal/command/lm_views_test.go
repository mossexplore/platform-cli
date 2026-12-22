package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func lmViewServer(t *testing.T, action string, handler func(http.ResponseWriter, string, map[string]any)) localstate.Paths {
	t.Helper()
	t.Setenv("COLUMNS", "320")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			assertAccess(t, w, r, "ml lm-service "+action)
			return
		}
		assertBusinessHeader(t, r)
		body := readRequest(t, r)
		if r.Method != "POST" {
			t.Errorf("unexpected method %s", r.Method)
		}
		if strings.HasSuffix(r.URL.Path, "/queryFrameworkPkgDetail") {
			if r.URL.Path != "/ai/backend/mep/scm/frameworkPkg/queryFrameworkPkgDetail" || len(body) != 1 {
				t.Errorf("framework %s %v", r.URL.Path, body)
			}
		} else {
			path := "/ai/backend/mep/services/lmsmgr/queryLMSClusterList"
			size := 4
			switch action {
			case "detail":
				path = "/ai/backend/mep/services/lmsmgr/queryLMSDetail"
				size = 2
			case "group list":
				path = "/ai/backend/mep/services/lmsmgr/queryLMSGroupList"
			case "pod list":
				path = "/ai/backend/mep/services/lmsmgr/queryLMSPodList"
				size = 10
			}
			if r.URL.Path != path || len(body) != size || body["businessId"] != "business-real" || body["lmsId"] != "svc" || (action != "detail" && action != "group list" && body["pageSize"] != float64(10)) {
				t.Errorf("request %s %v", r.URL.Path, body)
			}
		}
		handler(w, r.URL.Path, body)
	}))
	t.Cleanup(server.Close)
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	return paths
}

func TestLMViewPods(t *testing.T) {
	var calls atomic.Int32
	paths := lmViewServer(t, "pod list", func(w http.ResponseWriter, _ string, b map[string]any) {
		status, cluster, instance, ip := "", "", "", ""
		if calls.Add(1) == 2 {
			status, cluster, instance, ip = "1", "c", "i", "a:80"
		}
		if b["status"] != status || b["cceClusterName"] != cluster || b["lmsInstanceName"] != instance || b["lmsPodIp"] != ip || b["quotaType"] != nil || b["lmsGroupName"] != "" {
			t.Error(b)
		}
		fmt.Fprint(w, `{"result":{"code":0,"count":16,"lmsPodList":[{"status":0,"lmsPodIp":"a:80","lmsPodId":"pod","lmsGroupId":"g","updateTime":"2026-09-08T06:54:36.000+00:00"},{"status":"4"}]}}`)
	})
	code, out, stderr := run(t, paths, "lm-service", "pod", "list", "svc")
	for _, part := range []string{"a:80", "正常", "不存在", "2026-09-08 14:54:36", "共 16 条"} {
		if code != 0 || !strings.Contains(out, part) {
			t.Fatal(out, stderr)
		}
	}
	a := compactResult(t, paths, "lm-service", "pod", "list", "svc", "--agent", "--status", "异常", "--cluster-name", "c", "--instance-name", "i", "--pod-ip", "a:80")
	item := a["items"].([]any)[0].(map[string]any)
	if len(a["columns"].([]any)) != 11 || item["lmsPodId"] != "pod" || item["status"] != float64(0) || a["returnedCount"] != float64(2) || a["total"] != float64(16) || !strings.Contains(a["fields"].(map[string]any)["status"].(string), "4=不存在") {
		t.Fatal(a)
	}
	if code, _, _ := run(t, paths, "lm-service", "pod", "list", "svc", "--status", "5"); code != 2 || calls.Load() != 2 {
		t.Fatal(code)
	}
}

func TestLMViewDeployments(t *testing.T) {
	var calls atomic.Int32
	paths := lmViewServer(t, "deployment list", func(w http.ResponseWriter, _ string, b map[string]any) {
		if id := b["frameworkPkgId"]; id != nil {
			calls.Add(1)
			if id == "bad" {
				fmt.Fprint(w, `{"result":{"code":1}}`)
				return
			}
			fmt.Fprint(w, `{"result":{"code":0,"data":{"name":"demo","version":"2"}}}`)
			return
		}
		fmt.Fprint(w, `{"result":{"code":0,"count":12,"lmsClusterList":[
 {"lmsClusterId":"id","inferFrameworkId":"f","finalYaml":"private","roleInstanceRatio":{"z":6,"b":1,"a":3,"x":1},"readyGroupCount":0,"expectedGroupReplicas":4,"currentGroupReplicas":2},
 {"inferFrameworkId":"f","currentGroupReplicas":2,"finalYaml":""},{"inferFrameworkId":"bad","finalYaml":"  \n "},{}]}}`)
	})
	code, out, stderr := run(t, paths, "lm-service", "deployment", "list", "svc")
	if code != 0 || calls.Load() != 2 || !strings.Contains(stderr, "1 个推理框架") || strings.Contains(out, "private") || !strings.Contains(out, "共 12 条\n\n[提示] 查看部署 YAML\n       ml lm-service deployment yaml svc\n\n[提示] 查看指定部署下的全部 Pod") || strings.Count(out, "deployment yaml svc") != 1 || strings.Count(out, "可查看") != 1 {
		t.Fatal(out, stderr)
	}
	for _, part := range []string{"0/2/4", "-/2/-", "6/1/3/1", "demo@2", "框架信息不可用", "共 12 条"} {
		if !strings.Contains(out, part) {
			t.Fatal(out)
		}
	}
	a := compactResult(t, paths, "lm-service", "deployment", "list", "svc", "--agent")
	r := a["items"].([]any)[0].(map[string]any)
	cols := a["columns"].([]any)
	if len(cols) != 10 || cols[8].(map[string]any)["key"] != "hasYaml" || cols[8].(map[string]any)["title"] != "部署 YAML" || cols[9].(map[string]any)["key"] != "createTime" {
		t.Fatal(cols)
	}
	for i, item := range a["items"].([]any) {
		row := item.(map[string]any)
		want := "-"
		if i == 0 {
			want = "可查看"
		}
		if row["hasYaml"] != (i == 0) || row["display"].(map[string]any)["hasYaml"] != want || row["finalYaml"] != nil {
			t.Fatal(row)
		}
	}
	if r["hasYaml"] != true || r["finalYaml"] != nil || r["lmsClusterId"] != "id" || r["framework"] != "demo@2" || r["display"].(map[string]any)["groupCount"] != "0/2/4" {
		t.Fatal(a)
	}
	code, out, _ = run(t, paths, "lm-service", "deployment", "list", "svc", "-o", "json")
	if code != 0 || !strings.Contains(out, "private") || strings.Contains(out, "hasYaml") || !strings.Contains(out, "demo@2") {
		t.Fatal(out)
	}
}

func TestLMViewEmptyYAMLColumn(t *testing.T) {
	var calls atomic.Int32
	paths := lmViewServer(t, "deployment list", func(w http.ResponseWriter, _ string, _ map[string]any) {
		calls.Add(1)
		fmt.Fprint(w, `{"result":{"code":0,"count":1,"lmsClusterList":[{"lmsClusterId":"id","finalYaml":"  "}]}}`)
	})
	code, out, stderr := run(t, paths, "lm-service", "deployment", "list", "svc", "--show-id")
	if code != 0 || calls.Load() != 1 || strings.Contains(out, "deployment yaml svc") || strings.Contains(out, "可查看") {
		t.Fatal(out, stderr)
	}
	var lines [][]string
	for _, line := range strings.Split(strings.ReplaceAll(out, "┃", "│"), "\n") {
		if strings.HasPrefix(line, "│") {
			lines = append(lines, strings.Split(strings.Trim(line, "│"), "│"))
		}
	}
	if len(lines) != 2 || len(lines[0]) != 11 || len(lines[1]) != 11 || strings.TrimSpace(lines[0][9]) != "部署 YAML" || strings.TrimSpace(lines[1][9]) != "-" {
		t.Fatal(out)
	}
}

func TestLMViewDeniedFramework(t *testing.T) {
	paths := lmViewServer(t, "deployment list", func(w http.ResponseWriter, _ string, b map[string]any) {
		if b["frameworkPkgId"] != nil {
			w.WriteHeader(403)
			return
		}
		fmt.Fprint(w, `{"result":{"code":0,"count":1,"lmsClusterList":[{"inferFrameworkId":"f"}]}}`)
	})
	code, out, stderr := run(t, paths, "lm-service", "deployment", "list", "svc")
	if code == 0 || !strings.Contains(stderr, "403") || out != "" {
		t.Fatal(code, out, stderr)
	}
}

func TestLMViewYAML(t *testing.T) {
	const yaml = "# keep\nkind: Deployment\n\nspec:\n  command: 'echo \\n'\n"
	paths := lmViewServer(t, "deployment yaml", func(w http.ResponseWriter, _ string, b map[string]any) {
		if b["frameworkPkgId"] != nil {
			t.Error("unexpected framework lookup")
			return
		}
		var rows []map[string]string
		first := (int(b["pageIndex"].(float64)) - 1) * 10
		for i := first; i < min(first+10, 11); i++ {
			name, text := "same", ""
			if i == 10 {
				name, text = "target", yaml
			}
			rows = append(rows, map[string]string{"lmsClusterName": name, "lmsClusterId": fmt.Sprint(i), "finalYaml": text, "inferFrameworkId": "skip"})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"code": 0, "count": 11, "lmsClusterList": rows}})
	})
	query := func(args ...string) (int, string, string) {
		return run(t, paths, append([]string{"lm-service", "deployment", "yaml", "svc"}, args...)...)
	}
	code, out, stderr := query("--lms-cluster-name", "target")
	if code != 0 || out != yaml {
		t.Fatalf("%q %s", out, stderr)
	}
	code, out, stderr = query("--agent", "--lms-cluster-name", "same")
	if code == 0 || !strings.Contains(out, "DEPLOYMENT_AMBIGUOUS") || strings.Contains(out, "finalYaml") {
		t.Fatal(out, stderr)
	}
	for _, args := range [][]string{{"--no-input"}, {"--lms-cluster-id", "0"}, {"--lms-cluster-name", "tar"}, {"--lms-cluster-name", "target", "--lms-cluster-id", "10"}} {
		if code, _, _ := query(args...); code == 0 {
			t.Fatal(args)
		}
	}
	a := compactResult(t, paths, "lm-service", "deployment", "yaml", "svc", "--lms-cluster-id", "10", "--agent")
	if a["finalYaml"] != yaml {
		t.Fatal(a)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "deploy.yaml")
	code, out, stderr = query("--agent", "--lms-cluster-id", "10", "--file", file)
	if code != 0 || !strings.Contains(out, `"saved":true`) || strings.Contains(out, "finalYaml") {
		t.Fatal(out, stderr)
	}
	if _, err := saveLMYaml(file, "overwrite"); err == nil {
		t.Fatal("overwrote file")
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != yaml {
		t.Fatal(err, string(data))
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatal(files)
	}
	if _, err := saveLMYaml(filepath.Join(dir, "missing", "d.yaml"), yaml); err == nil {
		t.Fatal("missing directory")
	}
}

func TestLMViewValues(t *testing.T) {
	if text, warning := decodeLMYaml(`apiVersion: v1\nkind: Pod\n`); warning || text != "apiVersion: v1\nkind: Pod\n" {
		t.Fatal(text)
	}
	if text, warning := decodeLMYaml(`command: echo \n`); !warning || text != `command: echo \n` {
		t.Fatal(text)
	}
	if lmDeploymentValue(platform.Record{}, "groupCount") != "-" {
		t.Fatal("missing counts")
	}
	for i, color := range []string{"green", "red", "yellow", "blue", "gray"} {
		if lmServiceEnums["status"].Color(fmt.Sprint(i)) != color {
			t.Fatal(i)
		}
	}
}

func TestLMViewChoice(t *testing.T) {
	cmd := &cobra.Command{}
	var out, prompt bytes.Buffer
	cmd.SetIn(strings.NewReader("0\n2\n"))
	cmd.SetOut(&out)
	cmd.SetErr(&prompt)
	i, err := chooseLMDeployment(cmd, []lmCandidate{{ID: "a", Name: "same"}, {ID: "b", Name: "same", HasYaml: true}}, true)
	if err != nil || i != 1 || out.Len() != 0 || !strings.Contains(prompt.String(), "可查看") {
		t.Fatal(i, err, prompt.String())
	}
}

func TestLMViewFrameworkConcurrency(t *testing.T) {
	var active, calls atomic.Int32
	paths := lmViewServer(t, "deployment list", func(w http.ResponseWriter, _ string, b map[string]any) {
		if id := b["frameworkPkgId"]; id != nil {
			if active.Add(1) > 4 {
				t.Error("more than four concurrent framework lookups")
			}
			defer active.Add(-1)
			calls.Add(1)
			time.Sleep(10 * time.Millisecond)
			fmt.Fprintf(w, `{"result":{"code":0,"data":{"name":"f%s","version":"1"}}}`, id)
			return
		}
		var rows []map[string]string
		for i := 0; i < 10; i++ {
			rows = append(rows, map[string]string{"inferFrameworkId": fmt.Sprint(i % 7)})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"code": 0, "count": 10, "lmsClusterList": rows}})
	})
	result := compactResult(t, paths, "lm-service", "deployment", "list", "svc", "--agent")
	if calls.Load() != 7 {
		t.Fatal(calls.Load())
	}
	for i, row := range result["items"].([]any) {
		if row.(map[string]any)["framework"] != fmt.Sprintf("f%d@1", i%7) {
			t.Fatal(row)
		}
	}
}

func TestLMViewSingleYAML(t *testing.T) {
	paths := lmViewServer(t, "deployment yaml", func(w http.ResponseWriter, _ string, b map[string]any) {
		fmt.Fprint(w, `{"result":{"code":0,"count":1,"lmsClusterList":[{"lmsClusterId":"one","finalYaml":"kind: Pod\nmetadata:\n  name: example"}]}}`)
	})
	code, out, stderr := run(t, paths, "lm-service", "deployment", "yaml", "svc", "--no-input")
	if code != 0 || out != "kind: Pod\nmetadata:\n  name: example" {
		t.Fatal(code, out, stderr)
	}
}

func TestLMGroupList(t *testing.T) {
	var calls atomic.Int32
	paths := lmViewServer(t, "group list", func(w http.ResponseWriter, _ string, b map[string]any) {
		page, size := 1, 10
		if calls.Add(1) == 2 {
			page, size = 2, 200
		}
		if b["pageIndex"] != float64(page) || b["pageSize"] != float64(size) {
			t.Error(b)
		}
		fmt.Fprint(w, `{"result":{"code":0,"count":298,"lmsGroupList":[{
            "lmsGroupName":"g1","lmsClusterName":"lm-cluster","cceClusterName":"cce",
            "lmsGroupId":"gid","lmsId":"svc","lmsClusterId":"cid",
            "lmsPodList":[{"extra":true}],"status":"Ready",
            "createTime":"2026-09-08T06:54:36.000+00:00","updateTime":"2026-09-08T09:54:36+02:00"},{"status":"Unknown"},{"status":"Updating"},{"status":"Terminating"},{"status":null},{},{"status":"Future"}]}}`)
	})
	code, out, stderr := run(t, paths, "lm-service", "group", "list", "svc")
	for _, part := range []string{"g1", "lm-cluster", "cce", "正常", "更新中", "停止中", "未知", "2026-09-08 14:54:36", "2026-09-08 15:54:36", "共 298 条"} {
		if code != 0 || !strings.Contains(out, part) {
			t.Fatal(out, stderr)
		}
	}
	a := compactResult(t, paths, "lm-service", "group", "list", "svc", "--page", "2", "--page-size", "200", "--agent")
	items := a["items"].([]any)
	first := items[0].(map[string]any)
	if a["pagination"] != "paged" || a["total"] != float64(298) || a["returnedCount"] != float64(7) ||
		len(a["columns"].([]any)) != 6 || first["lmsGroupId"] != "gid" || first["lmsClusterId"] != "cid" ||
		first["lmsId"] != "svc" || first["lmsPodList"] != nil || items[1].(map[string]any)["status"] != "Unknown" ||
		a["fields"].(map[string]any)["status"] != "状态（Updating=更新中, Ready=正常, Terminating=停止中, Unknown=未知）" {
		t.Fatal(a)
	}
	if items[6].(map[string]any)["status"] != "Future" {
		t.Fatal(items[6])
	}
	for i, want := range []string{"正常", "未知", "更新中", "停止中", "未知", "未知", "未知"} {
		item := items[i]
		if item.(map[string]any)["display"].(map[string]any)["status"] != want {
			t.Fatal(item)
		}
	}
	code, out, stderr = run(t, paths, "lm-service", "group", "list", "svc", "-o", "json")
	if code != 0 || !strings.Contains(out, `"extra": true`) || !strings.Contains(out, `"status": "Updating"`) {
		t.Fatal(out, stderr)
	}
	for _, flags := range []string{"--page 0", "--page-size 201", "-A", "--agent -o json"} {
		if code, _, _ := run(t, paths, strings.Fields("lm-service group list svc "+flags)...); code != 2 || calls.Load() != 3 {
			t.Fatal(flags, code, calls.Load())
		}
	}
	for _, tc := range []struct{ code, color string }{
		{"Updating", "orange"}, {"Ready", "green"}, {"Terminating", "blue"}, {"Unknown", "gray"},
		{"ready", "gray"}, {" Ready", "gray"}, {"", "gray"},
	} {
		row := platform.Record{}
		_ = row.Put("status", tc.code)
		if got := lmGroupStatus(row).Color; got != tc.color {
			t.Errorf("%q: got %s, want %s", tc.code, got, tc.color)
		}
	}
}

func TestLMDetail(t *testing.T) {
	paths := lmViewServer(t, "detail", func(w http.ResponseWriter, _ string, b map[string]any) {
		fmt.Fprint(w, `{"meta":{"uuid":"keep"},"result":{"code":0,"count":1,"lmsDetail":{"trafficAccessPoint":"prompt","lmsDetailInfo":[{
            "modelName":"same","modelVersion":"v1","modelType":"pt-workflow","roleType":"prompt",
            "replicasPerGroup":0,"replicasPerInstance":1,"roleIndex":0,
            "modelId":"mid","businessId":"biz","lmsDeployItemId":"did","extra":true},{
            "modelName":"same","roleType":"decoder"}]}}}`)
	})
	code, out, stderr := run(t, paths, "lm-service", "detail", "svc")
	if code != 0 || strings.Count(out, "same") != 2 || !strings.Contains(out, "pt-workflow") || !strings.Contains(out, "decoder") || strings.Contains(out, "第 1 页") {
		t.Fatal(out, stderr)
	}
	a := compactResult(t, paths, "lm-service", "detail", "svc", "--agent")
	first := a["items"].([]any)[0].(map[string]any)
	if a["pagination"] != "unpaged" || a["total"] != nil || a["returnedCount"] != float64(2) ||
		a["trafficAccessPoint"] != "prompt" || len(a["columns"].([]any)) != 6 || first["replicasPerGroup"] != float64(0) ||
		first["roleIndex"] != float64(0) || first["modelId"] != "mid" || first["lmsDeployItemId"] != "did" ||
		first["businessId"] != "biz" || first["extra"] != nil {
		t.Fatal(a)
	}
	code, out, stderr = run(t, paths, "lm-service", "detail", "svc", "-o", "json")
	if code != 0 || !strings.Contains(out, `"extra": true`) || !strings.Contains(out, `"uuid": "keep"`) {
		t.Fatal(out, stderr)
	}
}

func TestLMGroupAndDetailEmptyOrError(t *testing.T) {
	for _, tc := range []struct {
		action, body, want string
		failed             bool
	}{
		{"group list", `{"code":0,"count":0,"lmsGroupList":[]}`, "暂无大模型服务分组记录", false},
		{"group list", `{"code":1,"des":"融合部署不支持分组"}`, "融合部署不支持 Group 视图", true},
		{"group list", `{"code":1,"des":"failure"}`, "服务端未确认成功", true},
		{"detail", `{"code":0,"lmsDetail":{"lmsDetailInfo":[]}}`, "暂无大模型服务概览信息", false},
		{"detail", `{"code":0,"lmsDetail":{}}`, "lmsDetailInfo", true},
	} {
		paths := lmViewServer(t, tc.action, func(w http.ResponseWriter, _ string, b map[string]any) { fmt.Fprintf(w, `{"result":%s}`, tc.body) })
		code, out, stderr := run(t, paths, strings.Fields("lm-service "+tc.action+" svc")...)
		if (code != 0) != tc.failed || !strings.Contains(out+stderr, tc.want) {
			t.Fatal(tc, code, out, stderr)
		}
	}
}
