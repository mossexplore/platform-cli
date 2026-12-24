package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestDatasetRelated(t *testing.T) {
	const id = "c82db14e-7312-4ac8-bcc6-8b8dc1694c49"
	for _, tc := range []struct {
		name, route, profile, category, label, unknown string
		cols                                           int
	}{
		{"task", "/ai/backend/mtp/traintask/queryDataSetRelatedTask", "wiserec", "train", "普通训练", "spark_jar", 8},
		{"data-task", "/ai/backend/mtp/train/data/task/dataset/related", "mlops", "spark_jar", "SparkJar", "train", 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ML_AGENT", "")
			t.Setenv("COLUMNS", "240")
			response := fmt.Sprintf(`{"version":"1.0","result":{"code":0,"totalSize":328,"data":[{"taskId":%q,"taskName":"Ranking","taskType":"ignored","category":%q,"jobStatus":"RUNNING","createUser":"alice","updateUser":"bob","taskOwner":"owner","description":"notes","extra":"preserved"},{"category":%q,"jobStatus":"FUTURE"},{"category":"feature_preprocess_offline","taskOwner":null}]}}`, id, tc.category, tc.unknown)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if r.URL.Path == "/cli-permission/api/v1/access/check" {
					assertAccess(t, w, r, "ml dataset related "+tc.name)
					return
				}
				if r.Method != "POST" || r.URL.Path != tc.route {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
					return
				}
				body := readRequest(t, r)
				if tc.name == "data-task" {
					meta, _ := body["meta"].(map[string]any)
					uuid, _ := meta["uuid"].(string)
					if len(body) != 3 || body["version"] != "1.0" || len(uuid) != 36 {
						t.Errorf("bad envelope %v", body)
					}
					body, _ = body["data"].(map[string]any)
				}
				want := map[string]any{"businessId": "business-real", "dataSetId": "ds", "pageIndex": float64(1), "pageSize": float64(10)}
				if tc.name == "task" {
					want["algorithmId"], want["excludeSpecFlag"] = "", false
				}
				switch body["pageIndex"] {
				case float64(2):
					want["pageIndex"], want["pageSize"] = float64(2), float64(20)
				case float64(40):
					want["pageIndex"] = float64(40)
				}
				if !reflect.DeepEqual(body, want) {
					t.Errorf("body %v want %v", body, want)
				}
				if body["pageIndex"] == float64(40) {
					fmt.Fprint(w, `{"result":{"code":0,"totalSize":328,"data":[]}}`)
					return
				}
				fmt.Fprint(w, response)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, tc.profile, "")
			saveState(t, paths, server.URL)
			query := func(flags ...string) string {
				t.Helper()
				code, out, stderr := run(t, paths, append([]string{"dataset", "related", tc.name, "ds"}, flags...)...)
				if code != 0 {
					t.Fatal(code, out, stderr)
				}
				return out
			}
			table := query()
			for _, word := range []string{id, "任务名称", "Ranking", tc.label, tc.unknown, "feature_preprocess_offline", "alice", "bob", "owner", "notes", "共 328 条"} {
				if !strings.Contains(table, word) {
					t.Fatalf("missing %s in %s", word, table)
				}
			}
			if strings.Contains(table, "执行中") != (tc.name == "task") || strings.Contains(table, "FUTURE") != (tc.name == "task") {
				t.Fatal(table)
			}
			var result struct {
				Total, PageIndex, PageSize int
				Columns                    []agentColumn
				Fields                     map[string]string
				Items                      []struct {
					Category, TaskName, JobStatus string
					Display                       map[string]string
				}
			}
			out := query("--page", "2", "--page-size", "20", "--agent")
			if err := json.Unmarshal([]byte(out), &result); err != nil || result.Total != 328 || result.PageIndex != 2 || result.PageSize != 20 || len(result.Columns) != tc.cols || result.Columns[1].Key != "taskName" || len(result.Items) != 3 {
				t.Fatal(err, out)
			}
			item := result.Items[0]
			if item.TaskName != "Ranking" || item.Category != tc.category || item.Display["category"] != tc.label || !strings.Contains(result.Fields["category"], tc.category+"="+tc.label) || result.Items[1].Category != tc.unknown {
				t.Fatal(out)
			}
			if tc.name == "task" {
				if item.JobStatus != "RUNNING" || item.Display["jobStatus"] != "执行中" || !strings.Contains(result.Fields["jobStatus"], "RUNNING=执行中") {
					t.Fatal(out)
				}
			} else if strings.Contains(out, "jobStatus") {
				t.Fatal(out)
			}
			raw := query("-o", "json")
			if !strings.Contains(raw, "preserved") || !strings.Contains(raw, "totalSize") || strings.Contains(raw, tc.label) {
				t.Fatal(raw)
			}
			if empty := query("--page", "40"); !strings.Contains(empty, "当前页无记录") || !strings.Contains(empty, "共 328 条") {
				t.Fatal(empty)
			}
			for _, args := range [][]string{nil, {"  "}, {"ds", "--page", "0"}, {"ds", "--agent", "-o", "json"}, {"ds", "-A"}} {
				if code, _, _ := run(t, paths, append([]string{"dataset", "related", tc.name}, args...)...); code != 2 {
					t.Errorf("%v exit %d", args, code)
				}
			}
		})
	}
}
