package command

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestMSGList(t *testing.T) {
	t.Setenv("COLUMNS", "360")
	var queries atomic.Int32
	var sparse, allTenants atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			fmt.Fprint(w, allowPreview(r))
		case "/ai/backend/mep/services/gateway/queryGatewayList":
			queries.Add(1)
			body := readRequest(t, r)
			want := map[string]any{"pageIndex": float64(1), "pageSize": float64(10), "businessId": "business-real", "gatewayName": "", "teamId": "", "upstreamName": "", "status": nil}
			if allTenants.Load() {
				want["businessId"] = nil
			}
			if body["gatewayName"] == "demo" {
				want["gatewayName"], want["businessId"], want["status"], want["pageSize"] = "demo", "target", "1", float64(200)
			}
			if body["pageIndex"] == float64(2) {
				want["pageIndex"], want["status"] = float64(2), "0"
			}
			if r.Method != "POST" || !reflect.DeepEqual(body, want) {
				t.Error(r.Method, body)
			}
			if body["pageIndex"] == float64(2) {
				fmt.Fprint(w, `{"result":{"code":0,"count":0,"gateways":[]}}`)
				return
			}
			if sparse.Load() {
				fmt.Fprint(w, `{"result":{"code":0,"count":1,"gateways":[{"gatewayId":"abc","status":0,"env":"unknown-env","infraType":"future-runtime","currentCpuUsage":0.6}]}}`)
				return
			}
			fmt.Fprint(w, `{"result":{"code":0,"count":10,"gateways":[{"gatewayId":"12345678-1234-1234-1234-123456789012","gatewayName":"demo","env":"prod","status":1,"count":2,"businessId":"target","runtimeClusterName":"runtime-a","infraType":"container","currentCpuUsage":"0.01","currentMemUsage":"0.47","createTime":1755056194000,"updateTime":"2026-09-08T06:54:36.000+00:00","extra":"unknown"}]}}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer s.Close()
	p := clusterPaths(t, s.URL)
	saveState(t, p, s.URL)
	setTestAdminRole(t, p, false, false)
	for _, args := range []string{"", "-A", "--business-id target"} {
		code, out, err := run(t, p, strings.Fields("msg list --agent "+args)...)
		if code == 0 || !strings.Contains(out, "PERMISSION_DENIED") {
			t.Fatal(args, code, out, err)
		}
	}
	setTestAdminRole(t, p, false, true)
	for _, args := range []string{"--page-size 201", "--page 0", "--status 2", "-A --business-id target", "--agent -o json"} {
		if code, out, err := run(t, p, strings.Fields("msg list "+args)...); code != 2 {
			t.Fatal(args, code, out, err)
		}
	}
	if code, out, err := run(t, p, "msg", "list", "--business-id", "  "); code != 2 {
		t.Fatal(code, out, err)
	}
	if queries.Load() != 0 {
		t.Fatal("unexpected gateway query")
	}
	code, out, err := run(t, p, "msg", "list")
	for _, v := range []string{"12345678-1234-1234-1234-123456789012", "生产", "异常", "runtime-a", "云化", "1.00%", "47.00%", "2025-08-13 11:36:34", "2026-09-08 14:54:36", "共 10 条"} {
		if code != 0 || !strings.Contains(out, v) {
			t.Fatal(v, code, out, err)
		}
	}
	for _, status := range []string{"0", "正常"} {
		code, out, err := run(t, p, "msg", "list", "--page", "2", "--status", status)
		if code != 0 || !strings.Contains(out, "暂无模型网关") || !strings.Contains(out, "共 0 条") {
			t.Fatal(status, code, out, err)
		}
	}
	setTestAdminRole(t, p, true, false)
	for _, status := range []string{"异常", "1"} {
		code, out, err = run(t, p, "msg", "list", "--name", "demo", "--business-id", "target", "--status", status, "--page-size", "200", "-o", "json")
		if code != 0 || !strings.Contains(out, "unknown") || !strings.Contains(out, "container") {
			t.Fatal(out, err)
		}
	}
	compactResult(t, p, "msg", "list", "--agent")
	allTenants.Store(true)
	result := compactResult(t, p, "msg", "list", "-A", "--agent")
	compactResult(t, p, "msg", "list", "--all-business", "--agent")
	allTenants.Store(false)
	compactResult(t, p, "msg", "list", "--all-business=false", "--agent")
	item := result["items"].([]any)[0].(map[string]any)
	if result["total"] != float64(10) || item["currentMemUsage"] != "0.47" || item["extra"] != nil {
		t.Fatal(result)
	}
	fields := fmt.Sprint(result["fields"])
	display := item["display"].(map[string]any)
	if item["infraType"] != "container" || display["infraType"] != "云化" || !strings.Contains(fields, "container=云化") {
		t.Fatal(result)
	}
	if !strings.Contains(fields, "内存使用率（比例") || !strings.Contains(fields, "CPU 使用率（比例") {
		t.Fatal(fields)
	}
	if len(result["columns"].([]any)) != 12 || item["count"] != float64(2) || !strings.Contains(fields, "1=异常") || !strings.Contains(fields, "prod=生产") || !strings.Contains(fmt.Sprint(item["display"]), "47.00%") {
		t.Fatal(result)
	}
	sparse.Store(true)
	code, out, err = run(t, p, "msg", "list")
	for _, text := range []string{"unknown-env", "future-runtime", "正常", "60.00%", "共 1 条"} {
		if code != 0 || !strings.Contains(out, text) {
			t.Fatal(text, code, out, err)
		}
	}
}

func TestGatewayUsage(t *testing.T) {
	for _, tc := range [][3]string{{"0", "0.00%", "green"}, {"0.5999", "59.99%", "green"}, {"0.6", "60.00%", "orange"}, {"0.9", "90.00%", "orange"}, {"0.901", "90.10%", "red"}, {"NaN", "-", ""}, {"-", "-", ""}} {
		if v, c := gatewayUsage(tc[0]); v != tc[1] || c != tc[2] {
			t.Error(tc, v, c)
		}
	}
}
