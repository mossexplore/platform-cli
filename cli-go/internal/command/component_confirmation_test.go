package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func TestComponentDSHGate(t *testing.T) {
	for _, env := range []string{"dev", "uat"} {
		t.Run(env, func(t *testing.T) {
			var checks, queries atomic.Int32
			var revoked atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("businessid") != "tenant-a" {
					t.Errorf("wrong business %q", r.Header.Get("businessid"))
				}
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					checks.Add(1)
					if revoked.Load() {
						fmt.Fprint(w, `{"allowed":false}`)
					} else {
						fmt.Fprint(w, allowResponse("alice", env, "http://"+r.Host))
					}
					return
				}
				if r.URL.Path != componentPackagePrefix+"queryList" {
					t.Errorf("unexpected route %s", r.URL.Path)
				}
				queries.Add(1)
				fmt.Fprint(w, `{"result":{"code":0,"count":0,"componentPkgs":[]}}`)
			}))
			defer server.Close()
			base := multiEnvFixture(t, server.URL, server.URL)
			if _, err := base.LoadOrInitializeConfig(); err != nil {
				t.Fatal(err)
			}
			saveSharedEnvState(t, base, env, server.URL, "alice")
			sess := base.WithSession(localstate.SessionScope{Mode: localstate.SessionModeDSH, ID: "session"})
			for _, args := range [][]string{{"env", "use", env}, {"business", "tenant-a"}} {
				if code, _, stderr := run(t, sess, args...); code != 0 {
					t.Fatal(stderr)
				}
			}
			for _, mode := range []string{"reject", "timeout", "unavailable", "approve", "revoke"} {
				checks.Store(0)
				queries.Store(0)
				revoked.Store(false)
				var out, stderr bytes.Buffer
				calls := 0
				code := Run(context.Background(), Options{Args: []string{"component-pkg", "list", "--name", "demo", "--type", "mix", "--page", "2", "--agent"}, Version: "1.2.3", Stdout: &out, Stderr: &stderr, Paths: func() (localstate.Paths, error) { return sess, nil },
					confirmComponents: func(ctx context.Context, q componentConfirmation) error {
						calls++
						if q.Output != "agent" || strings.Join(q.Explicit, ",") != "type,page" {
							t.Fatalf("missing display options %+v", q)
						}
						if checks.Load() != 1 || queries.Load() != 0 || q.Environment != env || q.Session != "session" || q.Type != "mix" || q.Name != "demo" || q.Page != 2 || q.Size != 10 || q.BusinessID != "tenant-a" || q.Username != "alice" || q.All {
							t.Fatalf("unexpected prompt %+v", q)
						}
						switch mode {
						case "reject":
							return &confirmationError{"USER_CONFIRMATION_REJECTED", "已拒绝"}
						case "timeout":
							return confirmationTimeout
						case "unavailable":
							return pluginRequired
						case "revoke":
							revoked.Store(true)
						}
						return nil
					}})
				if calls != 1 {
					t.Fatalf("%s prompts %d: %s %s", mode, calls, out.String(), stderr.String())
				}
				if mode == "approve" {
					if code != 0 || queries.Load() != 1 || checks.Load() != 2 {
						t.Fatal(code, out.String(), stderr.String())
					}
				} else if code == 0 || queries.Load() != 0 || !strings.Contains(out.String(), `"retryable":false`) {
					t.Fatal(mode, code, out.String(), stderr.String())
				}
			}
		})
	}
}
func TestOnlyMatchingApprovalSucceeds(t *testing.T) {
	for _, decision := range []string{"approved", "unknown", "rejected", "timeout", "cancelled", "wrong-protocol", "wrong-session", "wrong-id", "closed"} {
		t.Run(decision, func(t *testing.T) {
			cli, host := net.Pipe()
			defer cli.Close()
			go func() {
				defer host.Close()
				var m struct {
					Protocol string `json:"protocol"`
					Session  string `json:"sessionId"`
					ID       string `json:"confirmationId"`
					Decision string `json:"decision"`
				}
				if json.NewDecoder(host).Decode(&m) != nil || decision == "closed" {
					return
				}
				m.Decision = "approved"
				switch decision {
				case "wrong-protocol":
					m.Protocol = "other"
				case "wrong-session":
					m.Session = "other"
				case "wrong-id":
					m.ID = "other"
				default:
					m.Decision = decision
				}
				_ = json.NewEncoder(host).Encode(m)
			}()
			if err := exchangeConfirmation(cli, componentConfirmation{Protocol: confirmationProtocol, ID: "id", Session: "test"}); (err == nil) != (decision == "approved") {
				t.Fatalf("unexpected result %v", err)
			}
		})
	}
}
