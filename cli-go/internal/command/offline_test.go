package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func TestOfflineExperimentListColumns(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	t.Setenv("COLUMNS", "180")
	const projectID = "0a89125b-1abe-4652-b577-fa4ce85f51f8"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			body := readRequest(t, r)
			if body["command"] != "ml "+localstate.ModelBuildExperimentList && body["command"] != "ml model-build experiment list" && body["command"] != "ml "+localstate.LegacyExperimentList {
				t.Errorf("unexpected access command: %v", body["command"])
			}
			fmt.Fprint(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
		case offlinePrefix + "/project/list":
			fmt.Fprint(w, `{"result":{"code":0,"count":37,"total":3,"data":[
				{"projectId":"`+projectID+`","projectName":"ranking-project","hasContinuousTraining":true,"experimentCount":1,"modelIdentityName":"ranking"},
				{"projectName":"unconverted","hasContinuousTraining":false,"experimentCount":0},
				{"projectName":"empty-project","hasContinuousTraining":null}
			]}}`)
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	args := strings.Fields(localstate.ModelBuildExperimentList)
	code, out, stderr := run(t, paths, args...)
	if code != 0 || stderr != "" {
		t.Fatalf("list failed: %d %q %q", code, out, stderr)
	}
	header := strings.Split(out, "\n")[1]
	last := -1
	for _, label := range []string{"实验名称", "是否已转持续训练", "trial数量", "模型身份", "描述"} {
		position := strings.Index(header, label)
		if position <= last {
			t.Fatalf("incorrect column order: %q", header)
		}
		last = position
	}
	for _, want := range []string{projectID, "共 37 条", "│ 是 ", "│ 否 ", "│ 0 ", "ranking", "empty-project"} {
		if !strings.Contains(out, want) {
			t.Errorf("table missing %q:\n%s", want, out)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "empty-project") {
			cells := strings.Split(line, "│")
			if len(cells) < 4 || strings.TrimSpace(cells[3]) != "-" {
				t.Fatalf("empty conversion status should render as a dash: %s", line)
			}
		}
	}
	for _, flags := range [][]string{{"--agent"}, {"-o", "json"}} {
		code, out, stderr := run(t, paths, append(args, flags...)...)
		var result struct {
			Items  []map[string]any
			Fields map[string]string
		}
		if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &result) != nil || len(result.Items) != 3 {
			t.Fatalf("%v failed: %d %q %q", flags, code, out, stderr)
		}
		if result.Items[0]["experimentCount"] != float64(1) || result.Items[0]["modelIdentityName"] != "ranking" ||
			result.Items[1]["experimentCount"] != float64(0) || result.Items[0]["hasContinuousTraining"] != true ||
			result.Items[1]["hasContinuousTraining"] != false || result.Items[2]["hasContinuousTraining"] != nil {
			t.Fatal(out)
		}
		if flags[0] == "--agent" && !strings.Contains(result.Fields["hasContinuousTraining"], "true=是, false=否") {
			t.Fatal(out)
		}
	}
}

func TestModelBuildExperimentListRename(t *testing.T) {
	var legacyChecks, projectCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			body := readRequest(t, r)
			switch body["command"] {
			case "ml " + localstate.ModelBuildExperimentList, "ml model-build experiment list":
				fmt.Fprint(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
			case "ml " + localstate.LegacyExperimentList:
				legacyChecks.Add(1)
				fmt.Fprint(w, `{"allowed":false,"reason":"COMMAND_DISABLED"}`)
			default:
				t.Errorf("unexpected access command: %v", body["command"])
			}
		case offlinePrefix + "/project/list":
			projectCalls.Add(1)
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	t.Setenv("ML_AGENT", "")

	code, tree, stderr := run(t, paths, "tree", "-l", "0")
	for _, want := range []string{
		"model-build  管理持续训练与离线实验\n│   ├── ct  查询持续训练及执行记录\n│   │   ├── exec  查询持续训练执行记录\n│   │   │   ├── detail  查询指定执行记录的执行链路与模型输出\n│   │   │   │   └── latest  查询持续训练的最新执行详情\n│   │   │   ├── list  分页查询持续训练执行记录\n│   │   │   └── logs  查询执行链路节点日志\n│   │   │       └── show  查看持续训练执行链路节点日志\n│   │   └── list  分页查询持续训练列表\n│   └── exp  查询与克隆离线实验\n│       ├── clone  克隆指定离线实验\n│       ├── list  分页查询离线实验列表\n│       └── trial  查询离线实验的 Trial 及执行记录\n│           ├── exec  查询 Trial 执行记录\n│           │   ├── detail  查询指定执行记录的执行链路与模型输出\n│           │   │   └── latest  查询 Trial 的最新执行详情\n│           │   ├── list  分页查询 Trial 执行记录\n│           │   └── logs  查询执行链路节点日志\n│           │       └── show  查看 Trial 执行链路节点日志\n│           └── list  分页查询指定离线实验的 Trial 列表\n",
	} {
		if code != 0 || stderr != "" || !strings.Contains(tree, want) {
			t.Fatalf("missing command tree entry %q: %d %q\n%s", want, code, stderr, tree)
		}
	}
	if strings.Contains(tree, "offline  离线业务管理") {
		t.Fatalf("obsolete offline group in command tree:\n%s", tree)
	}
	if code, _, stderr := run(t, paths, "offline", "experiment", "trial", "list", "project"); code == 0 ||
		!strings.Contains(stderr, "trial") {
		t.Fatalf("removed trial command should fail: %d %q", code, stderr)
	}
	legacy := strings.Fields(localstate.LegacyExperimentList)
	if code, _, stderr := run(t, paths, append(legacy, "--name", "demo")...); code == 0 ||
		!strings.Contains(stderr, "ml "+localstate.ModelBuildExperimentList) {
		t.Fatalf("the former command did not report the new path: %d %q", code, stderr)
	}
	code, out, stderr := run(t, paths, strings.Fields(localstate.ModelBuildExperimentList)...)
	if code == 0 || out != "" || legacyChecks.Load() != 1 || projectCalls.Load() != 0 {
		t.Fatalf("legacy policy was bypassed: %d %q %q (checks %d, project calls %d)", code, out, stderr, legacyChecks.Load(), projectCalls.Load())
	}
	for _, rule := range []string{"ml offline", "ml offline experiment", "ml " + localstate.LegacyExperimentList} {
		if !localstate.Denied(localstate.ModelBuildExperimentList, []string{rule}) {
			t.Errorf("legacy policy %q does not cover the renamed path", rule)
		}
	}
}

func TestModelBuildExperimentClone(t *testing.T) {
	for _, tc := range []struct {
		name, flag                 string
		deniedAfterPreview         bool
		wantLegacyChecks, wantPOST int32
	}{
		{"preview", "--dry-run", false, 1, 0},
		{"clone", "--yes", false, 2, 1},
		{"legacy denied before write", "--yes", true, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ML_AGENT", "")
			var legacyChecks, detailCalls, createCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					body := readRequest(t, r)
					switch body["command"] {
					case "ml " + localstate.ModelBuildExperimentClone, "ml model-build experiment clone":
					case "ml " + localstate.LegacyExperimentClone:
						if legacyChecks.Add(1) == 2 && tc.deniedAfterPreview {
							fmt.Fprint(w, `{"allowed":false,"reason":"COMMAND_DISABLED"}`)
							return
						}
					default:
						t.Errorf("unexpected access command: %v", body["command"])
					}
					fmt.Fprint(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
				case offlinePrefix + "/project/source":
					detailCalls.Add(1)
					if r.Method != http.MethodGet || r.URL.Query().Get("businessId") != "business-real" {
						t.Errorf("unexpected detail request: %s %s", r.Method, r.URL)
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":{"projectId":"source","projectName":"source-name","businessId":"business-real","configName":"source-config"}}}`)
				case offlinePrefix + "/project":
					createCalls.Add(1)
					body := readRequest(t, r)
					data, _ := body["data"].(map[string]any)
					if r.Method != http.MethodPost || data["projectName"] != "copy" || data["businessId"] != "business-real" || data["configName"] != "source-config" {
						t.Errorf("unexpected create request: %s %v", r.Method, body)
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":{"projectId":"new-project"}}}`)
				default:
					t.Errorf("unexpected endpoint: %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			args := []string{"source", "--name", "copy", tc.flag, "--agent"}
			legacy := append(strings.Fields(localstate.LegacyExperimentClone), args...)
			if code, _, stderr := run(t, paths, legacy...); code == 0 ||
				!strings.Contains(stderr, "ml "+localstate.ModelBuildExperimentClone) {
				t.Fatalf("missing clone migration message: %d %q", code, stderr)
			}
			code, out, stderr := run(t, paths, append(strings.Fields(localstate.ModelBuildExperimentClone), args...)...)
			if legacyChecks.Load() != tc.wantLegacyChecks || detailCalls.Load() != 1 || createCalls.Load() != tc.wantPOST {
				t.Fatalf("unexpected requests: legacy checks %d, details %d, creates %d", legacyChecks.Load(), detailCalls.Load(), createCalls.Load())
			}
			if tc.deniedAfterPreview {
				if code == 0 || !strings.Contains(out, `"code":"PERMISSION_DENIED"`) || !strings.Contains(stderr, "服务端拒绝命令") {
					t.Fatalf("legacy rejection did not stop cloning: %d %q %q", code, out, stderr)
				}
				return
			}
			if code != 0 || stderr != "" || !json.Valid([]byte(out)) || !strings.Contains(out, `"projectName":"copy"`) {
				t.Fatalf("clone failed: %d %q %q", code, out, stderr)
			}
		})
	}
	if !localstate.Denied(localstate.ModelBuildExperimentClone, []string{"ml " + localstate.LegacyExperimentClone}) {
		t.Fatal("legacy clone policy did not cover the renamed command")
	}
}

func TestExperimentShortPathPolicy(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	for _, action := range []string{"list", "clone"} {
		t.Run(action, func(t *testing.T) {
			current := "model-build exp " + action
			old := "model-build experiment " + action
			for _, rule := range []string{"model-build experiment", "ml " + old, "offline experiment", "ml offline experiment " + action} {
				if !localstate.Denied(current, []string{rule}) || localstate.Denied("model-build ct list", []string{rule}) {
					t.Errorf("incorrect scope for %q", rule)
				}
			}
			var checks atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/cli-permission/api/v1/access/check" {
					t.Error("unexpected API call", r.URL)
					http.NotFound(w, r)
					return
				}
				switch readRequest(t, r)["command"] {
				case "ml " + current:
					fmt.Fprint(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
				case "ml " + old:
					checks.Add(1)
					fmt.Fprint(w, `{"allowed":false,"reason":"COMMAND_DISABLED"}`)
				default:
					t.Error("unexpected permission check")
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			if code, _, stderr := run(t, paths, "model-build", "experiment", action); code != 2 || !strings.Contains(stderr, "ml model-build exp") {
				t.Fatal("expected migration hint", code, stderr)
			}
			args := strings.Fields(current)
			if action == "clone" {
				args = append(args, "source", "--name", "copy", "--yes")
			}
			if code, _, stderr := run(t, paths, args...); code == 0 || checks.Load() != 1 || !strings.Contains(stderr, "服务端拒绝命令") {
				t.Fatal(code, checks.Load(), stderr)
			}
		})
	}
}

func TestOfflineTrialList(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	t.Setenv("COLUMNS", "260")
	const id = "12345678-1234-1234-1234-123456789012"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			fmt.Fprint(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
		case offlinePrefix:
			q := r.URL.Query()
			if r.Method != "GET" || q.Get("businessId") != "business-real" || q.Get("projectId") != "p+1" || q.Get("pageIndex") != "1" || q.Get("pageSize") != "10" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL)
			}
			for _, k := range strings.Fields("experimentNameRef experimentType creator updater latestJobStatus trafficType aimodule") {
				if !q.Has(k) || q.Get(k) != "" {
					t.Errorf("expected empty %s: %v", k, q)
				}
			}
			fmt.Fprint(w, `{"result":{"code":0,"total":4,"count":15,"data":[
 {"experimentId":"`+id+`","experimentName":"trial-a","associateContinuousTrainName":"ct-a","experimentType":"batch","creator":"alice","updater":"bob","createTime":"2026-12-15T11:11:20.000Z","updateTime":"2026-12-15T20:00:00.000+00:00","latestJobPeriod":"20261008-000000","latestJobStatus":"INIT","description":"demo","extra":1},
 {"experimentName":"trial-b","associateContinuousTrainName":"","experimentType":"stream","latestJobStatus":"QUEUE_TIMEOUT"},
 {"experimentName":"trial-c","associateContinuousTrainName":null,"latestJobStatus":"NEW_STATUS"},
 {"experimentName":"trial-d","hasContinuousTraining":true}]}}`)
		default:
			t.Errorf("unexpected URL: %s", r.URL)
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	base := strings.Fields(localstate.ModelBuildTrialList)
	for _, args := range [][]string{nil, {"  "}, {"p", "q"}, {"p", "--agent", "-o", "json"}, {"p", "-A"}, {"p", "--page", "0"}} {
		if code, _, _ := run(t, paths, append(base, args...)...); code == 0 {
			t.Errorf("accepted %v", args)
		}
	}
	args := append(base, "p+1")
	code, out, stderr := run(t, paths, args...)
	if code != 0 || stderr != "" {
		t.Fatal(code, out, stderr)
	}
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "trial-") {
			continue
		}
		cells := strings.Split(line, "│")
		if len(cells) != 14 {
			t.Fatal(line)
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if cells[2] == "trial-a" {
			if strings.Join(cells[1:13], "|") != id+"|trial-a|是|ct-a|批式|alice|bob|2026-12-15 19:11:20|2026-12-16 04:00:00|20261008-000000|初始状态|demo" {
				t.Fatal(line)
			}
		} else if cells[3] != "否" || cells[4] != "-" {
			t.Fatal(line)
		}
	}
	for _, want := range []string{id, "┃ Trial ID（experimentId）", "trial-a", "trial-b", "trial-c", "trial-d", "流式", "排队失败", "NEW_STATUS"} {
		if !strings.Contains(out, want) {
			t.Fatal(out)
		}
	}
	for _, flags := range [][]string{{"--agent"}, {"-o", "json"}} {
		code, out, stderr := run(t, paths, append(args, flags...)...)
		var v struct {
			Items  []map[string]any
			Fields map[string]string
			Total  int
		}
		if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &v) != nil || v.Total != 15 || len(v.Items) != 4 {
			t.Fatal(out, stderr)
		}
		for i, row := range v.Items {
			if row["hasContinuousTraining"] != (i == 0) || row["extra"] != nil {
				t.Fatal(out)
			}
		}
		if v.Items[0]["experimentType"] != "batch" || v.Items[0]["latestJobStatus"] != "INIT" || v.Items[0]["associateContinuousTrainName"] != "ct-a" {
			t.Fatal(out)
		}
		if flags[0] == "--agent" {
			if v.Fields["experimentId"] != "Trial ID" || v.Fields["latestJobStatus"] != continuousNodeStatuses.FieldDesc("状态") || !strings.Contains(v.Fields["experimentType"], "stream=流式") || !strings.Contains(v.Fields["hasContinuousTraining"], "false=否") {
				t.Fatal(out)
			}
		} else if v.Items[1]["associateContinuousTrainName"] != "" || v.Items[2]["associateContinuousTrainName"] != nil || v.Items[0]["createTime"] != "2026-12-15T11:11:20.000Z" {
			t.Fatal(out)
		}
	}
}
