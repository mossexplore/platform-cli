package command

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestClusterTenantQueries(t *testing.T) {
	const id = "01234567-89ab-cdef-0123-456789abcdef"
	const team = `{"teamId":"` + id + `","quotaId":"quota","businessId":"target","cpuUsageNum":"2715.0","cpuQuota":"3500","memUsageNum":"10317.0","memQuota":"14000","elasticMemUsageNum":"10","elasticMemQuota":"40","elasticNpuQuota":"2","isAllowPublic":"false","createTime":1757578518000,"updateTime":1797335746000,"extra":42}`
	const service = `{"serviceId":"sid","serviceName":"demo","serviceVersion":"v","env":"prod","count":4,"infraType":"algo-container","cpuOccupy":"14.0","gpuOccupy":"0","npuOccupy":"0","memOccupy":"56.0","cpuUsage":"0.18","gpuUsage":"-1.0","npuUsage":0,"memUsage":0.42,"extra":42}`
	const lm = `{"lmsId":"lid","lmsName":"lm-demo","lmsVersion":"v","totalInstanceNum":0,"infraType":"nuwa","cpuOccupy":"10.0","gpuOccupy":"0.0","npuOccupy":"2.0","memOccupy":"89.0","extra":42}`
	for _, tc := range []struct {
		name, key, row string
		expected       map[string]any
		text           []string
	}{
		{"team", "resourceQuotas", team, map[string]any{"quotaId": "quota", "teamId": id, "cpuUsagePercent": 77.57, "memoryUsagePercent": 73.69, "elasticMemoryUsagePercent": float64(25), "gpuUsagePercent": nil, "createTime": "2025-09-11 16:15:18", "updateTime": "2026-12-15 19:55:46"}, []string{id, "2715.0/3500", "77.57%", "73.69%", "10/40", "25.00%", "否"}},
		{"service", "serviceUsages", service, map[string]any{"serviceId": "sid", "count": float64(4), "cpuUsage": "0.18", "cpuMaxUsagePercent24h": float64(18), "gpuMaxUsagePercent24h": nil, "npuMaxUsagePercent24h": float64(0), "memoryMaxUsagePercent24h": float64(42)}, []string{"demo", "生产", "算子云化", "14.0", "56.0", "18.00%", "42.00%", "0.00%"}},
		{"lm-service", "lmsUsages", lm, map[string]any{"lmsId": "lid", "totalInstanceNum": float64(0), "memOccupy": "89.0"}, []string{"lm-demo", "云原生", "10.0", "89.0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := "mep-cluster assign " + tc.name + " list"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml "+path)
					return
				}
				assertBusinessHeader(t, r)
				route := "/ai/backend/mep/services/rtcContainer/queryResourceMonitorService"
				want := map[string]any{"clusterName": "cluster", "businessId": "target", "pageIndex": float64(1), "pageSize": float64(10)}
				if tc.name == "team" {
					route = "/ai/backend/mep/systemManager/cluster/queryClusterResourceQuotaList"
				} else {
					want["teamId"] = nil
				}
				if tc.name == "lm-service" {
					want["deployFrom"] = "lms"
				}
				got := readRequest(t, r)
				if got["pageIndex"] == float64(2) {
					want["pageIndex"], want["pageSize"] = float64(2), float64(200)
					if tc.name != "team" {
						want["teamId"] = id
					}
				}
				if r.Method != "POST" || r.URL.Path != route || !reflect.DeepEqual(got, want) {
					t.Errorf("%s %s got %v want %v", r.Method, r.URL.Path, got, want)
				}
				code := "0"
				if tc.name == "team" {
					code = `"0"`
				}
				row := tc.row
				if tc.name == "team" && got["pageIndex"] == float64(2) {
					row = strings.Replace(row, `"false"`, "true", 1)
				}
				fmt.Fprintf(w, `{"result":{"code":%s,"count":231,"%s":[%s]}}`, code, tc.key, row)
			}))
			defer server.Close()
			p := clusterPaths(t, server.URL)
			saveState(t, p, server.URL)
			args := strings.Fields(path + " cluster target")
			args = args[:len(args):len(args)]
			for _, bad := range [][]string{args[:len(args)-1], append(args, "--team-id", " "), append(args, "--page-size", "201"), append(args, "--page", "0"), append(args, "-o", "json", "--agent")} {
				if code, _, _ := run(t, p, bad...); code == 0 {
					t.Fatal(bad)
				}
			}
			flags := []string{"--agent", "--page", "2", "--page-size", "200"}
			if tc.name != "team" {
				flags = append(flags, "--team-id", id)
			}
			v := compactResult(t, p, append(args, flags...)...)
			item := v["items"].([]any)[0].(map[string]any)
			if tc.name == "team" && (item["isAllowPublic"] != true || item["display"].(map[string]any)["isAllowPublic"] != "是") {
				t.Fatal(item)
			}
			if v["total"] != float64(231) || item["extra"] != nil || strings.Contains(fmt.Sprint(v), "█") {
				t.Fatal(v)
			}
			for k, x := range tc.expected {
				if got, ok := item[k]; !ok || got != x {
					t.Errorf("%s got %v want %v in %v", k, got, x, item)
				}
			}
			code, raw, stderr := run(t, p, append(args, "-o", "json")...)
			if code != 0 || !strings.Contains(raw, "extra") || strings.Contains(raw, "UsagePercent") {
				t.Fatal(raw, stderr)
			}
			terminal := runewidth.Condition{StrictEmojiNeutral: true}
			for _, width := range []int{40, 80, 119, 120, 139, 140, 199, 200, 279, 280, 360} {
				t.Setenv("COLUMNS", fmt.Sprint(width))
				code, out, stderr := run(t, p, args...)
				if code != 0 || !strings.Contains(out, "共 231 条") || strings.Contains(out, "-1.0") {
					t.Fatal(out, stderr)
				}
				for _, line := range strings.Split(out, "\n") {
					if terminal.StringWidth(line) > width {
						t.Fatalf("overflow %d %s", width, line)
					}
					if tc.name == "team" && width >= 280 && strings.HasPrefix(line, "│") {
						if terminal.StringWidth(strings.Split(line, "│")[1]) != 38 {
							t.Fatal(line)
						}
					}
				}
				if width < 120 && strings.Contains(out, "┏") {
					t.Fatal("unexpected table after card", out)
				}
				if tc.name == "team" && !strings.Contains(out, id) {
					t.Fatal("truncated team ID", out)
				}
				if width == 80 || width == 360 {
					for _, word := range tc.text {
						if !strings.Contains(out, word) {
							t.Fatalf("missing %s: %s", word, out)
						}
					}
				}
				if tc.name == "lm-service" && strings.Contains(out, "%") {
					t.Fatal(out)
				}
			}
		})
	}
}

func TestClusterPeakRates(t *testing.T) {
	v := newServiceUsage(false, nil)
	for _, tc := range []struct{ raw, text, color string }{{"-1.0", "-", "gray"}, {"0", "0.00%", "gray"}, {"0.18", "18.00%", "green"}, {"0.8", "80.00%", "green"}, {"0.9", "90.00%", "orange"}, {"0.905", "90.50%", "red"}, {"1", "100.00%", "red"}, {"NaN", "-", "gray"}} {
		row := platform.Record{}
		_ = row.Put("cpuUsage", tc.raw)
		if got := v.cell(row, "cpuUsage"); got.text != tc.text || got.color != tc.color {
			t.Error(tc, got)
		}
	}
}
