package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestCompositeReadConfirmation(t *testing.T) {
	const main = "ml model-build ct exec list"
	const lookup = "ml model-build ct list"
	for _, tc := range []struct {
		name, rule             string
		wantPrompts, wantCalls int
	}{
		{"both", "ml model-build", 1, 2},
		{"dsh", "ml model-build", 1, 2},
		{"only lookup", lookup, 1, 2},
		{"only parent", main, 1, 2},
		{"rejected", "ml model-build", 1, 0},
		{"denied", "ml model-build", 0, 0},
		{"revoked", "ml model-build", 1, 0},
		{"changed", "ml model-build", 1, 0},
		{"no lookup", "ml model-build", 1, 1},
		{"retry", "ml model-build", 2, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			channel := "terminal"
			if tc.name == "dsh" {
				channel = "dsh"
				t.Setenv("DSH_SHELL", "1")
				t.Setenv("DSH_SESSION_ID", "approval-test")
			}
			var mu sync.Mutex
			prompts, calls := 0, 0
			decisions := map[string]string{}
			ids := map[string]string{}
			deadline := time.Now().UTC().Add(9 * time.Minute).Format(time.RFC3339)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				assertBusinessHeader(t, r)
				invocation := r.Header.Get("X-CLI-Invocation-ID")
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					body := readRequest(t, r)
					path := fmt.Sprint(body["command"])
					if path != main && (path != lookup || tc.name == "no lookup") {
						t.Errorf("unexpected command: %s", path)
					}
					_, again := body["confirmation_id"]
					if path == lookup && (tc.name == "denied" || tc.name == "revoked" && again) {
						fmt.Fprint(w, `{"allowed":false,"reason":"COMMAND_DISABLED"}`)
						return
					}
					required := path == tc.rule || tc.rule == "ml model-build"
					response := map[string]any{"protocol": "2", "allowed": true, "require_confirm": required, "command": path, "username": "preview-user", "environment": "preview", "command_policy": map[string]any{"revision": 4, "environment": "preview", "platform_origin": "http://" + r.Host, "risk_level": "unknown", "deny": []string{}, "confirm": []string{tc.rule}}}
					if required {
						key := invocation + path
						if !again {
							if ids[key] != "" {
								t.Error("duplicate challenge")
							}
							ids[key] = fmt.Sprintf("id-%d", len(ids))
						}
						id := ids[key]
						response["reason"] = "CONFIRM_REQUIRED"
						response["confirmation_id"] = id
						response["execution_channel"] = channel
						response["business_id"] = "business-real"
						response["expires_at"] = deadline
						response["grant_revision"] = 3
						if path == lookup && tc.name == "changed" && again {
							response["grant_revision"] = 4
						}
						if again {
							if id == "" || body["confirmation_id"] != id || decisions[id] != "approved" {
								t.Errorf("unbound recheck %v", body)
							}
							response["reason"] = "CONFIRM_APPROVED"
						}
					}
					_ = json.NewEncoder(w).Encode(response)
				case "/cli-permission/api/v1/access/confirm-report":
					body := readRequest(t, r)
					id := fmt.Sprint(body["confirmation_id"])
					if id != ids[invocation+fmt.Sprint(body["command"])] {
						t.Error("wrong confirmation scope")
					}
					if decision, ok := body["decision"].(string); ok {
						if decisions[id] != "" {
							t.Error("duplicate decision")
						}
						decisions[id] = decision
					}
					fmt.Fprint(w, `{"recorded":true}`)
				case continuousTrainingListPath:
					calls++
					fmt.Fprint(w, `{"result":{"code":0,"data":[{"experimentId":"id","experimentName":"demo"}],"count":1}}`)
				case "/ai/backend/pipeline/job/list":
					calls++
					fmt.Fprint(w, `{"result":{"code":0,"data":[],"count":0}}`)
				default:
					t.Errorf("unexpected request %s", r.URL)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			if channel == "dsh" {
				paths = paths.WithSession(localstate.DetectSessionScope(nil))
				if _, err := paths.UseEnvironment("preview"); err != nil {
					t.Fatal(err)
				}
			}
			saveState(t, paths, server.URL)
			args := strings.Fields("model-build ct exec list --name demo --agent")
			if tc.name == "no lookup" {
				args = strings.Fields("model-build ct exec list id --agent")
			}
			runs := 1
			if tc.name == "retry" {
				runs = 2
			}
			for range runs {
				var out, stderr bytes.Buffer
				code := Run(context.Background(), Options{Args: args, Version: "1.2.3", Paths: func() (localstate.Paths, error) { return paths, nil }, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &stderr, checkShell: func() bool { return true },
					confirmControlled: func(_ context.Context, q platform.Challenge) (string, error) {
						mu.Lock()
						defer mu.Unlock()
						prompts++
						showLookup := tc.name != "no lookup" && tc.rule != main
						if q.Channel != channel || q.Command != main || !strings.Contains(q.Display, main) || strings.Contains(q.Impact, lookup) != showLookup || (showLookup && ids[q.Invocation+lookup] == "") {
							t.Errorf("wrong approval scope %+v", q)
						}
						if tc.name == "rejected" {
							return "rejected", rejected
						}
						return "approved", nil
					}})
				if (code == 0) != (tc.wantCalls > 0) {
					t.Fatalf("code %d: %s %s", code, out.String(), stderr.String())
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if prompts != tc.wantPrompts || calls != tc.wantCalls {
				t.Fatalf("prompts %d business calls %d", prompts, calls)
			}
			if len(ids) != len(decisions) {
				t.Fatalf("missing decisions %v %v", ids, decisions)
			}
			if tc.name == "rejected" {
				for _, value := range decisions {
					if value != "rejected" {
						t.Error(decisions)
					}
				}
			}
		})
	}
}
