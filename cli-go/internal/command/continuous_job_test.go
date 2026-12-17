package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLatestContinuousJob(t *testing.T) {
	const experimentID = "129defc9-4d32-42f6-9cf4-79fe96ceb767"
	const jobID = "1796745671b2976fee-78dc-402f-aa48-0ac155b97b32"
	const statusFields = "任务状态（INIT=初始状态, RUNNING=执行中, WAIT=等待中, COMPLETED=执行完成, FAILED=执行失败, DEP_FALSE=依赖不满足, SKIP=跳过, CANCELED=执行取消, TIMEOUT=超时, LACK_RESOURCE=资源不足, QUEUE=排队中, QUEUE_TIMEOUT=排队失败, APPLY_FOR_RESOURCE=等待中, WAIT_FOR_QUOTA_QUEUE=等待中, QUOTA_WAIT_TIMEOUT=配额等待失败, FORCE_STOP=强制停止, TERMINATING=停止中）"
	for _, tc := range []struct {
		name, records, outputs string
		agent, mermaid         bool
		wantDetail             int32
	}{
		{"agent graph", `[{"experimentJobId":"` + jobID + `","experimentName":"demo"}]`, `[{"modelName":"demo-model","modelVersion":"20261210-000000","extra":{"kept":true}}]`, true, false, 1},
		{"agent graph with no output", `[{"experimentJobId":"` + jobID + `","experimentName":"demo"}]`, "[]", true, false, 1},
		{"mermaid graph", `[{"experimentJobId":"` + jobID + `","experimentName":"demo"}]`, `[{"modelName":"mermaid-model","modelVersion":"v1"}]`, false, true, 1},
		{"agent no job", "[]", "[]", true, false, 0},
		{"plain no job", "[]", "[]", false, false, 0},
		{"invalid job", `[{"experimentJobId":""}]`, "[]", true, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ML_AGENT", "")
			var traceCalls, outputCalls, accessCalls, elapsedCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					if accessCalls.Add(1) == 1 {
						assertAccess(t, w, r, "ml model-build ct exec detail latest")
					} else {
						assertAccess(t, w, r, "ml model-build continuous job latest")
					}
				case "/ai/backend/pipeline/job/list":
					body := readRequest(t, r)
					meta, _ := body["meta"].(map[string]any)
					uuid, _ := meta["uuid"].(string)
					want := map[string]any{
						"businessId": "business-real", "experimentId": experimentID, "pageIndex": float64(1), "pageSize": float64(1),
						"sortField": "startPeriod", "sortOrder": "desc",
						"statusList": []any{"RUNNING", "COMPLETED", "FAILED", "CANCELED"},
					}
					if r.Method != http.MethodPost || r.URL.RawQuery != "" || body["version"] != "1.0" || len(uuid) != 36 ||
						!reflect.DeepEqual(body["data"], want) {
						t.Errorf("unexpected latest-job request: %s %s %v", r.Method, r.URL, body)
					}
					fmt.Fprintf(w, `{"result":{"code":0,"data":%s}}`, tc.records)
				case continuousTrainingListPath + "/job/" + jobID:
					traceCalls.Add(1)
					if r.Method != http.MethodGet || r.URL.RawQuery != "businessId=business-real" {
						t.Errorf("unexpected workflow request: %s %s", r.Method, r.URL)
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":{"status":"FAILED","createTime":"2026-12-12T10:52:14.000Z","statusTime":"2026-12-12T10:55:35.000Z","nodes":[{"id":"node","unknown":"kept","period":"20261210","taskStatus":"COMPLETED"}],"edges":[{"source":"node","target":"warm","sourcePort":"bottom2","targetPort":"warm-left","edgeType":"warm","dependCycleType":"T_MINUS_N"},{"source":"node","target":"output","sourcePort":"bottom1","targetPort":"model-left","edgeType":"model","dependCycleType":"FULL_CYCLE"}],"stages":[{"id":"stage-model-training","childIds":["node"]}]}}}`)
				case continuousElapsedPath:
					elapsedCalls.Add(1)
					body := readRequest(t, r)
					want := map[string]any{"businessId": "business-real", "experimentId": experimentID, "experimentJobId": jobID}
					if r.Method != "POST" || !reflect.DeepEqual(body["data"], want) {
						t.Error(body)
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":{"task":[{"beginTime":1797245600000,"statusTime":1797245735123},{"beginTime":1797245534000,"statusTime":1797245650000}]}}}`)
				case continuousOutputPath:
					outputCalls.Add(1)
					query := r.URL.Query()
					if traceCalls.Load() != 1 || r.Method != http.MethodGet || len(query) != 2 ||
						query.Get("businessId") != "business-real" || query.Get("runId") != jobID {
						t.Errorf("unexpected output status request: %s %s", r.Method, r.URL)
					}
					fmt.Fprintf(w, `{"result":{"code":0,"data":%s,"total":0}}`, tc.outputs)
				default:
					t.Errorf("unexpected endpoint: %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			args := []string{"model-build", "ct", "exec", "detail", "latest", experimentID}
			if tc.agent {
				args = append(args, "--agent")
			}
			if tc.mermaid {
				t.Setenv("ML_AGENT", "1")
				args = append(args, "--mermaid")
			}
			code, out, stderr := run(t, paths, args...)
			wantElapsed := int32(0)
			if tc.agent {
				wantElapsed = tc.wantDetail
			}
			if elapsedCalls.Load() != wantElapsed {
				t.Fatalf("elapsed calls %d, want %d", elapsedCalls.Load(), wantElapsed)
			}
			if traceCalls.Load() != tc.wantDetail || outputCalls.Load() != tc.wantDetail {
				t.Fatalf("unexpected workflow or output calls: %d, %d (%s)", traceCalls.Load(), outputCalls.Load(), stderr)
			}
			if tc.name == "invalid job" {
				if code == 0 || !strings.Contains(stderr, "experimentJobId") {
					t.Fatalf("bad execution ID was accepted: %d %q %q", code, out, stderr)
				}
				return
			}
			if code != 0 || stderr != "" {
				t.Fatalf("command failed: %d %q %q", code, out, stderr)
			}
			if tc.mermaid {
				if !strings.HasPrefix(out, "```mermaid\nflowchart LR\n") || !strings.Contains(out, "mermaid-model") ||
					!strings.Contains(out, "<br/>#91;最新周期：20261210#93;<br/>#91;执行完成#93;") ||
					!strings.Contains(out, "归属未确认") || strings.Contains(out, "已生成持续训练执行链路") {
					t.Fatal(out)
				}
				return
			}
			if !tc.agent {
				if strings.TrimSpace(out) != "暂无执行记录" {
					t.Fatal(out)
				}
				return
			}
			var view continuousJobDetail
			if err := json.Unmarshal([]byte(out), &view); err != nil || view.ExperimentID != experimentID ||
				view.Nodes == nil || view.Edges == nil || view.Stages == nil || view.Outputs == nil || !strings.Contains(view.Fields["dependCycleType"], "T_MINUS_N=T-N") ||
				!strings.Contains(view.Fields["edgeType"], "primary=主") || !strings.Contains(view.Fields["edgeType"], "standby=备") ||
				view.Fields["taskStatus"] != statusFields {
				t.Fatal(out, err)
			}
			if tc.wantDetail == 0 {
				if !strings.Contains(out, `"execution":null`) {
					t.Fatal(out)
				}
			} else {
				var raw struct {
					Execution map[string]any `json:"execution"`
				}
				want := map[string]any{"status": "FAILED", "createTime": "2026-12-12T10:52:14.000Z", "statusTime": "2026-12-12T10:55:35.000Z", "beginTime": 1797245534000.0, "endTime": 1797245735123.0, "elapsedTime": 201123.0}
				if json.Unmarshal([]byte(out), &raw) != nil || !reflect.DeepEqual(raw.Execution, want) {
					t.Fatal(out)
				}
				for key := range want {
					if view.Fields["execution."+key] == "" {
						t.Error(key)
					}
				}
				if !strings.Contains(view.Fields["execution.status"], "FAILED=执行失败") || !strings.Contains(view.Fields["execution.elapsedTime"], "毫秒") {
					t.Fatal(view.Fields)
				}
			}
			var expected []json.RawMessage
			if err := json.Unmarshal([]byte(tc.outputs), &expected); err != nil || len(view.Outputs) != len(expected) ||
				(len(expected) > 0 && string(view.Outputs[0]["extra"]) != `{"kept":true}`) {
				t.Fatal(out, err)
			}
			if tc.wantDetail == 1 && (view.ExperimentJobID != jobID || view.ExperimentName != "demo" ||
				len(view.Nodes) != 1 || view.Nodes[0].Text("unknown") != "kept" || view.Nodes[0].Text("taskStatus") != "COMPLETED" ||
				view.Nodes[0].Text("period") != "20261210" || len(view.Edges) != 2 ||
				view.Edges[0].Text("targetPort") != "warm-left" || view.Edges[1].Text("targetPort") != "model-left" ||
				view.Edges[1].Text("edgeType") != "model" || len(view.Stages) != 1) {
				t.Fatal(out)
			}
		})
	}
}

func TestLatestContinuousJobByName(t *testing.T) {
	const name = "Train & demo"
	const firstID = "129defc9-4d32-42f6-9cf4-79fe96ceb767"
	const secondID = "30e89169-6102-4c91-965b-eae5d6a3f185"
	fuzzy := `{"experimentId":"fuzzy","experimentName":"train & demo"}`
	noID := `{"experimentName":"Train & demo"}`
	first := `{"experimentId":"` + firstID + `","experimentName":"Train & demo","experimentType":"batch","trafficType":"MAIN","cronIntervalStartFlag":true}`
	second := `{"experimentId":"` + secondID + `","experimentName":"Train & demo","experimentType":"streaming","trafficType":"EXPERIMENT","cronIntervalStartFlag":false}`
	filledPage := `[` + first + strings.Repeat(","+fuzzy, continuousTrainingMaxPageSize-1) + `]`
	for _, tc := range []struct {
		title            string
		pages            []string
		total, code      int
		agent            bool
		wantJob          int32
		wantOut, wantErr string
	}{
		{"unique on second page", []string{`[` + strings.TrimSuffix(strings.Repeat(fuzzy+",", continuousTrainingMaxPageSize), ",") + `]`, `[` + first + `]`}, 0, 0, true, 1, firstID, ""},
		{"empty", []string{`[]`}, 0, 1, false, 0, "", "未找到持续训练信息"},
		{"different case and missing ID", []string{`[` + fuzzy + "," + noID + `]`}, 2, 1, false, 0, "", "未找到持续训练信息"},
		{"multiple in table", []string{filledPage, `[` + first + "," + second + `]`}, 102, 1, false, 0, "链路关系", "找到多个同名的持续训练，请指定持续训练 ID"},
		{"multiple in JSON", []string{`[` + first + "," + second + `]`}, 2, 1, true, 0, `"returnedCount":2`, "找到多个同名的持续训练，请指定持续训练 ID"},
		{"duplicate page", []string{filledPage, filledPage}, 0, 1, true, 0, "", "分页结果不完整或重复"},
	} {
		t.Run(tc.title, func(t *testing.T) {
			t.Setenv("ML_AGENT", "")
			var listCalls, jobCalls, accessCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					checks := []string{"ml model-build ct exec detail latest", "ml model-build continuous job latest", "ml model-build ct list", "ml model-build continuous list"}
					assertAccess(t, w, r, checks[accessCalls.Add(1)-1])
				case continuousTrainingListPath:
					page := int(listCalls.Add(1))
					q := r.URL.Query()
					if page > len(tc.pages) || r.Method != http.MethodGet || q.Get("businessId") != "business-real" ||
						q.Get("experimentNameRef") != name || q.Get("pageIndex") != strconv.Itoa(page) ||
						q.Get("pageSize") != strconv.Itoa(continuousTrainingMaxPageSize) || accessCalls.Load() != 4 {
						t.Errorf("unexpected continuous list request: %s %s", r.Method, r.URL)
						http.NotFound(w, r)
						return
					}
					fmt.Fprintf(w, `{"result":{"code":0,"data":%s,"count":%d}}`, tc.pages[page-1], tc.total)
				case "/ai/backend/pipeline/job/list":
					jobCalls.Add(1)
					body := readRequest(t, r)
					data, _ := body["data"].(map[string]any)
					if data["experimentId"] != firstID {
						t.Errorf("incorrect experiment ID: %v", data)
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":[]}}`)
				default:
					t.Errorf("unexpected endpoint: %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			args := []string{"model-build", "ct", "exec", "detail", "latest", "--name", name}
			if tc.agent {
				args = append(args, "--agent")
			}
			code, out, stderr := run(t, paths, args...)
			if code != tc.code || !strings.Contains(out, tc.wantOut) || !strings.Contains(stderr, tc.wantErr) ||
				(tc.wantOut == "" && out != "") || listCalls.Load() != int32(len(tc.pages)) || jobCalls.Load() != tc.wantJob {
				t.Fatalf("code %d, stdout %q, stderr %q, list calls %d, job calls %d", code, out, stderr, listCalls.Load(), jobCalls.Load())
			}
			if strings.Contains(tc.title, "multiple") {
				for _, value := range []string{firstID, secondID, "批式", "流式"} {
					if !strings.Contains(out, value) {
						t.Fatalf("candidate output missing %q: %s", value, out)
					}
				}
			}
		})
	}
}

func TestLatestContinuousJobSelectorArguments(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	for _, tc := range []struct {
		title, wantError string
		args             []string
	}{
		{"missing selector", "必须且只能提供一个", nil},
		{"both selectors", "必须且只能提供一个", []string{"id", "--name", "demo"}},
		{"blank name", "--name 不能为空", []string{"--name", " "}},
		{"blank directory", "--output-dir 不能为空", []string{"id", "--output-dir", " "}},
	} {
		t.Run(tc.title, func(t *testing.T) {
			cmd := trainingExec.detail(Options{}, nil, true)
			if err := cmd.ParseFlags(tc.args); err != nil {
				t.Fatal(err)
			}
			err := cmd.Args(cmd, cmd.Flags().Args())
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("unexpected argument validation: %v", err)
			}
		})
	}
}

func TestLatestContinuousJobOutputDirWithAgent(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	paths := fixtureConfig(t, t.TempDir(), "https://platform.example.test", "", false, "wiserec", "")
	code, out, stderr := run(t, paths, "model-build", "ct", "exec", "detail", "latest", "id", "--output-dir", "reports", "--agent")
	if code != 2 || out != "" || !strings.Contains(stderr, "--output-dir 仅用于生成 HTML，不能与 --agent 同时使用") {
		t.Fatalf("unexpected agent option validation: %d, %q, %q", code, out, stderr)
	}
}

func TestLatestContinuousJobMermaidConflicts(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	paths := fixtureConfig(t, t.TempDir(), "https://platform.example.test", "", false, "wiserec", "")
	for _, other := range [][]string{{"--agent"}, {"--output-dir", "reports"}} {
		args := append([]string{"model-build", "ct", "exec", "detail", "latest", "id", "--mermaid"}, other...)
		code, out, stderr := run(t, paths, args...)
		if code != 2 || out != "" || !strings.Contains(stderr, "--mermaid 不能与 --agent 或 --output-dir 同时使用") {
			t.Fatalf("unexpected Mermaid option validation: %d, %q, %q", code, out, stderr)
		}
	}
}
