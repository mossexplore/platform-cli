package command

import (
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

const nodeLogCommand = "ml msg deployment node log-search"

func TestMSGNodeLogRequests(t *testing.T) {
	for _, kind := range []string{"run", "interface", "gc", "router", "service", "switch", "stat", "access"} {
		t.Run(kind, func(t *testing.T) {
			var calls atomic.Int32
			var uuid atomic.Value
			p := gatewayLogServer(t, "mlops", nodeLogCommand, func(action string, b map[string]any) string {
				step := calls.Add(1)
				switch step {
				case 1, 3:
					want := map[string]any{"deployId": "d", "pageIndex": float64((step + 1) / 2), "pageSize": float64(10), "status": "", "hostIp": "", "nodeHost": "", "clusterName": ""}
					if action != "queryInfraInfoByDeployId" || !reflect.DeepEqual(b, want) {
						t.Error(action, b)
					}
					if step == 1 {
						return `{"code":0,"businessId":"other","count":2,"data":[{"nodeName":"first","nodeId":"1"}]}`
					}
					return `{"code":0,"businessId":"other","count":2,"data":[{"nodeName":"target","nodeId":"2","health_status":1}]}`
				case 2:
					if action != "queryDeployByBlockId" || b["blockId"] != "b" || len(b) != 3 {
						t.Error(action, b)
					}
					return `{"code":0,"data":[{"deployId":"other","clusterName":"west"},{"deployId":"d","clusterName":"east","deployYaml":"private"}]}`
				}
				meta, _ := b["meta"].(map[string]any)
				id, _ := meta["uuid"].(string)
				if b["version"] != "1.0" || id == "" || uuid.Swap(id) == id {
					t.Error(b)
				}
				search := map[string]any{"type": kind}
				want := map[string]any{"businessId": "other", "type": "gateway", "podName": "target", "clusterName": "east", "podStatus": float64(0), "belongingService": "", "serviceLogSearch": search}
				if step == 4 {
					if action != "queryPodAdvanceLogFileList" || !reflect.DeepEqual(want, b["data"]) {
						t.Error(action, b)
					}
					return `{"code":0,"podLogFiles":[{"fileName":"other.log"},{"fileName":"pod.log"}]}`
				}
				search["keywords"], search["line"], search["searchOrder"] = []any{"a", "b"}, float64(50), "tail"
				search["logFileName"], search["grepScope"], search["grepLine"] = "pod.log", "C", float64(3)
				if action != "queryPodAdvanceLog" || step != 5 || !reflect.DeepEqual(want, b["data"]) {
					t.Error(action, b)
				}
				return `{"code":0,"data":{"content":"first\n  second"}}`
			})
			args := strings.Fields("msg deployment node log-search d --block-id b --pod target --type " + kind + " -k a -k b -n 50 --grep-line 3 --file pod.log -A --agent")
			result := compactResult(t, p, args...)
			if calls.Load() != 5 || result["deployId"] != "d" || result["nodeId"] != "2" || result["clusterName"] != "east" || result["podName"] != "target" || result["type"] != kind || result["content"] != "first\n  second" || result["gatewayId"] != nil || strings.Contains(fmt.Sprint(result), "private") {
				t.Fatal(result, calls.Load())
			}
		})
	}
}

func TestMSGNodeLogList(t *testing.T) {
	for _, tc := range []struct{ resp, args string }{
		{`{"code":0,"businessId":"other","data":[{"nodeName":"pod","clusterName":"east","blockId":"b"}]}`, ""},
		{`{"code":0,"businessId":"other","clusterName":"east","data":[{"nodeName":"pod"}]}`, "--pod pod"},
		{`{"code":0,"businessId":"other","data":[{"nodeName":"pod"}]}`, "--cluster-name east --pod pod"},
		{`{"code":0,"businessId":"other","data":[{"nodeName":"pod","blockId":"b"}]}`, ""},
	} {
		var lists atomic.Int32
		p := gatewayLogServer(t, "wiserec", nodeLogCommand, func(action string, b map[string]any) string {
			switch action {
			case "queryInfraInfoByDeployId":
				return tc.resp
			case "queryDeployByBlockId":
				if strings.Contains(tc.resp, "clusterName") || b["blockId"] != "b" {
					t.Error(b)
				}
				return `{"code":0,"data":[{"deployId":"d","clusterName":"east"}]}`
			case "queryPodAdvanceLogFileList":
				lists.Add(1)
				return `{"code":0,"podLogFiles":[{"fileName":"run.log","updateTime":1798077993000}]}`
			default:
				t.Error(action)
				return "{}"
			}
		})
		setTestAdminRole(t, p, true, false)
		result := compactResult(t, p, strings.Fields("msg deployment node log-search d --type run --list --agent "+tc.args)...)
		if result["deployId"] != "d" || result["podName"] != "pod" || result["clusterName"] != "east" || !strings.Contains(fmt.Sprint(result), "run.log") || lists.Load() != 1 {
			t.Fatal(result)
		}
	}
}

func TestMSGNodeLogStopsBeforeLogs(t *testing.T) {
	for _, tc := range []struct{ rows, args, want string }{
		{`[{"nodeName":"pod"}]`, "", "CLUSTER_REQUIRED"},
		{`[{"nodeName":"pod","clusterName":"east"}]`, "--pod other", "POD_NOT_FOUND"},
		{`[{"nodeName":"pod","clusterName":"east"}]`, "--cluster-name west", "集群名称"},
		{`[{"nodeName":"pod","deployId":"other"}]`, "--cluster-name east", "部署 ID"},
		{`[{"nodeName":"pod"}]`, "--block-id b", "未找到指定部署"},
		{`[{"nodeName":"p1"},{"nodeName":"p2"}]`, "--cluster-name east", "POD_AMBIGUOUS"},
	} {
		p := gatewayLogServer(t, "wiserec", nodeLogCommand, func(action string, b map[string]any) string {
			switch action {
			case "queryInfraInfoByDeployId":
				return `{"code":0,"businessId":"other","data":` + tc.rows + `}`
			case "queryDeployByBlockId":
				return `{"code":0,"data":[]}`
			default:
				t.Error(action, b)
				return "{}"
			}
		})
		code, out, err := run(t, p, strings.Fields("msg deployment node log-search d --agent --type run "+tc.args)...)
		if code == 0 || !strings.Contains(out+err, tc.want) {
			t.Error(tc, code, out, err)
		}
	}
	p := gatewayLogServer(t, "wiserec", nodeLogCommand, func(action string, b map[string]any) string { t.Error(action, b); return "{}" })
	setTestAdminRole(t, p, false, false)
	for _, mode := range []string{"", "-A"} {
		code, out, err := run(t, p, strings.Fields("msg deployment node log-search d --type run --agent "+mode)...)
		if code == 0 || !strings.Contains(out, "PERMISSION_DENIED") {
			t.Error(code, out, err)
		}
	}
	for _, args := range []string{"d --list", "d --type run --list -n 20", "d --type metrics", "d --type run --block-id="} {
		if code, out, err := run(t, p, strings.Fields("msg deployment node log-search "+args)...); code != 2 {
			t.Error(args, code, out, err)
		}
	}
}
