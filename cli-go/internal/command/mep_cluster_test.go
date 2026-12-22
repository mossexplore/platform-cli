package command

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func clusterPaths(t *testing.T, url string) localstate.Paths {
	t.Helper()
	p, err := localstate.NewPaths(t.TempDir(), []byte(fmt.Sprintf(`{"current":"preview","profiles":[
 {"name":"preview","api_endpoint":%q,"mep_resource_cluster":{"region":{"华北":"north","华南":"south","华东":"east","华西":"west"},"env":{"生产":"prod"}}},
 {"name":"other","api_endpoint":"https://other.example.test","platform_type":"mlops","mep_resource_cluster":{"region":{"开发区":"dev"}}}],"access_control":{"url":%q}}`, url, url)))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestClusterHelp(t *testing.T) {
	p := clusterPaths(t, "https://preview.example.test")
	for _, width := range []string{"80", "160"} {
		t.Setenv("COLUMNS", width)
		t.Setenv("TERMINAL_WIDTH", width)
		code, out, stderr := run(t, p, "mep-cluster", "list", "--help")
		out = strings.Join(strings.Fields(strings.ReplaceAll(out, "│", "")), "")
		if code != 0 || stderr != "" || !strings.Contains(out, "north：华北") || !strings.Contains(out, "prod（生产）") || strings.Contains(out, "开发区") {
			t.Fatal(out, stderr)
		}
	}
	if _, err := os.Stat(p.Config()); !os.IsNotExist(err) {
		t.Fatal("help wrote selection")
	}
	if err := os.WriteFile(p.Config(), []byte(`{"current":"other"}`), 0600); err != nil {
		t.Fatal(err)
	}
	code, out, stderr := run(t, p, "help", "mep-cluster", "list")
	if code != 0 || !strings.Contains(out, "开发区") || strings.Contains(out, "north") {
		t.Fatal(out, stderr)
	}
	for _, args := range []string{"--env prod", "--region north", "--provider-type 2", "--host a,,b", "--page 0", "--page-size 201", "--agent -o json"} {
		if code, _, _ := run(t, p, strings.Fields("mep-cluster list "+args)...); code == 0 {
			t.Fatal(args)
		}
	}
}

func TestClusterList(t *testing.T) {
	t.Setenv("COLUMNS", "360")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			assertAccess(t, w, r, "ml mep-cluster list")
			return
		}
		assertBusinessHeader(t, r)
		if r.Method != "POST" || r.URL.Path != "/ai/backend/mep/systemManager/cluster/queryClusterList" {
			t.Error(r.Method, r.URL.Path)
		}
		got := readRequest(t, r)
		want := map[string]any{"pageIndex": float64(1), "pageSize": float64(10), "nodeHost": "", "env": nil, "region": nil, "providerType": nil, "clusterName": ""}
		if got["pageSize"] == float64(200) {
			want["pageSize"], want["pageIndex"] = float64(200), float64(2)
			want["clusterName"], want["region"], want["env"], want["providerType"], want["hostIps"] = "demo", "north", "prod", float64(0), "a@b@c"
		}
		if !reflect.DeepEqual(want, got) {
			t.Errorf("want %v got %v", want, got)
		}
		fmt.Fprint(w, `{"result":{"code":"0","count":205,"clusters":[{"clusterId":"id","clusterName":"demo","env":"prod","region":"north","used":2,"cceType":2,"providerType":0,"cpuUseTotal":"15119.69","cpuLimitTotal":"15574.65","gpuUseTotal":"0.0","gpuLimitTotal":"0.0","npuUseTotal":8,"npuLimitTotal":16,"memoryUseTotal":"49957.16","memoryLimitTotal":"58553.57","createTime":1656661012000,"updateTime":1796107623000,"extra":42}]}}`)
	}))
	defer s.Close()
	p := clusterPaths(t, s.URL)
	saveState(t, p, s.URL)
	code, out, stderr := run(t, p, "mep-cluster", "list")
	for _, part := range []string{"华北", "生产", "否", "自有算力", "CCE-Turbo", "15119.69/15574.65", "97.08%", "0.00%", "50.00%", "85.32%", "2022-07-01 15:36:52", "2026-12-01 14:47:03", "共 205 条"} {
		if code != 0 || !strings.Contains(out, part) {
			t.Fatal(part, out, stderr)
		}
	}
	code, out, stderr = run(t, p, "mep-cluster", "list", "-o", "json")
	if code != 0 || !strings.Contains(out, "extra") {
		t.Fatal(out, stderr)
	}
	v := compactResult(t, p, strings.Fields("mep-cluster list --agent --page-size 200 --page 2 --name demo --region 华北 --env prod --provider-type 自有算力 --host a --host b --host b --host c")...)
	row := v["items"].([]any)[0].(map[string]any)
	gpu, ok := row["gpuUsagePercent"]
	if !ok || gpu != nil || row["cpuUsagePercent"] != 97.08 || row["memoryUsagePercent"] != 85.32 || row["clusterId"] != "id" || v["total"] != float64(205) || strings.Contains(fmt.Sprint(row), "█") || !strings.Contains(fmt.Sprint(v["fields"]), "north=华北") {
		t.Fatal(v)
	}
}

func TestClusterProgress(t *testing.T) {
	for _, tc := range []struct{ used, limit, color, text string }{
		{"0", "0", "gray", "0.00%"}, {"1", "0", "gray", "N/A"}, {"NaN", "10", "gray", "N/A"}, {"-1", "10", "gray", "N/A"}, {"0", "100", "gray", "0.00%"}, {"80", "100", "green", "80.00%"}, {"85", "100", "orange", "▌"}, {"90", "100", "orange", "90.00%"}, {"91", "100", "red", "91.00%"}, {"120", "100", "red", "██████████ 120.00%"},
	} {
		row := platform.Record{}
		_ = row.Put("cpuUseTotal", tc.used)
		_ = row.Put("cpuLimitTotal", tc.limit)
		text, color := clusterUsage(row, "cpu").progress()
		if color != tc.color || !strings.Contains(text, tc.text) {
			t.Error(tc, text, color)
		}
	}
}

func TestClusterConfigValidation(t *testing.T) {
	for _, mapping := range []string{`{"a":"x","b":"x"}`, `{"a":"b","b":"c"}`, `{"a":""}`, `{" ":"a"}`} {
		_, err := localstate.NewPaths(t.TempDir(), []byte(fmt.Sprintf(`{"current":"preview","profiles":[{"name":"preview","api_endpoint":"https://preview.example.test","mep_resource_cluster":{"env":%s}}]}`, mapping)))
		if err == nil || !strings.Contains(err.Error(), "mep_resource_cluster.env") {
			t.Fatal(mapping, err)
		}
	}
}

func TestClusterAdaptiveLayout(t *testing.T) {
	item := platform.Record{}
	longName := strings.Repeat("推理集群A", 15)
	longDescription := strings.Repeat("完整描述B", 40)
	longSite := strings.Repeat("site.example.", 7)
	number := "123456789.12345678901234567890123456789"
	for k, v := range map[string]any{"clusterName": longName, "description": longDescription, "domainName": longSite, "region": "north", "env": "prod", "used": 1, "providerType": 1, "cceType": 1, "createTime": 1656661012000, "updateTime": 1796107623000} {
		if err := item.Put(k, v); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range clusterResources {
		_ = item.Put(key+"UseTotal", number)
		_ = item.Put(key+"LimitTotal", number)
	}
	for _, width := range []int{40, 80, 120, 139, 140, 160, 199, 200, 220, 360} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			t.Setenv("COLUMNS", fmt.Sprint(width))
			var buf strings.Builder
			cmd := &cobra.Command{}
			cmd.SetOut(&buf)
			if err := renderClusters(cmd, []platform.Record{item, item}, clusterEnums(localstate.MEPResourceCluster{}), 1, 10, nil); err != nil {
				t.Fatal(err)
			}
			text := buf.String()
			n := 1
			if width >= 200 {
				n = 14
			} else if width >= 140 {
				n = 6
			}
			// Measure as a terminal rendering blocks and borders in single cells,
			// independently of the process locale used by the renderer.
			terminal := runewidth.Condition{StrictEmojiNeutral: true}
			widths := make([]int, n)
			cols := make([]string, n)
			for _, line := range strings.Split(text, "\n") {
				if w := terminal.StringWidth(line); w > width {
					t.Fatalf("%d > %d: %s", w, width, line)
				}
				if !strings.HasPrefix(line, "│") {
					continue
				}
				parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, "│"), "│"), "│")
				if len(parts) != n {
					t.Fatal(line)
				}
				for i, part := range parts {
					w := terminal.StringWidth(part)
					if widths[i] != 0 && widths[i] != w {
						t.Fatalf("column %d changed width from %d to %d: %s", i+1, widths[i], w, line)
					}
					widths[i] = w
					cols[i] += strings.TrimSpace(part)
				}
			}
			body := strings.Join(cols, "|")
			for _, want := range []string{longName, longSite, longDescription, "north", "prod", "CCE-标准", "三方算力", "是", "2022-07-01", "15:36:52", "2026-12-01", "14:47:03"} {
				if strings.Count(body, want) != 2 {
					t.Fatalf("lost %q in %s", want, text)
				}
			}
			if strings.Count(body, number+"/"+number) != 8 || strings.Count(text, "100.00%") != 8 || strings.Contains(text, "\x1b") {
				t.Fatal(text)
			}
			if width < 140 && strings.Count(text, "┌") != 2 {
				t.Fatal(text)
			}
		})
	}
}
