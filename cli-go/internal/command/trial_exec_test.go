package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestTrialExecution(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	t.Setenv("COLUMNS", "80")
	const job = "17914301947249c738-d089-4f5b-a383-784807f56ec6"
	const prefix = "ml model-build exp trial exec "
	for _, tc := range []struct {
		args   string
		checks []string
		want   string
	}{
		{"list trial-id", []string{"list"}, job},
		{"list trial-id --status FAILED --agent", []string{"list"}, "Trial ID"},
		{"detail " + job + " --agent", []string{"detail"}, "Trial 名称"},
		{"detail " + job + " --mermaid", []string{"detail"}, "mermaid"},
		{"detail latest trial-id --agent", []string{"detail latest", "list", "detail"}, "trial-demo"},
		{"detail latest empty", []string{"detail latest", "list", "detail"}, "暂无执行记录"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			checks := make(chan string, 10)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					checks <- fmt.Sprint(readRequest(t, r)["command"])
					fmt.Fprint(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
				case "/ai/backend/pipeline/job/list":
					data := readRequest(t, r)["data"].(map[string]any)
					if data["businessId"] != "business-real" || r.Method != "POST" {
						t.Error(data)
					}
					if strings.Contains(tc.args, "latest") {
						if data["pageSize"] != float64(1) || data["sortField"] != "startPeriod" || data["sortOrder"] != "desc" || !reflect.DeepEqual(data["statusList"], []any{"RUNNING", "COMPLETED", "FAILED", "CANCELED"}) {
							t.Error(data)
						}
					} else if strings.Contains(tc.args, "FAILED") && !reflect.DeepEqual(data["statusList"], []any{"FAILED"}) {
						t.Error(data)
					}
					if data["experimentId"] == "empty" {
						fmt.Fprint(w, `{"result":{"code":0,"data":[]}}`)
						return
					}
					if data["experimentId"] != "trial-id" {
						t.Error(data)
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":[{"experimentJobId":"`+job+`","status":"FAILED"}]}}`)
				case continuousTrainingListPath + "/job/" + job:
					fmt.Fprint(w, `{"result":{"code":0,"data":{"experimentId":"trial-id","experimentName":"trial-demo","status":"FAILED","nodes":[{"id":"node","jobId":"worker","taskStatus":"FAILED"}],"edges":[],"stages":[{"id":"stage-model-training","childIds":["node"]}]}}}`)
				case continuousOutputPath:
					fmt.Fprint(w, `{"result":{"code":0,"data":[]}}`)
				case continuousElapsedPath:
					fmt.Fprint(w, `{"result":{"code":0,"data":{"task":[{"beginTime":1797245600000,"statusTime":1797245600001}]}}}`)
				default:
					t.Errorf("unexpected %s", r.URL)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, strings.Fields(string(trialExec)+" "+tc.args)...)
			if code != 0 || stderr != "" || !strings.Contains(out, tc.want) || strings.Contains(out, "持续训练") {
				t.Fatal(code, out, stderr)
			}
			if tc.args == "list trial-id" {
				assertExecutionIDColumn(t, out, job)
			}
			if len(checks) != len(tc.checks) {
				t.Fatal(len(checks))
			}
			for _, check := range tc.checks {
				if got := <-checks; got != prefix+check {
					t.Fatal(got)
				}
			}
			if strings.Contains(tc.args, "--agent") {
				if !json.Valid([]byte(out)) || !strings.Contains(out, `"experimentId":"trial-id"`) {
					t.Fatal(out)
				}
				if strings.HasPrefix(tc.args, "detail") && (!strings.Contains(out, `"elapsedTime":1`) || !strings.Contains(out, `"jobId":"worker"`)) {
					t.Fatal(out)
				}
			}
		})
	}
}

func TestTrialExecutionValidationAndPermissions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cli-permission/api/v1/access/check" {
			t.Errorf("unexpected request %s", r.URL)
			return
		}
		command := readRequest(t, r)["command"]
		if command == "ml model-build exp trial exec detail" {
			fmt.Fprint(w, `{"allowed":false,"reason":"detail-denied"}`)
			return
		}
		fmt.Fprint(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	for _, args := range []string{"list", "list --name demo", "list t --page-size 101", "list t --status TIMEOUT", "detail latest", "detail latest --name demo", "detail latest t --agent --mermaid", "detail j --agent --output-dir dir", "logs show j"} {
		if code, _, stderr := run(t, paths, strings.Fields(string(trialExec)+" "+args)...); code != 2 {
			t.Error(args, code, stderr)
		}
	}
	for _, args := range []string{"detail latest t --agent", "logs show j n --agent"} {
		if code, out, stderr := run(t, paths, strings.Fields(string(trialExec)+" "+args)...); code == 0 || !strings.Contains(out+stderr, "未获授权") {
			t.Error(args, code, out, stderr)
		}
	}
}
