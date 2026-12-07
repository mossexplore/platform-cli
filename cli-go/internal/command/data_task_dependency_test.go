package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestDataTaskDependencyCommand(t *testing.T) {
	const currentID = "05050505-0505-0505-0505-050505050505"
	const upID = "01010101-0101-0101-0101-010101010101"
	const downID = "02020202-0202-0202-0202-020202020202"
	const upEdge = `{"taskId":"` + currentID + `","depTaskId":"` + upID + `","depTaskClass":3,"depTaskName":"up-task","depPeriodType":0,"depPeriodStepLen":1,"depIgnoreFailures":false}`
	const downEdge = `{"taskId":"` + downID + `","taskName":"down-task","taskClass":1,"depTaskId":"` + currentID + `","depPeriodType":2,"depPeriodStepLen":2}`
	for _, tc := range []struct {
		name, direction, edges string
		args                   []string
		wantID                 string
	}{
		{"up table", "up", upEdge + "," + downEdge, nil, upID},
		{"down table", "down", upEdge + "," + downEdge, nil, downID},
		{"down agent", "down", upEdge + "," + downEdge, []string{"--agent"}, downID},
		{"up json", "up", upEdge + "," + downEdge, []string{"-o", "json"}, upID},
		{"empty table", "down", upEdge, nil, ""},
		{"empty agent", "up", downEdge, []string{"--agent"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("COLUMNS", "160")
			t.Setenv("ML_AGENT", "")
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					assertAccess(t, w, r, "ml data-task dependency "+tc.direction)
				case dataTaskDetailPath:
					calls.Add(1)
					body := readRequest(t, r)
					data, _ := body["data"].(map[string]any)
					if r.Method != http.MethodPost || data["taskId"] != currentID || data["businessId"] != "business-real" {
						t.Errorf("unexpected detail request: %v", body)
					}
					fmt.Fprintf(w, `{"result":{"code":0,"data":{"taskInfo":{"taskId":%q,"dependConfig":{"dependencies":[%s]}}}}}`, currentID, tc.edges)
				default:
					t.Errorf("unexpected path: %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "mlops", "")
			saveState(t, paths, server.URL)
			args := append([]string{"data-task", "dependency", tc.direction, currentID}, tc.args...)
			code, out, stderr := run(t, paths, args...)
			if code != 0 || stderr != "" || calls.Load() != 1 {
				t.Fatalf("exit %d, calls %d, out %q, stderr %q", code, calls.Load(), out, stderr)
			}
			if len(tc.args) == 0 {
				switch tc.name {
				case "up table":
					if !strings.Contains(out, upID) || !strings.Contains(out, "数据任务") || strings.Contains(out, downID) {
						t.Fatal(out)
					}
				case "down table":
					if !strings.Contains(out, downID) || !strings.Contains(out, "T-N依赖") || strings.Contains(out, upID) {
						t.Fatal(out)
					}
				case "empty table":
					if strings.TrimSpace(out) != "暂无下游依赖" {
						t.Fatal(out)
					}
				}
				if strings.Contains(out, "基本信息") || strings.Contains(out, "上下游依赖") {
					t.Fatal(out)
				}
				return
			}
			var result struct {
				Items  []platform.Record
				Fields map[string]string
			}
			if err := json.Unmarshal([]byte(out), &result); err != nil || result.Items == nil {
				t.Fatalf("invalid list: %s, %v", out, err)
			}
			if tc.wantID == "" {
				if len(result.Items) != 0 {
					t.Fatal(out)
				}
			} else if len(result.Items) != 1 || result.Items[0].Text("taskId") != tc.wantID {
				t.Fatal(out)
			}
			if tc.args[0] == "--agent" && !strings.Contains(result.Fields["taskClass"], "3=数据任务") {
				t.Fatal(out)
			}
		})
	}
}
