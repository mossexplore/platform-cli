package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestTrainListUsesCorrectManagerProtocol(t *testing.T) {
	for _, profile := range []string{"wiserec", "mlops"} {
		t.Run(profile, func(t *testing.T) {
			paths := localstate.Paths{Dir: t.TempDir()}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml train list")
					return
				}
				body := readRequest(t, r)
				endpoint := "/ai/backend/mtp/traintask/queryList"
				if profile == "wiserec" {
					endpoint = "/ai/backend/modelDev/modelTrain/list"
					if nested, ok := body["data"].(map[string]any); ok {
						body = nested
					} else {
						t.Error("WiseRec request does not wrap data")
					}
				}
				if r.URL.Path != endpoint || body["businessId"] != "business-real" ||
					body["pageIndex"] != float64(2) || body["pageSize"] != float64(200) || body["taskName"] != "样例" {
					t.Errorf("unexpected %s request: %s %v", profile, r.URL.Path, body)
				}
				if statuses, ok := body["jobStatus"].([]any); !ok || len(statuses) != 0 ||
					body["taskId"] != "" || body["jobId"] != "" {
					t.Errorf("unexpected default filters: %v", body)
				}
				if _, hasField := body["sortField"]; hasField {
					t.Error("default request sent sortField")
				}
				if _, hasOrder := body["sortOrder"]; hasOrder {
					t.Error("default request sent sortOrder")
				}
				if profile == "wiserec" {
					fmt.Fprintln(w, `{"result":{"code":0,"data":{"count":21,"taskInfos":[{"taskId":"00000000-0000-4000-8000-000000000000","updateTime":"2026-09-08T06:54:36.000+00:00","extension":{"any":true}}]}}}`)
				} else {
					if _, exists := body["reverseTags"]; exists {
						t.Error("WiseRec-only filter sent to MLOps")
					}
					fmt.Fprintln(w, `{"result":{"code":0,"count":0}}`)
				}
			}))
			defer server.Close()
			paths = fixtureConfig(t, paths.Dir, server.URL, server.URL, false, profile, "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, "train", "list", "--page", "2", "--page-size", "200", "--name", "样例", "-o", "json")
			if code != 0 || stderr != "" {
				t.Fatalf("train list failed: %d %s %s", code, out, stderr)
			}
			var result struct {
				Count, PageIndex, PageSize int
				Items                      []map[string]json.RawMessage
			}
			if json.Unmarshal([]byte(out), &result) != nil || result.PageIndex != 2 || result.PageSize != 200 {
				t.Fatalf("unexpected result: %s", out)
			}
			if profile == "mlops" && (result.Count != 0 || result.Items == nil || len(result.Items) != 0) {
				t.Fatalf("empty MLOps result: %s", out)
			}
			if profile == "wiserec" && (result.Count != 21 || len(result.Items) != 1 || result.Items[0]["extension"] == nil) {
				t.Fatalf("unexpected WiseRec result: %s", out)
			}
			code, out, stderr = run(t, paths, "train", "list", "--page-size", "201", "-o", "json")
			if code == 0 || out != "" || !strings.Contains(stderr, "page-size 必须为 1 到 200") {
				t.Fatalf("train list accepted page size 201: %d %s %s", code, out, stderr)
			}
		})
	}
}

func TestTrainHistoryListLatestFlag(t *testing.T) {
	for _, profile := range []string{"wiserec", "mlops"} {
		t.Run(profile, func(t *testing.T) {
			for _, tc := range []struct {
				name, value, want string
			}{
				{name: "default", want: "true"},
				{name: "explicit true", value: "true", want: "true"},
				{name: "all", value: "all", want: "all"},
				{name: "invalid", value: "false"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					var requests atomic.Int32
					server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						requests.Add(1)
						assertBusinessHeader(t, r)
						if strings.HasSuffix(r.URL.Path, "/access/check") {
							assertAccess(t, w, r, "ml train history list")
							return
						}
						if strings.HasSuffix(r.URL.Path, "/modelTrain/list") {
							fmt.Fprintln(w, `{"result":{"code":0,"data":{"count":1,"taskInfos":[{"taskId":"fixture-task","taskType":"train","businessId":"business-real"}]}}}`)
							return
						}
						if strings.HasSuffix(r.URL.Path, "/traintask/queryList") {
							fmt.Fprintln(w, `{"result":{"code":0,"count":1,"taskInfos":[{"taskId":"fixture-task","taskType":"train","businessId":"business-real"}]}}`)
							return
						}
						body := readRequest(t, r)
						if r.Method != http.MethodPost || r.URL.Path != "/ai/backend/mtp/traintask/queryScheduleTaskList" ||
							body["taskId"] != "fixture-task" || body["latestFlag"] != tc.want ||
							body["sortField"] != "createTime" || body["sortOrder"] != "descend" {
							t.Errorf("unexpected history request: %s %s %v", r.Method, r.URL.Path, body)
						}
						fmt.Fprintln(w, `{"result":{"code":0,"count":1,"jobs":[{"jobId":"fixture-job"}]}}`)
					}))
					defer server.Close()
					paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, profile, "")
					saveState(t, paths, server.URL)
					args := []string{"train", "history", "list", "fixture-task", "-o", "json"}
					if tc.value != "" {
						args = append(args, "--latest-flag", tc.value)
					}
					code, out, stderr := run(t, paths, args...)
					if tc.want == "" {
						if code != 2 || !strings.Contains(stderr, "--latest-flag 仅支持 true 或 all") || requests.Load() != 0 {
							t.Fatalf("invalid flag result: %d %s %s, %d requests", code, out, stderr, requests.Load())
						}
						return
					}
					if code != 0 || !strings.Contains(out, "fixture-job") {
						t.Fatalf("train history list failed: %d %s %s", code, out, stderr)
					}
				})
			}
		})
	}
}

func TestTrainingMutationStopsAfterBusinessChange(t *testing.T) {
	paths := localstate.Paths{Dir: t.TempDir()}
	var probes, deletes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			if probes.Add(1) == 2 {
				settings, err := localstate.LoadConfig(paths)
				if err != nil {
					t.Error(err)
					return
				}
				creds, err := paths.LoadCredentials(settings.Profile(), time.Now())
				if err != nil {
					t.Error(err)
					return
				}
				if _, err := paths.SelectBusiness(settings.Profile(), creds, "dept", "tenant", ""); err != nil {
					t.Error(err)
					return
				}
			}
			body := assertAccess(t, w, r, "ml train delete")
			if body["full_command"] != "ml train delete fixture-task --yes" {
				t.Errorf("incorrect audit command: %v", body["full_command"])
			}
		case "/ai/backend/mtp/traintask/queryList":
			fmt.Fprintln(w, `{"result":{"code":0,"count":1,"taskInfos":[{"taskId":"fixture-task","taskName":"待删除","teamId":"team"}]}}`)
		case "/ai/backend/modelDev/modelTrain/v2/delete":
			deletes.Add(1)
			fmt.Fprintln(w, `{"result":{"code":0}}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer server.Close()
	paths = fixtureConfig(t, paths.Dir, server.URL, server.URL, false, "mlops", "")
	saveState(t, paths, server.URL)
	code, _, stderr := run(t, paths, "train", "delete", "fixture-task", "--yes")
	if code == 0 || !strings.Contains(stderr, "业务已变化") || probes.Load() != 2 || deletes.Load() != 0 {
		t.Fatalf("unsafe delete: code=%d %s, probes=%d deletes=%d", code, stderr, probes.Load(), deletes.Load())
	}
}

func assertBusinessHeader(t *testing.T, r *http.Request) {
	t.Helper()
	if r.Header.Get("businessid") != "business-real" {
		t.Errorf("wrong business ID in %s", r.URL.Path)
	}
}
func assertAccess(t *testing.T, w http.ResponseWriter, r *http.Request, command string) map[string]any {
	t.Helper()
	body := readRequest(t, r)
	if r.Header.Get("Cookie") != "" || r.Header.Get("csrftoken") != "" || body["command"] != command {
		t.Errorf("unexpected permission request for %s", command)
	}
	fmt.Fprintln(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
	return body
}
func readRequest(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Error(err)
	}
	return body
}

func TestIsPeriodicTrainTask(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      bool
	}{
		{"periodic int interval", `{"trainTaskCron":{"cronPeriod":5,"cronInterval":1}}`, true},
		{"periodic string interval", `{"trainTaskCron":{"cronPeriod":5,"cronInterval":"2"}}`, true},
		{"missing cron", `{}`, false},
		{"null cron", `{"trainTaskCron":null}`, false},
		{"wrong period", `{"trainTaskCron":{"cronPeriod":4,"cronInterval":1}}`, false},
		{"string period", `{"trainTaskCron":{"cronPeriod":"5","cronInterval":1}}`, false},
		{"null interval", `{"trainTaskCron":{"cronPeriod":5,"cronInterval":null}}`, false},
		{"missing interval", `{"trainTaskCron":{"cronPeriod":5}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var task platform.Record
			if err := json.Unmarshal([]byte(tc.raw), &task); err != nil {
				t.Fatal(err)
			}
			if got := platform.IsPeriodicTrainTask(task); got != tc.want {
				t.Fatalf("IsPeriodicTrainTask(%s) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestTrainPeriodicAndHistorySortFilter(t *testing.T) {
	const periodicTask = `{"taskId":"task-1","taskName":"demo","taskType":"train","businessId":"business-real","trainTaskCron":{"cronPeriod":5,"cronInterval":1}}`
	const normalTask = `{"taskId":"task-1","taskName":"demo","taskType":"train","businessId":"business-real","trainTaskCron":{"cronPeriod":5,"cronInterval":null}}`

	for _, tc := range []struct {
		name           string
		taskJSON       string
		args           []string
		wantPath       string
		wantSortField  string
		wantSortOrder  string
		wantLatestFlag string
		wantStatuses   []string
		wantTaskLookup bool
		wantExit       int
		wantErrText    string
	}{
		{
			name:           "periodic instance default",
			taskJSON:       periodicTask,
			args:           []string{"train", "instance", "list", "task-1", "-o", "json"},
			wantPath:       "/ai/backend/mtp/traintask/queryJobInstanceByTaskId",
			wantSortField:  "periodDate",
			wantSortOrder:  "ascend",
			wantTaskLookup: true,
		},
		{
			name:           "non-periodic instance default",
			taskJSON:       normalTask,
			args:           []string{"train", "instance", "list", "task-1", "-o", "json"},
			wantPath:       "/ai/backend/mtp/traintask/queryJobInstanceByTaskId",
			wantSortField:  "createTime",
			wantSortOrder:  "ascend",
			wantTaskLookup: true,
		},
		{
			name:           "periodic history default",
			taskJSON:       periodicTask,
			args:           []string{"train", "history", "list", "task-1", "-o", "json"},
			wantPath:       "/ai/backend/mtp/traintask/queryScheduleTaskList",
			wantSortField:  "periodDate",
			wantSortOrder:  "descend",
			wantLatestFlag: "true",
			wantStatuses:   []string{},
			wantTaskLookup: true,
		},
		{
			name:           "non-periodic history default",
			taskJSON:       normalTask,
			args:           []string{"train", "history", "list", "task-1", "-o", "json"},
			wantPath:       "/ai/backend/mtp/traintask/queryScheduleTaskList",
			wantSortField:  "createTime",
			wantSortOrder:  "descend",
			wantLatestFlag: "true",
			wantStatuses:   []string{},
			wantTaskLookup: true,
		},
		{
			name:           "periodic history explicit periodDate ascend",
			taskJSON:       periodicTask,
			args:           []string{"train", "history", "list", "task-1", "--sort-field", "periodDate", "--sort-order", "ascend", "-o", "json"},
			wantPath:       "/ai/backend/mtp/traintask/queryScheduleTaskList",
			wantSortField:  "periodDate",
			wantSortOrder:  "ascend",
			wantLatestFlag: "true",
			wantStatuses:   []string{},
			wantTaskLookup: true,
		},
		{
			name:           "periodic history rejects createTime",
			taskJSON:       periodicTask,
			args:           []string{"train", "history", "list", "task-1", "--sort-field", "createTime"},
			wantTaskLookup: true,
			wantExit:       2,
			wantErrText:    "周期任务不支持按 createTime 排序",
		},
		{
			name:           "non-periodic history rejects periodDate",
			taskJSON:       normalTask,
			args:           []string{"train", "history", "list", "task-1", "--sort-field", "periodDate"},
			wantTaskLookup: true,
			wantExit:       2,
			wantErrText:    "非周期任务不支持按 periodDate 排序",
		},
		{
			name:     "history fileSize ascend with all four statuses deduplicated",
			taskJSON: normalTask,
			args: []string{
				"train", "history", "list", "task-1",
				"--page", "1", "--page-size", "200",
				"--sort-field", "fileSize", "--sort-order", "ascend",
				"--status", " COMPLETED ", "--status", "FAILED", "--status", "TIMEOUT", "--status", "CANCELED", "--status", "COMPLETED",
				"-o", "json",
			},
			wantPath:       "/ai/backend/mtp/traintask/queryScheduleTaskList",
			wantSortField:  "fileSize",
			wantSortOrder:  "ascend",
			wantLatestFlag: "true",
			wantStatuses:   []string{"COMPLETED", "FAILED", "TIMEOUT", "CANCELED"},
			wantTaskLookup: false,
		},
		{
			name:        "invalid status",
			taskJSON:    normalTask,
			args:        []string{"train", "history", "list", "task-1", "--status", "LACK_RESOURCE"},
			wantExit:    2,
			wantErrText: "--status 仅支持 COMPLETED、FAILED、TIMEOUT 或 CANCELED",
		},
		{
			name:        "invalid sort-field",
			taskJSON:    normalTask,
			args:        []string{"train", "history", "list", "task-1", "--sort-field", "unknown"},
			wantExit:    2,
			wantErrText: "--sort-field 仅支持 fileSize、checkTime、createTime、periodDate 或 statusTime",
		},
		{
			name:        "invalid sort-order",
			taskJSON:    normalTask,
			args:        []string{"train", "history", "list", "task-1", "--sort-order", "asc"},
			wantExit:    2,
			wantErrText: "--sort-order 仅支持 ascend 或 descend",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var taskLookups atomic.Int32
			var queryBody map[string]any
			var queryPath string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					fmt.Fprintln(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
					return
				}
				if strings.HasSuffix(r.URL.Path, "/modelTrain/list") {
					taskLookups.Add(1)
					fmt.Fprintf(w, `{"result":{"code":0,"data":{"count":1,"taskInfos":[%s]}}}`, tc.taskJSON)
					return
				}
				queryPath = r.URL.Path
				queryBody = readRequest(t, r)
				fmt.Fprintln(w, `{"result":{"code":0,"count":1,"jobs":[{"jobId":"job-1"}]}}`)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, tc.args...)
			if tc.wantExit != 0 {
				if code != tc.wantExit || !strings.Contains(stderr, tc.wantErrText) {
					t.Fatalf("got code=%d out=%s stderr=%s, want exit=%d containing %q", code, out, stderr, tc.wantExit, tc.wantErrText)
				}
				return
			}
			if code != 0 {
				t.Fatalf("unexpected failure: code=%d out=%s stderr=%s", code, out, stderr)
			}
			if (taskLookups.Load() > 0) != tc.wantTaskLookup {
				t.Fatalf("taskLookups=%d, wantTaskLookup=%v", taskLookups.Load(), tc.wantTaskLookup)
			}
			if queryPath != tc.wantPath {
				t.Fatalf("path=%s, want %s", queryPath, tc.wantPath)
			}
			if queryBody["sortField"] != tc.wantSortField || queryBody["sortOrder"] != tc.wantSortOrder {
				t.Fatalf("sort=%v/%v, want %s/%s", queryBody["sortField"], queryBody["sortOrder"], tc.wantSortField, tc.wantSortOrder)
			}
			if tc.wantLatestFlag != "" && queryBody["latestFlag"] != tc.wantLatestFlag {
				t.Fatalf("latestFlag=%v, want %s", queryBody["latestFlag"], tc.wantLatestFlag)
			}
			if tc.wantStatuses != nil {
				rawStatuses, ok := queryBody["status"].([]any)
				if !ok || len(rawStatuses) != len(tc.wantStatuses) {
					t.Fatalf("status=%v, want %v", queryBody["status"], tc.wantStatuses)
				}
				for i, want := range tc.wantStatuses {
					if rawStatuses[i] != want {
						t.Fatalf("status[%d]=%v, want %s", i, rawStatuses[i], want)
					}
				}
			}
		})
	}
}

func TestTrainJobListsLookupByTaskID(t *testing.T) {
	for _, manager := range []string{"wiserec", "mlops"} {
		for _, group := range []string{"instance", "history"} {
			for _, target := range []string{"target", "missing"} {
				t.Run(manager+"/"+group+"/"+target, func(t *testing.T) {
					var lookups, jobs atomic.Int32
					lookupPath := "/ai/backend/modelDev/modelTrain/list"
					if manager == "mlops" {
						lookupPath = "/ai/backend/mtp/traintask/queryList"
					}
					jobPath := "/ai/backend/mtp/traintask/queryJobInstanceByTaskId"
					if group == "history" {
						jobPath = "/ai/backend/mtp/traintask/queryScheduleTaskList"
					}
					server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						assertBusinessHeader(t, r)
						switch r.URL.Path {
						case "/cli-permission/api/v1/access/check":
							assertAccess(t, w, r, "ml train "+group+" list")
						case lookupPath:
							body := readRequest(t, r)
							if manager == "wiserec" {
								body, _ = body["data"].(map[string]any)
							}
							if lookups.Add(1) != 1 || body["taskId"] != target || body["pageIndex"] != float64(1) || body["businessId"] != "business-real" {
								t.Errorf("unexpected task lookup: %v", body)
								http.Error(w, "bad lookup", 400)
								return
							}
							// A large count must not trigger a tenant-wide scan when the ID is absent.
							rows := `"count":501,"taskInfos":[{"taskId":"other"},{"taskId":"target","taskType":"train","businessId":"business-real"}]`
							if manager == "wiserec" {
								rows = `"data":{` + rows + `}`
							}
							fmt.Fprintf(w, `{"result":{"code":0,%s}}`, rows)
						case jobPath:
							jobs.Add(1)
							body := readRequest(t, r)
							if body["taskId"] != "target" || body["pageIndex"] != float64(2) || body["pageSize"] != float64(20) {
								t.Errorf("unexpected job query: %v", body)
							}
							fmt.Fprint(w, `{"result":{"code":0,"count":0,"jobs":[]}}`)
						default:
							t.Errorf("unexpected path: %s", r.URL)
							http.NotFound(w, r)
						}
					}))
					defer server.Close()
					paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, manager, "")
					saveState(t, paths, server.URL)
					code, out, stderr := run(t, paths, "train", group, "list", target, "--page", "2", "--page-size", "20", "-o", "json")
					if lookups.Load() != 1 {
						t.Fatalf("task lookups: %d", lookups.Load())
					}
					if target == "missing" {
						if code != 1 || jobs.Load() != 0 || !strings.Contains(stderr, "未找到 taskId missing") {
							t.Fatal(code, jobs.Load(), out, stderr)
						}
					} else if code != 0 || jobs.Load() != 1 {
						t.Fatal(code, jobs.Load(), out, stderr)
					}
				})
			}
		}
	}
}
