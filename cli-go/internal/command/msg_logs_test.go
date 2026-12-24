package command

import (
	"bufio"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const gatewayLogHostResult = `{"code":0,"count":1,"businessId":"other","data":[{"nodeName":"pod","clusterName":"east","health_status":1}]}`

func gatewayLogFixture(t *testing.T, manager string, reply func(string, map[string]any) string) localstate.Paths {
	t.Helper()
	return gatewayLogServer(t, manager, "ml msg host log-search", reply)
}

func gatewayLogServer(t *testing.T, manager, command string, reply func(string, map[string]any) string) localstate.Paths {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		if r.URL.Path == "/cli-permission/api/v1/access/check" {
			assertAccess(t, w, r, command)
			return
		}
		action := path.Base(r.URL.Path)
		if r.Method != "POST" || r.URL.Path != gatewayNodePath && r.URL.Path != gatewayWorkloadPath && r.URL.Path != "/ai/backend/mep/services/gateway/queryServiceByGatewayId" && r.URL.Path != "/ai/backend/mep/services/queryGatewayHostList" && r.URL.Path != "/ai/backend/mep/services/rtcContainer/"+action {
			t.Error(r.Method, r.URL.Path)
		}
		b := readRequest(t, r)
		if strings.HasPrefix(action, "queryPodAdvanceLog") {
			data, ok := b["data"].(map[string]any)
			if !ok || data["businessId"] != "other" || data["type"] != "gateway" || data["belongingService"] != "" {
				t.Error("invalid gateway request", b)
			}
		}
		fmt.Fprintf(w, `{"result":%s}`, reply(action, b))
	}))
	t.Cleanup(s.Close)
	p := fixtureConfig(t, t.TempDir(), s.URL, s.URL, false, manager, "")
	saveState(t, p, s.URL)
	setTestAdminRole(t, p, false, true)
	return p
}

func TestGatewayLogRequests(t *testing.T) {
	for _, kind := range []string{"run", "interface", "gc", "router", "service", "switch", "stat", "access"} {
		t.Run(kind, func(t *testing.T) {
			var calls atomic.Int32
			var uuid atomic.Value
			p := gatewayLogFixture(t, "wiserec", func(action string, b map[string]any) string {
				step := calls.Add(1)
				switch step {
				case 1:
					if action != "queryServiceByGatewayId" || b["gatewayId"] != "gw" || b["clusterName"] != "east" {
						t.Error(action, b)
					}
					return `{"code":0,"data":[{"blockId":"one","gatewayId":"gw"}]}`
				case 2, 3:
					if action != "queryGatewayHostList" || !reflect.DeepEqual(b["blockIds"], []any{"one"}) || b["clusterName"] != "east" || b["pageIndex"] != float64(step-1) {
						t.Error(action, b)
					}
					if step == 2 {
						return `{"code":0,"businessId":"other","count":2,"data":[{"nodeName":"pod","clusterName":"west"}]}`
					}
					return `{"code":0,"count":2,"businessId":"other","data":[{"nodeName":"pod","clusterName":"east","health_status":1}]}`
				}
				meta, _ := b["meta"].(map[string]any)
				id, _ := meta["uuid"].(string)
				if b["version"] != "1.0" || id == "" || uuid.Swap(id) == id || len(b) != 3 {
					t.Error(b)
				}
				search := map[string]any{"type": kind}
				want := map[string]any{"businessId": "other", "podStatus": float64(0), "podName": "pod", "clusterName": "east", "type": "gateway", "belongingService": "", "serviceLogSearch": search}
				if step == 4 {
					if action != "queryPodAdvanceLogFileList" || !reflect.DeepEqual(want, b["data"]) {
						t.Error(action, b)
					}
					return `{"code":0,"podLogFiles":[{"fileName":"other.log"},{"fileName":"run.log"}]}`
				}
				search["line"], search["keywords"], search["logFileName"] = float64(200), []any{}, "run.log"
				search["searchOrder"], search["grepScope"], search["grepLine"] = "tail", "C", float64(0)
				if kind == "router" {
					search["line"], search["keywords"], search["searchOrder"] = float64(500), []any{"a,b", "two words"}, "head"
					search["grepScope"], search["grepLine"] = "B", float64(3)
				}
				if step != 5 || action != "queryPodAdvanceLog" || !reflect.DeepEqual(want, b["data"]) {
					t.Error(action, b)
				}
				return `{"code":0,"data":{"content":"第一行\n\n  last\\n"}}`
			})
			args := strings.Fields("msg host log-search gw -A --pod pod --cluster-name east --type " + kind + " --file run.log --no-input")
			if kind == "router" {
				args = append(args, "-n", "500", "-k", "a,b", "--keyword", "two words", "--search-order", "head", "--grep-scope", "B", "--grep-line", "3")
			}
			code, out, err := run(t, p, args...)
			if code != 0 || out != "第一行\n\n  last\\n" || err != "" || calls.Load() != 5 {
				t.Fatal(code, out, err, calls.Load())
			}
		})
	}
}

func TestGatewayLogAgent(t *testing.T) {
	var content atomic.Int32
	p := gatewayLogFixture(t, "mlops", func(action string, b map[string]any) string {
		switch action {
		case "queryServiceByGatewayId":
			return `{"code":0,"data":[{"blockId":"b"}]}`
		case "queryGatewayHostList":
			return gatewayLogHostResult
		case "queryPodAdvanceLogFileList":
			return `{"code":0,"podLogFiles":[{"fileName":"a.log","fileSize":"42","updateTime":1798077993000,"extra":"secret"}]}`
		case "queryPodAdvanceLog":
			content.Add(1)
			return `{"code":0,"data":{"content":""}}`
		default:
			t.Error(action)
			return "{}"
		}
	})
	setTestAdminRole(t, p, true, false)
	args := strings.Fields("msg host log-search gw --type run --agent")
	list := compactResult(t, p, append(args, "--list")...)
	if content.Load() != 0 || list["gatewayId"] != "gw" || list["type"] != "run" || list["podName"] != "pod" || list["clusterName"] != "east" || strings.Contains(fmt.Sprint(list), "secret") || !strings.Contains(fmt.Sprint(list), "2026-12-24 10:06:33") {
		t.Fatal(list)
	}
	data := compactResult(t, p, args...)
	if content.Load() != 1 || data["content"] != "" || data["fileName"] != "a.log" || data["gatewayId"] != "gw" || data["clusterName"] != "east" {
		t.Fatal(data)
	}
}

func TestGatewayLogGuards(t *testing.T) {
	p := gatewayLogFixture(t, "mlops", func(action string, b map[string]any) string { t.Error(action, b); return "{}" })
	for _, s := range []string{"", "gw --no-input", "gw --type invalid", "gw --type run --pod abc", "gw --type run --cluster-name east", "gw --type gc -n 0", "gw --type gc --grep-line -1", "gw --type gc --grep-scope X", "gw --type gc --search-order desc", "gw --type run --list -k a", "gw --type run --list --file f", "gw --type run --list -n 200", "gw --type run --list --grep-line 0"} {
		if code, out, err := run(t, p, strings.Fields("msg host log-search "+s)...); code != 2 {
			t.Error(s, code, out, err)
		}
	}
	setTestAdminRole(t, p, false, false)
	for _, mode := range []string{"--list", "-A --file run.log"} {
		code, out, err := run(t, p, strings.Fields("msg host log-search gw --agent --type run "+mode)...)
		if code == 0 || !strings.Contains(out, "PERMISSION_DENIED") {
			t.Fatal(code, out, err)
		}
	}
}

func TestGatewayLogSelectionErrors(t *testing.T) {
	for _, tc := range []struct{ args, hosts, files, expect string }{
		{"--pod missing --cluster-name east", gatewayLogHostResult, "", "未找到"},
		{"", `{"code":0,"businessId":"other","data":[{"nodeName":"a","clusterName":"c"},{"nodeName":"b","clusterName":"c"}]}`, "", "POD_AMBIGUOUS"},
		{"", gatewayLogHostResult, `[{"fileName":"a"},{"fileName":"b"}]`, "LOG_FILE_AMBIGUOUS"},
		{"--file a", gatewayLogHostResult, `[{"fileName":"a"},{"fileName":"a"}]`, "LOG_FILE_AMBIGUOUS"},
		{"--file absent", gatewayLogHostResult, `[]`, "LOG_FILE_NOT_FOUND"},
		{"", gatewayLogHostResult, `[{}]`, "fileName"},
		{"", gatewayLogHostResult, `[]`, ""},
	} {
		p := gatewayLogFixture(t, "wiserec", func(action string, _ map[string]any) string {
			switch action {
			case "queryServiceByGatewayId":
				return `{"code":0,"data":[{"blockId":"b"}]}`
			case "queryGatewayHostList":
				return tc.hosts
			case "queryPodAdvanceLogFileList":
				if tc.files != "" {
					return `{"code":0,"podLogFiles":` + tc.files + `}`
				}
			}
			t.Error(action)
			return "{}"
		})
		code, out, err := run(t, p, strings.Fields("msg host log-search gw --type run --agent "+tc.args)...)
		if tc.expect == "" {
			if code != 0 || strings.Contains(out, "fileName") || !strings.Contains(out, `"content":""`) {
				t.Error(code, out, err)
			}
		} else if code == 0 || !strings.Contains(out, tc.expect) {
			t.Error(tc.expect, code, out, err)
		}
	}
}

func TestGatewayLogInteractivePages(t *testing.T) {
	cmd := &cobra.Command{}
	var prompt bytes.Buffer
	cmd.SetErr(&prompt)
	calls := 0
	fetch := func(page int) (platform.Record, error) {
		calls++
		var rows []map[string]any
		for i := 0; i < 10; i++ {
			rows = append(rows, map[string]any{"nodeName": fmt.Sprintf("p%d", i), "clusterName": fmt.Sprint(page), "health_status": 1})
		}
		if page == 2 {
			rows = rows[:1]
		}
		result := platform.Record{}
		_ = result.Put("businessId", "other")
		return result, result.Put("data", rows)
	}
	row, err := selectGatewayLogHost(cmd, bufio.NewReader(strings.NewReader("n\np\nn\n1\n")), fetch, "", "", true, false)
	if err != nil || row.Text("clusterName") != "2" || calls != 2 || !strings.Contains(prompt.String(), "异常") {
		t.Fatal(err, row, calls, prompt.String())
	}
}

func TestGatewayLogContentBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		success          bool
	}{
		{"empty", `{"code":0,"data":{"content":""}}`, "", true},
		{"null", `{"code":0,"data":{"content":null}}`, "content", false},
		{"rotation", `{"code":1}`, "--list", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			p := gatewayLogFixture(t, "mlops", func(action string, b map[string]any) string {
				switch action {
				case "queryServiceByGatewayId":
					return `{"code":0,"data":[{"blockId":"b"}]}`
				case "queryGatewayHostList":
					return gatewayLogHostResult
				case "queryPodAdvanceLogFileList":
					return `{"code":0,"podLogFiles":[{"fileName":"run.log","fileSize":10,"updateTime":1798077993000}]}`
				case "queryPodAdvanceLog":
					calls.Add(1)
					return tc.body
				default:
					t.Error(action)
					return "{}"
				}
			})
			args := strings.Fields("msg host log-search gw --type run --no-input")
			code, out, err := run(t, p, append(args, "--list")...)
			if code != 0 || calls.Load() != 0 || !strings.Contains(out, "run.log") || !strings.Contains(out, "2026-12-24 10:06:33") {
				t.Fatal(code, out, err)
			}
			code, out, err = run(t, p, args...)
			if calls.Load() != 1 || (code == 0) != tc.success || out != "" || !strings.Contains(err, tc.want) {
				t.Fatal(calls.Load(), code, out, err)
			}
		})
	}
}

func TestGatewayLogHostRejectsRepeat(t *testing.T) {
	fetch := func(page int) (platform.Record, error) {
		if page > 2 {
			t.Fatal(page)
		}
		result := platform.Record{}
		_ = result.Put("businessId", "other")
		_ = result.Put("count", 2)
		_ = result.Put("data", []map[string]string{{"nodeName": "pod", "clusterName": "east"}})
		return result, nil
	}
	_, err := selectGatewayLogHost(&cobra.Command{}, nil, fetch, "pod", "east", false, false)
	if err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatal(err)
	}
}

func TestGatewayLogBusinessGuards(t *testing.T) {
	for _, command := range []string{"ml msg host log-search", nodeLogCommand} {
		for _, tc := range []struct{ name, field, want string }{
			{"missing", "", "BUSINESS_ID_REQUIRED"},
			{"blank", `"businessId":" ",`, "BUSINESS_ID_REQUIRED"},
			{"null", `"businessId":null,`, "BUSINESS_ID_REQUIRED"},
			{"changed", `"businessId":"different",`, "BUSINESS_ID_MISMATCH"},
		} {
			t.Run(command+"/"+tc.name, func(t *testing.T) {
				p := gatewayLogServer(t, "wiserec", command, func(action string, b map[string]any) string {
					switch action {
					case "queryServiceByGatewayId":
						return `{"code":0,"data":[{"blockId":"b"}]}`
					case "queryGatewayHostList", "queryInfraInfoByDeployId":
						if b["pageIndex"] == float64(1) {
							return `{"code":0,"count":2,"businessId":"other","data":[{"nodeName":"first","clusterName":"east"}]}`
						}
						return `{"code":0,"count":2,` + tc.field + `"data":[{"nodeName":"pod","clusterName":"east","businessId":"other"}]}`
					default:
						t.Error("unexpected request", action)
						return "{}"
					}
				})
				args := strings.Fields(command + " id --pod pod --cluster-name east --type run --agent")
				code, out, err := run(t, p, args[1:]...)
				if code == 0 || !strings.Contains(out, tc.want) {
					t.Fatal(code, out, err)
				}
			})
		}
	}
}
