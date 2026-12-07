package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestDataTaskDetail(t *testing.T) {
	const taskID = "da3bfa92-3ab0-40cc-ab99-d80952f1151e"
	const upID = "6c4636bf-0901-4149-9c6f-e271767323bd"
	const downTaskID = "2b9d6cfb-a362-4f23-986c-9f1d1e35c4a7"
	const downGroupID = "f6e1ba7f-b598-45b6-a397-5f4e2c75a234"
	const zoneID = "1234dabcc64b4aba884e740dfb09d1ac1659013351099"
	const edges = `[
		{"taskId":"` + downTaskID + `","taskName":"same-name","taskClass":0,"depTaskId":"` + taskID + `","depTaskClass":3,"depPeriodType":0,"depPeriodStepLen":1,"depIgnoreFailures":false},
		{"taskId":"` + taskID + `","taskClass":3,"depTaskId":"` + upID + `","depTaskName":"up-task","depTaskClass":0,"depPeriodType":0,"depPeriodStepLen":1,"depIgnoreFailures":false,"subDataZoneId":"` + zoneID + `"},
		{"taskId":"` + downGroupID + `","taskName":"same-name","taskClass":1,"depTaskId":"` + taskID + `","depPeriodType":0,"depIgnoreFailures":false},
		{"taskId":"unrelated","depTaskId":"another-task"}
	]`
	for _, tc := range []struct {
		name, profile, config string
		args                  []string
	}{
		{"table", "mlops", `{"dependencies":` + edges + `}`, nil},
		{"agent", "wiserec", `{"dependencies":` + edges + `}`, []string{"--agent"}},
		{"raw", "mlops", `{"dependencies":` + edges + `}`, []string{"-o", "json"}},
		{"empty table", "mlops", "null", nil},
		{"empty agent", "mlops", `{"dependencies":null}`, []string{"--agent"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("COLUMNS", "160")
			t.Setenv("ML_AGENT", "")
			response := `{"version":"1.0","meta":{"uuid":"response-fixture"},"result":{"code":0,"data":{"taskInfo":{"taskId":"` +
				taskID + `","businessId":"business-real","teamId":"test-team","taskName":"current-task","dependConfig":` + tc.config +
				`}},"diffFeatureSetRefList":[],"extra":"preserved"}}`
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					assertAccess(t, w, r, "ml data-task detail")
				case dataTaskDetailPath:
					body := readRequest(t, r)
					data, _ := body["data"].(map[string]any)
					meta, _ := body["meta"].(map[string]any)
					uuid, _ := meta["uuid"].(string)
					if r.Method != http.MethodPost || body["version"] != "1.0" || len(uuid) != 36 ||
						len(data) != 2 || data["taskId"] != taskID || data["businessId"] != "business-real" {
						t.Errorf("unexpected detail request: %v", body)
					}
					fmt.Fprint(w, response)
				default:
					t.Errorf("unexpected path: %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, tc.profile, "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, append([]string{"data-task", "detail", taskID}, tc.args...)...)
			if code != 0 || stderr != "" {
				t.Fatalf("exit %d, stderr %q, out %q", code, stderr, out)
			}
			switch tc.name {
			case "table":
				rest := out
				for _, heading := range []string{"1. 基本信息", "2. 上下游依赖", "2.1 上游依赖", "2.2 下游依赖"} {
					_, remaining, found := strings.Cut(rest, heading+"\n")
					if !found {
						t.Fatalf("missing heading %q in order:\n%s", heading, out)
					}
					rest = remaining
				}
				up, down, _ := strings.Cut(out, "2.2 下游依赖")
				if !strings.Contains(up, upID) || strings.Contains(up, downTaskID) ||
					!strings.Contains(down, downTaskID) || !strings.Contains(down, downGroupID) || strings.Contains(down, upID) ||
					!strings.Contains(out, "任务组") || !strings.Contains(out, "普通依赖") || !strings.Contains(out, "不忽略错误") ||
					strings.Contains(out, zoneID) || strings.Contains(out, "unrelated") {
					t.Fatal(out)
				}
			case "empty table":
				if !strings.Contains(out, "暂无上游依赖") || !strings.Contains(out, "暂无下游依赖") {
					t.Fatal(out)
				}
			case "agent", "empty agent":
				var result struct {
					TaskInfo platform.Record
					Up, Down []platform.Record
					Fields   map[string]string
				}
				if err := json.Unmarshal([]byte(out), &result); err != nil || result.TaskInfo.Text("taskName") != "current-task" ||
					result.TaskInfo.Text("businessId") != "business-real" || result.TaskInfo.Text("teamId") != "test-team" ||
					!strings.Contains(result.Fields["taskClass"], "1=任务组") ||
					!strings.Contains(result.Fields["taskClass"], "3=数据任务") {
					t.Fatal(out, err)
				}
				if tc.name == "empty agent" {
					if result.Up == nil || result.Down == nil || len(result.Up)+len(result.Down) != 0 {
						t.Fatal(out)
					}
					return
				}
				if len(result.Up) != 1 || len(result.Down) != 2 || result.Up[0].Text("taskId") != upID ||
					result.Down[0].Text("taskId") != downTaskID || result.Down[1].Text("taskId") != downGroupID ||
					string(result.Down[1]["taskClass"]) != "1" || string(result.Up[0]["depIgnoreFailures"]) != "false" ||
					string(result.Up[0]["depPeriodStepLen"]) != "1" || result.Up[0].Text("subDataZoneId") != zoneID {
					t.Fatal(out)
				}
			case "raw":
				var envelope platform.Record
				if err := json.Unmarshal([]byte(out), &envelope); err != nil ||
					envelope.Object("meta").Text("uuid") != "response-fixture" ||
					envelope.Object("result").Text("extra") != "preserved" ||
					!strings.Contains(out, "unrelated") || !strings.Contains(out, "diffFeatureSetRefList") {
					t.Fatal(out, err)
				}
			}
		})
	}
}

func TestDataTaskDependencyTableValues(t *testing.T) {
	row := platform.Record{
		"taskClass": json.RawMessage("2"), "service": json.RawMessage(`"test-zone"`),
		"depPeriodType": json.RawMessage("0"), "depPeriodStepLen": json.RawMessage("1"),
	}
	if got := dataTaskDependencyValue(row, "depPeriodStepLen"); got != "-" {
		t.Fatal(got)
	}
	row["depPeriodType"] = json.RawMessage("2")
	if got := dataTaskDependencyValue(row, "depPeriodStepLen"); got != "1" {
		t.Fatal(got)
	}
	if got := dataTaskDependencyValue(row, "service"); got != "test-zone" {
		t.Fatal(got)
	}
	row["taskClass"] = json.RawMessage("3")
	if got := dataTaskDependencyValue(row, "taskClass"); got != "数据任务" {
		t.Fatal(got)
	}
}
