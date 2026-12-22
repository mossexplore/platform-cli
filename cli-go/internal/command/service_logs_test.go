package command

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func TestRenderServiceLogHosts(t *testing.T) {
	t.Setenv("COLUMNS", "140")
	var hosts []platform.Record
	if err := json.Unmarshal([]byte(`[
		{"clusterName":"cluster-a","nodeName":"infer-a","nodeHost":"10.0.1.8:8080","hostIp":"10.0.0.12","health_status":"0","create_time":"2026-12-07T01:00:00Z","update_time":"2026-12-07T02:00:00Z"},
		{"clusterName":"cluster-a","nodeName":"infer-b","health_status":"1"}
	]`), &hosts); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := renderServiceLogHosts(&out, hosts); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"┏", "编号", "集群", "Pod 名称", "Pod IP", "主机 IP", "状态", "创建时间", "更新时间",
		"│ 1", "│ 2", "10.0.1.8:8080", "10.0.0.12", "正常", "异常", "2026-12-07 09:00:00", "2026-12-07 10:00:00"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("host table missing %q:\n%s", want, out.String())
		}
	}
}

func TestChooseServiceLogDisplaysTableOnce(t *testing.T) {
	cmd := &cobra.Command{}
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	rows := [][]string{{"1", "run.log", "18432", "2026-12-07 10:06:00"}, {"2", "run.log.1", "32768", "2026-12-07 09:55:00"}}
	input := bufio.NewReader(strings.NewReader("0\n2\n"))
	index, err := chooseServiceLog(cmd, input, serviceLogFileHeaders, rows, "日志文件", "--file", true)
	if err != nil || index != 1 || stdout.Len() != 0 {
		t.Fatalf("unexpected selection: index=%d err=%v stdout=%q", index, err, stdout.String())
	}
	for _, want := range []string{"┏", "文件名称", "大小", "修改时间", "run.log.1", "32768"} {
		if strings.Count(stderr.String(), want) != 1 {
			t.Errorf("expected exactly one %q in selection output:\n%s", want, stderr.String())
		}
	}
}

func TestServiceLogSearchRequestTypes(t *testing.T) {
	for _, tc := range []struct {
		infra, requestType, category string
	}{
		{"algo", "predictlite", "run"},
		{"algo", "predictlite", "interface"},
		{"algo", "predictlite", "interface_manager"},
		{"algo", "predictlite", "gc"},
		{"algo", "predictlite", "metrics"},
		{"algo", "predictlite", "rtc"},
		{"infer-python", "rtc_python", "ascend"},
		{"rtc", "", "rtc"},
	} {
		t.Run(tc.infra+"/"+tc.category, func(t *testing.T) {
			var listCalls, contentCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if serveOtherNuwaService(t, w, r) {
					return
				}
				action := path.Base(r.URL.Path)
				switch action {
				case "check":
					assertServiceViewAccess(t, w, r, "ml service host log-search")
				case "queryServiceHostList":
					body := readRequest(t, r)
					if body["pageIndex"] == float64(1) {
						fmt.Fprint(w, `{"result":{"code":0,"count":11,"data":[{"nodeName":"target","clusterName":"other","infraType":"rtc"}]}}`)
						return
					}
					if body["pageIndex"] != float64(2) {
						t.Errorf("unexpected host page: %v", body["pageIndex"])
					}
					fmt.Fprintf(w, `{"result":{"code":0,"count":11,"data":[{"nodeName":"target","clusterName":"cluster","infraType":%q}]}}`, tc.infra)
				case "queryPodAdvanceLogFileList", "queryPodAdvanceLog":
					body := readRequest(t, r)
					data, _ := body["data"].(map[string]any)
					search, _ := data["serviceLogSearch"].(map[string]any)
					requestType, hasRequestType := data["type"]
					if r.Method != http.MethodPost || r.URL.Path != containerPrefix+action ||
						data["podName"] != "target" || data["clusterName"] != "cluster" || data["businessId"] != "business-real" ||
						hasRequestType != (tc.requestType != "") || (hasRequestType && requestType != tc.requestType) ||
						data["belongingService"] != "" || search["type"] != tc.category {
						t.Errorf("unexpected %s request: %v", action, body)
					}
					if action == "queryPodAdvanceLogFileList" {
						listCalls.Add(1)
						fmt.Fprint(w, `{"result":{"code":0,"podLogFiles":[{"fileName":"app.log"}]}}`)
						return
					}
					contentCalls.Add(1)
					if search["logFileName"] != "app.log" {
						t.Errorf("unexpected log file: %v", search["logFileName"])
					}
					fmt.Fprint(w, `{"result":{"code":0,"data":{"content":"sample log"}}}`)
				default:
					t.Errorf("unexpected path: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()

			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			args := []string{"service", "host", "log-search", "svc", "--pod", "target", "--cluster-name", "cluster", "--type", tc.category, "--no-input"}
			if tc.infra == "algo" && tc.category == "rtc" {
				code, _, stderr := run(t, paths, args...)
				if code != 1 || !strings.Contains(stderr, "该主机不支持日志类别 rtc") || listCalls.Load() != 0 || contentCalls.Load() != 0 {
					t.Fatalf("unsupported category: code=%d stderr=%q", code, stderr)
				}
				return
			}
			code, out, stderr := run(t, paths, append(args, "--list")...)
			if code != 0 || stderr != "" || !strings.Contains(out, "app.log") || listCalls.Load() != 1 || contentCalls.Load() != 0 {
				t.Fatalf("log file listing: code=%d out=%q stderr=%q", code, out, stderr)
			}
			code, out, stderr = run(t, paths, append(args, "--file", "app.log")...)
			if code != 0 || stderr != "" || out != "sample log" || listCalls.Load() != 2 || contentCalls.Load() != 1 {
				t.Fatalf("log content: code=%d out=%q stderr=%q", code, out, stderr)
			}
		})
	}
}
