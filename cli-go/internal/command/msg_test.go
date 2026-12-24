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
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			fmt.Fprint(w, allowPreview(r))
		case "/ai/backend/mep/services/gateway/queryGatewayList":
			queries.Add(1)
			body := readRequest(t, r)
			want := map[string]any{"pageIndex": float64(1), "pageSize": float64(10), "businessId": nil, "gatewayName": "", "teamId": "", "upstreamName": "", "status": nil}
			if body["gatewayName"] == "demo" {
				want["gatewayName"], want["businessId"], want["status"], want["pageSize"] = "demo", "target", "1", float64(200)
			}
			if r.Method != "POST" || !reflect.DeepEqual(body, want) {
				t.Error(r.Method, body)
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
	if queries.Load() != 0 {
		t.Fatal("unexpected gateway query")
	}
	code, out, err := run(t, p, "msg", "list")
	for _, v := range []string{"12345678-1234-1234-1234-123456789012", "生产", "异常", "runtime-a", "1.00%", "47.00%", "2025-08-13 11:36:34", "2026-09-08 14:54:36", "共 10 条"} {
		if code != 0 || !strings.Contains(out, v) {
			t.Fatal(v, code, out, err)
		}
	}
	setTestAdminRole(t, p, true, false)
	for _, status := range []string{"异常", "1"} {
		code, out, err = run(t, p, "msg", "list", "--name", "demo", "--business-id", "target", "--status", status, "--page-size", "200", "-o", "json")
		if code != 0 || !strings.Contains(out, "unknown") {
			t.Fatal(out, err)
		}
	}
	result := compactResult(t, p, "msg", "list", "-A", "--agent")
	item := result["items"].([]any)[0].(map[string]any)
	fields := fmt.Sprint(result["fields"])
	if len(result["columns"].([]any)) != 12 || item["count"] != float64(2) || !strings.Contains(fields, "1=异常") || !strings.Contains(fields, "prod=生产") || !strings.Contains(fmt.Sprint(item["display"]), "47.00%") {
		t.Fatal(result)
	}
}

func TestGatewayUsage(t *testing.T) {
	for _, tc := range [][3]string{{"0", "0.00%", "green"}, {"0.5999", "59.99%", "green"}, {"0.6", "60.00%", "orange"}, {"0.9", "90.00%", "orange"}, {"0.901", "90.10%", "red"}, {"NaN", "-", ""}, {"-", "-", ""}} {
		if v, c := gatewayUsage(tc[0]); v != tc[1] || c != tc[2] {
			t.Error(tc, v, c)
		}
	}
}
