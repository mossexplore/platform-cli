package command

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func allowResponse(user, env, origin any) string {
	return fmt.Sprintf(`{"protocol":"2","allowed":true,"require_confirm":false,"username":%q,"environment":%q,"command_policy":{"environment":%q,"platform_origin":%q,"revision":0,"risk_level":"unknown","confirm":[],"deny":[]}}`, user, env, env, origin)
}
func allowPreview(r *http.Request) string {
	return allowResponse("preview-user", "preview", "http://"+r.Host)
}

func TestManualConfirmationLine(t *testing.T) {
	for _, line := range []string{"yes\n", "yes\r\n", "y\n", "Yes\n", "YES\n", "yes \n", " yes\n", "\n", "yes", "", "yes\r\r\n", "y\nyes\n", strings.Repeat("x", 300) + "\n"} {
		got, err := readApproval(context.Background(), strings.NewReader(line))
		want := line == "yes\n" || line == "yes\r\n"
		if (got == "approved") != want || (err == nil) != want {
			t.Errorf("%q: %s %v", line, got, err)
		}
	}
	in, out := io.Pipe()
	defer out.Close()
	defer in.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := readApproval(ctx, in); !errors.Is(err, platform.Expired) {
		t.Fatal(err)
	}
}
func TestControlledChannelSignals(t *testing.T) {
	t.Setenv("DSH_SHELL", "1")
	t.Setenv("DSH_SESSION_ID", "one")
	for _, scope := range []localstate.SessionScope{{Mode: localstate.SessionModeEnv, ID: "one"}, {Mode: localstate.SessionModeGlobal}, {Mode: localstate.SessionModeDSH, ID: "two"}} {
		if (Options{}).executionChannel(scope) != "unknown" {
			t.Fatal("conflicting DSH signals cannot fall back to terminal")
		}
	}
	t.Setenv("ML_SESSION_ID", "other")
	if (Options{}).executionChannel(localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "one"}) != "unknown" {
		t.Fatal("session override")
	}
}

func TestControlledBusinessBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, args, code string
		writes, prompts  int
	}{
		{"approve", "train delete fixture-task --yes", "", 1, 1},
		{"reject", "train delete fixture-task -y", "USER_CONFIRMATION_REJECTED", 0, 1},
		{"revoke", "train delete fixture-task --yes", "EXECUTION_CHANNEL_DENIED", 0, 1},
		{"bad-ack", "train delete fixture-task --yes", "CONFIRM_REPORT_FAILED", 0, 1},
		{"expired", "train delete fixture-task --yes", "USER_CONFIRMATION_EXPIRED", 0, 1},
		{"changed", "train delete fixture-task --yes", "CONFIRM_SCOPE_CHANGED", 0, 1},
		{"legacy", "train delete fixture-task --yes", "CLI_PROTOCOL_UNSUPPORTED", 0, 0},
		{"contradict", "component-pkg list", "CLI_PROTOCOL_UNSUPPORTED", 0, 0},
		{"unknown", "train delete fixture-task --yes", "EXECUTION_CHANNEL_DENIED", 0, 0},
		{"disabled", "component-pkg list", "CONTROLLED_COMMAND_DENIED", 0, 0},
		{"dsh-allow", "component-pkg list --page 2", "", 1, 0},
		{"dsh-approve", "component-pkg list -A", "", 1, 1},
		{"dsh-deny", "component-pkg list", "CONTROLLED_COMMAND_DENIED", 0, 0},
		{"dsh-reject", "component-pkg list", "USER_CONFIRMATION_REJECTED", 0, 1},
		{"query", "component-pkg list", "USER_CONFIRMATION_REJECTED", 0, 1},
		{"jupyter", "jupyter exec -- python -c password=fixturesecret", "USER_CONFIRMATION_REJECTED", 0, 1},
		{"stdin", "jupyter files write target.py --stdin --overwrite", "USER_CONFIRMATION_REJECTED", 0, 1},
		{"batch", "train cancel fixture-task --yes", "EXECUTION_CHANNEL_DENIED", 1, 1},
		{"preview", "model-build exp clone source --name new --dry-run", "", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			channel := "terminal"
			if strings.HasPrefix(tc.name, "dsh-") {
				channel = "dsh"
				t.Setenv("DSH_SHELL", "1")
				t.Setenv("DSH_SESSION_ID", "policy-test")
			}
			var checks, writes, prompts int
			var invocation string
			var events []string
			ids := map[string]bool{}
			deadline := time.Now().UTC().Add(9 * time.Minute).Format(time.RFC3339)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				assertBusinessHeader(t, r)
				if strings.HasPrefix(r.URL.Path, "/cli-permission/") {
					if r.Header.Get("X-CLI-Protocol-Version") != "2" || r.Header.Get("Cookie") != "" || r.Header.Get("X-CLI-Installation-ID") == "" {
						t.Error("invalid permission headers")
					}
					id := r.Header.Get("X-Request-ID")
					if id == "" || ids[id] {
						t.Error("request id reused")
					}
					ids[id] = true
					if invocation == "" {
						invocation = r.Header.Get("X-CLI-Invocation-ID")
					}
					if invocation == "" || r.Header.Get("X-CLI-Invocation-ID") != invocation {
						t.Error("wrong invocation")
					}
					body := readRequest(t, r)
					if tc.name == "jupyter" && strings.HasSuffix(r.URL.Path, "/access/check") {
						if body["full_command"] != "ml --agent "+tc.args {
							t.Error("missing inline argument in access audit")
						}
						delete(body, "full_command")
					}
					if strings.Contains(fmt.Sprint(body), "fixturesecret") {
						t.Error("input leaked outside the explicit audit argument")
					}
					if strings.HasSuffix(r.URL.Path, "confirm-report") {
						if body["invocation_id"] != invocation || body["confirmation_id"] != "single" || body["channel"] != channel {
							t.Error("wrong report scope")
						}
						event := body["decision"]
						if event == nil {
							event = body["execution_status"]
						}
						events = append(events, fmt.Sprint(event))
						if tc.name == "batch" && event == "partial" && (body["succeeded"] != float64(1) || body["not_executed"] != float64(1)) {
							t.Errorf("bad partial counts %v", body)
						}
						if tc.name == "expired" {
							w.WriteHeader(410)
							return
						}
						if tc.name == "bad-ack" {
							fmt.Fprint(w, `{"recorded":false}`)
							return
						}
						fmt.Fprint(w, `{"recorded":true}`)
						return
					}
					if tc.name == "unknown" {
						if body["execution_channel"] != "unknown" {
							t.Errorf("unverified host reported %v", body["execution_channel"])
						}
						fmt.Fprint(w, `{"allowed":false,"reason":"EXECUTION_CHANNEL_DENIED","username":"preview-user","environment":"preview"}`)
						return
					}
					if body["execution_channel"] != channel {
						t.Errorf("wrong channel %v", body["execution_channel"])
					}
					command := body["command"].(string)
					if tc.name == "preview" && command != "ml model-build exp clone" {
						fmt.Fprint(w, allowPreview(r))
						return
					}
					checks++
					if tc.name == "legacy" {
						fmt.Fprint(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
						return
					}
					if tc.name == "dsh-allow" {
						fmt.Fprint(w, allowPreview(r))
						return
					}
					if tc.name == "disabled" || tc.name == "dsh-deny" {
						fmt.Fprint(w, `{"allowed":false,"reason":"CONTROLLED_COMMAND_DENIED"}`)
						return
					}
					if (tc.name == "revoke" && checks > 1) || (tc.name == "batch" && writes > 0) {
						fmt.Fprint(w, `{"allowed":false,"reason":"EXECUTION_CHANNEL_DENIED"}`)
						return
					}
					reason := "CONFIRM_REQUIRED"
					grant := 3
					if checks > 1 {
						reason = "CONFIRM_APPROVED"
						if body["confirmation_id"] != "single" || body["grant_revision"] != float64(3) || body["policy_revision"] != float64(4) {
							t.Errorf("missing recheck binding %v", body)
						}
						if tc.name == "changed" {
							grant++
						}
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"protocol": "2", "allowed": true, "require_confirm": tc.name != "contradict", "reason": reason, "command": command, "username": "preview-user", "environment": "preview", "business_id": "business-real", "execution_channel": channel, "confirmation_id": "single", "grant_revision": grant, "expires_at": deadline, "command_policy": map[string]any{"revision": 4, "environment": "preview", "platform_origin": "http://" + r.Host, "risk_level": "unknown", "deny": []string{}, "confirm": []string{command}}})
					return
				}
				if r.Header.Get("X-CLI-Protocol-Version") != "1" {
					t.Error("protocol leaked to business request")
				}
				switch r.URL.Path {
				case componentPackagePrefix + "queryList":
					if checks == 0 || (tc.name == "dsh-approve" && (checks < 2 || strings.Join(events, ",") != "approved,executing")) {
						t.Errorf("premature query: %v %d", events, checks)
					}
					writes++
					fmt.Fprint(w, `{"result":{"code":0,"count":0,"componentPkgs":[]}}`)
				case trainFixtureList:
					fmt.Fprint(w, `{"result":{"code":0,"count":1,"taskInfos":[{"taskId":"fixture-task","taskType":"train","taskName":"目标","teamId":"team","businessId":"business-real"}]}}`)
				case "/ai/backend/mtp/traintask/queryJobInstanceByTaskId":
					fmt.Fprint(w, `{"result":{"code":0,"count":2,"jobs":[{"taskName":"目标","jobId":"job1"},{"taskName":"目标","jobId":"job2"}]}}`)
				case offlinePrefix + "/project/source":
					fmt.Fprint(w, `{"result":{"code":0,"data":{"projectId":"source","projectName":"source-name","businessId":"business-real","configName":"source-config"}}}`)
				case "/ai/backend/modelDev/modelTrain/v2/delete", "/ai/backend/mtp/train/cancelMultiInstanceTask":
					if strings.Join(events, ",") != "approved,executing" || checks < 3 {
						t.Errorf("premature write: %v %d", events, checks)
					}
					writes++
					fmt.Fprint(w, `{"result":{"code":0,"des":"ok"}}`)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					w.WriteHeader(500)
				}
			}))
			defer server.Close()
			manager := "mlops"
			if tc.name == "preview" {
				manager = "wiserec"
			}
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, manager, server.URL)
			if channel == "dsh" {
				paths = paths.WithSession(localstate.DetectSessionScope(nil))
				if _, err := paths.UseEnvironment("preview"); err != nil {
					t.Fatal(err)
				}
			}
			saveState(t, paths, server.URL)
			if tc.name == "dsh-approve" {
				setTestAdminRole(t, paths, true, false)
			}
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), Options{
				Args: append([]string{"--agent"}, strings.Fields(tc.args)...), Version: "1.2.3",
				Paths: func() (localstate.Paths, error) { return paths, nil },
				Stdin: strings.NewReader("yes\nfixturesecret"), Stdout: &stdout, Stderr: &stderr,
				// The CI worker's real ancestor chain may be incomplete. Model both outcomes.
				checkShell: func() bool { return tc.name != "unknown" },
				confirmControlled: func(ctx context.Context, q platform.Challenge) (string, error) {
					mu.Lock()
					defer mu.Unlock()
					prompts++
					if channel == "dsh" && (q.Channel != "dsh" || q.Command != "ml component-pkg list" || (tc.name == "dsh-approve" && !strings.Contains(q.Title, "全部租户"))) {
						t.Errorf("unexpected prompt %+v", q)
					}
					text := (approvalCard{columns: 79}).render(q, strings.Fields(q.Display), "")
					if remaining, _ := ctx.Deadline(); time.Until(remaining) < 8*time.Minute || strings.Contains(text, "fixturesecret") || !strings.Contains(text, "等待确认") || !strings.Contains(text, "[preview环境]") {
						t.Errorf("invalid prompt %s", text)
					}
					if tc.name == "batch" && len(q.Items) != 2 {
						t.Error("missing target list")
					}
					if tc.name == "stdin" && !strings.Contains(q.Impact, "SHA256") {
						t.Error("write summary not prepared")
					}
					switch tc.name {
					case "reject", "dsh-reject", "query", "jupyter", "stdin":
						return "rejected", rejected
					}
					return "approved", nil
				}})
			mu.Lock()
			defer mu.Unlock()
			if writes != tc.writes || prompts != tc.prompts || ((code == 0) != (tc.code == "")) || !strings.Contains(stdout.String(), tc.code) || !json.Valid(stdout.Bytes()) {
				t.Fatalf("code=%d prompts=%d writes=%d events=%v stdout=%s stderr=%s", code, prompts, writes, events, stdout.String(), stderr.String())
			}
			if (tc.name == "approve" || tc.name == "dsh-approve") && strings.Join(events, ",") != "approved,executing,succeeded" {
				t.Fatal(events)
			}
			if tc.name == "preview" && strings.Join(events, ",") != "dry_run_exempt" {
				t.Fatal(events)
			}
			if tc.name == "batch" && strings.Join(events, ",") != "approved,executing,partial" {
				t.Fatal(events)
			}
		})
	}
}

const trainFixtureList = "/ai/backend/mtp/traintask/queryList"

func TestDynamicCardResponse(t *testing.T) {
	for _, change := range []string{"", "confirmation_id", "invocation_id", "protocol", "decision"} {
		t.Run("mismatch_"+change, func(t *testing.T) {
			q := platform.Challenge{ID: "test-confirmation", Invocation: "test-invocation", Deadline: time.Now().Add(time.Minute)}
			reply := map[string]string{"confirmation_id": q.ID, "invocation_id": q.Invocation, "protocol": confirmationProtocol, "decision": "approved"}
			if change != "" {
				reply[change] = "unknown"
			}
			var wire bytes.Buffer
			if err := json.NewEncoder(&wire).Encode(reply); err != nil {
				t.Fatal(err)
			}
			decision, err := exchangeDynamic(context.Background(), &wire, "A", q)
			if (err == nil) != (change == "") || (decision == "approved") != (change == "") {
				t.Fatal(decision, err)
			}
		})
	}
}

// Exercise the same wire exchange locally without claiming Windows PID validation.
func TestUnixPluginPipe(t *testing.T) {
	path := os.Getenv("WISEREC_TEST_PIPE")
	if runtime.GOOS == "windows" || !strings.HasPrefix(path, "/tmp/wiserec-test-") {
		t.Skip("run via confirmation.test.mjs")
	}
	checkPluginPipe(t, func() (io.ReadWriteCloser, error) { return net.DialTimeout("unix", path, time.Second) })
}

func checkPluginPipe(t *testing.T, connect func() (io.ReadWriteCloser, error)) {
	t.Helper()
	dynamic, err := connect()
	if err != nil {
		t.Fatal(err)
	}
	defer dynamic.Close()
	decision, err := exchangeDynamic(context.Background(), dynamic, "A", platform.Challenge{
		Invocation: rand.Text(), ID: rand.Text(), Command: "ml train cancel", Environment: "custom", Platform: "mlops", Risk: "non_production",
		Username: "alice", BusinessID: "biz", Tenant: "tenant", Deadline: time.Now().Add(time.Minute),
		Plan: platform.Plan{Title: "允许取消训练任务吗？", Display: "ml train cancel task --yes", Target: "task", Impact: "取消两个实例", Items: []string{"run1", "run2"}},
	})
	if err != nil || decision != "approved" {
		t.Fatal(decision, err)
	}
}
