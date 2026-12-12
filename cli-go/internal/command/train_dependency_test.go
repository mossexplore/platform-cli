package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTrainDependencyQuery(t *testing.T) {
	t.Setenv("COLUMNS", "65")
	const taskID = "299f236f-33a2-4b27-8a4c-56bdf0c581fe"
	const dependencyID = "123306528b06407bad8f87696e57a27d"
	const zoneID = "123e6a37de1544f2a2fa98dd1d03d0561612661118193"
	for _, tc := range []struct {
		manager, direction, emptyMessage string
		upper                            bool
	}{
		{"wiserec", "up", "暂无上游依赖", true},
		{"mlops", "down", "暂无下游任务", false},
	} {
		t.Run(tc.manager+"/"+tc.direction, func(t *testing.T) {
			const related = `[` +
				`{"depTaskId":"` + dependencyID + `","depTaskClass":2,"depTaskName":"ABTEST_FAKE_DATA6","depPeriodType":0,` +
				`"depPeriodStepLen":1,"depIgnoreFailures":false,"service":null,"subDataZoneId":"` + zoneID + `","extra":"preserved"},` +
				`{"depTaskClass":"1","depPeriodType":"1","depPeriodStepLen":0,"depIgnoreFailures":true},` +
				`{"depTaskClass":0,"depPeriodType":2},{"depTaskClass":3,"depPeriodType":3},{"depTaskClass":8,"depPeriodType":99,"depIgnoreFailures":null}]`
			edges := related
			currentKey, otherKey := "taskId", "depTaskId"
			if !tc.upper {
				edges = strings.NewReplacer("depTaskId", "taskId", "depTaskClass", "taskClass", "depTaskName", "taskName").Replace(edges)
				currentKey, otherKey = otherKey, currentKey
			}
			edges = strings.ReplaceAll(edges, "{", fmt.Sprintf(`{%q:%q,`, currentKey, taskID))
			fixture := fmt.Sprintf(`{"version":"1.0","meta":{"uuid":"trace"},"result":{"code":0,"totalCount":1001,"dependencies":%s,{%q:%q,%q:"reverse"}]}}`,
				strings.TrimSuffix(edges, "]"), otherKey, taskID, currentKey)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					assertAccess(t, w, r, "ml train dependency "+tc.direction)
				case "/ai/backend/mtp/dependence/list":
					body := readRequest(t, r)
					if r.Method != http.MethodPost || r.URL.RawQuery != "" || len(body) != 6 ||
						body["businessId"] != "business-real" || body["taskClass"] != float64(0) || body["upper"] != tc.upper ||
						body["pageIndex"] != float64(1) || body["pageSize"] != float64(1000) {
						t.Errorf("unexpected request: %s %s %v", r.Method, r.URL, body)
					}
					switch body["taskId"] {
					case taskID:
						fmt.Fprint(w, fixture)
					case "empty":
						fmt.Fprint(w, `{"result":{"code":0,"totalCount":0,"dependencies":[]}}`)
					case "no-match":
						fmt.Fprintf(w, `{"result":{"code":0,"totalCount":1,"dependencies":[{%q:"no-match"}]}}`, otherKey)
					case "failure":
						fmt.Fprint(w, `{"result":{"code":1}}`)
					default:
						t.Errorf("unexpected task ID: %v", body["taskId"])
						w.WriteHeader(http.StatusBadRequest)
					}
				default:
					t.Errorf("unexpected endpoint: %s", r.URL)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, tc.manager, "")
			saveState(t, paths, server.URL)
			base := []string{"train", "dependency", tc.direction}
			code, out, stderr := run(t, paths, append(base, taskID, "-o", "table")...)
			if code != 0 || stderr != "" {
				t.Fatalf("table failed: %d %q %q", code, out, stderr)
			}
			for _, want := range []string{"│ " + dependencyID + strings.Repeat(" ", 37-len(dependencyID)) + "│", zoneID,
				"│ DataOps ", "任务组", "数据类型", "│ 8 ", "普通依赖", "全周期依", "T-N依赖", "T+N依赖", "│ 99 ",
				"│ 不忽略错误 ", "│ 忽略错误 ", "匹配 5 条，接口总数 1001 条"} {
				if !strings.Contains(out, want) {
					t.Errorf("table missing %q:\n%s", want, out)
				}
			}
			if strings.Contains(out, taskID) || strings.Contains(out, "reverse") {
				t.Fatalf("table contains the current task or a reverse edge: %s", out)
			}
			for _, flags := range [][]string{{"-o", "json"}, {"--agent"}} {
				code, out, stderr := run(t, paths, append(append(base, taskID), flags...)...)
				var result map[string]any
				if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &result) != nil {
					t.Fatalf("%v failed: %d %q %q", flags, code, out, stderr)
				}
				if flags[0] == "-o" {
					if result["version"] != "1.0" || !strings.Contains(out, `"extra": "preserved"`) || !strings.Contains(out, `"service": null`) ||
						!strings.Contains(out, `"depPeriodType": 0`) || !strings.Contains(out, `"depIgnoreFailures": false`) ||
						!strings.Contains(out, `"reverse"`) {
						t.Fatalf("JSON lost response fields: %s", out)
					}
					continue
				}
				if result["pagination"] != "fixedFirstPage" || result["pageIndex"] != float64(1) || result["pageSize"] != float64(1000) ||
					result["total"] != float64(1001) || result["returnedCount"] != float64(5) ||
					!strings.Contains(out, "2=DataOps任务") || !strings.Contains(out, "1=全周期依赖") || !strings.Contains(out, "true=忽略错误") ||
					!strings.Contains(out, `"depPeriodType":0`) || !strings.Contains(out, `"depIgnoreFailures":false`) ||
					!strings.Contains(out, `"depTaskId":"`+dependencyID+`"`) || strings.Contains(out, taskID) || strings.Contains(out, "reverse") {
					t.Fatalf("unexpected agent result: %s", out)
				}
			}
			if code, out, stderr := run(t, paths, append(base, "empty", "-o", "table")...); code != 0 || strings.TrimSpace(out) != tc.emptyMessage || stderr != "" {
				t.Fatalf("unexpected empty result: %d %q %q", code, out, stderr)
			}
			if code, out, stderr := run(t, paths, append(base, "no-match", "-o", "table")...); code != 0 || strings.TrimSpace(out) != tc.emptyMessage || stderr != "" {
				t.Fatalf("unexpected result when no edge matches: %d %q %q", code, out, stderr)
			}
			if code, out, stderr := run(t, paths, append(base, "failure")...); code != 1 || out != "" || !strings.Contains(stderr, "服务端未确认成功") {
				t.Fatalf("unexpected service error: %d %q %q", code, out, stderr)
			}
			if code, _, stderr := run(t, paths, append(base, taskID, "--page", "2")...); code != 2 || !strings.Contains(stderr, "unknown flag: --page") {
				t.Fatalf("pagination must be fixed: %d %q", code, stderr)
			}
			if code, out, stderr := run(t, paths, append(base, "--help")...); code != 0 || stderr != "" || !strings.Contains(out, "1000") {
				t.Fatalf("unexpected help: %d %q %q", code, out, stderr)
			}
			code, tree, stderr := run(t, paths, "tree", "-l", "0")
			if code != 0 || stderr != "" || !strings.Contains(tree, "dependency  查询训练任务的上下游依赖") ||
				!strings.Contains(tree, "up  查询训练任务的上游依赖\n") || !strings.Contains(tree, "down  查询训练任务的下游任务\n") {
				t.Fatalf("unexpected command tree: %d %q %q", code, tree, stderr)
			}
		})
	}
}
