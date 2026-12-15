package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestListPageSizeLimits(t *testing.T) {
	for _, tc := range []struct {
		args string
		max  int
	}{
		{"algorithm list", 100},
		{"dataset list", 200},
		{"model list", 200},
		{"service list", 200},
		{"webstudio list", 100},
		{"deployment template list", 200},
		{"resource template list", 200},
		{"feature-task list", 200},
		{"feature-task execution list task-id", 200},
		{"featureset model list", 200},
		{"featureset wide list", 200},
		{"model-build exp list", 100},
		{"model-build exp trial list project-id", 100},
		{"mtp swanboard project list", 100},
		{"mtp swanboard experiment feature list experiment-id", 100},
		{"sample-task list --source legacy", 50},
		{"sample-task list --source new", 50},
		{"sample-task execution list task-id", 200},
		{"sample-task period list task-id", 100},
	} {
		t.Run(tc.args, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					fmt.Fprintln(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
					return
				}
				requests.Add(1)
				assertBusinessHeader(t, r)
				if r.Method == http.MethodGet {
					if got := r.URL.Query().Get("pageSize"); got != strconv.Itoa(tc.max) {
						t.Errorf("pageSize = %q, want %d", got, tc.max)
					}
				} else {
					body, err := io.ReadAll(r.Body)
					if err != nil || !bytes.Contains(body, fmt.Appendf(nil, `"pageSize":%d`, tc.max)) {
						t.Errorf("request %v lacks pageSize %d: %v", string(body), tc.max, err)
					}
				}
				// Only the request boundary is under test. No list fixture is needed.
				fmt.Fprintln(w, `{"result":{"code":1}}`)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)

			for _, size := range []int{0, tc.max + 1} {
				args := append(strings.Fields(tc.args), "--page-size", strconv.Itoa(size))
				code, _, stderr := run(t, paths, args...)
				if code != 2 || !strings.Contains(stderr, fmt.Sprintf("--page-size 必须为 1 到 %d", tc.max)) || requests.Load() != 0 {
					t.Fatalf("unexpected result for page size %d: exit %d, %d list requests, %s", size, code, requests.Load(), stderr)
				}
			}
			args := append(strings.Fields(tc.args), "--page-size", strconv.Itoa(tc.max))
			_, _, stderr := run(t, paths, args...)
			if requests.Load() != 1 {
				t.Fatalf("page size %d reached %d list endpoints: %s", tc.max, requests.Load(), stderr)
			}
		})
	}
}

func TestListPageFooters(t *testing.T) {
	t.Setenv("ML_AGENT", "")
	for _, tc := range []struct{ args, result, footer string }{
		{"model-build exp trial list project", `"count":1,"total":36,"data":[{}]`, "第 1 页 · 每页 10 条 · 共 36 条"},
		{"model-build exp list --page 2 --page-size 5", `"total":6,"data":[{}]`, "第 2 页 · 每页 5 条 · 共 6 条"},
		{"model-build exp trial list project --page 2", `"total":1,"data":[{}]`, "第 2 页 · 本页 1 条"},
		{"model-build exp list", `"count":2,"data":[{},{}]`, "第 1 页 · 本页 2 条"},
		{"model-build exp trial list project", `"total":0,"data":[]`, "第 1 页 · 每页 10 条 · 共 0 条"},
		{"mtp swanboard project list --page 2", `"count":21,"data":[{}]`, "第 2 页 · 每页 10 条 · 共 21 条"},
		{"mtp swanboard experiment feature list exp", `"count":null,"data":[{}]`, "第 1 页 · 本页 1 条"},
		{"mtp swanboard project namespace list project", `"count":1,"data":[{}]`, ""},
	} {
		t.Run(tc.args, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					fmt.Fprint(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
					return
				}
				fmt.Fprintf(w, `{"result":{"code":0,%s}}`, tc.result)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			for _, flags := range []string{"", " -o json", " --agent"} {
				code, out, stderr := run(t, paths, strings.Fields(tc.args+flags)...)
				if code != 0 || stderr != "" {
					t.Fatal(code, out, stderr)
				}
				if flags != "" {
					if !json.Valid([]byte(out)) {
						t.Fatal(out)
					}
				} else if tc.footer == "" {
					if strings.Contains(out, "第 1 页") {
						t.Fatal(out)
					}
				} else if !strings.HasSuffix(strings.TrimSpace(out), tc.footer) || strings.Count(out, tc.footer) != 1 {
					t.Fatal(out)
				}
			}
		})
	}
}
