package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"unicode"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestContinuousLogRouting(t *testing.T) {
	for _, field := range []string{"category", "nodeCategory"} {
		for _, kind := range strings.Fields("train_fi train_fi_sync_hdfs train_fi_data_monitor train_spark streaming_feature feature_generate feature_evaluation feature_improve work_flow feature-push data-preproc generate_samples sample-monitor online_storage") {
			node := platform.Record{field: json.RawMessage(fmt.Sprintf("%q", kind)), "nodeType": json.RawMessage(`"data_sync"`)}
			if msg := continuousLogUnsupported(node); msg != "" {
				t.Errorf("%s %s: %s", field, kind, msg)
			}
		}
	}
	for _, tc := range []struct{ a, b, want string }{
		{"common", "experiment_task", ""}, {"experiment_task", "feature_assembly", ""},
		{"feature_assembly", "data_sync", "暂未支持查询DPP日志"},
		{"feature_replenish", "", "暂未支持查询DPP日志"},
		{"label_assembly", "feature_data", "暂未支持查询DPP日志"},
		{"sample_offline", "", "暂未支持查询DPP日志"}, {"sample_realtime", "", "暂未支持查询DPP日志"},
		{"feature_data", "data_sync", "暂未支持查询数据同步任务日志"},
		{"feature_data", "common", "暂未支持查询DataOps任务日志"}, {"", "", "不支持查询任务日志"},
	} {
		for _, pair := range [][2]string{{tc.a, tc.b}, {tc.b, tc.a}} {
			node := platform.Record{"nodeType": json.RawMessage(fmt.Sprintf("%q", pair[0])), "taskType": json.RawMessage(fmt.Sprintf("%q", pair[1]))}
			if msg := continuousLogUnsupported(node); msg != tc.want {
				t.Errorf("%v: %q", pair, msg)
			}
		}
	}
}

func TestContinuousLogShow(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	for _, tc := range []struct {
		name, id, flags, want string
		calls                 int
		fail                  bool
	}{
		{"trial", "worker", "--agent", "log text", 4, false},
		{"default", "worker", "", "日志元数据信息", 4, false},
		{"agent", "worker", "--agent --page 2 --page-size 1000", `"searchStartLine":1001`, 4, false},
		{"json", "worker", "-o json", "log text", 4, false},
		{"empty", "", "", "[警告] 无日志", 0, false}, {"null", "null", "--agent", "无日志", 0, false},
		{"unsupported", "sync", "", "[警告] 暂未支持查询数据同步任务日志", 1, false},
		{"warning-json", "sync", "-o json", "暂未支持查询数据同步任务日志", 1, false},
		{"warning-agent", "sync", "--agent", `"supported":false`, 1, false},
		{"missing", "node", "", "未找到", 1, true}, {"duplicate", "dup", "", "多个节点", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := "model-build ct exec"
			if tc.name == "trial" {
				path = "model-build exp trial exec"
			}
			var calls, access atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if r.URL.Path == "/cli-permission/api/v1/access/check" {
					checks := []string{"ml " + path + " logs show", "ml " + path + " detail", "ml train history logs show"}
					i := int(access.Add(1)) - 1
					if i >= len(checks) {
						t.Error("unexpected permission check")
						http.NotFound(w, r)
						return
					}
					assertAccess(t, w, r, checks[i])
					return
				}
				calls.Add(1)
				if r.URL.Path == continuousTrainingListPath+"/job/exec-id" {
					if r.Method != "GET" || r.URL.Query().Get("businessId") != "business-real" {
						t.Error(r.URL)
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":{"nodes":[{"id":"worker","jobId":null},{"id":"node","jobId":"worker","category":"other","nodeCategory":"train_fi","taskType":"data_sync"},{"jobId":"sync","nodeType":"data_sync"},{"jobId":"dup"},{"jobId":"dup"}]}}}`)
					return
				}
				body := readRequest(t, r)
				if r.URL.Path != trainLogPrefix+"queryModelTaskDetail" {
					body, _ = body["data"].(map[string]any)
				}
				if r.Method != "POST" || body["jobId"] != "worker" {
					t.Error(r.URL, body)
				}
				switch r.URL.Path {
				case trainLogPrefix + "queryModelTaskDetail":
					fmt.Fprint(w, `{"result":{"code":0}}`)
				case trainLogPrefix + "job/logs/totalLineNum":
					fmt.Fprint(w, `{"result":{"code":0,"data":[{"totalLineNum":7543,"fileSize":1349810}]}}`)
				case advancedLogSearchPath:
					start, end := 5001., 7543.
					if tc.name == "agent" {
						start, end = 1001, 2000
					}
					if body["searchStartLine"] != start || body["searchEndLine"] != end {
						t.Error(body)
					}
					fmt.Fprint(w, `{"result":{"code":0,"logs":[{"log":"log text"}]}}`)
				default:
					t.Error(r.URL)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			args := append(strings.Fields(path+" logs show exec-id"), tc.id)
			code, out, stderr := run(t, paths, append(args, strings.Fields(tc.flags)...)...)
			if (code != 0) != tc.fail || int(calls.Load()) != tc.calls || !strings.Contains(out+stderr, tc.want) {
				t.Fatal(code, calls.Load(), out, stderr)
			}
			if tc.flags != "" && !json.Valid([]byte(out)) {
				t.Error(out)
			}
		})
	}
}

func TestContinuousLogTreeAndFlags(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	paths := fixtureConfig(t, t.TempDir(), "https://test.example", "https://permissions.example", false, "wiserec", "")
	code, out, stderr := run(t, paths, "tree", "-l", "0")
	if code != 0 || !strings.Contains(out, "查看持续训练执行链路节点日志") {
		t.Fatal(code, stderr)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		chars := []rune(strings.TrimSpace(line))
		if len(chars) > 0 && unicode.IsPunct(chars[len(chars)-1]) {
			t.Error(line)
		}
	}
	for _, args := range []string{"exec", ".. job", "exec job --page 0", "exec job --page-size 5001", "exec job --agent -o json"} {
		if code, _, stderr := run(t, paths, strings.Fields("model-build ct exec logs show "+args)...); code != 2 {
			t.Error(args, code, stderr)
		}
	}
}
