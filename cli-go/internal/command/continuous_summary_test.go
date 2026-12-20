package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestContinuousSummaryTimes(t *testing.T) {
	for ms, want := range map[int64]string{-1: "-", 0: "0秒", 999: "0秒", 8000: "8秒", 60000: "1分 0秒", 201999: "3分 21秒", 3600000: "1小时 0分 0秒", 3723000: "1小时 2分 3秒", 90061000: "1天 1小时 1分 1秒"} {
		if got := continuousElapsedText(ms); got != want {
			t.Errorf("%d: %s", ms, got)
		}
	}
	for raw, want := range map[string]string{
		`"2026-12-15T01:46:53.000Z"`:      "2026-12-15 09:46:53",
		`"2026-12-15T03:55:13.000+02:00"`: "2026-12-15 09:55:13",
		"1797245734000":                   "2026-12-14 18:55:34", "null": "-", `""`: "-", `"bad"`: "-", "0": "-",
	} {
		if got := summaryDate(summaryMillis(json.RawMessage(raw))); got != want {
			t.Errorf("%s: %s", raw, got)
		}
	}
}

func TestContinuousHTMLSummary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses the system browser directly")
	}
	t.Setenv("ML_AGENT", "")
	// Intercept the OS opener so the test only writes to its temporary directory.
	bin := t.TempDir()
	for _, name := range []string{"open", "xdg-open"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	const start = "2026-12-14 18:52:14"
	const end = "2026-12-14 18:55:35"
	const ok = `{"result":{"code":0,"data":{"task":[{"beginTime":1797245620000,"statusTime":1797245690000},{"statusTime":1797245735000},{"beginTime":1797245534000},{"beginTime":1797245600000,"statusTime":1797245681000}],"modelRelease":[]}}}`
	for _, tc := range []struct {
		name, body, begin, finish, elapsed string
		status                             int
	}{
		{"specific", ok, start, end, "3分 21秒", 200},
		{"latest", ok, start, end, "3分 21秒", 200},
		{"sparse", `{"result":{"code":0,"data":{"task":[{"beginTime":null,"statusTime":"invalid"},{"beginTime":1797245534000},{"statusTime":1797245735000},{"beginTime":0},{}]}}}`, start, end, "3分 21秒", 200},
		{"one", `{"result":{"code":0,"data":{"task":[{"beginTime":1797245534000,"statusTime":1797245534000}]}}}`, start, start, "0秒", 200},
		{"reversed", `{"result":{"code":0,"data":{"task":[{"beginTime":1797245734000},{"statusTime":1797245681000}]}}}`, "2026-12-14 18:55:34", "2026-12-14 18:54:41", "-", 200},
		{"running", `{"result":{"code":0,"data":{"task":[{"beginTime":1797245534000},{"statusTime":null}]}}}`, start, "-", "-", 200},
		{"no start", `{"result":{"code":0,"data":{"task":[{},{"statusTime":1797245735000}]}}}`, "-", end, "-", 200},
		{"empty", `{"result":{"code":0,"data":{"task":[]}}}`, "-", "-", "-", 200},
		{"bad response", "invalid", "-", "-", "-", 200},
		{"business error", strings.Replace(ok, `"code":0`, `"code":1`, 1), "-", "-", "-", 200},
		{"missing", ok, "-", "-", "-", 404},
		{"server error", ok, "-", "-", "-", 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			latest := tc.name == "latest"
			var calls, access atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					path := "ml model-build ct exec detail"
					if latest {
						path += " latest"
						if access.Add(1) > 1 {
							t.Error("unexpected additional permission check")
						}
					}
					assertAccess(t, w, r, path)
				case "/ai/backend/pipeline/job/list":
					if !latest {
						t.Error("unexpected list query")
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":[{"experimentJobId":"exec-id"}]}}`)
				case continuousTrainingListPath + "/job/exec-id":
					fmt.Fprint(w, `{"result":{"code":0,"data":{"experimentId":"exp-id","experimentName":"示例持续训练","status":"COMPLETED","createTime":"2026-12-15T01:46:53.000Z","statusTime":"2026-12-15T01:55:13.000Z","nodes":[]}}}`)
				case continuousOutputPath:
					fmt.Fprint(w, `{"result":{"code":0,"data":[]}}`)
				case "/ai/backend/experiment/taskElapsedTime":
					calls.Add(1)
					body := readRequest(t, r)
					meta, _ := body["meta"].(map[string]any)
					uuid, _ := meta["uuid"].(string)
					want := map[string]any{"businessId": "business-real", "experimentId": "exp-id", "experimentJobId": "exec-id"}
					if r.Method != "POST" || r.URL.RawQuery != "" || body["version"] != "1.0" || len(uuid) != 36 || !reflect.DeepEqual(body["data"], want) {
						t.Error(r.Method, r.URL, body)
					}
					w.WriteHeader(tc.status)
					fmt.Fprint(w, tc.body)
				default:
					t.Error(r.URL)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			dir := t.TempDir()
			args := strings.Fields("model-build ct exec detail")
			if latest {
				args = append(args, "latest", "exp-id")
			} else {
				args = append(args, "exec-id")
			}
			code, out, stderr := run(t, paths, append(args, "--output-dir", dir)...)
			if code != 0 || stderr != "" || calls.Load() != 1 {
				t.Fatal(code, out, stderr, calls.Load())
			}
			files, err := filepath.Glob(filepath.Join(dir, "*.html"))
			if err != nil || len(files) != 1 {
				t.Fatal(files, err)
			}
			raw, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			html := string(raw)
			for _, part := range []string{`class="run-status green">执行完成`, "流水线创建时间</dt><dd>2026-12-15 09:46:53", "流水线结束时间</dt><dd>2026-12-15 09:55:13", "执行开始时间</dt><dd>" + tc.begin, "执行结束时间</dt><dd>" + tc.finish, "执行耗时</dt><dd><strong>" + tc.elapsed, "暂无执行链路"} {
				if !strings.Contains(html, part) {
					t.Errorf("missing %s", part)
				}
			}
		})
	}
}

func TestContinuousNodeElapsed(t *testing.T) {
	graph := json.RawMessage(`{"nodes":[
 {"id":"sample","nodeJobId":"run-2","jobId":"run-1","parentGroupId":"stage-sample-generation","taskName":"样本生成","processType":"batch","period":"20261214-000000","taskStatus":"COMPLETED"},
 {"id":"train","nodeJobId":"run-1","parentGroupId":"stage-model-training","taskName":"模型训练","processType":"batch","period":"20261214-000000","taskStatus":"COMPLETED"},
 {"id":"zero","nodeJobId":"zero-duration","parentGroupId":"stage-model-training"},
 {"id":"missing","jobId":"run-1","parentGroupId":"stage-model-training"},
 {"id":"incomplete","nodeJobId":"partial","parentGroupId":"stage-model-training"},
 {"id":"negative","nodeJobId":"invalid","parentGroupId":"stage-model-training"}
 ],"edges":[{"source":"sample","sourcePort":"right","target":"train","targetPort":"left"}]}`)
	diagram, err := buildContinuousJobDiagram(continuousJobDetail{ExperimentName: "推荐模型持续训练", ExperimentJobID: "exec-demo"}, graph)
	if err != nil {
		t.Fatal(err)
	}
	var tasks []platform.Record
	err = json.Unmarshal([]byte(`[
 {"experimentTaskJobId":"run-1","beginTime":1797245534000,"statusTime":1797245681000},
 {"experimentTaskJobId":"run-2","beginTime":1797245534000,"statusTime":1797245588000},
 {"experimentTaskJobId":"zero-duration","beginTime":1797245534000,"statusTime":1797245534000},
 {"experimentTaskJobId":"partial","beginTime":1797245534000},
 {"experimentTaskJobId":"partial","statusTime":1797245735000},
 {"experimentTaskJobId":"invalid","beginTime":1797245588000,"statusTime":1797245534000},
 {"experimentTaskJobId":"","beginTime":1797245534000,"statusTime":1797245594000}
 ]`), &tasks)
	if err != nil {
		t.Fatal(err)
	}
	e := continuousExecution{Status: "COMPLETED"}
	e.setTaskTimes(tasks)
	e.applyToDiagram(&diagram)
	got := map[string]string{}
	for _, node := range diagram.Nodes {
		got[node.ID] = node.Elapsed
	}
	want := map[string]string{"sample": "54秒", "train": "2分27秒", "zero": "0秒", "missing": "", "incomplete": "", "negative": ""}
	if !reflect.DeepEqual(got, want) || diagram.Summary.Elapsed != "3分 21秒" {
		t.Fatal(got, diagram.Summary)
	}
}
