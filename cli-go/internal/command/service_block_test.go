package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const blockRecord = `{"deployId":"d","workLoadName":"predict","replicas":0,"deploymentStatus":{"replicas":12},"compts":[{"comptPkgName":"p","comptPkgVersion":"1"},{"comptPkgName":"q","comptPkgVersion":"2"},{"comptPkgName":"r"}],"deployYaml":"kind: Pod\nmetadata:\n  name: private\n","createTime":1796289824000,"updateTime":"2026-12-03T09:23:44Z"}`

func TestServiceBlock(t *testing.T) {
	paths := deploymentFixture(t, "block", func(w http.ResponseWriter, path string, b map[string]any) {
		if path == containerPrefix+"queryDetail" {
			fmt.Fprint(w, `{"result":{"code":0,"data":[{"blockId":"b","clusterName":"az"}]}}`)
			return
		}
		if b["pageIndex"] != float64(2) || b["pageSize"] != float64(10) {
			t.Error(b)
		}
		fmt.Fprintf(w, `{"result":{"code":0,"data":[%s,{"replicas":1,"deployYaml":""}]}}`, blockRecord)
	})
	for _, infra := range []string{"container", "组合服务云化", "algo-container", "nuwa", "云原生"} {
		args := []string{"service", "deployment", "block", "svc", "--infra-type", infra, "--cluster-name", "az", "--page", "2"}
		code, out, stderr := run(t, paths, args...)
		algo := infra == "algo-container"
		option, _ := serviceInfraFilters.find(infra)
		hint := "\n\n[提示] 查看部署 YAML\n       ml service deployment yaml svc --infra-type " + option.APICode + " --block-id b\n"
		if !strings.HasSuffix(out, hint) {
			t.Fatal(out)
		}
		if code != 0 || strings.Contains(out, "private") || strings.Contains(out, "\n\n[提示] "+shardNote) != algo || strings.Contains(out, "PredictLite") != algo || strings.Contains(out, "p@1,q@2,r") == algo || !strings.Contains(out, "2026-12-03 17:23:44") || !strings.Contains(out, "可查看") || !strings.Contains(out, "本页返回 2 条") {
			t.Fatal(out, stderr)
		}
		a := compactResult(t, paths, append(args, "--agent")...)
		row := a["items"].([]any)[0].(map[string]any)
		raw, _ := json.Marshal(a)
		want := 7
		if algo {
			want = 5
		}
		if len(a["columns"].([]any)) != want || a["total"] != nil || a["returnedCount"] != float64(2) || row["replicas"] != float64(0) || row["blockId"] != "b" || row["hasYaml"] != true || row["deployId"] != "d" || strings.Contains(string(raw), "private") || strings.Contains(string(raw), shardNote) != algo || (!algo && row["k8sReplicas"] != float64(12)) {
			t.Fatal(a)
		}
		code, out, stderr = run(t, paths, append(args, "-o", "json")...)
		if code != 0 || !strings.Contains(out, "private") || strings.Contains(out, "total") {
			t.Fatal(out, stderr)
		}
	}
}

func TestServiceBlockValidation(t *testing.T) {
	for _, action := range []string{"block", "yaml"} {
		paths := deploymentFixture(t, action, func(w http.ResponseWriter, path string, b map[string]any) { t.Error(path) })
		for _, flags := range []string{"", "--infra-type other", "--infra-type container --block-id b --cluster-name c", "--infra-type container --agent -o json"} {
			if code, _, _ := run(t, paths, strings.Fields("service deployment "+action+" svc "+flags)...); code == 0 {
				t.Fatal(flags)
			}
		}
		extra := "--page-size 201"
		if action == "yaml" {
			extra = "--deploy-id d --workload-name n"
		}
		if code, _, _ := run(t, paths, strings.Fields("service deployment "+action+" svc --infra-type container "+extra)...); code == 0 {
			t.Fatal(extra)
		}
	}
}

func TestServiceBlockYaml(t *testing.T) {
	paths := deploymentFixture(t, "yaml", func(w http.ResponseWriter, path string, b map[string]any) {
		if path == containerPrefix+"queryDetail" {
			fmt.Fprint(w, `{"result":{"code":0,"data":[{"blockId":"b","envs":[{"secret":"hidden"}]},{"blockId":"other"}]}}`)
			return
		}
		if b["pageSize"] != float64(200) {
			t.Error(b)
		}
		rows := []string{blockRecord}
		if b["pageIndex"] == float64(1) {
			rows = nil
			for i := 0; i < 200; i++ {
				rows = append(rows, fmt.Sprintf(`{"deployId":"d%d","workLoadName":"predict","deployYaml":""}`, i))
			}
		}
		fmt.Fprintf(w, `{"result":{"code":0,"data":[%s]}}`, strings.Join(rows, ","))
	})
	args := strings.Fields("service deployment yaml svc --infra-type 云化")
	code, out, stderr := run(t, paths, append(args, "--agent")...)
	if code == 0 || !strings.Contains(out, "DEPLOYMENT_AMBIGUOUS") || strings.Contains(out, "hidden") {
		t.Fatal(out, stderr)
	}
	args = append(args, "--block-id", "b")
	code, out, stderr = run(t, paths, append(args, "--workload-name", "predict", "--agent")...)
	if code == 0 || !strings.Contains(out, "WORKLOAD_AMBIGUOUS") || strings.Contains(out, "private") || !strings.Contains(out, `"deployId":"d"`) {
		t.Fatal(out, stderr)
	}
	for _, id := range []string{"d1", "missing"} {
		if code, _, _ := run(t, paths, append(args, "--deploy-id", id)...); code == 0 {
			t.Fatal(id)
		}
	}
	args = append(args, "--deploy-id", "d")
	const yaml = "kind: Pod\nmetadata:\n  name: private\n"
	code, out, stderr = run(t, paths, args...)
	if code != 0 || out != yaml {
		t.Fatal(out, stderr)
	}
	a := compactResult(t, paths, append(args, "--agent")...)
	if a["deployYaml"] != yaml || a["serviceId"] != "svc" || a["blockId"] != "b" {
		t.Fatal(a)
	}
	file := filepath.Join(t.TempDir(), "config.yaml")
	args = append(args, "--file", file, "--agent")
	a = compactResult(t, paths, args...)
	if data, err := os.ReadFile(file); err != nil || string(data) != yaml || a["saved"] != true || a["deployYaml"] != nil {
		t.Fatal(a, err)
	}
	if code, _, _ := run(t, paths, args...); code == 0 {
		t.Fatal("overwrite")
	}
}

func TestServiceBlockYamlRepeatedPage(t *testing.T) {
	paths := deploymentFixture(t, "yaml", func(w http.ResponseWriter, path string, b map[string]any) {
		if path == containerPrefix+"queryDetail" {
			fmt.Fprint(w, `{"result":{"code":0,"data":[{"blockId":"b"}]}}`)
			return
		}
		if b["pageIndex"].(float64) > 2 {
			t.Error("unexpected page")
			return
		}
		rows := make([]string, 200)
		for i := range rows {
			rows[i] = fmt.Sprintf(`{"deployId":"d%d","workLoadName":"n%d","deployYaml":"hidden"}`, i, i)
		}
		fmt.Fprintf(w, `{"result":{"code":0,"data":[%s]}}`, strings.Join(rows, ","))
	})
	code, out, stderr := run(t, paths, "service", "deployment", "yaml", "svc", "--infra-type", "container", "--workload-name", "n1", "--agent")
	if code == 0 || !strings.Contains(stderr, "重复") || strings.Contains(out+stderr, "hidden") {
		t.Fatal(out, stderr)
	}
}
