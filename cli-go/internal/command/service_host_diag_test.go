package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync/atomic"
	"testing"
)

func TestServiceHostPodEventTableAndJSON(t *testing.T) {
	for _, manager := range []string{"wiserec", "mlops"} {
		t.Run(manager, func(t *testing.T) {
			var hostCalls, eventCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if serveOtherNuwaService(t, w, r) {
					return
				}
				switch path.Base(r.URL.Path) {
				case "check":
					command, _ := readRequest(t, r)["command"].(string)
					if command != "ml service list" && command != "ml service host list" && command != "ml service host pod-event" {
						t.Errorf("unexpected admission command: %s", command)
					}
					fmt.Fprint(w, allowPreview(r))
				case "queryServiceHostList":
					hostCalls.Add(1)
					fmt.Fprint(w, `{"result":{"code":0,"count":1,"data":[{"nodeName":"test-fb49d6d85-q2mxh","clusterName":"test-mirror-npu-arm"}]}}`)
				case "queryPodEvent":
					eventCalls.Add(1)
					body := readRequest(t, r)
					if body["businessId"] != "business-real" || body["podName"] != "test-fb49d6d85-q2mxh" || body["clusterName"] != "test-mirror-npu-arm" {
						t.Errorf("unexpected pod event request body: %v", body)
					}
					fmt.Fprint(w, `{
						"version":"1.0.0",
						"meta":{"uuid":"ad6c81a3-fa0e-4d86-adc9-8437023cf298"},
						"result":{
							"code":0,
							"des":"success",
							"eventContents":[
								{
									"type":"Warning",
									"reason":"Unhealthy",
									"message":"Liveness probe failed: dial tcp 10.1.1.1:0->10.20.1.1:18090: connect: connection refused",
									"lastTimestamp":"2026-11-19T11:30:23Z",
									"count":31411
								},
								{
									"type":"Warning",
									"reason":"Unhealthy",
									"message":"Readiness probe failed: dial tcp 10.1.1.1:0->10.20.1.1:18090: connect: connection refused",
									"lastTimestamp":"2026-11-19T11:25:23Z",
									"count":31381
								}
							]
						}
					}`)
				default:
					t.Errorf("unexpected path: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()

			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, manager, "")
			saveState(t, paths, server.URL)

			// Direct mode: --pod + --cluster-name without SERVICE_ID (zero host list calls).
			code, out, stderr := run(t, paths, "service", "host", "pod-event", "--pod", "test-fb49d6d85-q2mxh", "--cluster-name", "test-mirror-npu-arm")
			if code != 0 || stderr != "" || hostCalls.Load() != 0 || eventCalls.Load() != 1 {
				t.Fatalf("direct pod-event failed: code=%d hostCalls=%d eventCalls=%d stderr=%q out=%q", code, hostCalls.Load(), eventCalls.Load(), stderr, out)
			}
			for _, want := range []string{"类型", "事件原因", "消息", "最后更新时间", "次数", "Warning", "Unhealthy", "2026-11-19 19:30:23", "31411", "2026-11-19 19:25:23", "31381"} {
				if !strings.Contains(out, want) {
					t.Fatalf("table output missing %q:\n%s", want, out)
				}
			}

			// SERVICE_ID mode: single host auto-selected, JSON output.
			code, out, stderr = run(t, paths, "service", "host", "pod-event", "svc-1", "-o", "json")
			if code != 0 || stderr != "" || hostCalls.Load() != 1 || eventCalls.Load() != 2 || !json.Valid([]byte(out)) {
				t.Fatalf("service-id pod-event json failed: code=%d hostCalls=%d eventCalls=%d stderr=%q out=%q", code, hostCalls.Load(), eventCalls.Load(), stderr, out)
			}

			list := compactResult(t, paths, "service", "host", "list", "svc-1", "--agent")
			row := list["items"].([]any)[0].(map[string]any)
			events := compactResult(t, paths, "service", "host", "pod-event", "--agent",
				"--pod", row["nodeName"].(string), "--cluster-name", row["clusterName"].(string))
			event := events["items"].([]any)[0].(map[string]any)
			if hostCalls.Load() != 2 || eventCalls.Load() != 3 || event["count"] != float64(31411) ||
				event["lastTimestamp"] != "2026-11-19 19:30:23" || events["fields"].(map[string]any)["count"] == nil {
				t.Fatal(list, events, hostCalls.Load(), eventCalls.Load())
			}
		})
	}
}

func TestServiceHostPodEventEmptyAndServicePodLookup(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		if serveOtherNuwaService(t, w, r) {
			return
		}
		switch path.Base(r.URL.Path) {
		case "check":
			assertServiceViewAccess(t, w, r, "ml service host pod-event")
		case "queryServiceHostList":
			fmt.Fprint(w, `{"result":{"code":0,"count":2,"data":[{"nodeName":"pod-a","clusterName":"cluster-a"},{"nodeName":"pod-b","clusterName":"cluster-b"}]}}`)
		case "queryPodEvent":
			body := readRequest(t, r)
			if body["podName"] != "pod-b" || body["clusterName"] != "cluster-b" {
				t.Errorf("unexpected body: %v", body)
			}
			fmt.Fprint(w, `{"result":{"code":0,"des":"success","eventContents":[]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)

	code, out, stderr := run(t, paths, "service", "host", "pod-event", "svc-1", "--pod", "pod-b")
	if code != 0 || stderr != "" || !strings.Contains(out, "暂无 Pod 事件") {
		t.Fatalf("empty pod-event failed: code=%d stderr=%q out=%q", code, stderr, out)
	}

	// Usage errors.
	code, _, stderr = run(t, paths, "service", "host", "pod-event")
	if code != 2 || !strings.Contains(stderr, "请提供 SERVICE_ID") {
		t.Fatalf("expected usage error when no args/flags: code=%d stderr=%q", code, stderr)
	}
	code, _, stderr = run(t, paths, "service", "host", "pod-event", "--cluster-name", "cluster-a")
	if code != 2 || !strings.Contains(stderr, "必须同时指定 --pod") {
		t.Fatalf("expected usage error for cluster without pod: code=%d stderr=%q", code, stderr)
	}
}

func TestServiceHostLogStdoutDynamicContainers(t *testing.T) {
	for _, manager := range []string{"wiserec", "mlops"} {
		t.Run(manager, func(t *testing.T) {
			var containers []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if serveOtherNuwaService(t, w, r) {
					return
				}
				switch path.Base(r.URL.Path) {
				case "check":
					assertServiceViewAccess(t, w, r, "ml service host log-stdout")
				case "queryServiceHostList":
					fmt.Fprint(w, `{"result":{"code":0,"count":1,"data":[{"nodeName":"test001","clusterName":"cluster-a"}]}}`)
				case "queryPodLog":
					body := readRequest(t, r)
					if body["businessId"] != "business-real" || body["podName"] != "test001" {
						t.Errorf("unexpected queryPodLog body: %v", body)
					}
					name, _ := body["containerName"].(string)
					containers = append(containers, name)
					content := "2026-11-19T11:46:10.523164588Z the request body contain reqData\\n2026-11-19T11:46:10.523533608Z [2026-11-19 19:46:10 +0800] [16]: [INFO] start check doing task"
					if name == "init1container" {
						content = "init line 1\\ninit line 2"
					}
					fmt.Fprintf(w, `{
						"version":"1.0.0",
						"meta":{"uuid":"3c66ba0f-f4b1-410f-a633-a46a9545c2a9"},
						"result":{
							"code":0,
							"des":"success",
							"data":{"content":"%s"},
							"containerStates":[
								{"name":"appcontainer","state":"running","restartCount":0,"exitCode":0},
								{"name":"filebeat","state":"running","restartCount":0,"exitCode":0},
								{"name":"registercontainer","state":"running","restartCount":0,"exitCode":0},
								{"name":"init1container","state":"running","restartCount":4051,"exitCode":1,"reason":"Error"}
							]
						}
					}`, content)
				default:
					t.Errorf("unexpected path: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()

			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, manager, "")
			saveState(t, paths, server.URL)

			// 1. Default appcontainer via --pod (single API call).
			containers = nil
			code, out, stderr := run(t, paths, "service", "host", "log-stdout", "--pod", "test001")
			if code != 0 || stderr != "" || len(containers) != 1 || containers[0] != "appcontainer" {
				t.Fatalf("default log-stdout failed: code=%d containers=%v stderr=%q out=%q", code, containers, stderr, out)
			}
			want := strings.Join([]string{
				"1. 容器状态",
				"容器名称：appcontainer，重启次数：0，状态：running",
				"容器名称：filebeat，重启次数：0，状态：running",
				"容器名称：registercontainer，重启次数：0，状态：running",
				"容器名称：init1container，重启次数：4051，状态：running",
				"2. 详细日志",
				"2026-11-19T11:46:10.523164588Z the request body contain reqData",
				"2026-11-19T11:46:10.523533608Z [2026-11-19 19:46:10 +0800] [16]: [INFO] start check doing task",
				"",
			}, "\n")
			if out != want {
				t.Fatalf("unexpected log-stdout output:\ngot:\n%s\nwant:\n%s", out, want)
			}

			// 2. Custom existing container via SERVICE_ID + -c (probe appcontainer, then fetch target).
			containers = nil
			code, out, stderr = run(t, paths, "service", "host", "log-stdout", "svc-1", "-c", "init1container")
			if code != 0 || stderr != "" || len(containers) != 2 || containers[0] != "appcontainer" || containers[1] != "init1container" {
				t.Fatalf("custom container failed: code=%d containers=%v stderr=%q out=%q", code, containers, stderr, out)
			}
			if !strings.Contains(out, "init line 1\ninit line 2\n") {
				t.Fatalf("expected target container log lines:\n%s", out)
			}

			// 3. Non-existent container: probe only once, print exact prompt.
			containers = nil
			code, out, stderr = run(t, paths, "service", "host", "log-stdout", "--pod", "test001", "-c", "sidecar")
			if code != 1 || out != "" || len(containers) != 1 || !strings.Contains(stderr, "该容器没有sidecar类型日志，请确认容器类型是否正确！") {
				t.Fatalf("missing container not rejected properly: code=%d containers=%v stderr=%q out=%q", code, containers, stderr, out)
			}

			// 4. JSON output.
			containers = nil
			code, out, stderr = run(t, paths, "service", "host", "log-stdout", "--pod", "test001", "-o", "json")
			if code != 0 || stderr != "" || !json.Valid([]byte(out)) || !strings.Contains(out, `"containerStates"`) {
				t.Fatalf("json output failed: code=%d stderr=%q out=%q", code, stderr, out)
			}
		})
	}
}

func TestServiceLogsRemovedAndTreeUpdated(t *testing.T) {
	for _, manager := range []string{"wiserec", "mlops"} {
		paths := fixtureConfig(t, t.TempDir(), "https://preview.example.test", "", false, manager, "")
		code, out, stderr := run(t, paths, "tree", "-l", "0")
		if code != 0 || stderr != "" {
			t.Fatalf("%s tree failed: code=%d stderr=%q", manager, code, stderr)
		}
		for _, want := range []string{
			"list  分页查询指定服务的主机视图",
			"log-search  检索指定服务主机的业务日志文件",
			"log-stdout  查询指定服务主机的标准输出日志",
			"pod-event  查询指定服务主机的 Pod 事件",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("%s tree missing %q:\n%s", manager, want, out)
			}
		}
		if strings.Contains(out, "logs  选择服务主机和文件并查看日志") {
			t.Fatalf("%s tree still contains removed ml service logs:\n%s", manager, out)
		}

		// The help panel lists the registered Go service diagnostics.
		code, out, stderr = run(t, paths, "service", "host", "--help")
		if code != 0 || stderr != "" || !strings.Contains(out, "pod-event") || !strings.Contains(out, "log-stdout") || !strings.Contains(out, "log-search") {
			t.Fatalf("%s service host --help failed: code=%d stderr=%q out=%q", manager, code, stderr, out)
		}
	}

	paths := fixtureConfig(t, t.TempDir(), "https://preview.example.test", "", false, "wiserec", "")
	code, help, stderr := run(t, paths, "service", "host", "list", "--help")
	if code != 0 || stderr != "" {
		t.Fatalf("host list help failed: code=%d stderr=%q", code, stderr)
	}
	compact := strings.ReplaceAll(strings.NewReplacer("│", "", "\n", "").Replace(help), " ", "")
	for _, want := range []string{"--status", "主机状态", "可选值：", "-0：正常", "-1：异常", "-2：未发布", "-3：已卸载", "-4：不存在", "--cluster-name"} {
		if !strings.Contains(compact, want) {
			t.Errorf("host list help missing %q:\n%s", want, help)
		}
	}
	code, _, stderr = run(t, paths, "service", "logs", "svc-1")
	if code == 0 || !strings.Contains(stderr, `unknown command "logs"`) {
		t.Fatalf("expected ml service logs to be removed: code=%d stderr=%q", code, stderr)
	}
}

func TestServiceHostListHidesDeployIDInTableAndKeepsInJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		if serveOtherNuwaService(t, w, r) {
			return
		}
		switch path.Base(r.URL.Path) {
		case "check":
			assertServiceViewAccess(t, w, r, "ml service host list")
		case "queryServiceHostList":
			fmt.Fprint(w, `{"result":{"code":0,"count":1,"data":[{"deployId":"dep-123456","clusterName":"cluster-a","nodeName":"pod-a","nodeHost":"10.0.0.1:8080","hostIp":"10.0.0.2","spec":"2C4G","health_status":"0"}]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)

	code, out, stderr := run(t, paths, "service", "host", "list", "svc-1")
	if code != 0 || stderr != "" {
		t.Fatalf("host list table failed: code=%d stderr=%q out=%q", code, stderr, out)
	}
	if strings.Contains(out, "部署 ID") || strings.Contains(out, "dep-123456") {
		t.Fatalf("host list table should not display deployId column:\n%s", out)
	}
	if !strings.Contains(out, "集群") || !strings.Contains(out, "pod名称") {
		t.Fatalf("host list table missing expected columns:\n%s", out)
	}

	code, out, stderr = run(t, paths, "service", "host", "list", "svc-1", "-o", "json")
	if code != 0 || stderr != "" || !json.Valid([]byte(out)) || !strings.Contains(out, `"deployId": "dep-123456"`) {
		t.Fatalf("host list json should retain deployId: code=%d stderr=%q out=%q", code, stderr, out)
	}
}

func TestServiceHostListStatusPresentation(t *testing.T) {
	t.Setenv("COLUMNS", "160")
	statuses := []struct{ raw, label, color string }{
		{`0`, "正常", "green"},
		{`"1"`, "异常", "red"},
		{`2`, "未发布", "yellow"},
		{`"3"`, "已卸载", "blue"},
		{`4`, "不存在", "red"},
		{`"9"`, "9", ""},
		{`""`, "-", ""},
		{`null`, "-", ""},
		{"", "-", ""},
	}
	hosts := make([]map[string]any, len(statuses))
	for i, status := range statuses {
		hosts[i] = map[string]any{"nodeName": fmt.Sprintf("pod-%d", i), "status": "0"}
		if status.raw != "" {
			hosts[i]["health_status"] = json.RawMessage(status.raw)
		}
		if color := serviceHostStatuses.Color(fieldText(json.RawMessage(status.raw))); color != status.color {
			t.Errorf("status %q color = %q, want %q", status.raw, color, status.color)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		if serveOtherNuwaService(t, w, r) {
			return
		}
		switch path.Base(r.URL.Path) {
		case "check":
			assertServiceViewAccess(t, w, r, "ml service host list")
		case "queryServiceHostList":
			if err := json.NewEncoder(w).Encode(map[string]any{
				"result": map[string]any{"code": 0, "count": len(hosts), "data": hosts},
			}); err != nil {
				t.Error(err)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	base := []string{"service", "host", "list", "svc-1"}
	code, table, stderr := run(t, paths, append(base, "-o", "table")...)
	if code != 0 || stderr != "" || strings.Contains(table, "\x1b[") {
		t.Fatalf("expected a plain host list table: code=%d stderr=%q out=%q", code, stderr, table)
	}
	var labels []string
	for _, line := range strings.Split(table, "\n") {
		if strings.HasPrefix(line, "│") {
			cells := strings.Split(line, "│")
			if len(cells) <= 6 {
				t.Fatalf("table row missing status column: %s", line)
			}
			labels = append(labels, strings.TrimSpace(cells[6]))
		}
	}
	if len(labels) != len(statuses) {
		t.Fatalf("unexpected table rows:\n%s", table)
	}
	for i, status := range statuses {
		if labels[i] != status.label {
			t.Errorf("status %q label = %q, want %q", status.raw, labels[i], status.label)
		}
	}
	for _, flags := range [][]string{{"-o", "json"}, {"--agent"}} {
		code, out, stderr := run(t, paths, append(base, flags...)...)
		var result struct {
			Items  []map[string]json.RawMessage
			Fields map[string]string
		}
		if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &result) != nil || len(result.Items) != len(statuses) {
			t.Fatalf("unexpected %v output: code=%d stderr=%q out=%q", flags, code, stderr, out)
		}
		for i, status := range statuses {
			want := status.raw
			if flags[0] == "--agent" && (want == `""` || want == `null`) {
				want = ""
			}
			if raw := string(result.Items[i]["health_status"]); raw != want {
				t.Errorf("%v status = %q, want %q", flags, raw, want)
			}
		}
		if flags[0] == "--agent" && result.Fields["health_status"] != "状态（0=正常, 1=异常, 2=未发布, 3=已卸载, 4=不存在）" {
			t.Errorf("unexpected status field description: %q", result.Fields["health_status"])
		}
	}
}

func TestServiceHostListPagination(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		args                    []string
		page, size              int
		hostIP, status, cluster string
		wantError               string
	}{
		{name: "defaults", page: 1, size: 10},
		{
			name: "maximum size with combined filters",
			args: []string{"--page", "2", "--page-size", "200", "--pod-ip", "10.0.0.1", "--status", "正常", "--cluster-name", " cluster-a "},
			page: 2, size: 200, hostIP: "10.0.0.1", status: "0", cluster: "cluster-a",
		},
		{name: "abnormal code", args: []string{"--status", "1"}, page: 1, size: 10, status: "1"},
		{name: "unpublished", args: []string{"--status", "未发布"}, page: 1, size: 10, status: "2"},
		{name: "uninstalled", args: []string{"--status", "已卸载"}, page: 1, size: 10, status: "3"},
		{name: "missing", args: []string{"--status", "不存在"}, page: 1, size: 10, status: "4"},
		{name: "all statuses", args: []string{"--status", "全部"}, page: 1, size: 10},
		{name: "explicit empty status and cluster", args: []string{"--status=", "--cluster-name="}, page: 1, size: 10},
		{name: "unknown status", args: []string{"--status", "5"}, wantError: "--status 不支持"},
		{name: "zero page", args: []string{"--page", "0"}, wantError: "page 或 page-size 超出有效范围"},
		{name: "zero size", args: []string{"--page-size", "0"}, wantError: "page 或 page-size 超出有效范围"},
		{name: "size above maximum", args: []string{"--page-size", "201"}, wantError: "page 或 page-size 超出有效范围"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hostCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if serveOtherNuwaService(t, w, r) {
					return
				}
				switch path.Base(r.URL.Path) {
				case "check":
					assertServiceViewAccess(t, w, r, "ml service host list")
				case "queryServiceHostList":
					hostCalls.Add(1)
					body := readRequest(t, r)
					if body["pageIndex"] != float64(tc.page) || body["pageSize"] != float64(tc.size) ||
						body["status"] != tc.status || body["clusterName"] != tc.cluster ||
						body["hostIp"] != tc.hostIP || body["serviceId"] != "svc-1" || body["businessId"] != "business-real" {
						t.Errorf("unexpected host list request: %v", body)
					}
					fmt.Fprint(w, `{"result":{"code":0,"count":201,"data":[{"nodeName":"pod-a"}]}}`)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)

			args := append([]string{"service", "host", "list", "svc-1", "-o", "json"}, tc.args...)
			code, out, stderr := run(t, paths, args...)
			if tc.wantError != "" {
				if code != 2 || !strings.Contains(stderr, tc.wantError) || hostCalls.Load() != 0 {
					t.Fatalf("expected usage error before host query: code=%d calls=%d stderr=%q", code, hostCalls.Load(), stderr)
				}
				return
			}
			var result struct {
				PageIndex, PageSize, Total int
			}
			if code != 0 || stderr != "" || hostCalls.Load() != 1 || json.Unmarshal([]byte(out), &result) != nil ||
				result.PageIndex != tc.page || result.PageSize != tc.size || result.Total != 201 {
				t.Fatalf("unexpected pagination result: code=%d calls=%d stderr=%q out=%q", code, hostCalls.Load(), stderr, out)
			}
		})
	}
}

func TestServiceHostListPaginatesFullResponse(t *testing.T) {
	const total = 23
	hosts := make([]map[string]string, total)
	for i := range hosts {
		hosts[i] = map[string]string{"nodeName": fmt.Sprintf("pod-%02d", i+1)}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		if serveOtherNuwaService(t, w, r) {
			return
		}
		switch path.Base(r.URL.Path) {
		case "check":
			assertServiceViewAccess(t, w, r, "ml service host list")
		case "queryServiceHostList":
			if err := json.NewEncoder(w).Encode(map[string]any{
				"result": map[string]any{"code": 0, "count": total, "data": hosts},
			}); err != nil {
				t.Error(err)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)

	code, table, stderr := run(t, paths, "service", "host", "list", "svc-1", "-o", "table")
	if code != 0 || stderr != "" || !strings.Contains(table, "pod-10") || strings.Contains(table, "pod-11") {
		t.Fatalf("table did not stop at ten hosts: code=%d stderr=%q out=%q", code, stderr, table)
	}
	for _, tc := range []struct {
		name        string
		args        []string
		first, last int
		count       int
	}{
		{"default page", []string{"-o", "json"}, 1, 10, 10},
		{"second page", []string{"--agent", "--page", "2"}, 11, 20, 10},
		{"custom size", []string{"-o", "json", "--page", "2", "--page-size", "20"}, 21, 23, 3},
		{"past last page", []string{"-o", "json", "--page", "4"}, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"service", "host", "list", "svc-1"}, tc.args...)
			code, out, stderr := run(t, paths, args...)
			var result struct {
				Items []map[string]string
				Total int
			}
			if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &result) != nil ||
				result.Items == nil || len(result.Items) != tc.count || result.Total != total {
				t.Fatalf("unexpected result: code=%d stderr=%q out=%q", code, stderr, out)
			}
			if tc.count > 0 && (result.Items[0]["nodeName"] != hosts[tc.first-1]["nodeName"] ||
				result.Items[tc.count-1]["nodeName"] != hosts[tc.last-1]["nodeName"]) {
				t.Fatalf("returned the wrong hosts: %v", result.Items)
			}
		})
	}
}
