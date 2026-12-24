package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestListPageSizeLimits(t *testing.T) {
	for _, tc := range []struct {
		args string
		max  int
	}{
		{"algorithm list", 100},
		{"dataset related task id", 200},
		{"dataset related data-task id", 200},
		{"dataset list", 200},
		{"model list", 200},
		{"service deployment list id", 200}, {"service list", 200}, {"lm-service list", 200}, {"lm-service pod list id", 200}, {"lm-service deployment list id", 200},
		{"webstudio list", 100},
		{"deployment template list", 200},
		{"resource template list", 200},
		{"feature-task list", 200},
		{"feature-task execution list task-id", 200},
		{"featureset model list", 200},
		{"featureset wide list", 200},
		{"model-build exp list", 100},
		{"model-build exp trial list project-id", 100},
		{"mtp swanboard project list", 100},
		{"mtp swanboard experiment feature list experiment-id", 100},
		{"sample-task list --source legacy", 50},
		{"sample-task list --source new", 50},
		{"sample-task execution list task-id", 200},
		{"sample-task period list task-id", 100},
	} {
		t.Run(tc.args, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					fmt.Fprintln(w, allowPreview(r))
					return
				}
				requests.Add(1)
				assertBusinessHeader(t, r)
				if r.Method == http.MethodGet {
					if got := r.URL.Query().Get("pageSize"); got != strconv.Itoa(tc.max) {
						t.Errorf("pageSize = %q, want %d", got, tc.max)
					}
				} else {
					body, err := io.ReadAll(r.Body)
					if err != nil || !bytes.Contains(body, fmt.Appendf(nil, `"pageSize":%d`, tc.max)) {
						t.Errorf("request %v lacks pageSize %d: %v", string(body), tc.max, err)
					}
				}
				// Only the request boundary is under test. No list fixture is needed.
				fmt.Fprintln(w, `{"result":{"code":1}}`)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)

			for _, size := range []int{0, tc.max + 1} {
				args := append(strings.Fields(tc.args), "--page-size", strconv.Itoa(size))
				code, _, stderr := run(t, paths, args...)
				if code != 2 || !strings.Contains(stderr, fmt.Sprintf("--page-size 必须为 1 到 %d", tc.max)) || requests.Load() != 0 {
					t.Fatalf("unexpected result for page size %d: exit %d, %d list requests, %s", size, code, requests.Load(), stderr)
				}
			}
			args := append(strings.Fields(tc.args), "--page-size", strconv.Itoa(tc.max))
			_, _, stderr := run(t, paths, args...)
			if requests.Load() != 1 {
				t.Fatalf("page size %d reached %d list endpoints: %s", tc.max, requests.Load(), stderr)
			}
		})
	}
}

func TestListPageFooters(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	for _, tc := range []struct{ args, result, footer string }{
		{"model-build exp trial list project", `"count":36,"total":1,"data":[{}]`, "第 1 页 · 每页 10 条 · 共 36 条"},
		{"model-build exp list --page 2 --page-size 5", `"count":6,"data":[{}]`, "第 2 页 · 每页 5 条 · 共 6 条"},
		{"model-build exp trial list project --page 2", `"count":1,"total":11,"data":[{}]`, "第 2 页 · 本页 1 条"},
		{"model-build exp list", `"total":2,"data":[{},{}]`, "第 1 页 · 本页 2 条"},
		{"model-build exp trial list project", `"count":0,"data":[]`, "第 1 页 · 每页 10 条 · 共 0 条"},
		{"mtp swanboard project list --page 2", `"count":21,"data":[{}]`, "第 2 页 · 每页 10 条 · 共 21 条"},
		{"mtp swanboard experiment feature list exp", `"count":null,"data":[{}]`, "第 1 页 · 本页 1 条"},
		{"mtp swanboard project namespace list project", `"count":1,"data":[{}]`, ""},
	} {
		t.Run(tc.args, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					fmt.Fprint(w, allowPreview(r))
					return
				}
				fmt.Fprintf(w, `{"result":{"code":0,%s}}`, tc.result)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			for _, flags := range []string{"", " -o json", " --agent"} {
				code, out, stderr := run(t, paths, strings.Fields(tc.args+flags)...)
				if code != 0 || stderr != "" {
					t.Fatal(code, out, stderr)
				}
				if flags != "" {
					if !json.Valid([]byte(out)) {
						t.Fatal(out)
					}
					if strings.HasPrefix(tc.args, "model-build") && strings.Contains(tc.footer, "本页") {
						var page map[string]any
						if err := json.Unmarshal([]byte(out), &page); err != nil {
							t.Fatal(err)
						}
						if _, ok := page["total"]; flags == " --agent" && ok {
							t.Fatal(out)
						}
						if flags == " -o json" && (page["count"] != nil || page["total"] != nil) {
							t.Fatal(out)
						}
					}
				} else if tc.footer == "" {
					if strings.Contains(out, "第 1 页") {
						t.Fatal(out)
					}
				} else if !strings.HasSuffix(strings.TrimSpace(out), tc.footer) || strings.Count(out, tc.footer) != 1 {
					t.Fatal(out)
				}
			}
		})
	}
}

// Each candidate counter differs from both the matching total and the single returned row.
func TestListTotalsByPlatform(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	for _, tc := range []struct{ args, rows, wiseRec, mlops string }{
		{"component-pkg list", "componentPkgs", "count", "count"},
		{"component-pkg clodeye-pkg list --wise-eye-service-id com.abc.cloud --module-name demo.module --domain rcm", "wiseEyeSoftwarePackageInfoList", "count", "count"},
		{"model-build exp list", "data", "count", ""},
		{"model-build exp trial list p", "data", "count", ""},
		{"model-build exp trial exec list t", "data", "count", ""},
		{"model-build ct list", "data", "count", ""},
		{"model-build ct exec list e", "data", "count", ""},
		{"train list", "taskInfos", "data.count", "count"},
		{"train history list task", "jobs", "count", "count"},
		{"train instance list task", "jobs", "count", "count"},
		{"sample-task list --source new", "list", "data.total", ""},
		{"sample-task period list task", "instances", "count", ""},
		{"sample-task execution list task", "jobs", "count", ""},
		{"data-task list", "taskInfos", "count", "count"},
		{"model list", "models", "count", "count"},
		{"resource template list", "resourceTemplateInfoList", "count", "count"},
		{"deployment template list", "deployTemplates", "count", "count"},
		{"algorithm list", "list", "data.total", ""},
		{"dataset list", "data", "totalSize", "totalSize"},
		{"service list", "services", "count", "count"},
		{"service host list svc", "data", "count", "count"},
		{"featureset model list", "featureSetInfoList", "totalCount", ""},
		{"featureset wide list", "featureSetInfoList", "totalCount", ""},
		{"feature-task list", "taskInfos", "count", "count"},
		{"feature-task execution list task", "jobs", "count", "count"},
		{"webstudio list", "envs", "count", "count"},
		{"quality feature list", "featureList", "data.totalCount", ""},
	} {
		for manager, source := range map[string]string{"wiserec": tc.wiseRec, "mlops": tc.mlops} {
			if source == "" {
				continue
			}
			t.Run(manager+"/"+tc.args, func(t *testing.T) {
				var calls atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					assertBusinessHeader(t, r)
					if strings.HasSuffix(r.URL.Path, "/access/check") {
						fmt.Fprint(w, allowPreview(r))
						return
					}
					if strings.HasPrefix(tc.args, "service host list ") && serveOtherNuwaService(t, w, r) {
						return
					}
					if tc.rows == "wiseEyeSoftwarePackageInfoList" && r.URL.Path != cloudEyePrefix+"queryCloudEyePackages" {
						serveCloudEyeFixture(t, w, r, "")
						return
					}
					if tc.rows == "jobs" && strings.HasPrefix(tc.args, "train ") {
						switch r.URL.Path {
						case "/ai/backend/mtp/traintask/queryList":
							fmt.Fprint(w, `{"result":{"code":0,"count":1,"taskInfos":[{"taskId":"task","taskType":"dps-train","businessId":"business-real"}]}}`)
							return
						case "/ai/backend/modelDev/modelTrain/list":
							fmt.Fprint(w, `{"result":{"code":0,"data":{"count":1,"taskInfos":[{"taskId":"task","taskType":"dps-train","businessId":"business-real"}]}}}`)
							return
						}
					}
					calls.Add(1)
					result := map[string]any{"code": 0, "count": 12, "total": 13, "totalCount": 14, "totalSize": 15}
					target := result
					if strings.HasPrefix(source, "data.") {
						target = map[string]any{"count": 16, "total": 17}
						result["data"] = target
					}
					target[strings.TrimPrefix(source, "data.")] = 156
					target[tc.rows] = []any{map[string]any{"taskId": "task", "jobId": "job", "status": "RUNNING", "jobType": "dps-train", "experimentId": "e", "experimentJobId": "job"}}
					if err := json.NewEncoder(w).Encode(map[string]any{"result": result}); err != nil {
						t.Error(err)
					}
				}))
				defer server.Close()
				paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, manager, "")
				saveState(t, paths, server.URL)
				args := strings.Fields(tc.args + " --page-size 1")
				v := compactResult(t, paths, append(args, "--agent")...)
				if calls.Load() != 1 || v["total"] != float64(156) || v["returnedCount"] != float64(1) || v["pageSize"] != float64(1) || v["pageIndex"] != float64(1) {
					t.Fatal(calls.Load(), v)
				}
				code, out, stderr := run(t, paths, args...)
				if code != 0 || !strings.Contains(out, "共 156 条") {
					t.Fatal(out, stderr)
				}
			})
		}
	}
}

func TestQualityFeatureMixedPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			assertAccess(t, w, r, "ml quality feature list")
			return
		}
		assertBusinessHeader(t, r)
		fmt.Fprint(w, `{"result":{"code":0,"totalCount":99,"featureList":[{"featureId":"f"}],"pageSize":5,"data":{"pageIndex":2,"totalCount":13}}}`)
	}))
	defer server.Close()
	p := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, p, server.URL)
	v := compactResult(t, p, "quality", "feature", "list", "--agent")
	if v["total"] != float64(13) || v["pageSize"] != float64(5) || v["pageIndex"] != float64(2) || v["returnedCount"] != float64(1) {
		t.Fatal(v)
	}
	code, out, stderr := run(t, p, "quality", "feature", "list", "-o", "json")
	var page struct {
		Count int
		Items []struct{ FeatureID string }
	}
	if code != 0 || json.Unmarshal([]byte(out), &page) != nil || page.Count != 13 || len(page.Items) != 1 || page.Items[0].FeatureID != "f" {
		t.Fatal(out, stderr)
	}
}

func TestPageTotalValidation(t *testing.T) {
	for _, tc := range []struct {
		raw                  string
		page, returned, want int
	}{
		{"", 1, 1, -1}, {"null", 1, 1, -1}, {"-1", 1, 1, -1}, {"1.5", 1, 1, -1}, {`"12"`, 1, 1, -1}, {"0", 1, 0, 0}, {"0", 1, 1, -1}, {"12", 2, 8, -1}, {"18", 2, 8, 18}, {"18", 3, 0, 18},
	} {
		got := validPageTotal(json.RawMessage(tc.raw), tc.page, 10, tc.returned)
		if got == nil && tc.want >= 0 || got != nil && *got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}

func TestModelTotalScope(t *testing.T) {
	for _, tc := range []struct {
		manager string
		page    int
		rows    string
		want    any
	}{
		{"wiserec", 2, `[{}]`, nil},
		{"wiserec", 2, `[]`, float64(3)},
		{"mlops", 2, `[{}]`, nil},
		{"mlops", 2, `[]`, float64(3)},
	} {
		t.Run(tc.manager, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					fmt.Fprint(w, allowPreview(r))
					return
				}
				fmt.Fprintf(w, `{"result":{"code":0,"count":3,"total":99,"models":%s}}`, tc.rows)
			}))
			defer server.Close()
			p := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, tc.manager, "")
			saveState(t, p, server.URL)
			v := compactResult(t, p, "model", "list", "--page", strconv.Itoa(tc.page), "--agent")
			if total, ok := v["total"]; total != tc.want || ok != (tc.want != nil) {
				t.Fatal(v)
			}
		})
	}
}
