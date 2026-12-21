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
			if action == "pod list" {
				path = "/ai/backend/mep/services/lmsmgr/queryLMSPodList"
				size = 10
			}
			if r.URL.Path != path || len(body) != size || body["businessId"] != "business-real" || body["lmsId"] != "svc" || body["pageSize"] != float64(10) {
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
 {"inferFrameworkId":"f","currentGroupReplicas":2},{"inferFrameworkId":"bad"},{}]}}`)
	})
	code, out, stderr := run(t, paths, "lm-service", "deployment", "list", "svc")
	if code != 0 || calls.Load() != 2 || !strings.Contains(stderr, "1 个推理框架") || strings.Contains(out, "private") || strings.Count(out, "deployment yaml svc") != 1 {
		t.Fatal(out, stderr)
	}
	for _, part := range []string{"0/2/4", "-/2/-", "6/1/3/1", "demo@2", "框架信息不可用", "共 12 条"} {
		if !strings.Contains(out, part) {
			t.Fatal(out)
		}
	}
	a := compactResult(t, paths, "lm-service", "deployment", "list", "svc", "--agent")
	r := a["items"].([]any)[0].(map[string]any)
	if len(a["columns"].([]any)) != 9 || r["hasYaml"] != true || r["finalYaml"] != nil || r["lmsClusterId"] != "id" || r["framework"] != "demo@2" || r["display"].(map[string]any)["groupCount"] != "0/2/4" {
		t.Fatal(a)
	}
	code, out, _ = run(t, paths, "lm-service", "deployment", "list", "svc", "-o", "json")
	if code != 0 || !strings.Contains(out, "private") || !strings.Contains(out, "demo@2") {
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
