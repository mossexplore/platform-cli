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

func TestLMServiceList(t *testing.T) {
	t.Setenv("COLUMNS", "360")
	const id = "12fe0b8c-947f-4df2-ad9e-b6d049925e66"
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			assertAccess(t, w, r, "ml lm-service list")
			return
		}
		n := calls.Add(1)
		assertBusinessHeader(t, r)
		if r.URL.Path != "/ai/backend/mep/services/lmsmgr/queryLMSList" || r.Method != "POST" {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		want := map[string]any{
			"businessId": "business-real", "pageIndex": float64(1), "pageSize": float64(10),
			"teamId": "", "queryParam": "", "scaleFlag": "", "lmsName": "", "lmsVersion": "",
			"modelName": "", "lmsType": "", "infraType": "", "inferenceType": "", "owner": "",
		}
		if n == 2 {
			want["lmsName"], want["lmsVersion"], want["modelName"], want["owner"] = "demo", "v", "model", "user"
			want["lmsType"], want["infraType"], want["inferenceType"] = "custom", "nuwa", "online"
			want["pageSize"] = float64(200)
		}
		if got := readRequest(t, r); !reflect.DeepEqual(got, want) {
			t.Errorf("request %v, want %v", got, want)
		}
		if n == 4 {
			fmt.Fprint(w, `{"result":{"code":0,"count":0,"lms":[]}}`)
			return
		}
		fmt.Fprintf(w, `{"result":{"code":0,"count":1,"lms":[{"lmsId":"%s","status":"1","businessId":"business-real",
"roleInstanceNumInfo":{"prompt":0,"decoder":2},"rolePodNumInfo":{"prompt":2,"decoder":3},
"lmsType":"custom","infraType":"nuwa","inferenceType":"online",
"createTime":"2026-09-08T06:54:36.000+00:00","updateTime":"2026-12-08 10:30:02","extra":42}]}}`, id)
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	code, out, stderr := run(t, paths, "lm-service", "list")
	for _, v := range []string{id, "异常", "0/2", "2/3", "自定义部署", "云原生", "在线推理", "2026-09-08 14:54:36", "2026-12-08 10:30:02"} {
		if code != 0 || stderr != "" || !strings.Contains(out, v) {
			t.Fatalf("missing %s: %s %s", v, out, stderr)
		}
	}
	a := compactResult(t, paths, "lm-service", "list", "--name", " demo ",
		"--model-name", "model", "--service-version", "v", "--owner", "user",
		"--infra-type", "云原生", "--service-type", "custom", "--inference-type", "在线推理",
		"--page-size", "200", "--agent")
	row := a["items"].([]any)[0].(map[string]any)
	display := row["display"].(map[string]any)
	if len(a["columns"].([]any)) != 18 || row["extra"] != nil || row["status"] != "1" ||
		display["status"] != "异常" || display["rolePodNumInfo"] != "2/3" ||
		row["rolePodNumInfo"].(map[string]any)["decoder"] != float64(3) ||
		!strings.Contains(a["fields"].(map[string]any)["lmsType"].(string), "predict_separate=推荐大模型分离部署") {
		t.Fatal(a)
	}
	code, out, stderr = run(t, paths, "lm-service", "list", "-o", "json")
	if code != 0 || !strings.Contains(out, `"extra": 42`) || !strings.Contains(out, `"total": 1`) {
		t.Fatal(out, stderr)
	}
	code, out, stderr = run(t, paths, "lm-service", "list")
	if code != 0 || !strings.Contains(out, "暂无大模型服务记录") {
		t.Fatal(out, stderr)
	}
	for _, args := range [][]string{{"--name", " "}, {"--service-type", "bad"}, {"--infra-type", "online"}, {"--inference-type", "custom"}, {"--agent", "-o", "json"}} {
		if code, _, _ := run(t, paths, append([]string{"lm-service", "list"}, args...)...); code == 0 || calls.Load() != 4 {
			t.Fatal(args)
		}
	}
}

func TestLMServiceValues(t *testing.T) {
	for raw, want := range map[string]string{"": "-", "null": "-", "{}": "-", `{"prompt":0}`: "0", `{"z":3,"b":2,"a":0}`: "3/2/0"} {
		if got := lmRoleCounts([]byte(raw)); got != want {
			t.Errorf("%s: %s", raw, got)
		}
	}
	status := lmServiceEnums["status"]
	if status.Color("0") != "green" || status.Color("1") != "yellow" || status.Label("9") != "9" {
		t.Fatal(status)
	}
	for _, p := range lmServiceParams {
		for _, opt := range p.options {
			for _, v := range []string{opt.Input, opt.Label} {
				if got, ok := p.options.find(v); !ok || got.APICode != opt.Input {
					t.Error(v)
				}
			}
		}
	}
}
