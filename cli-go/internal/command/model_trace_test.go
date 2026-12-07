package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestModelTrace(t *testing.T) {
	const modelList = "/ai/backend/mep/models/queryList"
	const modelDetail = "/ai/backend/mep/models/queryDetail"
	const source = "/ai/backend/mtp/offlinemodel/version/queryDetail"
	const linked = "/ai/backend/mtp/traintask/queryModelTaskDetail"
	const taskDetail = "/ai/backend/modelDev/modelTrain/detailNew"
	const dependencies = "/ai/backend/mtp/dependence/list"
	fullPath := []string{modelList, modelList, modelDetail, source, linked, taskDetail, dependencies, dependencies}
	for _, tc := range []struct {
		name, manager, output, version, wantError string
		firstPage, sourceResponse, linkedResponse string
		denyCommand                               string
		noMatch                                   bool
		wantCalls                                 []string
	}{
		{name: "default version and empty dependencies", manager: "wiserec", output: "json", wantCalls: fullPath},
		{name: "explicit version", manager: "mlops", output: "agent", version: "2.1.0", wantCalls: fullPath},
		{name: "table with empty dependencies", manager: "wiserec", output: "table", wantCalls: fullPath},
		{name: "both candidate IDs across pages", manager: "wiserec", output: "json", firstPage: `{"modelId":"model-a","name":"chosen","version":"1.0.0"}`, wantError: "候选 modelId：model-a、model-b", wantCalls: fullPath[:2]},
		{name: "no exact match", manager: "wiserec", output: "json", noMatch: true, wantError: "当前业务下未找到", wantCalls: fullPath[:2]},
		{name: "empty origin response", manager: "wiserec", output: "json", sourceResponse: `{"result":{"code":0,"des":"success","jobId":null}}`, wantError: "模型来源为空，无法继续溯源", wantCalls: fullPath[:4]},
		{name: "null origin response", manager: "wiserec", output: "json", sourceResponse: `{"result":null}`, wantError: "模型来源为空，无法继续溯源", wantCalls: fullPath[:4]},
		{name: "missing job ID", manager: "wiserec", output: "json", sourceResponse: `{"result":{"code":0,"modelName":"chosen"}}`, wantError: "result.jobId", wantCalls: fullPath[:4]},
		{name: "missing task ID", manager: "wiserec", output: "json", linkedResponse: `{"result":{"code":0,"jobHistoryDetail":{"taskName":"training-task"}}}`, wantError: "result.jobHistoryDetail.taskId", wantCalls: fullPath[:5]},
		{name: "training detail forbidden", manager: "wiserec", output: "json", denyCommand: "ml train detail", wantError: "查询训练任务详情失败：服务端拒绝命令", wantCalls: fullPath[:5]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("COLUMNS", "160")
			var calls, admission []string
			var mu sync.Mutex
			version := tc.version
			if version == "" {
				version = "1.0.0"
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				assertBusinessHeader(t, r)
				if r.URL.Path == "/cli-permission/api/v1/access/check" {
					body := readRequest(t, r)
					admission = append(admission, fmt.Sprint(body["command"]))
					if body["command"] == tc.denyCommand {
						fmt.Fprint(w, `{"allowed":false,"username":"preview-user","environment":"preview","reason":"COMMAND_DISABLED"}`)
						return
					}
					fmt.Fprint(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
					return
				}
				calls = append(calls, r.URL.Path)
				body := readRequest(t, r)
				switch r.URL.Path {
				case modelList:
					if body["modelName"] != "chosen" || body["pageSize"] != float64(10) || body["businessId"] != "business-real" || body["modelUsage"] != "cloud" {
						t.Errorf("unexpected model list request: %v", body)
					}
					switch body["pageIndex"] {
					case float64(1):
						item := tc.firstPage
						if item == "" {
							item = fmt.Sprintf(`{"modelId":"similar-model","name":"chosen-shadow","version":%q}`, version)
						}
						fmt.Fprintf(w, `{"result":{"code":0,"count":2,"models":[%s]}}`, item)
					case float64(2):
						itemVersion := version
						if tc.noMatch {
							itemVersion = "0.0.1"
						}
						fmt.Fprintf(w, `{"result":{"code":0,"count":2,"models":[{"modelId":"model-b","name":"chosen","version":%q}]}}`, itemVersion)
					default:
						t.Errorf("unexpected model list page: %v", body)
					}
				case modelDetail:
					if body["modelId"] != "model-b" {
						t.Errorf("unexpected model detail request: %v", body)
					}
					fmt.Fprint(w, `{"result":{"code":0,"sourceId":"source-version"}}`)
				case source:
					if body["versionId"] != "source-version" {
						t.Errorf("unexpected source request: %v", body)
					}
					reply := tc.sourceResponse
					if reply == "" {
						reply = `{"result":{"code":0,"jobId":"job-a","modelName":"chosen","extra":"retained"}}`
					}
					fmt.Fprint(w, reply)
				case linked:
					if body["jobId"] != "job-a" {
						t.Errorf("unexpected linked task request: %v", body)
					}
					reply := tc.linkedResponse
					if reply == "" {
						reply = `{"result":{"code":0,"jobHistoryDetail":{"taskId":"task-a","taskName":"training-task"}}}`
					}
					fmt.Fprint(w, reply)
				case taskDetail:
					data, _ := body["data"].(map[string]any)
					if data["id"] != "task-a" || data["businessId"] != "business-real" {
						t.Errorf("unexpected training detail request: %v", body)
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":{"taskId":"task-a","name":"training-current","taskInfo":{}}}}`)
				case dependencies:
					if body["taskId"] != "task-a" || body["upper"] != (len(calls) == 7) || body["pageSize"] != float64(1000) {
						t.Errorf("unexpected dependency request: %v", body)
					}
					if tc.output == "agent" {
						fmt.Fprint(w, `{"result":{"code":0,"totalCount":2,"dependencies":[{"taskId":"task-a","depTaskId":"parent-a","depPeriodType":0},{"taskId":"child-a","depTaskId":"task-a","taskClass":1,"depPeriodType":0}]}}`)
						return
					}
					fmt.Fprint(w, `{"result":{"code":0,"totalCount":0,"dependencies":null}}`)
				default:
					t.Errorf("unexpected endpoint: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, tc.manager, "")
			saveState(t, paths, server.URL)
			args := []string{"model", "trace", "chosen"}
			if tc.version != "" {
				args = append(args, tc.version)
			}
			if tc.output == "agent" {
				args = append(args, "--agent")
			} else {
				args = append(args, "-o", tc.output)
			}
			code, out, stderr := run(t, paths, args...)
			mu.Lock()
			defer mu.Unlock()
			if !reflect.DeepEqual(calls, tc.wantCalls) {
				t.Fatalf("requests = %v, want %v (stderr: %s)", calls, tc.wantCalls, stderr)
			}
			if tc.wantError != "" {
				if code == 0 || out != "" || !strings.Contains(stderr, tc.wantError) {
					t.Fatalf("expected %q: %d %q %q", tc.wantError, code, out, stderr)
				}
				return
			}
			if code != 0 || stderr != "" {
				t.Fatalf("trace failed: %d %q %q", code, out, stderr)
			}
			wantAdmission := []string{"ml model trace", "ml model list", "ml model source", "ml train detail", "ml train dependency up", "ml train dependency down"}
			if !reflect.DeepEqual(admission, wantAdmission) {
				t.Fatalf("unexpected authorization checks: %v", admission)
			}
			if tc.output == "table" {
				if !strings.Contains(out, "3. 上游依赖\n暂无上游依赖") || !strings.Contains(out, "4. 下游任务\n暂无下游任务") {
					t.Fatalf("unexpected trace table: %q", out)
				}
				assertDetailHeadings(t, out, []string{
					"1. 模型溯源", "   1.1 输出版本基本信息", "   1.2 任务基本信息", "2. 训练任务详情",
					"   2.1 基本信息", "   2.2 数据集", "   2.3 输出引用", "   2.4 组合配置引用",
					"   2.5 特征集引用", "   2.6 参数", "   2.7 自定义参数", "3. 上游依赖", "4. 下游任务",
				})
				code, tree, stderr := run(t, paths, "tree", "--all")
				if code != 0 || stderr != "" || !strings.Contains(tree, "trace  按模型名称和版本汇总来源、训练详情及任务上下游依赖\n") ||
					!strings.Contains(tree, "source  按模型 ID 查询输出版本及关联训练任务\n") {
					t.Fatalf("unexpected model command descriptions: %d %q %q", code, tree, stderr)
				}
				return
			}
			var trace modelTraceResult
			if err := json.Unmarshal([]byte(out), &trace); err != nil || trace.Model.Version != version ||
				trace.Source.JobHistoryDetail.Text("taskId") != "task-a" || trace.Task.Text("name") != "training-current" ||
				trace.Downstream.Items == nil || trace.Upstream.Items == nil {
				t.Fatalf("unexpected trace JSON: %v %q", err, out)
			}
			if tc.output == "agent" && (trace.Upstream.ReturnedCount != 1 || trace.Downstream.ReturnedCount != 1 ||
				len(trace.Upstream.Items) != 1 || trace.Upstream.Items[0].Text("depTaskId") != "parent-a" ||
				len(trace.Downstream.Items) != 1 || trace.Downstream.Items[0].Text("depTaskId") != "child-a" ||
				!strings.Contains(out, "0=普通依赖")) {
				t.Fatalf("unexpected dependency agent output: %q", out)
			}
			if tc.output == "json" && (trace.Upstream.ReturnedCount != 0 || trace.Downstream.ReturnedCount != 0 ||
				trace.Downstream.Total != 0 || trace.Source.OutputVersion.Text("extra") != "retained") {
				t.Fatalf("unexpected raw source or empty dependencies: %q", out)
			}
		})
	}
}
