package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mattn/go-runewidth"
	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func TestContinuousExecList(t *testing.T) {
	const id = "1796875608bd9ead56-7eb7-4e52-b2eb-9ed77246a069"
	const row = `{"experimentId":"exp","experimentJobId":"` + id + `","status":"COMPLETED","startPeriod":"20261214-000000","endPeriod":"20261215-000000","actionType":"triger","intervalType":"MINUTE","periodStep":0,"periodPolicy":"batch","createTime":1797177606000,"statusTime":1797207804000,"beginTime":1797177605000,"extra":42}`
	for _, tc := range []struct {
		name, args, data string
		total            int
	}{
		{"table", "exp", "[" + row + "]", 56},
		{"mixed", "exp", `[{"experimentJobId":"short","status":"WAIT"},` + row + "]", 2},
		{"filtered", "exp --page 2 --page-size 100 --status WAIT --status FAILED --status WAIT --sort-field createTime --sort-order desc --agent", "[" + row + "]", 101},
		{"raw", "exp -o json", "[" + row + "]", 56},
		{"empty", "--name demo --agent", "[]", 0},
		{"fallback", "exp --agent", "[" + row + "]", 0},
		{"unknown", "exp", `[{"status":"TIMEOUT","actionType":"new-action","intervalType":null,"periodPolicy":"stream"}]`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ML_AGENT", "")
			t.Setenv("COLUMNS", "240")
			if tc.name == "mixed" {
				t.Setenv("COLUMNS", "80")
			}
			var calls, access atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					checks := []string{"ml model-build ct exec list", "ml model-build ct list"}
					assertAccess(t, w, r, checks[access.Add(1)-1])
				case continuousTrainingListPath:
					if tc.name != "empty" || r.URL.Query().Get("experimentNameRef") != "demo" || access.Load() != 2 {
						t.Errorf("unexpected name lookup: %s", r.URL)
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":[{"experimentId":"exp","experimentName":"demo"}],"count":1}}`)
				case "/ai/backend/pipeline/job/list":
					calls.Add(1)
					body := readRequest(t, r)
					want := map[string]any{"businessId": "business-real", "experimentId": "exp", "pageIndex": float64(1), "pageSize": float64(10), "sortField": "", "sortOrder": "", "statusList": []any{}}
					if tc.name == "filtered" {
						want["pageIndex"], want["pageSize"] = float64(2), float64(100)
						want["sortField"], want["sortOrder"], want["statusList"] = "createTime", "desc", []any{"WAIT", "FAILED"}
					}
					if r.Method != "POST" || body["version"] != "1.0" || !reflect.DeepEqual(body["data"], want) || len(body["meta"].(map[string]any)["uuid"].(string)) != 36 {
						t.Errorf("request %v", body)
					}
					fmt.Fprintf(w, `{"result":{"code":0,"data":%s,"total":10,"count":%d},"additional":true}`, tc.data, tc.total)
				default:
					t.Errorf("unexpected request %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, append([]string{"model-build", "ct", "exec", "list"}, strings.Fields(tc.args)...)...)
			if code != 0 || calls.Load() != 1 || stderr != "" {
				t.Fatal(code, out, stderr)
			}
			switch tc.name {
			case "table", "mixed":
				assertExecutionIDColumn(t, out, id)
				if tc.name == "mixed" {
					if strings.Count(out, id) != 1 || !strings.Contains(out, "short") || !strings.Contains(out, "执行完成") {
						t.Fatal(out)
					}
					return
				}
				for _, want := range []string{id, "执行完成", "20261214-000000", "20261215-000000", "触发器", "分钟", "批式并行", "2026-12-14 00:00:06", "2026-12-14 08:23:24", "共 56 条"} {
					if !strings.Contains(out, want) {
						t.Fatalf("missing %s in %s", want, out)
					}
				}
			case "unknown":
				if !strings.Contains(out, "超时") || !strings.Contains(out, "new-action") || !strings.Contains(out, "流式") {
					t.Fatal(out)
				}
			case "raw":
				if !json.Valid([]byte(out)) || !strings.Contains(out, "additional") || !strings.Contains(out, "extra") {
					t.Fatal(out)
				}
			default:
				var v struct {
					Pagination                         string
					PageIndex, PageSize, ReturnedCount int
					Total                              *int
					Items                              []map[string]any
					Fields                             map[string]string
				}
				if json.Unmarshal([]byte(out), &v) != nil || v.Pagination != "paged" || v.Items == nil || len(v.Items) != v.ReturnedCount {
					t.Fatal(out)
				}
				if tc.name == "empty" {
					if len(v.Items) != 0 || v.Total == nil || *v.Total != 0 {
						t.Fatal(out)
					}
					return
				}
				if tc.name == "fallback" && v.Total != nil {
					t.Fatal(out)
				}
				if tc.name == "filtered" && (v.Total == nil || *v.Total != 101 || v.PageIndex != 2 || v.PageSize != 100) {
					t.Fatal(out)
				}
				if len(v.Items) != 1 || v.Items[0]["status"] != "COMPLETED" || v.Items[0]["createTime"] != float64(1797177606000) || v.Items[0]["periodStep"] != float64(0) || v.Items[0]["experimentId"] != "exp" || v.Items[0]["extra"] != nil {
					t.Fatal(out)
				}
				display, ok := v.Items[0]["display"].(map[string]any)
				if !ok || display["status"] != "执行完成" || display["createTime"] != "2026-12-14 00:00:06" {
					t.Fatal(out)
				}
				for key, want := range map[string]string{"status": "COMPLETED=执行完成", "actionType": "triger=触发器", "periodPolicy": "batch=批式并行", "intervalType": "MINUTE=分钟"} {
					if !strings.Contains(v.Fields[key], want) {
						t.Fatal(out)
					}
				}
			}
		})
	}
}

func TestContinuousExecArguments(t *testing.T) {
	for _, args := range []string{"", "exp --name x", "exp --page 0", "exp --page-size 101", "exp --page-size 0", "exp --status TIMEOUT", "exp --sort-field beginTime", "exp --sort-order descend"} {
		cmd := trainingExec.list(Options{}, nil)
		if err := cmd.ParseFlags(strings.Fields(args)); err != nil {
			t.Fatal(err)
		}
		if cmd.Args(cmd, cmd.Flags().Args()) == nil {
			t.Errorf("accepted %q", args)
		}
	}
	for _, args := range []string{"exp --status INIT --status RUNNING --status WAIT --status COMPLETED --status FAILED --status CANCELED", "exp --sort-order asc", "exp --sort-field endPeriod", "exp --sort-field startPeriod", "exp --sort-field statusTime"} {
		cmd := trainingExec.list(Options{}, nil)
		if err := cmd.ParseFlags(strings.Fields(args)); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Args(cmd, cmd.Flags().Args()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestContinuousExecDetailByID(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			assertAccess(t, w, r, "ml model-build ct exec detail")
		case continuousTrainingListPath + "/job/job-id":
			calls.Add(1)
			fmt.Fprint(w, `{"result":{"code":0,"data":{"experimentId":"exp","experimentName":"demo","status":"RUNNING","createTime":"2026-12-14T10:52:14.000Z","nodes":[{"id":"node"}]}}}`)
		case continuousElapsedPath:
			body := readRequest(t, r)
			if !reflect.DeepEqual(body["data"], map[string]any{"businessId": "business-real", "experimentId": "exp", "experimentJobId": "job-id"}) {
				t.Error(body)
			}
			http.NotFound(w, r)
		case continuousOutputPath:
			if r.URL.Query().Get("runId") != "job-id" {
				t.Error(r.URL)
			}
			fmt.Fprint(w, `{"result":{"code":0,"data":[{"modelName":"demo-model"}]}}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	code, out, stderr := run(t, paths, "model-build", "ct", "exec", "detail", "job-id", "--agent")
	var raw struct {
		Execution map[string]any `json:"execution"`
	}
	want := map[string]any{"status": "RUNNING", "createTime": "2026-12-14T10:52:14.000Z", "statusTime": nil, "beginTime": nil, "endTime": nil, "elapsedTime": nil}
	if stderr != "" || json.Unmarshal([]byte(out), &raw) != nil || !reflect.DeepEqual(raw.Execution, want) {
		t.Fatal(out, stderr)
	}
	if code != 0 || calls.Load() != 1 || !strings.Contains(out, `"experimentJobId":"job-id"`) || !strings.Contains(out, `"experimentId":"exp"`) || !strings.Contains(out, "demo-model") {
		t.Fatal(code, out, stderr)
	}
}

func TestContinuousExecPolicyAndHelp(t *testing.T) {
	for path, rule := range map[string]string{
		"model-build ct list":               "ml model-build continuous list",
		"model-build ct exec detail latest": "model-build continuous job latest",
		"model-build ct exec list":          "model-build continuous",
	} {
		if localstate.Denied(path, []string{rule}) || !localstate.Denied(path, []string{"ml model-build ct"}) {
			t.Errorf("incorrect policy match for %q and %q", rule, path)
		}
	}
	code, out, stderr := run(t, localstate.Paths{}, "model-build", "ct", "exec", "detail", "--help")
	if code != 0 || !strings.Contains(out, "ml model-build ct exec detail [OPTIONS] (JOB_ID | COMMAND [ARGS]...)") || !strings.Contains(out, "latest") {
		t.Fatal(code, out, stderr)
	}
}

func TestContinuousAliasRemoved(t *testing.T) {
	root := newRoot(Options{Version: "test"})
	if _, rest, err := root.Find([]string{"model-build", "continuous", "list"}); err == nil && len(rest) == 0 {
		t.Fatal("continuous alias still resolves")
	}
	if _, _, err := resolveTreeTarget(root, []string{"model-build", "continuous"}); err == nil {
		t.Fatal("tree still accepts continuous")
	}
}

func assertExecutionIDColumn(t *testing.T, out, id string) {
	t.Helper()
	lines := strings.Split(out, "\n")
	if !strings.HasPrefix(lines[0], "┏"+strings.Repeat("━", len(id)+2)+"┳") || !strings.Contains(out, "│ "+id+" │") {
		t.Fatal(out)
	}
	width := runewidth.StringWidth(lines[0])
	for _, line := range lines {
		if strings.HasPrefix(line, "│") && runewidth.StringWidth(line) != width {
			t.Fatalf("border width %d, row width %d:\n%s", width, runewidth.StringWidth(line), out)
		}
	}
}
