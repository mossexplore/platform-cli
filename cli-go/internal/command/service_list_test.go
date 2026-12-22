package command

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServiceListInfraType(t *testing.T) {
	t.Setenv("COLUMNS", "300")
	for _, tc := range []struct{ code, label string }{
		{"container", "云化"}, {"algo-container", "算子云化"}, {"composite-container", "组合服务云化"}, {"nuwa", "云原生"}, {"", ""},
	} {
		t.Run(tc.code, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml service list")
					return
				}
				assertBusinessHeader(t, r)
				var want any
				if tc.code != "" {
					want = tc.code
				}
				if got, present := readRequest(t, r)["infraType"]; !present || got != want {
					t.Errorf("infraType = %v (present=%t), want %v", got, present, want)
				}
				fmt.Fprintf(w, `{"result":{"code":0,"count":1,"services":[{"serviceId":"svc","env":"production","infraType":%q}]}}`, tc.code)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			if tc.code == "" {
				for _, bad := range []string{" ", "invalid"} {
					if code, _, stderr := run(t, paths, "service", "list", "--infra-type", bad); code == 0 || !strings.Contains(stderr, "--infra-type") {
						t.Fatal(code, stderr)
					}
				}
				compactResult(t, paths, "service", "list", "--agent")
				return
			}
			code, out, stderr := run(t, paths, "service", "list", "--infra-type", tc.code)
			if code != 0 || !strings.Contains(out, "部署方式") || !strings.Contains(out, tc.label) || !strings.Contains(out, "production") {
				t.Fatal(out, stderr)
			}
			a := compactResult(t, paths, "service", "list", "--infra-type", tc.label, "--agent")
			row := a["items"].([]any)[0].(map[string]any)
			if row["infraType"] != tc.code || row["display"].(map[string]any)["infraType"] != tc.label || !strings.Contains(a["fields"].(map[string]any)["infraType"].(string), tc.code+"="+tc.label) {
				t.Fatal(a)
			}
		})
	}
}
