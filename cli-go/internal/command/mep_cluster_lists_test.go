package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
)

func TestClusterListValidation(t *testing.T) {
	p := clusterPaths(t, "https://preview.example.test")
	check := func(want string, args ...string) {
		t.Helper()
		code, out, stderr := run(t, p, append([]string{"mep-cluster"}, args...)...)
		if code == 0 || !strings.Contains(stderr, want) {
			t.Fatalf("%v: %d %s %s", args, code, out, stderr)
		}
	}
	for _, bad := range []string{"", "   ", "a,b", "a，b", "a@b", "a\nb", "a\r", "a b"} {
		check("每个 --host", "list", "--host", bad)
		check("每个 --host", "node", "list", "cluster", "--host", bad)
	}
	for _, name := range []string{"node", "assign", "pv"} {
		check("位置参数", name, "list")
		check("位置参数", name, "list", " ")
		check("--page-size", name, "list", "cluster", "--page-size", "201")
		check("--page", name, "list", "cluster", "--page", "0")
	}
	check("不能为空", "assign", "list", "cluster", "--business-id", " ")
	check("--schedule", "node", "list", "cluster", "--schedule", "2")
	check("须与 --service-name", "node", "list", "cluster", "--service-version", "v")
	check("须与 --lm-service-name", "node", "list", "cluster", "--lm-service-version", "v", "--service-name", "svc")
	check("不能同时使用", "node", "list", "cluster", "--service-name", "s", "--lm-service-name", "l")
}

func TestClusterSubLists(t *testing.T) {
	const node = `{"nodeId":"node-id","host":"1.1.1.1","clusterName":"demo","cpuUse":"47.475","cpu":"191.45","gpuUse":"0.0","gpu":null,"npuUse":"4.0","npu":"7","memUse":"172.54","memory":"1470.45","podUse":"8","pods":"40","forbiddenSchedule":1,"createTime":1756382534000,"updateTime":1794100443000,"extra":"preserved"}`
	const assign = `{"businessId":"tenant","assignId":"aid","cpuUsageNum":"1112.0","cpuOccupy":"2530.0","cpuQuota":"2530","npuUsageNum":"110.0","npuOccupy":"110","npuQuota":"110","memUsageNum":"4460.0","memOccupy":"19800","memQuota":"19800","elasticGpuUsageNum":"1","elasticGpuOccupy":"3","elasticGpuQuota":"4","registryGroup":"msg-group","roleRegistryGroup":"role-group","registryUsername":"mu","roleRegistryUsername":"ru","registryAddress":"msg.example","roleRegistryAddress":"role.example","createTime":"2026-06-16 20:44:04","extra":"preserved"}`
	const pv = `{"name":"pv-demo","capacity":"1000Gi","accessModels":"ReadWriteMany","reclaimPolicy":"Retain","status":"Bound","pvc":"pvc-demo","storageClass":"csi-sfsturbo","sfsId":"sfs-demo","extra":"preserved"}`
	for _, tc := range []struct {
		name, route, key, row, args string
		body                        map[string]any
		fields                      map[string]any
		values                      []string
	}{
		{"node", "queryNodeList", "clusterNodes", node, "--host a --host b --host a --schedule 可以调度 --service-name s --service-version v",
			map[string]any{"hostIp": "a@b", "nodeHost": "a\nb", "forbiddenSchedule": float64(0), "serviceName": "s", "serviceVersion": "v"},
			map[string]any{"nodeId": "node-id", "cpuUsagePercent": 24.8, "gpuUsagePercent": nil, "npuUsagePercent": 57.14, "memoryUsagePercent": 11.73, "podUsagePercent": float64(20), "gpu": float64(0), "createTime": "2025-08-28 20:02:14"},
			[]string{"1.1.1.1", "禁止", "0.0/0", "24.80%", "57.14%", "11.73%", "20.00%", "2026-11-08 09:14:03"}},
		{"assign", "queryAssignList", "assignInfo", assign, "--business-id tenant",
			map[string]any{"businessId": "tenant"},
			map[string]any{"businessId": "tenant", "assignId": "aid", "cpuUsagePercent": 43.95, "elasticGpuUsagePercent": float64(25), "memoryUsagePercent": 22.53, "elasticNpuUsagePercent": nil, "cpuOccupy": "2530.0"},
			[]string{"tenant", "1112.0/2530.0/2530", "43.95%", "100.00%", "1/3/4", "25.00%", "msg-group", "role-group", "role.example", "2026-06-16 20:44:04"}},
		{"pv", "queryPvList", "pvList", pv, "", nil, map[string]any{"capacity": "1000Gi", "sfsId": "sfs-demo", "accessModels": "ReadWriteMany"},
			[]string{"pv-demo", "1000Gi", "ReadWriteMany", "Bound", "Retain", "pvc-demo", "csi-sfsturbo", "sfs-demo"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml mep-cluster "+tc.name+" list")
					return
				}
				assertBusinessHeader(t, r)
				if r.Method != "POST" || r.URL.Path != "/ai/backend/mep/systemManager/cluster/"+tc.route {
					t.Error(r.Method, r.URL.Path)
				}
				body := readRequest(t, r)
				want := map[string]any{"clusterName": "demo", "pageIndex": float64(1), "pageSize": float64(10)}
				if tc.name == "node" {
					for _, k := range []string{"hostIp", "nodeHost", "serviceName", "serviceVersion", "lmsServiceName", "lmsServiceVersion", "labelSelector"} {
						want[k] = ""
					}
					want["forbiddenSchedule"] = nil
				}
				if tc.name == "assign" {
					want["businessId"] = nil
				}
				if body["pageSize"] == float64(200) {
					want["pageSize"], want["pageIndex"] = float64(200), float64(2)
					for k, v := range tc.body {
						want[k] = v
					}
				}
				if body["pageIndex"] == float64(3) {
					want["pageIndex"] = float64(3)
					want["hostIp"], want["nodeHost"] = "1.1.1.1", "1.1.1.1"
					want["lmsServiceName"], want["lmsServiceVersion"], want["forbiddenSchedule"] = "lm", "ver", float64(1)
				}
				if !reflect.DeepEqual(body, want) {
					t.Errorf("want %v got %v", want, body)
				}
				fmt.Fprintf(w, `{"result":{"code":"0","count":205,"%s":[%s]}}`, tc.key, tc.row)
			}))
			defer server.Close()
			p := clusterPaths(t, server.URL)
			saveState(t, p, server.URL)
			args := []string{"mep-cluster", tc.name, "list", "demo"}
			if tc.name == "node" {
				v := compactResult(t, p, append(args, "--page", "3", "--host", " 1.1.1.1 ", "--lm-service-name", "lm", "--lm-service-version", "ver", "--schedule", "禁止", "--agent")...)
				if !strings.Contains(fmt.Sprint(v["fields"]), "1=禁止") {
					t.Fatal(v)
				}
			}
			v := compactResult(t, p, append(args, strings.Fields("--agent --page 2 --page-size 200 "+tc.args)...)...)
			item := v["items"].([]any)[0].(map[string]any)
			if v["total"] != float64(205) || item["extra"] != nil || strings.Contains(fmt.Sprint(v), "█") {
				t.Fatal(v)
			}
			for k, val := range tc.fields {
				if actual, ok := item[k]; !ok || actual != val {
					t.Errorf("%s: %v want %v", k, actual, val)
				}
			}
			code, raw, stderr := run(t, p, append(args, "-o", "json")...)
			if code != 0 || !json.Valid([]byte(raw)) || !strings.Contains(raw, "preserved") {
				t.Fatal(raw, stderr)
			}
			terminal := runewidth.Condition{StrictEmojiNeutral: true}
			for _, width := range []int{40, 80, 119, 120, 139, 140, 179, 180, 319, 320, 400} {
				t.Setenv("COLUMNS", fmt.Sprint(width))
				code, out, stderr := run(t, p, args...)
				if code != 0 || !strings.Contains(out, "共 205 条") {
					t.Fatal(out, stderr)
				}
				for _, line := range strings.Split(out, "\n") {
					if terminal.StringWidth(line) > width {
						t.Fatalf("%d: %s", width, line)
					}
				}
				if width == 400 || width == 80 {
					for _, part := range tc.values {
						if !strings.Contains(out, part) {
							t.Fatalf("missing %q in %s", part, out)
						}
					}
				}
			}
		})
	}
}
