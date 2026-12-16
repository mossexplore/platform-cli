package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestAgentTableMatchesTerminal(t *testing.T) {
	t.Setenv("COLUMNS", "220")
	for _, tc := range []struct {
		command, items string
		n              int
	}{
		{"model", `[{"modelId":"model-01","name":"排序模型","version":"v1","businessId":"biz-01","type":"排序","createTime":"2026-09-08T06:54:36.000+00:00","updateTime":null,"owner":"alice","teamId":"team-01"}]`, 1},
		{"service", `[{"serviceId":"svc-01","serviceName":"在线排序","serviceVersion":"v1","env":"production","status":0,"instance":2,"modelName":"排序模型","owner":"alice","businessId":"biz-01"},{"serviceId":"svc-02","status":"1","instance":0},{"serviceId":"svc-03","status":42}]`, 3},
	} {
		t.Run(tc.command, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml "+tc.command+" list")
					return
				}
				fmt.Fprintf(w, `{"result":{"code":0,"count":%d,"%ss":%s}}`, tc.n, tc.command, tc.items)
			}))
			defer server.Close()
			p := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, p, server.URL)
			setTestAdminRole(t, p, true, false)
			for _, all := range []bool{false, true} {
				args := []string{tc.command, "list"}
				if all {
					args = append(args, "-A")
				}
				code, raw, stderr := run(t, p, append(args, "--agent")...)
				var result struct {
					Columns []agentColumn
					Items   []platform.Record
					Fields  map[string]string
				}
				if code != 0 || json.Unmarshal([]byte(raw), &result) != nil || len(result.Items) != tc.n {
					t.Fatal(raw, stderr)
				}
				var headers []string
				for _, c := range result.Columns {
					headers = append(headers, c.Title)
				}
				var rows [][]string
				for _, item := range result.Items {
					var cells []string
					for _, c := range result.Columns {
						val := item[c.Key]
						if override, ok := item.Object("display")[c.Key]; ok {
							val = override
						}
						cells = append(cells, fieldText(val))
					}
					rows = append(rows, cells)
				}
				first := result.Items[0]
				if tc.command == "service" {
					if string(first["status"]) != "0" || string(first["display"]) != `{"status":"正常"}` || result.Items[1].Object("display").Text("status") != "异常" || result.Items[2]["display"] != nil || result.Fields["status"] != "状态（0=正常, 1=异常）" {
						t.Fatal(raw)
					}
				} else if first.Text("createTime") != "2026-09-08 14:54:36" || first["display"] != nil {
					t.Fatal(raw)
				}
				var want bytes.Buffer
				if err := output.Table(&want, headers, rows); err != nil {
					t.Fatal(err)
				}
				fmt.Fprintf(&want, "第 1 页 · 每页 10 条 · 共 %d 条\n", tc.n)
				code, table, stderr := run(t, p, append(args, "-o", "table")...)
				if code != 0 || table != want.String() {
					t.Fatalf("agent:\n%s\ntable:\n%s\n%s", want.String(), table, stderr)
				}
				code, plain, stderr := run(t, p, append(args, "-o", "json")...)
				if code != 0 || !json.Valid([]byte(plain)) || strings.Contains(plain, `"columns"`) || strings.Contains(plain, `"display"`) {
					t.Fatal(plain, stderr)
				}
			}
		})
	}
}
