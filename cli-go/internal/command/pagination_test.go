package command

import (
	"bytes"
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
