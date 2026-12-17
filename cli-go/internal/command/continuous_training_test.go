package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestContinuousTrainingList(t *testing.T) {
	const id = "12a7b5f9-2352-4a7f-a4a5-efa44fc520be"
	const row = `{"experimentId":"` + id + `","experimentName":"train-demo","experimentType":"batch","trafficType":"EXPERIMENT","creator":"owner","updater":"editor","createTime":"2026-12-04T09:49:37.000Z","updateTime":"2026-12-04T09:49:44.000Z","cronIntervalStartFlag":true,"description":"","experimentRelation":{"id":"related"},"extra":"retained"}`
	const streaming = `{"experimentName":"stream","experimentType":"streaming","trafficType":"MAIN","cronIntervalStartFlag":false}`
	const missingTraffic = `{"experimentName":"no-traffic","trafficType":null}`
	defaultQuery := func() url.Values {
		return url.Values{
			"businessId": {"business-real"}, "pageIndex": {"1"}, "pageSize": {"10"},
			"experimentNameRef": {""}, "experimentType": {""}, "creator": {""}, "updater": {""},
			"projectId": {""}, "aimodule": {""},
		}
	}
	filtered := defaultQuery()
	filtered.Set("pageIndex", "2")
	filtered.Set("pageSize", "100")
	filtered.Set("experimentNameRef", "train & demo")
	filtered.Set("experimentType", "streaming")
	filtered.Set("creator", "owner")
	filtered.Set("updater", "editor")
	for _, tc := range []struct {
		name  string
		args  []string
		query url.Values
		body  string
		code  int
	}{
		{"table without total", nil, defaultQuery(), `"count":0,"total":3,"data":[` + row + "," + streaming + "," + missingTraffic + "]", 0},
		{"filtered agent", []string{"--name", "train & demo", "--type", "streaming", "--creator", "owner", "--updater", "editor", "--page", "2", "--page-size", "100", "--agent"}, filtered, `"count":103,"total":1,"data":[` + streaming + "]", 0},
		{"agent without total", []string{"--agent"}, defaultQuery(), `"count":0,"total":1,"data":[` + row + "]", 0},
		{"raw", []string{"-o", "json"}, defaultQuery(), `"total":0,"data":[` + row + "]", 0},
		{"empty table", nil, defaultQuery(), `"count":0,"total":99,"data":[]`, 0},
		{"empty agent", []string{"--agent"}, defaultQuery(), `"count":0,"total":99,"data":[]`, 0},
		{"invalid type", []string{"--type", "stream"}, nil, "", 2},
		{"invalid page", []string{"--page", "0"}, nil, "", 2},
		{"invalid size", []string{"--page-size", "101"}, nil, "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ML_AGENT", "")
			t.Setenv("COLUMNS", "220")
			var listCalls, accessCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					if accessCalls.Add(1) == 1 {
						assertAccess(t, w, r, "ml model-build ct list")
					} else {
						assertAccess(t, w, r, "ml model-build continuous list")
					}
				case continuousTrainingListPath:
					listCalls.Add(1)
					if r.Method != http.MethodGet || !reflect.DeepEqual(r.URL.Query(), tc.query) {
						t.Errorf("unexpected list request: %s %s", r.Method, r.URL)
					}
					fmt.Fprintf(w, `{"version":"1.0","meta":{},"result":{"code":0,"des":"ok",%s}}`, tc.body)
				default:
					t.Errorf("unexpected route %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, append([]string{"model-build", "ct", "list"}, tc.args...)...)
			if code != tc.code || (listCalls.Load() == 1) != (tc.query != nil) {
				t.Fatalf("exit %d, calls %d, stdout %q, stderr %q", code, listCalls.Load(), out, stderr)
			}
			if code != 0 {
				return
			}
			if stderr != "" {
				t.Fatal(stderr)
			}
			switch tc.name {
			case "table without total":
				for _, want := range []string{id, "┃ 持续训练ID（experimentId）", "持续训练名称", "批式", "流式", "调度启动", "调度停止", "实验流量", "主流量", "no-traffic", "2026-12-04 17:49:37", "2026-12-04 17:49:44", "related", "本页 3 条"} {
					if !strings.Contains(out, want) {
						t.Errorf("table missing %q:\n%s", want, out)
					}
				}
				for _, line := range strings.Split(out, "\n") {
					if strings.Contains(line, "no-traffic") {
						cells := strings.Split(line, "│")
						if len(cells) < 5 || strings.TrimSpace(cells[4]) != "-" {
							t.Fatalf("empty traffic type should render as a dash: %s", line)
						}
					}
				}
			case "raw":
				if !json.Valid([]byte(out)) || !strings.Contains(out, `"extra": "retained"`) || !strings.Contains(out, `"total": 0`) {
					t.Fatal(out)
				}
			case "empty table":
				if strings.TrimSpace(out) != "暂无持续训练记录\n第 1 页 · 每页 10 条 · 共 0 条" {
					t.Fatal(out)
				}
			default:
				var result struct {
					Items                              []platform.Record
					Fields                             map[string]string
					PageIndex, PageSize, ReturnedCount int
					Total                              *int
				}
				if err := json.Unmarshal([]byte(out), &result); err != nil || result.Items == nil || len(result.Items) != result.ReturnedCount ||
					!strings.Contains(result.Fields["experimentType"], "streaming=流式") ||
					!strings.Contains(result.Fields["trafficType"], "EXPERIMENT=实验流量, MAIN=主流量") ||
					!strings.Contains(result.Fields["cronIntervalStartFlag"], "true=调度启动") {
					t.Fatal(out, err)
				}
				switch tc.name {
				case "filtered agent":
					if result.Fields["experimentId"] != "持续训练ID" || result.Total == nil || *result.Total != 103 || result.PageIndex != 2 || result.PageSize != 100 ||
						len(result.Items) != 1 || result.Items[0].Text("experimentType") != "streaming" ||
						result.Items[0].Text("trafficType") != "MAIN" || string(result.Items[0]["cronIntervalStartFlag"]) != "false" {
						t.Fatal(out)
					}
				case "agent without total":
					if result.Total != nil || len(result.Items) != 1 || result.Items[0].Text("experimentId") != id ||
						result.Items[0].Text("createTime") != "2026-12-04 17:49:37" || result.Items[0].Object("experimentRelation").Text("id") != "related" {
						t.Fatal(out)
					}
				case "empty agent":
					if len(result.Items) != 0 || result.Total == nil || *result.Total != 0 {
						t.Fatal(out)
					}
				}
			}
		})
	}
}
