package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

const serviceBlock = `{"blockId":"12d3da04-64b3-465e-b8e2-f042f7bb78c6","serviceId":"svc","region":"east","domain":"site","clusterName":"az",
 "imageName":"repo","imageVersion":"tag","cpuLimit":"7","memoryLimit":57,"npuLimit":0,"inferId":"x","inferPkgId":"wrong","yamlId":"x",
 "replicas":0,"availableReplicas":6,"createTime":1796289824000,"updateTime":"2026-12-03T09:23:44Z","description":"desc",
 "envs":[{"envKey":"KEY","envValue":"a=b","other":"hidden"},{"envKey":"KEY","envValue":""}],
 "hostIpNames":[{"hostIp":"10.0.0.1","hostName":"demo.local"}],"deployYaml":"hidden"}`

func deploymentFixture(t *testing.T, action string, reply func(http.ResponseWriter, string, map[string]any)) localstate.Paths {
	t.Helper()
	t.Setenv("COLUMNS", "400")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			assertServiceViewAccess(t, w, r, "ml service deployment "+action)
			return
		}
		assertBusinessHeader(t, r)
		if serveOtherNuwaService(t, w, r) {
			return
		}
		body := readRequest(t, r)
		if r.Method != "POST" {
			t.Error(r.Method)
		}
		if r.URL.Path == containerPrefix+"queryDetail" {
			if len(body) != 4 || body["serviceId"] != "svc" || body["businessId"] != "business-real" {
				t.Error(body)
			}
		} else if (action == "block" || action == "yaml") && r.URL.Path == containerPrefix+"queryServiceBlockDetail" {
			if len(body) != 4 || body["blockId"] != "b" || body["businessId"] != "business-real" {
				t.Error(body)
			}
		} else if action != "list" {
			t.Error(r.URL.Path)
		}
		reply(w, r.URL.Path, body)
	}))
	t.Cleanup(server.Close)
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "mlops", "")
	saveState(t, paths, server.URL)
	return paths
}

func TestServiceDeploymentList(t *testing.T) {
	var frameworks, templates atomic.Int32
	paths := deploymentFixture(t, "list", func(w http.ResponseWriter, path string, b map[string]any) {
		switch path {
		case containerPrefix + "queryDetail":
			if b["pageIndex"] != float64(2) || b["pageSize"] != float64(20) {
				t.Error(b)
			}
			fmt.Fprintf(w, `{"result":{"code":0,"data":[%s,{"blockId":"b2","inferId":"x","yamlId":"x","envs":[]}]}}`, serviceBlock)
		case "/ai/backend/mep/scm/frameworkPkg/queryFrameworkPkgDetail":
			frameworks.Add(1)
			if len(b) != 1 || b["frameworkPkgId"] != "x" {
				t.Error(b)
			}
			fmt.Fprint(w, `{"result":{"code":0,"data":{"name":"python","version":"v1"}}}`)
		case "/ai/backend/mep/deployyaml/queryDeployYamlDetail":
			templates.Add(1)
			if len(b) != 1 || b["yamlId"] != "x" {
				t.Error(b)
			}
			fmt.Fprint(w, `{"result":{"code":0,"template":{"name":"yaml","version":"v2"}}}`)
		default:
			t.Error(path)
		}
	})
	args := strings.Fields("service deployment list svc --page 2 --page-size 20")
	code, out, stderr := run(t, paths, args...)
	for _, hidden := range []string{"Block ID", "blockId", "--show-id", "12d3da04-64b3-465e-b8e2-f042f7bb78c6"} {
		if strings.Contains(out, hidden) {
			t.Fatal(hidden, out)
		}
	}
	for _, want := range []string{"区域", "Block 名称", "repo tag", "7C57G", "python@v1", "yaml@v2", "2 项", "0 项", "0/6", "2026-12-03 17:23:44", "第 2 页 · 每页 20 条 · 本页返回 2 条", "deployment env svc", "deployment hosts svc"} {
		if code != 0 || !strings.Contains(out, want) || strings.Contains(out, "a=b") {
			t.Fatal(want, out, stderr)
		}
	}
	a := compactResult(t, paths, append(args, "--agent")...)
	data, _ := json.Marshal(a)
	for _, hidden := range []string{"a=b", "demo.local", "hidden", "deployYaml", "hostIpNames", "envs"} {
		if strings.Contains(string(data), hidden) {
			t.Fatal(hidden)
		}
	}
	row := a["items"].([]any)[0].(map[string]any)
	display := row["display"].(map[string]any)
	if row["blockId"] != "12d3da04-64b3-465e-b8e2-f042f7bb78c6" || a["columns"].([]any)[0].(map[string]any)["key"] != "region" || len(a["columns"].([]any)) != 14 || a["total"] != nil || a["returnedCount"] != float64(2) || a["pagination"] != "paged" || row["envCount"] != float64(2) || row["hostMappingCount"] != float64(1) || display["framework"] != "python@v1" || display["yamlTemplate"] != "yaml@v2" || display["instanceCount"] != "0/6" {
		t.Fatal(a)
	}
	code, out, stderr = run(t, paths, append(args, "-o", "json")...)
	if code != 0 || !strings.Contains(out, "hidden") || strings.Contains(out, "total") || frameworks.Load() != 2 || templates.Load() != 2 {
		t.Fatal(out, stderr, frameworks.Load(), templates.Load())
	}
}

func TestServiceDeploymentLookups(t *testing.T) {
	var active, calls atomic.Int32
	paths := deploymentFixture(t, "list", func(w http.ResponseWriter, path string, b map[string]any) {
		if path == containerPrefix+"queryDetail" {
			if b["pageIndex"] != float64(1) || b["pageSize"] != float64(10) {
				t.Error(b)
			}
			fmt.Fprint(w, `{"result":{"code":0,"data":[{"inferId":"a","yamlId":"b"},{"inferId":"c","yamlId":"d"},{"inferId":"e","yamlId":"f"},{}]}}`)
			return
		}
		calls.Add(1)
		if active.Add(1) > 4 {
			t.Error("too many concurrent lookups")
		}
		defer active.Add(-1)
		time.Sleep(10 * time.Millisecond)
		fmt.Fprint(w, `{"result":{"code":0}}`)
	})
	code, out, stderr := run(t, paths, "service", "deployment", "list", "svc")
	if code != 0 || calls.Load() != 6 || !strings.Contains(out, "框架信息不可用") || !strings.Contains(out, "模板信息不可用") || !strings.Contains(stderr, "3 个推理框架、3 个 YAML") {
		t.Fatal(code, out, stderr)
	}
}

func TestServiceDeploymentConfig(t *testing.T) {
	for _, action := range []string{"env", "hosts"} {
		paths := deploymentFixture(t, action, func(w http.ResponseWriter, path string, b map[string]any) {
			if b["pageIndex"] != float64(1) || b["pageSize"] != float64(200) {
				t.Error(b)
			}
			fmt.Fprintf(w, `{"result":{"code":0,"data":[%s]}}`, serviceBlock)
		})
		args := []string{"service", "deployment", action, "svc"}
		want := "KEY=a=b\nKEY=\n"
		if action == "hosts" {
			want = "10.0.0.1=demo.local\n"
		}
		code, out, stderr := run(t, paths, args...)
		if code != 0 || out != want {
			t.Fatal(code, out, stderr)
		}
		a := compactResult(t, paths, append(args, "--cluster-name", "az", "--agent")...)
		raw, _ := json.Marshal(a)
		if strings.Contains(string(raw), "hidden") || a["clusterName"] != "az" || a["serviceId"] != "svc" {
			t.Fatal(a)
		}
		if action == "env" && a["items"].([]any)[1].(map[string]any)["envValue"] != "" {
			t.Fatal(a)
		}
		code, out, stderr = run(t, paths, append(args, "-o", "json")...)
		if code != 0 || !json.Valid([]byte(out)) || strings.Contains(out, "deployYaml") || strings.Contains(out, "demo.local") != (action == "hosts") {
			t.Fatal(out, stderr)
		}
		for _, flags := range [][]string{{"--block-id", " "}, {"--block-id", "a", "--cluster-name", "b"}, {"--agent", "-o", "json"}} {
			if code, _, _ := run(t, paths, append(args, flags...)...); code != 2 {
				t.Fatal(flags, code)
			}
		}
	}
}

func TestServiceDeploymentPaging(t *testing.T) {
	var first []string
	for i := 0; i < 200; i++ {
		first = append(first, fmt.Sprintf(`{"blockId":"b%d","clusterName":"c%d","envs":[{"envKey":"secret","envValue":"sensitive"}]}`, i, i))
	}
	var calls atomic.Int32
	paths := deploymentFixture(t, "env", func(w http.ResponseWriter, path string, b map[string]any) {
		calls.Add(1)
		if b["pageSize"] != float64(200) {
			t.Error(b)
		}
		rows := strings.Join(first, ",")
		if b["pageIndex"] == float64(2) {
			rows = `{"blockId":"target","clusterName":"c0","envs":[]}`
		}
		fmt.Fprintf(w, `{"result":{"code":0,"data":[%s]}}`, rows)
	})
	args := strings.Fields("service deployment env svc")
	a := expectAgentError(t, paths, "DEPLOYMENT_AMBIGUOUS", append(args, "--cluster-name", "c0")...)
	if len(a["candidates"].([]any)) != 2 || strings.Contains(fmt.Sprint(a), "secret") || calls.Load() != 2 {
		t.Fatal(a)
	}
	code, out, stderr := run(t, paths, append(args, "--block-id", "target")...)
	if code != 0 || !strings.Contains(out, "未配置环境变量") || calls.Load() != 4 {
		t.Fatal(out, stderr)
	}
	code, _, _ = run(t, paths, append(args, "--block-id", "b1")...)
	if code != 0 || calls.Load() != 5 {
		t.Fatal(code, calls.Load())
	}
	paths = deploymentFixture(t, "env", func(w http.ResponseWriter, path string, b map[string]any) {
		fmt.Fprintf(w, `{"result":{"code":0,"data":[%s]}}`, strings.Join(first, ","))
	})
	if code, out, stderr := run(t, paths, args...); code == 0 || out != "" || !strings.Contains(stderr, "重复") {
		t.Fatal(out, stderr)
	}
}

func TestDeploymentHintConditions(t *testing.T) {
	for _, tc := range []struct {
		name, records string
		env, hosts    bool
	}{
		{"env", `[{"envs":[]},{"envs":[{}],"hostIpNames":[]}]`, true, false},
		{"hosts", `[{"hostIpNames":[{}]},{"hostIpNames":[{}]}]`, false, true},
		{"both", `[{"envs":[{}]},{"hostIpNames":[{}]}]`, true, true},
		{"none", `[{},{"envs":[],"hostIpNames":[]}]`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paths := deploymentFixture(t, "list", func(w http.ResponseWriter, path string, _ map[string]any) {
				if path != containerPrefix+"queryDetail" {
					t.Error(path)
				}
				fmt.Fprintf(w, `{"result":{"code":0,"data":%s}}`, tc.records)
			})
			args := strings.Fields("service deployment list svc")
			code, out, stderr := run(t, paths, args...)
			want := "第 1 页 · 每页 10 条 · 本页返回 2 条\n"
			if tc.env {
				want += "\n[提示] 查看环境变量\n       ml service deployment env svc\n"
			}
			if tc.hosts {
				want += "\n[提示] 查看主机映射\n       ml service deployment hosts svc\n"
			}
			want += "\n[提示] 查看 Block 详情\n       ml service deployment block svc --infra-type TYPE\n"
			if code != 0 || stderr != "" || !strings.HasSuffix(out, want) || strings.Contains(out, "\x1b") {
				t.Fatal(out, stderr)
			}
			for _, flags := range [][]string{{"--agent"}, {"-o", "json"}} {
				code, out, stderr = run(t, paths, append(args, flags...)...)
				if code != 0 || !json.Valid([]byte(out)) || strings.Contains(out, "[提示]") || strings.Contains(out, "\x1b") || stderr != "" {
					t.Fatal(out, stderr)
				}
			}
		})
	}
}
