package command

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func TestLMPodLog(t *testing.T) {
	const pods = `{"count":1,"lmsPodList":[{"lmsPodName":"pod"}]}`
	const containers = `{"count":2,"containers":["filebeat","appcontainer"],"extra":42}`
	const others = `{"count":2,"containers":["worker","sidecar"]}`
	const logs = `{"containerStates":[{"name":"appcontainer","state":"Running","restartCount":0}],"data":{"content":"line1\n\n  line2\n"},"extra":99}`
	for _, tc := range []struct {
		name, args, pods, containers, container, log string
		want                                         []string
		fail                                         bool
	}{
		{"default", "--pod pod", "", containers, "appcontainer", logs, []string{"容器状态", "Running", "重启次数：0", "详细日志", "line1\n\n  line2\n"}, false},
		{"explicit", "--pod pod -c filebeat --agent", "", containers, "filebeat", logs, []string{`"lmsId":"svc"`, `"podName":"pod"`, `"containerName":"filebeat"`, `"containers":["filebeat","appcontainer"]`, `"containerStates"`, `line1\n\n  line2`}, false},
		{"single fallback", "--no-input", pods, `{"count":1,"containers":["worker"]}`, "worker", `{"data":{"content":"text"}}`, []string{"暂无容器状态信息", "text"}, false},
		{"empty log", "--pod pod", "", containers, "appcontainer", `{"data":null}`, []string{"暂无日志内容"}, false},
		{"log json", "--pod pod -o json", "", containers, "appcontainer", logs, []string{`"extra": 99`}, false},
		{"list", "--pod pod --list-containers", "", containers, "", "", []string{"序号", "默认容器", "filebeat", "否", "appcontainer", "是", "共 2 个容器"}, false},
		{"list json", "--pod pod --list-containers -o json", "", containers, "", "", []string{`"extra": 42`}, false},
		{"list agent", "--list-containers --agent", pods, containers, "", "", []string{`"pagination":"unpaged"`, `"total":2`, `"returnedCount":2`, `"isDefault":true`, `"name":"filebeat"`, `"columns"`}, false},
		{"no pods", "--agent", `{"count":0,"lmsPodList":[]}`, "", "", "", []string{"没有可用的 Pod"}, true},
		{"ambiguous pod", "--agent", `{"count":2,"lmsPodList":[{"lmsPodName":"p1"},{"lmsPodName":"p2"}]}`, "", "", "", []string{"POD_AMBIGUOUS", `"candidates":["p1","p2"]`}, true},
		{"ambiguous container", "--pod pod --agent", "", others, "", "", []string{"CONTAINER_AMBIGUOUS", `"candidates":["worker","sidecar"]`}, true},
		{"unknown", "--pod pod -c Filebeat", "", containers, "", "", []string{"不存在容器 Filebeat", "filebeat、appcontainer"}, true},
		{"empty", "--pod pod", "", `{"containers":[],"count":0}`, "", "", []string{"暂无可用容器"}, true},
		{"missing", "--pod pod", "", `{"count":1}`, "", "", []string{"containers"}, true},
		{"invalid", "--pod pod", "", `{"containers":[null]}`, "", "", []string{"空白名称"}, true},
		{"denied", "--pod pod", "", "403", "", "", []string{"403"}, true},
		{"expired", "--pod pod", "", "401", "", "", []string{"401"}, true},
		{"conflict", "--pod pod --list-containers -c filebeat", "", "", "", "", nil, true},
		{"format conflict", "--pod pod -o json --agent", "", "", "", "", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var steps []string
			if tc.pods != "" {
				steps = append(steps, "queryLMSPodList")
			}
			if tc.containers != "" {
				steps = append(steps, "queryLMSPodContainers")
			}
			if tc.container != "" {
				steps = append(steps, "queryPodLog")
			}
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml lm-service pod log-stdout")
					return
				}
				assertBusinessHeader(t, r)
				n := int(calls.Add(1)) - 1
				if n >= len(steps) {
					t.Errorf("unexpected %s", r.URL.Path)
					w.WriteHeader(400)
					return
				}
				path := "/ai/backend/mep/services/lmsmgr/" + steps[n]
				body := map[string]any{"businessId": "business-real", "lmsId": "svc"}
				response := tc.containers
				switch steps[n] {
				case "queryLMSPodList":
					response = tc.pods
					body["pageIndex"], body["pageSize"], body["quotaType"] = float64(1), float64(10), nil
					for _, k := range []string{"cceClusterName", "lmsInstanceName", "lmsGroupName", "lmsPodIp", "status"} {
						body[k] = ""
					}
				case "queryLMSPodContainers":
					body["lmsPodName"] = "pod"
				case "queryPodLog":
					path = "/ai/backend/mep/services/rtcContainer/queryPodLog"
					response = tc.log
					delete(body, "lmsId")
					body["podName"], body["containerName"] = "pod", tc.container
				}
				if got := readRequest(t, r); r.Method != "POST" || r.URL.Path != path || !reflect.DeepEqual(got, body) {
					t.Errorf("%s %s %v, want %s %v", r.Method, r.URL.Path, got, path, body)
				}
				if response == "403" {
					w.WriteHeader(403)
					return
				}
				if response == "401" {
					w.WriteHeader(401)
					return
				}
				fmt.Fprintf(w, `{"result":{"code":0,%s}}`, response[1:len(response)-1])
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, strings.Fields("lm-service pod log-stdout svc "+tc.args)...)
			if (code != 0) != tc.fail || int(calls.Load()) != len(steps) {
				t.Fatalf("%d %s %s: requests %d, want %v", code, out, stderr, calls.Load(), steps)
			}
			if strings.Contains(tc.args, "--agent") && out != "" && !json.Valid([]byte(out)) {
				t.Fatal(out)
			}
			for _, v := range tc.want {
				if !strings.Contains(out+stderr, v) {
					t.Errorf("missing %q in %s %s", v, out, stderr)
				}
			}
		})
	}
}

func TestLMPodLogSelection(t *testing.T) {
	var prompts bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&prompts)
	input := bufio.NewReader(strings.NewReader("n\np\nn\n1\n2\n"))
	var pages []int
	fetch := func(page int) (platform.Record, error) {
		pages = append(pages, page)
		r := platform.Record{}
		_ = r.Put("count", 11)
		_ = r.Put("lmsPodList", []map[string]any{{"lmsPodName": fmt.Sprintf("pod-%d", page), "lmsPodRole": "decoder", "status": 1, "lmsPodIp": "ip:80"}})
		return r, nil
	}
	name, err := pickLMPod(cmd, input, true, fetch)
	if err != nil || name != "pod-2" || !reflect.DeepEqual(pages, []int{1, 2, 1, 2}) || !strings.Contains(prompts.String(), "decoder · ip:80 · 异常") {
		t.Fatal(name, err, pages, prompts.String())
	}
	target, err := chooseLMContainer(cmd, input, true, []string{"first", "second"}, defaultPodLogContainer, false)
	if err != nil || target != "second" {
		t.Fatal(target, err)
	}
	if _, err := pickLMPod(cmd, bufio.NewReader(strings.NewReader("q\n")), true, fetch); err != silentExit(130) {
		t.Fatal(err)
	}
}
