package command

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func TestHistoryLogPage(t *testing.T) {
	for _, tc := range []struct{ total, page, size, wantPage, start, end int64 }{
		{0, 0, 5000, 0, 0, 0}, {1, 0, 5000, 1, 1, 1}, {4999, 0, 5000, 1, 1, 4999}, {5000, 0, 5000, 1, 1, 5000},
		{5001, 0, 5000, 2, 5001, 5001}, {7543, 0, 5000, 2, 5001, 7543}, {7543, 1, 5000, 1, 1, 5000},
		{10000, 0, 5000, 2, 5001, 10000}, {10001, 0, 5000, 3, 10001, 10001}, {7543, 0, 1000, 8, 7001, 7543},
		{math.MaxInt64, 0, 5000, 1844674407370956, 9223372036854775001, math.MaxInt64},
	} {
		p, err := historyLogPage("job", tc.total, tc.page, tc.size)
		if err != nil || p.PageIndex != tc.wantPage || p.Start != tc.start || p.End != tc.end {
			t.Errorf("%+v: %+v %v", tc, p, err)
		}
	}
}

func TestHistoryLogShow(t *testing.T) {
	const valid = `{"result":{"code":0,"des":"query job instance detail success.","extra":true}}`
	const summary = `{"version":"1.0","result":{"code":0,"data":[{"totalLineNum":7543,"fileSize":1349810,"podName":"first","shouldLoginPod":false},{"totalLineNum":88888,"fileSize":234,"podName":"other"}]}}`
	const logs = `{"extra":"kept","result":{"code":0,"logs":[{"log":"  abc\tline\r\n\n\\tend","extra":1},{"log":"second"}]}}`
	const zero = `{"result":{"code":0,"data":[{"totalLineNum":0,"fileSize":0}]}}`
	const fail = `{"result":{"code":712,"des":"作业不可用"}}`
	const header = `1. 日志元数据信息
┏━━━━━━━━━━━━━━━━━━┳━━━━━━━━━━━━━━┓
┃ 字段             ┃ 值           ┃
┡━━━━━━━━━━━━━━━━━━╇━━━━━━━━━━━━━━┩
│ 日志总行数       │ %-12s │
│ 当前日志文件大小 │ %-12s │
│ 页码             │ %d（共 %d 页） │
│ 查询起始行       │ %-12s │
│ 查询结束行       │ %-12s │
└──────────────────┴──────────────┘

2. 日志内容：
`
	last := fmt.Sprintf(header, "7543", "1.29M", 2, 2, "5001", "7543")
	first := fmt.Sprintf(header, "7543", "1.29M", 1, 8, "1", "1000")
	empty := fmt.Sprintf(header, "0", "0B", 0, 0, "-", "-")
	for _, tc := range []struct {
		name, args, detail, stats, search string
		start, end, calls, code           int
		want                              string
	}{
		{"last", "", valid, summary, logs, 5001, 7543, 3, 0, last + "  abc\tline\r\n\n\\tend"},
		{"first", "--page 1 --page-size 1000 -o text", valid, summary, logs, 1, 1000, 3, 0, first + "  abc\tline\r\n\n\\tend"},
		{"raw", "--page 2 --page-size 1000 -o json", valid, summary, logs, 1001, 2000, 3, 0, ""},
		{"agent", "--page-size 1000 --agent", valid, summary, logs, 7001, 7543, 3, 0, ""},
		{"empty", "", valid, zero, "", 0, 0, 2, 0, empty + "暂无日志\n"},
		{"no pods", "--agent", valid, `{"result":{"code":0,"data":[]}}`, "", 0, 0, 2, 0, ""},
		{"empty logs", "", valid, summary, `{"result":{"code":0,"logs":[]}}`, 5001, 7543, 3, 0, last + "暂无日志\n"},
		{"detail denied", "", fail, "", "", 0, 0, 1, 1, "code：712\ndes：作业不可用"},
		{"missing code", "", `{"result":{}}`, "", "", 0, 0, 1, 1, "result.code"},
		{"bad stats", "", valid, fail, "", 0, 0, 2, 1, "查询训练日志总行数"},
		{"missing size", "", valid, `{"result":{"code":0,"data":[{"totalLineNum":1}]}}`, "", 0, 0, 2, 1, "文件大小无效"},
		{"page range", "--page 3", valid, summary, "", 0, 0, 2, 2, "最多 2 页"},
		{"bad search", "", valid, summary, fail, 5001, 7543, 3, 1, "查询训练任务日志"},
		{"missing log", "", valid, summary, `{"result":{"code":0,"logs":[{}]}}`, 5001, 7543, 3, 1, "logs[0].log"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ML_AGENT", "")
			t.Setenv("COLUMNS", "80")
			var calls atomic.Int32
			var firstUUID string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if r.URL.Path == "/cli-permission/api/v1/access/check" {
					assertAccess(t, w, r, "ml train history logs show")
					return
				}
				step := int(calls.Add(1))
				if step > tc.calls || r.Method != "POST" || r.URL.RawQuery != "" {
					t.Errorf("unexpected request %d %s", step, r.URL)
					http.NotFound(w, r)
					return
				}
				route := []string{"queryModelTaskDetail", "job/logs/totalLineNum", "advancedLogSearch"}[step-1]
				if r.URL.Path != "/ai/backend/mtp/traintask/"+route {
					t.Errorf("step %d: %s", step, r.URL)
				}
				body := readRequest(t, r)
				want := map[string]any{"jobId": "job"}
				if step > 1 {
					meta, _ := body["meta"].(map[string]any)
					uuid, _ := meta["uuid"].(string)
					if len(uuid) != 36 || uuid == firstUUID {
						t.Errorf("invalid or reused UUID: %s", uuid)
					}
					firstUUID = uuid
					want["businessId"], want["isTrace"] = "business-real", "false"
					if step == 3 {
						want["regex"], want["caseSensitive"] = false, false
						want["searchStartLine"], want["searchEndLine"] = float64(tc.start), float64(tc.end)
					}
					want = map[string]any{"version": "1.0", "meta": map[string]any{"uuid": uuid}, "data": want}
				}
				if !reflect.DeepEqual(body, want) {
					t.Errorf("step %d: got %v, want %v", step, body, want)
				}
				fmt.Fprint(w, []string{tc.detail, tc.stats, tc.search}[step-1])
			}))
			defer server.Close()
			manager := "wiserec"
			if tc.name == "first" {
				manager = "mlops"
			}
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, manager, "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, append(strings.Fields("train history logs show job"), strings.Fields(tc.args)...)...)
			if int(calls.Load()) != tc.calls || code != tc.code {
				t.Fatalf("calls %d, code %d, out %q stderr %q", calls.Load(), code, out, stderr)
			}
			if code != 0 {
				if out != "" || !strings.Contains(stderr, tc.want) {
					t.Fatal(out, stderr)
				}
				return
			}
			if stderr != "" {
				t.Fatal(stderr)
			}
			if tc.want != "" {
				if out != tc.want {
					t.Fatalf("got %q, want %q", out, tc.want)
				}
				return
			}
			var obj map[string]any
			if json.Unmarshal([]byte(out), &obj) != nil || obj["jobId"] != "job" || obj["searchStartLine"] != float64(tc.start) || obj["searchEndLine"] != float64(tc.end) {
				t.Fatal(out)
			}
			switch tc.name {
			case "raw":
				for key, raw := range map[string]string{"summary": summary, "search": logs} {
					var want any
					if json.Unmarshal([]byte(raw), &want) != nil || !reflect.DeepEqual(obj[key], want) {
						t.Fatal(out)
					}
				}
			case "agent":
				if obj["pageIndex"] != float64(8) || obj["totalPages"] != float64(8) || obj["fileSize"] != float64(1349810) || obj["totalLineNum"] != float64(7543) || obj["fields"] == nil || len(obj["logs"].([]any)) != 2 || strings.Contains(out, "other") {
					t.Fatal(out)
				}
			case "no pods":
				if !reflect.DeepEqual(obj["logs"], []any{}) || obj["totalPages"] != float64(0) {
					t.Fatal(out)
				}
			}
		})
	}
}

func TestHistoryLogShowInvalidArgs(t *testing.T) {
	for _, args := range []string{"", "job --page 0", "job --page-size 0", "job --page-size 5001", "job --agent -o json", "job extra"} {
		code, _, stderr := run(t, localstate.Paths{}, strings.Fields("train history logs show "+args)...)
		if code != 2 {
			t.Errorf("%q: exit %d: %s", args, code, stderr)
		}
	}
}
