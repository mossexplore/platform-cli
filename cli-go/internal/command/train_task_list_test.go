package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestTrainTaskListFiltersAndStatus(t *testing.T) {
	t.Setenv("COLUMNS", "180")
	const taskID = "00000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		manager, route, status, label string
	}{
		{"wiserec", "/ai/backend/modelDev/modelTrain/list", "WAIT_FOR_QUOTA_QUEUE", "等待中"},
		{"mlops", "/ai/backend/mtp/traintask/queryList", "QUEUE", "排队中"},
	} {
		t.Run(tc.manager, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml train list")
					return
				}
				body := readRequest(t, r)
				if tc.manager == "wiserec" {
					body, _ = body["data"].(map[string]any)
				}
				statuses, _ := body["jobStatus"].([]any)
				if r.Method != http.MethodPost || r.URL.Path != tc.route ||
					body["taskId"] != taskID || body["jobId"] != "job-id" ||
					body["sortField"] != "latestRunTime" || body["sortOrder"] != "descend" ||
					!slices.Equal(statuses, []any{"WAIT_FOR_QUOTA_QUEUE", "QUEUE", "INIT", "RUNNING"}) {
					t.Errorf("unexpected %s request: %s %s %v", tc.manager, r.Method, r.URL.Path, body)
				}
				rows := fmt.Sprintf(`"count":2,"taskInfos":[{"taskId":%q,"taskName":"测试任务","scene":"场景","jobStatus":%q},{"taskName":"未知状态任务","jobStatus":"FUTURE_STATUS"}]`, taskID, tc.status)
				if tc.manager == "wiserec" {
					rows = `"data":{` + rows + "}"
				}
				fmt.Fprintf(w, `{"result":{"code":0,%s}}`, rows)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, tc.manager, "")
			saveState(t, paths, server.URL)
			args := []string{"train", "list", "--status", "WAIT_FOR_QUOTA_QUEUE", "--status", "QUEUE",
				"--status", "INIT", "--status", "RUNNING", "--status", "QUEUE", "--task-id", taskID, "--job-id", "job-id",
				"--sort-field", "latestRunTime", "--sort-order", "descend"}

			code, table, stderr := run(t, paths, args...)
			if code != 0 || stderr != "" || !strings.Contains(table, taskID) || !strings.Contains(table, tc.label) ||
				!strings.Contains(table, "FUTURE_STATUS") {
				t.Fatalf("unexpected table: %d %s %s", code, table, stderr)
			}
			if scene, status := strings.Index(table, "业务场景"), strings.Index(table, "状态"); scene < 0 || status <= scene {
				t.Fatalf("expected status after business scene: %s", table)
			}
			agent := compactResult(t, paths, append(args, "--agent")...)
			row := agent["items"].([]any)[0].(map[string]any)
			fields := agent["fields"].(map[string]any)
			if row["jobStatus"] != tc.status || !strings.Contains(fields["jobStatus"].(string), tc.status+"="+tc.label) {
				t.Fatalf("unexpected agent status: %v", agent)
			}
			code, raw, stderr := run(t, paths, append(args, "-o", "json")...)
			var page platform.Page
			if code != 0 || stderr != "" || json.Unmarshal([]byte(raw), &page) != nil ||
				len(page.Items) != 2 || page.Items[0].Text("jobStatus") != tc.status {
				t.Fatalf("unexpected JSON: %d %s %s", code, raw, stderr)
			}
		})
	}
}

func TestTrainTaskListFilterValidationAndHelp(t *testing.T) {
	t.Setenv("TERMINAL_WIDTH", "80")
	paths := fixtureConfig(t, t.TempDir(), "https://platform.example", "https://access.example", false, "wiserec", "")
	for _, tc := range []struct{ flag, input string }{
		{"--status", "FAILED"},
		{"--status", "等待配额中"},
		{"--sort-field", "createTime"},
		{"--sort-field", ""},
		{"--sort-order", "descending"},
		{"--sort-order", ""},
	} {
		code, _, stderr := run(t, paths, "train", "list", tc.flag, tc.input)
		if code != 2 || !strings.Contains(stderr, tc.flag+" 仅支持") {
			t.Fatalf("unexpected result for %s %q: %d %s", tc.flag, tc.input, code, stderr)
		}
	}
	code, help, stderr := run(t, paths, "train", "list", "--help")
	if code != 0 || stderr != "" {
		t.Fatalf("help: %d %s %s", code, help, stderr)
	}
	normalized := strings.NewReplacer("│", "", "\n", "").Replace(help)
	compact := strings.Join(strings.Fields(normalized), " ")
	for _, want := range []string{
		"--status", "WAIT_FOR_QUOTA_QUEUE", "等待配额中", "QUEUE", "INIT", "RUNNING", "--task-id", "--job-id",
		"--sort-field", "taskName", "updateUser", "updateTime", "latestRunTime", "fileSize", "createUser",
		"--sort-order", "ascend", "descend", "最新执行时间", "可选值：", "排序字段", "排序方向",
	} {
		if !strings.Contains(strings.ReplaceAll(compact, " ", ""), strings.ReplaceAll(want, " ", "")) {
			t.Errorf("help omitted %q:\n%s", want, help)
		}
	}
}
