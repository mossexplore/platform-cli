package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDataTaskList(t *testing.T) {
	const taskID = "c82db14e-7312-4ac8-bcc6-8b8dc1694c49"
	const response = `{"version":"1.0","meta":{"uuid":"response-fixture"},"result":{"code":0,"des":"success","count":12,"taskInfos":[{"taskId":"` + taskID + `","taskName":"Ranking","category":"spark_jar","taskStatus":"STOP","updateUser":"system","updateTime":1796614312000,"latestRunTime":1796614315000,"description":"example","createUser":"owner","createTime":1792228001000,"businessId":"tenant-fixture","extra":"preserved"}]}}`
	defaultBody := func() map[string]any {
		return map[string]any{
			"businessId": "business-real", "pageIndex": float64(1), "pageSize": float64(10),
			"category":  "data_export,data_import,spark_jar,py_spark,spark_sql",
			"sortField": nil, "sortOrder": nil, "taskName": nil, "updateUser": nil, "createUser": nil,
		}
	}
	filtered := defaultBody()
	filtered["businessId"], filtered["pageIndex"], filtered["pageSize"] = nil, float64(2), float64(10)
	filtered["category"], filtered["taskName"] = "spark_jar", "Ranking,Ranking"
	filtered["sortField"], filtered["sortOrder"] = "latestRunTime", "descend"
	filtered["createUser"], filtered["updateUser"] = "owner", "system"
	sorted := defaultBody()
	sorted["sortOrder"], sorted["pageSize"] = "ascend", float64(200)
	uuidPattern := regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

	for _, tc := range []struct {
		name, profile string
		args          []string
		body          map[string]any
		want          []string
		code          int
	}{
		{"default", "mlops", nil, defaultBody(), []string{taskID, "SparkJar", "调度停止", "2026-12-07 11:31:52", "2026-12-07 11:31:55", "租户", "tenant-fixture", "共 12 条"}, 0},
		{"cross-tenant exact agent", "wiserec", []string{"-A", "--agent", "--name", "Ranking", "--exact", "--category", "spark_jar", "--update-user", "system", "--create-user", "owner", "--sort-field", "latestRunTime", "--sort-order", "descend", "--page", "2"}, filtered, nil, 0},
		{"raw", "mlops", []string{"-o", "json", "--sort-order", "ascend", "--page-size", "200"}, sorted, []string{"response-fixture", "preserved", "1796614312000"}, 0},
		{"invalid category", "mlops", []string{"--category", "py_spark,spark_sql"}, nil, []string{"--category 仅支持"}, 2},
		{"invalid field", "mlops", []string{"--sort-field", "taskStatus"}, nil, []string{"--sort-field 仅支持"}, 2},
		{"invalid order", "mlops", []string{"--sort-order", "desc"}, nil, []string{"--sort-order 仅支持"}, 2},
		{"invalid page", "mlops", []string{"--page", "0"}, nil, []string{"超出有效范围"}, 2},
		{"invalid size", "mlops", []string{"--page-size", "201"}, nil, []string{"超出有效范围"}, 2},
		{"missing exact name", "mlops", []string{"--exact"}, nil, []string{"必须提供名称"}, 2},
		{"unauthorized cross-tenant", "mlops", []string{"-A"}, nil, []string{"不具备超级管理员"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("COLUMNS", "220")
			t.Setenv("ML_AGENT", "")
			var listCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					assertAccess(t, w, r, "ml data-task list")
				case "/ai/user/info":
					fmt.Fprintf(w, `{"result":{"code":0,"isSuperAdmin":%t,"isAISupporter":false}}`, tc.name != "unauthorized cross-tenant")
				case dataTaskListPath:
					listCalls.Add(1)
					request := readRequest(t, r)
					meta, _ := request["meta"].(map[string]any)
					uuid, _ := meta["uuid"].(string)
					if r.Method != http.MethodPost || len(request) != 3 || request["version"] != "1.0" ||
						!uuidPattern.MatchString(uuid) || !reflect.DeepEqual(request["data"], tc.body) {
						t.Errorf("unexpected MTP request: %v", request)
					}
					fmt.Fprint(w, response)
				default:
					t.Errorf("unexpected path: %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, tc.profile, "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, append([]string{"data-task", "list"}, tc.args...)...)
			if code != tc.code || (listCalls.Load() == 1) != (tc.body != nil) {
				t.Fatalf("exit %d, requests %d, out %s, stderr %s", code, listCalls.Load(), out, stderr)
			}
			for _, want := range tc.want {
				if !strings.Contains(out+stderr, want) {
					t.Fatalf("missing %q in %s%s", want, out, stderr)
				}
			}
			if tc.name == "cross-tenant exact agent" {
				var result struct {
					PageIndex, PageSize, ReturnedCount, Total int
					Pagination                                string
					Items                                     []map[string]any
					Fields                                    map[string]string
				}
				if err := json.Unmarshal([]byte(out), &result); err != nil {
					t.Fatal(err, out)
				}
				if result.PageIndex != 2 || result.PageSize != 10 || result.ReturnedCount != 1 || result.Total != 12 ||
					result.Pagination != "paged" || len(result.Items) != 1 ||
					result.Items[0]["taskId"] != taskID || result.Items[0]["category"] != "spark_jar" ||
					result.Items[0]["taskStatus"] != "STOP" || result.Items[0]["businessId"] != "tenant-fixture" ||
					result.Items[0]["display"].(map[string]any)["taskStatus"] != "调度停止" || result.Items[0]["updateTime"] != "2026-12-07 11:31:52" ||
					!strings.Contains(result.Fields["category"], "data_export=数据导出（DataOps->MLOps）") ||
					!strings.Contains(result.Fields["taskStatus"], "START=调度启动") {
					t.Fatal(out)
				}
			}
		})
	}
}

func TestDataTaskTree(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	paths := fixtureConfig(t, t.TempDir(), "https://example.test", "https://access.test", false, "mlops", "")
	code, out, stderr := run(t, paths, "tree", "--all", "-l", "0")
	want := strings.Join([]string{
		"data-task  查询数据任务详情与上下游依赖",
		"│   ├── dependency  查询数据任务的上下游依赖",
		"│   │   ├── down  查询数据任务的下游直接依赖",
		"│   │   └── up  查询数据任务的上游直接依赖",
		"│   ├── detail  查询当前业务下的数据任务详情及直接上下游依赖",
		"│   └── list  分页查询当前业务下的数据任务",
	}, "\n")
	if code != 0 || stderr != "" || !strings.Contains(out, want+"\n") {
		t.Fatalf("unexpected tree output: exit %d, stderr %q\n%s", code, stderr, out)
	}
}
