package command

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func lmSearchServer(t *testing.T, handle func(http.ResponseWriter, string, map[string]any)) localstate.Paths {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			assertAccess(t, w, r, "ml lm-service pod log-search")
			return
		}
		assertBusinessHeader(t, r)
		action := path.Base(r.URL.Path)
		if r.Method != "POST" || (r.URL.Path != lmPodListRoute && r.URL.Path != containerPrefix+action) {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		handle(w, action, readRequest(t, r))
	}))
	t.Cleanup(srv.Close)
	paths := fixtureConfig(t, t.TempDir(), srv.URL, srv.URL, false, "wiserec", "")
	saveState(t, paths, srv.URL)
	return paths
}

func TestLMPodSearchRequests(t *testing.T) {
	for _, category := range []string{"run", "interface", "metrics", "engine", "ascend", "mslite", "alarm"} {
		t.Run(category, func(t *testing.T) {
			var calls atomic.Int32
			var uuid atomic.Value
			paths := lmSearchServer(t, func(w http.ResponseWriter, action string, b map[string]any) {
				step := calls.Add(1)
				if step <= 2 {
					if action != "queryLMSPodList" || b["lmsId"] != "svc" || b["cceClusterName"] != "az" || b["businessId"] != "business-real" || b["pageIndex"] != float64(step) {
						t.Error(action, b)
					}
					zone := "other"
					if step == 2 {
						zone = "az"
					}
					fmt.Fprintf(w, `{"result":{"code":0,"count":11,"lmsPodList":[{"lmsPodName":"pod","cceClusterName":%q,"status":1}]}}`, zone)
					return
				}
				meta, _ := b["meta"].(map[string]any)
				id, _ := meta["uuid"].(string)
				if b["version"] != "1.0" || id == "" || uuid.Swap(id) == id {
					t.Error(b)
				}
				search := map[string]any{"type": category}
				want := map[string]any{"podStatus": float64(0), "businessId": "business-real", "podName": "pod", "clusterName": "az", "type": "rtc_python", "belongingService": "lms", "serviceLogSearch": search}
				switch step {
				case 3:
					if action != "queryPodAdvanceLogFileList" {
						t.Error(action)
					}
					fmt.Fprint(w, `{"result":{"code":0,"podLogFiles":[{"fileName":"other.log"},{"fileName":"framework.log"}]}}`)
				case 4:
					if action != "queryPodAdvanceLog" {
						t.Error(action)
					}
					search["line"], search["keywords"], search["searchOrder"] = float64(200), []any{}, "tail"
					search["logFileName"], search["grepScope"], search["grepLine"] = "framework.log", "C", float64(0)
					if category == "engine" {
						search["line"], search["keywords"], search["searchOrder"] = float64(500), []any{"GPU error", "a,b"}, "head"
						search["grepScope"], search["grepLine"] = "B", float64(5)
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":{"content":"line\n\n  trace"}}}`)
				default:
					t.Error(action)
				}
				if !reflect.DeepEqual(b["data"], want) {
					t.Errorf("got %v want %v", b, want)
				}
			})
			args := strings.Fields("lm-service pod log-search svc --pod pod --cluster-name az --file framework.log --no-input")
			if category != "run" {
				args = append(args, "--type", category)
			}
			if category == "engine" {
				args = append(args, "-n", "500", "-k", "GPU error", "--keyword", "a,b", "--search-order", "head", "--grep-scope", "B", "--grep-line", "5", "--agent")
			}
			code, out, stderr := run(t, paths, args...)
			if code != 0 || stderr != "" || calls.Load() != 4 {
				t.Fatal(code, out, stderr, calls.Load())
			}
			if category == "engine" {
				var got map[string]any
				if json.Unmarshal([]byte(out), &got) != nil {
					t.Fatal(out)
				}
				if got["context"].(map[string]any)["businessId"] != "business-real" || got["content"] != "line\n\n  trace" || got["fileName"] != "framework.log" || got["lmsId"] != "svc" || got["podName"] != "pod" || got["clusterName"] != "az" || got["type"] != "engine" {
					t.Fatal(out)
				}
			} else if out != "line\n\n  trace" {
				t.Fatal(out)
			}
		})
	}
}

func TestLMPodSearchSelection(t *testing.T) {
	const files = `{"result":{"code":0,"count":2,"podLogFiles":[{"fileName":"a.log","fileSize":32,"updateTime":"2026-09-08T06:54:36.000+00:00"},{"fileName":"b.log"}]}}`
	for _, tc := range []struct {
		name, args, want string
		calls            int32
		fail             bool
	}{
		{"no count", "--agent --list", `"returnedCount":1`, 2, false},
		{"list", "--list", "2026-09-08 14:54:36", 2, false},
		{"agent", "--agent --list", `"total":2`, 2, false},
		{"missing", "--agent --file a", "LOG_FILE_NOT_FOUND", 2, true},
		{"many", "--agent", "LOG_FILE_AMBIGUOUS", 2, true},
		{"pods", "--agent", `"clusterName":"az"`, 1, true},
		{"wrong", "--pod pod --cluster-name different", "未找到", 1, true},
		{"denied", "--list", "403", 2, true},
		{"empty", "--no-input", "暂无日志文件", 2, false},
		{"single", "--no-input", "body", 3, false},
		{"bad response", "--no-input", "content", 3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			paths := lmSearchServer(t, func(w http.ResponseWriter, action string, b map[string]any) {
				calls.Add(1)
				switch action {
				case "queryLMSPodList":
					if tc.name == "pods" {
						fmt.Fprint(w, `{"result":{"code":0,"count":2,"lmsPodList":[{"lmsPodName":"pod","cceClusterName":"az"},{"lmsPodName":"pod","cceClusterName":"b"}]}}`)
						return
					}
					fmt.Fprint(w, `{"result":{"code":0,"count":1,"lmsPodList":[{"lmsPodName":"pod","cceClusterName":"az"}]}}`)
				case "queryPodAdvanceLogFileList":
					switch tc.name {
					case "denied":
						w.WriteHeader(403)
					case "empty":
						fmt.Fprint(w, `{"result":{"code":0,"podLogFiles":[]}}`)
					case "single", "bad response", "no count":
						fmt.Fprint(w, `{"result":{"code":0,"podLogFiles":[{"fileName":"one.log"}]}}`)
					default:
						fmt.Fprint(w, files)
					}
				case "queryPodAdvanceLog":
					if tc.name == "bad response" {
						fmt.Fprint(w, `{"result":{"code":0,"data":{}}}`)
						return
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":{"content":"body"}}}`)
				default:
					t.Error(action)
				}
			})
			code, out, stderr := run(t, paths, strings.Fields("lm-service pod log-search svc "+tc.args)...)
			if (code != 0) != tc.fail || !strings.Contains(out+stderr, tc.want) || calls.Load() != tc.calls {
				t.Fatal(code, out, stderr, calls.Load())
			}
			if tc.name == "no count" && strings.Contains(out, `"total"`) {
				t.Fatal(out)
			}
			if strings.Contains(tc.args, "--agent") && !json.Valid([]byte(out)) {
				t.Fatal(out)
			}
		})
	}
}

func TestLMPodSearchOptions(t *testing.T) {
	paths := lmSearchServer(t, func(_ http.ResponseWriter, action string, _ map[string]any) { t.Error("unexpected request", action) })
	for _, flags := range []string{"--pod p", "--cluster-name c", "--type rtc", "-n 0", "--grep-line -1", "--grep-scope D", "--search-order start", "--list --file a", "--list -k b", "--list -n 200", "--list --grep-line 0", "--list --search-order head", "--list --grep-scope A"} {
		if code, _, _ := run(t, paths, strings.Fields("lm-service pod log-search svc "+flags)...); code == 0 {
			t.Error(flags)
		}
	}
}

func TestLMPodSearchInteractive(t *testing.T) {
	var prompt bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&prompt)
	r, err := selectLMPod(cmd, bufio.NewReader(strings.NewReader("2\n")), true, func(page int) (platform.Record, error) {
		var rec platform.Record
		err := json.Unmarshal([]byte(`{"count":2,"lmsPodList":[{"lmsPodName":"a","cceClusterName":"az"},{"lmsPodName":"b","cceClusterName":"bz","status":1}]}`), &rec)
		return rec, err
	}, "", "", true)
	if err != nil || r.Text("lmsPodName") != "b" || !strings.Contains(prompt.String(), "异常") {
		t.Fatal(err, r, prompt.String())
	}
}
