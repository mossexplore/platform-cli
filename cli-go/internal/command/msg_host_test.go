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

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func gatewayHostFixture(t *testing.T, reply func(bool, map[string]any) string) localstate.Paths {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		if r.URL.Path == "/cli-permission/api/v1/access/check" {
			assertAccess(t, w, r, "ml msg host list")
			return
		}
		blocks := r.URL.Path == "/ai/backend/mep/services/gateway/queryServiceByGatewayId"
		if r.Method != "POST" || !blocks && r.URL.Path != "/ai/backend/mep/services/queryGatewayHostList" {
			t.Error(r.Method, r.URL.Path)
			return
		}
		fmt.Fprint(w, reply(blocks, readRequest(t, r)))
	}))
	t.Cleanup(s.Close)
	p := clusterPaths(t, s.URL)
	saveState(t, p, s.URL)
	setTestAdminRole(t, p, false, true)
	return p
}

const gatewayHostsResponse = `{"result":{"code":0,"count":12,"data":[{"clusterName":"east","nodeName":"pod-a","nodeHost":"10.1.1.1:8080","spec":"12C48G","health_status":0,"cpuUsage":0.02,"memUsage":0.57,"create_time":1782293766000,"update_time":1794896313000,"container_list":["extra"]}]}}`

func TestGatewayHostDefaults(t *testing.T) {
	t.Setenv("COLUMNS", "320")
	p := gatewayHostFixture(t, func(blocks bool, b map[string]any) string {
		want := map[string]any{"pageIndex": float64(1), "pageSize": float64(10), "hostIp": "", "clusterName": "", "status": ""}
		if blocks {
			want["nodeHost"], want["gatewayId"] = "", "gw"
			if !reflect.DeepEqual(want, b) {
				t.Error(b)
			}
			return `{"result":{"code":0,"count":2,"data":[{"blockId":"a","gatewayId":"gw"},{"blockId":"a"}]}}`
		}
		want["blockIds"] = []any{"a"}
		if !reflect.DeepEqual(want, b) {
			t.Error(b)
		}
		return gatewayHostsResponse
	})
	code, out, err := run(t, p, "msg", "host", "list", "gw")
	for _, v := range []string{"east", "pod-a", "10.1.1.1:8080", "12C48G", "正常", "2.00%", "57.00%", "2026-06-24 17:36:06", "2026-11-17 14:18:33", "共 12 条"} {
		if code != 0 || !strings.Contains(out, v) {
			t.Fatal(v, code, out, err)
		}
	}
	setTestAdminRole(t, p, true, false)
	code, out, err = run(t, p, "msg", "host", "list", "gw", "-A", "-o", "json")
	if code != 0 || !json.Valid([]byte(out)) || !strings.Contains(out, "extra") {
		t.Fatal(code, out, err)
	}
}

func TestGatewayHostPages(t *testing.T) {
	for _, status := range []string{"正常", "0"} {
		var calls atomic.Int32
		p := gatewayHostFixture(t, func(blocks bool, b map[string]any) string {
			n := calls.Add(1)
			want := map[string]any{"status": "0", "clusterName": "east", "hostIp": "a\nb", "nodeHost": "a\nb", "pageSize": float64(2), "pageIndex": float64(2)}
			if blocks {
				want["gatewayId"] = "gw"
				want["pageIndex"] = float64(n)
			} else {
				want["blockIds"] = []any{"x", "y", "z"}
			}
			if !reflect.DeepEqual(want, b) {
				t.Error(n, b)
			}
			if blocks && n == 1 {
				return `{"result":{"code":0,"data":[{"blockId":"x"},{"blockId":"y"}]}}`
			}
			if blocks && n == 2 {
				return `{"result":{"code":0,"data":[{"blockId":"z"}]}}`
			}
			if blocks || n != 3 {
				t.Error(n, blocks)
				return "{}"
			}
			return gatewayHostsResponse
		})
		result := compactResult(t, p, "msg", "host", "list", "gw", "--host", "a", "--host", "b", "--status", status, "--cluster-name", "east", "--page", "2", "--page-size", "2", "-A", "--agent")
		item := result["items"].([]any)[0].(map[string]any)
		display := item["display"].(map[string]any)
		if calls.Load() != 3 || len(result["columns"].([]any)) != 9 || result["total"] != float64(12) || result["pageIndex"] != float64(2) || item["container_list"] != nil || item["create_time"] != "2026-06-24 17:36:06" || item["cpuUsage"] != 0.02 || display["cpuUsage"] != "2.00%" || display["health_status"] != "正常" || !strings.Contains(fmt.Sprint(result["fields"]), "4=不存在") {
			t.Fatal(result)
		}
	}
}

func TestGatewayHostValidation(t *testing.T) {
	p := gatewayHostFixture(t, func(bool, map[string]any) string { t.Error("unexpected business request"); return "{}" })
	for _, s := range []string{"", "gw --page 0", "gw --page-size 201", "gw --status 5", "gw --host a,b", "gw --agent -o json"} {
		if code, out, err := run(t, p, strings.Fields("msg host list "+s)...); code != 2 {
			t.Error(s, code, out, err)
		}
	}
	setTestAdminRole(t, p, false, false)
	for _, s := range []string{"", "-A"} {
		if code, out, err := run(t, p, strings.Fields("msg host list gw --agent "+s)...); code != 1 || !strings.Contains(out, "PERMISSION_DENIED") {
			t.Error(code, out, err)
		}
	}
}

func TestGatewayHostBlockBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, resp string
		calls      int32
	}{
		{"empty", `{"code":0,"data":[]}`, 1},
		{"denied", `{"code":1,"data":[]}`, 1},
		{"missing", `{"code":0,"data":[{}]}`, 1},
		{"mismatch", `{"code":0,"data":[{"blockId":"x","gatewayId":"other"}]}`, 1},
		{"repeat", `{"code":0,"data":[{"blockId":"x"}]}`, 2},
		{"incomplete", `{"code":0,"count":2,"data":[]}`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			p := gatewayHostFixture(t, func(blocks bool, b map[string]any) string {
				if !blocks || calls.Add(1) > tc.calls {
					t.Error(b)
					return "{}"
				}
				return `{"result":` + tc.resp + `}`
			})
			code, out, err := run(t, p, "msg", "host", "list", "gw", "--page-size", "1", "-o", "json")
			if calls.Load() != tc.calls || tc.name == "empty" && (code != 0 || !json.Valid([]byte(out))) || tc.name != "empty" && code == 0 {
				t.Fatal(code, out, err)
			}
		})
	}
}
