package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestServiceMetrics(t *testing.T) {
	const fullSampleCount = 1439
	var fullSeries strings.Builder
	fullSeries.WriteByte('[')
	start := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	for i := range fullSampleCount {
		if i > 0 {
			fullSeries.WriteByte(',')
		}
		fmt.Fprintf(&fullSeries, `{"staticTime":%q,"totalNum":100,"successRate":1,"sequence":%d}`, start.Add(time.Duration(i)*time.Minute).Format(time.RFC3339), i)
	}
	fullSeries.WriteByte(']')
	for _, tc := range []struct {
		name, version, response string
		flags                   []string
		want                    []string
	}{
		{"agent", "2.0.0", monitorFixture, []string{"--agent"}, nil},
		{"agent-full-series", "", fullSeries.String(), []string{"--agent"}, nil},
		{"table", "", monitorFixture, []string{"-o", "table"}, []string{"北京时间", "无请求", "502"}},
		{"raw", "", monitorFixture, []string{"-o", "json"}, []string{`"extra": "keep"`, `"successRate": 0.9`}},
		{"empty", "", "[]", nil, []string{"该时间范围暂无监控数据"}},
		{"empty-agent", "", "null", []string{"--agent"}, nil},
		{"empty-array-agent", "", "[]", []string{"--agent"}, nil},
		{"agent-extra-fields", "", `[{"other":{"value":0.9000,"id":9007199254740993},"text":null}]`, []string{"--agent"}, nil},
		{"ambiguous", "", "", nil, []string{"匹配多个监控环境", "production", "staging"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			version := tc.version
			if version == "" {
				version = "1.0.0"
			}
			response := fmt.Sprintf(`{"version":"1.0","meta":{"uuid":"monitor-fixture"},"result":{"code":0,"data":%s},"extra":true}`, tc.response)
			var listCalls, monitorCalls, accessCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if r.Method != http.MethodPost {
					t.Errorf("expected POST for %s, got %s", r.URL.Path, r.Method)
				}
				req := readRequest(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					accessCalls.Add(1)
					if req["command"] != "ml service list" && req["command"] != "ml service metrics" {
						t.Errorf("unexpected access check %v", req)
					}
					fmt.Fprint(w, allowPreview(r))
				case "/ai/backend/mep/services/queryList":
					page := listCalls.Add(1)
					if req["modelName"] != "ranking" || req["modelVersion"] != version ||
						req["serviceName"] != nil || req["businessId"] != "business-real" ||
						req["pageIndex"] != float64(page) || req["pageSize"] != float64(100) {
						t.Errorf("unexpected list request %v", req)
					}
					env, name := "production", "ranking"
					if page == 1 {
						name = "ranking-suffix"
					}
					if page == 3 && tc.name == "ambiguous" {
						env = "staging"
					}
					fmt.Fprintf(w, `{"result":{"code":0,"count":3,"services":[{"instanceId":%d,"modelName":%q,"modelVersion":%q,"env":%q}]}}`, page, name, version, env)
				case serviceMonitorPath:
					monitorCalls.Add(1)
					end, endOK := req["endTime"].(float64)
					begin, beginOK := req["beginTime"].(float64)
					if len(req) != 5 || req["modelName"] != "ranking" || req["modelVersion"] != version ||
						req["env"] != "production" || !endOK || !beginOK || end-begin != 86400000 ||
						time.Since(time.UnixMilli(int64(end))).Abs() > time.Minute {
						t.Errorf("unexpected monitor request %v", req)
					}
					fmt.Fprint(w, response)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "mlops", "")
			saveState(t, paths, server.URL)
			args := []string{"service", "metrics", "ranking"}
			if tc.version != "" {
				args = append(args, tc.version)
			}
			code, out, stderr := run(t, paths, append(args, tc.flags...)...)
			if listCalls.Load() != 3 || accessCalls.Load() != 2 {
				t.Fatalf("list=%d access=%d, code=%d stderr=%s", listCalls.Load(), accessCalls.Load(), code, stderr)
			}
			if tc.name == "ambiguous" {
				if code == 0 || monitorCalls.Load() != 0 {
					t.Fatalf("code=%d monitor=%d stderr=%s", code, monitorCalls.Load(), stderr)
				}
				out = stderr
			} else if code != 0 || monitorCalls.Load() != 1 {
				t.Fatalf("code=%d monitor=%d stderr=%s", code, monitorCalls.Load(), stderr)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %q in output:\n%s", want, out)
				}
			}
			if tc.flags != nil && (tc.flags[0] == "--agent" || tc.name == "raw") {
				var got, expected bytes.Buffer
				if err := json.Compact(&got, []byte(out)); err != nil {
					t.Fatal(err)
				}
				if err := json.Compact(&expected, []byte(response)); err != nil {
					t.Fatal(err)
				}
				if tc.flags[0] == "--agent" {
					var envelope struct{ Context json.RawMessage }
					if err := json.Unmarshal(got.Bytes(), &envelope); err != nil || len(envelope.Context) == 0 {
						t.Fatalf("missing context: %v", err)
					}
					expected = *bytes.NewBuffer([]byte(`{"context":` + string(envelope.Context) + "," + expected.String()[1:]))
				}
				if !bytes.Equal(got.Bytes(), expected.Bytes()) {
					t.Fatalf("output differs from the original response: got %d bytes, want %d", got.Len(), expected.Len())
				}
			}
		})
	}
}

const monitorFixture = `[
	{"staticTime":"2026-12-04T06:26:00.000Z","totalNum":1,"successNum":1},
	{"staticTime":"2026-12-04T06:23:00.000Z","totalNum":10,"successNum":9,"failNum":1,"successRate":0.9,"p99Timeout":183,"topErrCode":"502","extra":"keep"},
	{"staticTime":"2026-12-04T06:25:00.000Z","totalNum":1,"successNum":1,"failNum":0,"successRate":1,"topErrCode":"0"},
	{"staticTime":"2026-12-04T06:24:00.000Z","totalNum":0,"successNum":0,"failNum":0,"successRate":1}
]`

func TestServiceMetricsReportKeepsAllSamplesInAllTwelvePanels(t *testing.T) {
	const count = 1439
	start := time.Date(2026, 12, 5, 0, 0, 0, 0, beijing)
	points := make([]serviceMonitorPoint, count)
	value := 97.5
	code := "502"
	for i := range points {
		points[i].time = start.Add(time.Duration(i) * time.Minute)
		points[i].values[monitorRate] = &value
		points[i].errorCode = &code
	}
	report := buildServiceMonitorReport(serviceMonitorTarget{ModelName: "ranking"}, serviceMonitorRange{start, start.Add(24 * time.Hour)}, points)
	if len(report.Panels) != 12 || len(report.Times) != count ||
		report.Times[count-1] != points[count-1].time.UnixMilli() {
		t.Fatal("wrong panel count or sample times")
	}
	if report.Panels[0].Label != "请求总数" || report.Panels[1].Label != "成功率" ||
		report.Panels[10].Label != "P99耗时" || report.Panels[11].Label != "Top 错误码" ||
		*report.Panels[1].Values[count-1] != value || *report.Panels[11].Categories[count-1] != code {
		t.Fatal("incorrectly populated dashboard panels")
	}
	for _, panel := range report.Panels {
		if len(panel.Values)+len(panel.Categories) != count {
			t.Fatalf("%s does not contain every sample", panel.Label)
		}
	}
}

func TestLMServiceMetrics(t *testing.T) {
	for _, tc := range []struct {
		name, flags, version, data string
		want                       []string
	}{
		{"agent", "--agent", "1.0.0", monitorFixture, []string{`"context":`, `"extra":"keep"`, `"successRate":0.9`}},
		{"table", "2.0 -o table", "2.0", monitorFixture, []string{"北京时间", "无请求", "502"}},
		{"json", "2.1 -o json", "2.1", monitorFixture, []string{`"extra": "keep"`, `"successRate": 0.9`}},
		{"empty", "--keep-history", "1.0.0", "[]", []string{"该时间范围暂无监控数据"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var access, monitor atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					access.Add(1)
					assertAccess(t, w, r, "ml lm-service metrics")
				case serviceMonitorPath:
					monitor.Add(1)
					req := readRequest(t, r)
					end, _ := req["endTime"].(float64)
					if r.Method != "POST" || len(req) != 5 || req["modelName"] != "gateway" || req["modelVersion"] != tc.version || req["env"] != "lms" || req["beginTime"] != end-86400000 || time.Since(time.UnixMilli(int64(end))).Abs() > time.Minute {
						t.Errorf("unexpected request %v", req)
					}
					fmt.Fprintf(w, `{"result":{"code":0,"data":%s}}`, tc.data)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "mlops", "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, strings.Fields("lm-service metrics gateway "+tc.flags)...)
			if code != 0 || access.Load() != 1 || monitor.Load() != 1 {
				t.Fatalf("code=%d access=%d monitor=%d %s", code, access.Load(), monitor.Load(), stderr)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %s in %s", want, out)
				}
			}
		})
	}
}

func TestLMServiceMetricsInvalidArgs(t *testing.T) {
	paths := fixtureConfig(t, t.TempDir(), "http://unused", "http://unused", false, "mlops", "")
	for _, args := range [][]string{nil, {" "}, {"a", "b", "c"}, {"a", "-A"}, {"a", "--env", "dev"}, {"a", "--agent", "-o", "json"}} {
		if code, _, _ := run(t, paths, append([]string{"lm-service", "metrics"}, args...)...); code != 2 {
			t.Errorf("args %v returned %d, want usage error", args, code)
		}
	}
}
