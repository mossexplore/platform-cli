package command

import (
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
