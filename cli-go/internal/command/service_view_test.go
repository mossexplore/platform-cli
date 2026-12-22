package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func assertServiceViewAccess(t *testing.T, w http.ResponseWriter, r *http.Request, command string) {
	t.Helper()
	body := readRequest(t, r)
	if r.Header.Get("Cookie") != "" || r.Header.Get("csrftoken") != "" || (body["command"] != command && body["command"] != "ml service list") {
		t.Errorf("unexpected permission request %v", body["command"])
	}
	fmt.Fprintln(w, allowPreview(r))
}

func serveOtherNuwaService(t *testing.T, w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != servicePrefix+"queryList" {
		return false
	}
	assertBusinessHeader(t, r)
	if readRequest(t, r)["infraType"] != "nuwa" {
		t.Error("expected nuwa filter")
	}
	fmt.Fprint(w, `{"result":{"code":0,"count":1,"services":[{"serviceId":"unrelated","infraType":"nuwa"}]}}`)
	return true
}

func TestNuwaViewRejected(t *testing.T) {
	previous := checkNuwaViews
	checkNuwaViews = true
	t.Cleanup(func() { checkNuwaViews = previous })
	for _, args := range []string{
		"host list svc --page 2", "host mock svc --pod-ip 10.1.1.1", "host log-search svc --list", "host pod-event svc", "host log-stdout svc",
		"deployment list svc -o json", "deployment env svc", "deployment hosts svc", "deployment block svc --infra-type container", "deployment yaml svc --infra-type 云化",
		"deployment block svc --infra-type nuwa", "deployment yaml svc --infra-type 云原生",
	} {
		t.Run(args, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					fmt.Fprintln(w, allowPreview(r))
					return
				}
				if r.URL.Path != servicePrefix+"queryList" || strings.HasSuffix(args, " nuwa") || strings.HasSuffix(args, " 云原生") {
					t.Errorf("unexpected business request %s", r.URL.Path)
					w.WriteHeader(500)
					return
				}
				req := readRequest(t, r)
				if req["businessId"] != "business-real" || req["clusterBusinessId"] != "business-real" || req["infraType"] != "nuwa" || req["pageSize"] != float64(200) {
					t.Error(req)
				}
				id := "other"
				if req["pageIndex"] == float64(2) {
					id = "svc"
				}
				fmt.Fprintf(w, `{"result":{"code":0,"count":2,"services":[{"serviceId":%q,"infraType":"nuwa"}]}}`, id)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, strings.Fields("service "+args)...)
			if code == 0 || !strings.Contains(stderr, nuwaViewMessage) {
				t.Fatal(code, out, stderr)
			}
			code, out, stderr = run(t, paths, strings.Fields("service "+strings.TrimSuffix(args, " -o json")+" --agent")...)
			if code == 0 || !strings.Contains(out, "NUWA_VIEW_UNSUPPORTED") || !strings.Contains(out, nuwaViewMessage) {
				t.Fatal(code, out, stderr)
			}
		})
	}
}

func TestServiceViewsWithoutNuwaPreflight(t *testing.T) {
	for _, tc := range []struct{ args, path string }{
		{"host list svc", "queryServiceHostList"}, {"deployment list svc", "queryDetail"}, {"deployment block svc --infra-type nuwa", "queryServiceBlockDetail"}, {"deployment yaml svc --infra-type 云原生", "queryServiceBlockDetail"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml service "+strings.Join(strings.Fields(tc.args)[:2], " "))
					return
				}
				if tc.path == "queryServiceBlockDetail" && r.URL.Path == containerPrefix+"queryDetail" {
					fmt.Fprint(w, `{"result":{"code":0,"data":[{"blockId":"b"}]}}`)
					return
				}
				if r.URL.Path != containerPrefix+tc.path {
					t.Error(r.URL.Path)
				}
				fmt.Fprint(w, `{"result":{"code":1234,"des":"view error","data":[{"deployYaml":"secret"}]}}`)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, strings.Fields("service "+tc.args)...)
			if code == 0 || !strings.Contains(stderr, "1234") || !strings.Contains(stderr, "view error") || strings.Contains(out+stderr, "secret") {
				t.Fatal(code, out, stderr)
			}
		})
	}
}

func TestServiceViewEmptyHints(t *testing.T) {
	for _, tc := range []struct {
		view, flags string
		count       int
		hint        bool
	}{
		{"host", "", 0, true},
		{"host", "--page 1 --page-size 20", 0, true},
		{"host", "--status 全部", 0, true},
		{"host", "--status 正常", 0, false},
		{"host", "--cluster-name az", 0, false},
		{"host", "--pod-ip 10.1.1.1", 0, false},
		{"host", "--page 2", 0, false},
		{"host", "--page 2", 1, false},
		{"host", "", 1, false},
		{"deployment", "", 0, true},
		{"deployment", "--page 2", 0, false},
	} {
		t.Run(fmt.Sprintf("%s/%s/count%d", tc.view, tc.flags, tc.count), func(t *testing.T) {
			path, label := "queryServiceHostList", "主机"
			response := fmt.Sprintf(`{"result":{"code":0,"data":[],"count":%d}}`, tc.count)
			if tc.view == "deployment" {
				path, label = "queryDetail", "部署"
				response = `{"result":{"code":0,"data":[]}}`
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml service "+tc.view+" list")
					return
				}
				if r.URL.Path != containerPrefix+path {
					t.Errorf("unexpected request %s", r.URL.Path)
				}
				fmt.Fprint(w, response)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			args := strings.Fields("service " + tc.view + " list svc " + tc.flags)
			code, out, stderr := run(t, paths, args...)
			if code != 0 || stderr != "" || !strings.Contains(out, "暂无服务"+label+"记录") || strings.Contains(out, "云原生") != tc.hint || strings.Contains(out, "\n\n[提示] 云原生部署方式暂不支持"+label+"视图查询。\n       如需确认服务的部署方式，请运行 ml service list") != tc.hint || strings.Contains(out, "ml service deployment") {
				t.Fatal(code, out, stderr)
			}
			for _, flags := range [][]string{{"-o", "json"}, {"--agent"}} {
				code, out, stderr := run(t, paths, append(args, flags...)...)
				var data map[string]any
				if code != 0 || stderr != "" || strings.Contains(out, "云原生") || json.Unmarshal([]byte(out), &data) != nil {
					t.Fatal(code, out, stderr)
				}
				items, ok := data["items"].([]any)
				_, total := data["total"]
				if !ok || len(items) != 0 || total != (tc.view == "host") || total && data["total"] != float64(tc.count) {
					t.Fatal(data)
				}
			}
		})
	}
}
