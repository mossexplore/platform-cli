package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func compactResult(t *testing.T, paths localstate.Paths, args ...string) map[string]any {
	t.Helper()
	code, out, stderr := run(t, paths, args...)
	var result map[string]any
	if code != 0 || strings.Count(out, "\n") != 1 || json.Unmarshal([]byte(out), &result) != nil {
		t.Fatalf("%v: %d %q %q", args, code, out, stderr)
	}
	return result
}

func TestAgentSelection(t *testing.T) {
	paths := kbPaths(t)
	t.Setenv("ML_AGENT", "1")
	compactResult(t, paths, "context")
	for _, args := range [][]string{{"context", "-o", "json"}, {"--agent=false", "context", "--output", "json"}} {
		code, out, _ := run(t, paths, args...)
		if code != 0 || !strings.Contains(out, "\n  ") {
			t.Fatal(args, code, out)
		}
	}
	for _, args := range [][]string{{"--agent", "context", "-o", "json"}, {"dataset", "list", "-o", "table", "--agent"}, {"--agent", "kb", "file", "list", "--output", "json"}} {
		var out, stderr bytes.Buffer
		code := Run(context.Background(), Options{Args: args, Stdout: &out, Stderr: &stderr, Version: "test", Paths: func() (localstate.Paths, error) { t.Fatal("conflict read state"); return paths, nil }, KBSettings: paths.KBSettings})
		if code != 2 || out.Len() != 0 || !strings.Contains(stderr.String(), "不能与") {
			t.Fatal(args, code, out.String(), stderr.String())
		}
	}
	for _, args := range [][]string{{"--agent", "tree", "--all"}, {"tree", "--all", "--agent"}} {
		tree := compactResult(t, paths, args...)
		nodes := tree["commands"].([]any)
		if nodes[0].(map[string]any)["name"] != "kb" {
			t.Fatal("missing conditional KB commands")
		}
	}
	code, tree, stderr := run(t, paths, "tree", "--all", "--agent=false")
	if code != 0 {
		t.Fatal(stderr)
	}
	for _, line := range strings.Split(tree, "\n") {
		_, label, found := strings.Cut(line, "── ")
		if !found {
			continue
		}
		_, summary, found := strings.Cut(label, "  ")
		if !found {
			t.Fatal(line)
		}
		summary, _, _ = strings.Cut(summary, "  ")
		last, _ := utf8.DecodeLastRuneInString(summary)
		if summary == "" || unicode.IsPunct(last) {
			t.Fatal("invalid command tree description", line)
		}
	}
	for _, args := range [][]string{
		{"context", "-o", "json"}, {"auth", "ping", "tick", "--capabilities"}, {"auth", "ping", "tick", "--json"},
		{"--version"}, {"--help"}, {"__complete", "train", ""},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			const hostInput = `{"protocol":"dsh-keepalive-v1","action":"release","host_id":"fixture","session_id":"fixture-session"}`
			invoke := func(enabled string) (int, string, string) {
				t.Setenv("ML_AGENT", enabled)
				var out, stderr bytes.Buffer
				code := Run(context.Background(), Options{
					Args: args, Version: "test", Stdin: strings.NewReader(hostInput), Stdout: &out, Stderr: &stderr,
					Paths: func() (localstate.Paths, error) { return paths, nil }, KBSettings: paths.KBSettings,
				})
				return code, out.String(), stderr.String()
			}
			base, plain, baseErr := invoke("0")
			code, agent, agentErr := invoke("1")
			if base != 0 || code != base || agent != plain || agentErr != baseErr || plain == "" {
				t.Fatalf("normal %d %q %q; agent %d %q %q", base, plain, baseErr, code, agent, agentErr)
			}
		})
	}
}

func TestAgentRegisteredInvocations(t *testing.T) {
	paths := kbPaths(t)
	root := newRoot(Options{KBSettings: paths.KBSettings, Version: "test"})
	var visit func(*cobra.Command)
	visit = func(cmd *cobra.Command) {
		if cmd.Hidden {
			return
		}
		if cmd.Runnable() {
			t.Run(cmd.CommandPath(), func(t *testing.T) {
				args := append([]string{"--agent"}, strings.Fields(cmd.CommandPath())[1:]...)
				code, out, stderr := run(t, paths, append(args, "--help")...)
				if code != 0 || !strings.Contains(out, "--agent") || !strings.Contains(out, cmd.CommandPath()) || stderr != "" {
					t.Fatal(args, code, out, stderr)
				}
				// Exercise the runnable entry point as well as help. Stop at the
				// configuration boundary so mutations, downloads and login cannot run.
				if cmd == root || cmd.CommandPath() == "ml service" || cmd.CommandPath() == "ml model-build" {
					code, out, stderr = run(t, paths, args...)
					if code != 0 || !strings.Contains(out, "--agent") || stderr != "" {
						t.Fatal(args, code, out, stderr)
					}
					return
				}
				cmd.LocalNonPersistentFlags().VisitAll(func(flag *pflag.Flag) {
					if isRequiredHelpFlag(flag) {
						args = append(args, "--"+flag.Name, "fixture")
					}
				})
				for _, name := range strings.Fields(cmd.Use)[1:] {
					if strings.HasPrefix(name, "[") || name == "--" {
						continue
					}
					args = append(args, "fixture")
				}
				switch cmd.CommandPath() {
				case "ml message pick":
					args = append(args, "--text-stdin")
				case "ml message send user", "ml message send group":
					args = append(args, "--text", "fixture")
				case "ml msg host log-search", "ml msg deployment node log-search":
					args = append(args, "--type", "run")
				case "ml business":
					args = append(args, "tenant")
				case "ml auth ping tick":
					args = append(args, "--capabilities")
				case "ml model-build ct exec list", "ml model-build ct exec detail latest":
					args = append(args, "--name", "fixture")
				}
				var result, diagnostic bytes.Buffer
				code = Run(context.Background(), Options{Args: args, Stdin: strings.NewReader("fixture"), Version: "test", Stdout: &result, Stderr: &diagnostic, KBSettings: paths.KBSettings, Paths: func() (localstate.Paths, error) { return localstate.Paths{}, errors.New("fixture unavailable") }})
				switch cmd.CommandPath() {
				case "ml train logs download":
					var failure struct{ Status, Stage, Error string }
					if code != 1 || json.Unmarshal(result.Bytes(), &failure) != nil || failure.Status != "failed" || failure.Stage != "authorize" || failure.Error != "fixture unavailable" {
						t.Fatal(args, code, result.String(), diagnostic.String())
					}
				case "ml jupyter terminal open", "ml jupyter terminal attach":
					if code != 1 || result.Len() != 0 || !strings.Contains(diagnostic.String(), "交互式终端") {
						t.Fatal(args, code, result.String(), diagnostic.String())
					}
				default:
					if strings.HasPrefix(cmd.CommandPath(), "ml jupyter files ") || cmd.CommandPath() == "ml jupyter exec" {
						var failure struct{ Status, Error string }
						if code != 1 || diagnostic.Len() != 0 || json.Unmarshal(result.Bytes(), &failure) != nil || failure.Status != "FAILED" || failure.Error != "fixture unavailable" {
							t.Fatal(args, code, result.String(), diagnostic.String())
						}
					} else if code != 1 || result.Len() != 0 || !strings.Contains(diagnostic.String(), "fixture unavailable") {
						t.Fatal(args, code, result.String(), diagnostic.String())
					}
				}

			})
		}
		for _, child := range cmd.Commands() {
			visit(child)
		}
	}
	visit(root)
}

func TestAgentQueryWorkflow(t *testing.T) {
	desc := strings.Repeat("汉", 257)
	hosts := make([]map[string]any, 10)
	for i := range hosts {
		hosts[i] = map[string]any{"nodeName": fmt.Sprintf("pod-%d", i), "clusterName": "cluster", "health_status": 0}
	}
	hostPage, err := json.Marshal(map[string]any{"result": map[string]any{"code": 0, "count": 23, "data": hosts}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args, reply, mode string
		total             any
	}{
		{"dataset list --page 2", fmt.Sprintf(`{"result":{"code":0,"totalSize":21,"data":[{"dataSetId":"ds","description":%q,"fileSize":0,"modifyTime":"2026-09-08T06:54:36.000+00:00","ignored":"noise"}]}}`, desc), "paged", float64(21)},
		{"service host list svc --page 2 --page-size 12", string(hostPage), "paged", float64(23)},
		{"service deployment list svc", `{"result":{"code":0,"data":[{"blockId":"b1","imageName":"repo","imageVersion":"tag","cpuLimit":0,"image":"unused","resourceSpec":"unused","framework":"unused"}]}}`, "paged", nil},
		{"train history list task", `{"result":{"code":0,"count":1,"jobs":[{"jobId":"job","status":"LACK_RESOURCE","jobType":"dps-train","roleJobInfo":[{"roleJobId":"a","status":"COMPLETED","sysParam":"{\"plogUploadSuccess\":\"1\"}"},{"roleJobId":"b","sysParam":"{}"}]}]}}`, "paged", float64(1)},
	} {
		t.Run(tc.args, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					fmt.Fprint(w, allowPreview(r))
					return
				}
				if strings.HasPrefix(tc.args, "service ") && serveOtherNuwaService(t, w, r) {
					return
				}
				if strings.HasSuffix(r.URL.Path, "/modelTrain/list") {
					fmt.Fprint(w, `{"result":{"code":0,"data":{"count":1,"taskInfos":[{"taskId":"task","taskName":"demo","taskType":"dps-train","businessId":"business-real"}]}}}`)
					return
				}
				fmt.Fprint(w, tc.reply)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			v := compactResult(t, paths, append(strings.Fields(tc.args), "--agent")...)
			items := v["items"].([]any)
			fields := v["fields"].(map[string]any)
			for _, row := range items {
				for key := range row.(map[string]any) {
					if fields[key] == nil {
						t.Errorf("missing field description for %s", key)
					}
				}
			}
			if v["returnedCount"] != float64(len(items)) || v["pagination"] != tc.mode || v["total"] != tc.total {
				t.Fatal(v)
			}
			switch {
			case strings.HasPrefix(tc.args, "service host"):
				if len(items) != 10 || v["pageIndex"] != float64(2) || v["pageSize"] != float64(12) {
					t.Fatal(v)
				}
				for i, raw := range items {
					row := raw.(map[string]any)
					if row["display"].(map[string]any)["health_status"] != "正常" || row["nodeName"] != fmt.Sprintf("pod-%d", i) || row["clusterName"] != "cluster" || row["health_status"] != float64(0) {
						t.Fatal(row)
					}
				}
			case strings.HasPrefix(tc.args, "service deployment"):
				row := items[0].(map[string]any)
				for _, key := range []string{"image", "resourceSpec", "framework"} {
					if _, ok := fields[key]; ok {
						t.Errorf("virtual field %s in dictionary", key)
					}
					if _, ok := row[key]; ok {
						t.Errorf("virtual field %s in row", key)
					}
				}
				if row["display"].(map[string]any)["image"] != "repo tag" || row["imageName"] != "repo" || row["imageVersion"] != "tag" || row["cpuLimit"] != float64(0) ||
					fields["imageName"] == nil || fields["cpuLimit"] == nil {
					t.Fatal(v)
				}
			case strings.HasPrefix(tc.args, "dataset"):
				r := items[0].(map[string]any)
				display, _ := r["display"].(map[string]any)
				if display["description"] != nil || r["fileSize"] != float64(0) || r["ignored"] != nil || r["modifyTime"] != "2026-09-08 14:54:36" || r["description"] != strings.Repeat("汉", 256) || r["_truncated"].(map[string]any)["description"] != float64(257) {
					t.Fatal(r)
				}
			case strings.HasPrefix(tc.args, "train"):
				row := items[0].(map[string]any)
				roles := row["roleJobInfo"].([]any)
				if row["display"].(map[string]any)["status"] != "资源不足" || row["status"] != "LACK_RESOURCE" || roles[0].(map[string]any)["status"] != "COMPLETED" ||
					!strings.Contains(fields["status"].(string), "LACK_RESOURCE=资源不足") || fields["roleJobInfo.status"] != fields["status"] {
					t.Fatal(v)
				}
				if roles[0].(map[string]any)["plogReady"] != true || roles[1].(map[string]any)["plogReady"] != false || roles[0].(map[string]any)["roleJobId"] != "a" {
					t.Fatal(roles)
				}
			}
		})
	}
}

func TestAgentConfigPreservesDocument(t *testing.T) {
	const config = `{"null":null,"array":[],"object":{},"empty":"","false":false,"integer":9007199254740993}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			assertAccess(t, w, r, "ml featureset wide config")
			return
		}
		fmt.Fprintf(w, `{"result":{"code":0,"des":"success","featureJson":%q}}`, config)
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	code, out, stderr := run(t, paths, "featureset", "wide", "config", "set", "--agent")
	var result struct {
		Data    json.RawMessage
		Context map[string]string
	}
	if code != 0 || json.Unmarshal([]byte(out), &result) != nil || string(result.Data) != config || result.Context["environment"] != "preview" {
		t.Fatal(code, out, stderr)
	}
}

func TestAgentMockKeepsPartialFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&output.AgentWriter{Writer: &stdout})
	cmd.SetErr(&stderr)
	var result platform.Record
	if err := json.Unmarshal([]byte(`{"nodeList":[{"hostName":"a","retCode":0,"mockResponse":"{}"},{"hostName":"b","retCode":3,"mockResponse":"unavailable"}]}`), &result); err != nil {
		t.Fatal(err)
	}
	err := renderServiceMock(cmd, nil, result, "json", false)
	var response struct {
		NodeList []struct {
			HostName     string
			RetCode      int
			MockResponse any
		}
	}
	if err != silentExit(1) || !strings.Contains(stderr.String(), "b") || json.Unmarshal(stdout.Bytes(), &response) != nil || len(response.NodeList) != 2 || response.NodeList[1].RetCode != 3 || response.NodeList[1].MockResponse != "unavailable" {
		t.Fatal(err, stdout.String(), stderr.String())
	}
}

func TestAgentListCommandSchemas(t *testing.T) {
	for _, tc := range []struct{ args, rows, mode string }{
		{"model list", "models", "paged"}, {"service list", "services", "paged"}, {"lm-service list", "lms", "paged"},
		{"lm-service pod list id", "lmsPodList", "paged"}, {"lm-service deployment list id", "lmsClusterList", "paged"},
		{"mep-cluster assign team list name tenant", "resourceQuotas", "paged"},
		{"mep-cluster assign service list name tenant", "serviceUsages", "paged"},
		{"mep-cluster assign lm-service list name tenant", "lmsUsages", "paged"},
		{"mep-cluster node list name", "clusterNodes", "paged"}, {"mep-cluster assign list name", "assignInfo", "paged"}, {"mep-cluster pv list name", "pvList", "paged"},
		{"mep-cluster list", "clusters", "paged"}, {"resource template list", "resourceTemplateInfoList", "paged"}, {"deployment template list", "deployTemplates", "paged"},
		{"feature-task list", "taskInfos", "paged"}, {"feature-task execution list task", "jobs", "paged"},
		{"featureset wide list", "featureSetInfoList", "paged"}, {"featureset model list", "featureSetInfoList", "paged"},
		{"quality feature list", "featureList", "paged"}, {"quality wide-featureset list", "featureSetList", "paged"},
		{"quality wide-featureset label-assemble feature list --set-id s --definition-id d", "featureList", "paged"},
		{"quality wide-featureset feature-assemble feature list --set-id s --definition-id d", "featureList", "paged"},
		{"quality wide-featureset label-assemble list --set-id s", "sampleDefinitionList", "unpaged"},
		{"quality wide-featureset feature-assemble list --set-id s", "sampleDefinitionList", "unpaged"},
		{"algorithm list", "data.list", "paged"}, {"sample-task list", "taskInfos", "paged"}, {"sample-task list --source new", "data.list", "paged"},
		{"sample-task execution list task", "jobs", "paged"}, {"sample-task period list task", "instances", "paged"}, {"webstudio list", "envs", "paged"},
		{"model-build exp list", "data", "paged"},
		{"mtp swanboard project list", "data", "paged"}, {"mtp swanboard project namespace list project", "data", "unpaged"},
		{"mtp swanboard experiment feature list experiment", "data", "paged"}, {"train list", "data.taskInfos", "paged"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					fmt.Fprint(w, allowPreview(r))
					return
				}
				result := map[string]any{"code": 0, "count": 0, "totalCount": 0, "total": 0}
				fields := strings.Split(tc.rows, ".")
				if len(fields) == 2 {
					result[fields[0]] = map[string]any{fields[1]: []any{}, "total": 0, "count": 0}
				} else {
					result[tc.rows] = []any{}
				}
				if err := json.NewEncoder(w).Encode(map[string]any{"result": result}); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			v := compactResult(t, paths, append([]string{"--agent"}, strings.Fields(tc.args)...)...)
			columns, hasColumns := v["columns"].([]any)
			if !hasColumns || len(columns) == 0 {
				t.Fatalf("missing columns for %s: %v", tc.args, v)
			}
			seen := map[string]bool{}
			for _, raw := range columns {
				col := raw.(map[string]any)
				key := col["key"].(string)
				if key == "" || col["title"] == "" || seen[key] {
					t.Fatalf("invalid column: %v", col)
				}
				seen[key] = true
			}
			items, ok := v["items"].([]any)
			fields, described := v["fields"].(map[string]any)
			if !ok || !described || len(fields) == 0 || len(items) != 0 || v["returnedCount"] != float64(0) || v["pagination"] != tc.mode {
				t.Fatal(v)
			}
		})
	}
}

func TestAgentProjectionOptionalValues(t *testing.T) {
	record := platform.Record{
		"jobType":     json.RawMessage(" \t null \n"),
		"description": json.RawMessage(` "" `),
		"disabled":    json.RawMessage(`false`),
		"zero":        json.RawMessage(`0`),
		"empty":       json.RawMessage(`[]`),
		"":            json.RawMessage(`"unused"`),
	}
	row := agentRecord(record, "", "jobType", "description", "disabled", "zero", "empty")
	if err := agentHistory(record, row); err != nil {
		t.Fatal(err)
	}
	if len(row) != 4 || string(row["disabled"]) != "false" || string(row["zero"]) != "0" ||
		string(row["empty"]) != "[]" || string(row["plogReady"]) != "false" {
		t.Fatal(row)
	}
}

func TestAgentRunningTime(t *testing.T) {
	now := time.Date(2026, 9, 8, 7, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ name, input, want string }{
		{"ISO start", `{"status":"RUNNING","createTime":"2026-09-08T14:55:10+08:00"}`, "4"},
		{"milliseconds", fmt.Sprintf(`{"status":"RUNNING","createTime":%d,"runningTime":null}`, now.Add(-time.Minute).UnixMilli()), "1"},
		{"reported zero", `{"status":"RUNNING","createTime":"2026-09-08T06:00:00Z","runningTime":0}`, "0"},
		{"queued", `{"status":"QUEUE","createTime":"2026-09-08T06:00:00Z"}`, ""},
		{"ended", `{"status":"COMPLETED","createTime":"2026-09-08T06:00:00Z"}`, ""},
		{"future", `{"status":"RUNNING","createTime":"2026-09-08T08:00:00Z"}`, ""},
		{"invalid start", `{"status":"RUNNING","createTime":"unknown"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var item platform.Record
			if err := json.Unmarshal([]byte(tc.input), &item); err != nil {
				t.Fatal(err)
			}
			row := agentRecord(item, "runningTime")
			fillAgentRunningTime(item, row, now)
			if got := string(row["runningTime"]); got != tc.want {
				t.Fatalf("runningTime %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAgentTrainInstanceList(t *testing.T) {
	t.Setenv("COLUMNS", "200")
	for _, tc := range []struct {
		name, taskType, jobs, wantType, status, label string
		wantRoles                                     bool
	}{
		{
			name:     "fallback taskType without roles",
			taskType: "dps-train",
			jobs:     `[{"jobId":"job-1","status":"RUNNING","createTime":"2026-09-08T14:55:10+08:00"}]`,
			wantType: "dps-train",
			status:   "RUNNING",
			label:    "执行中",
		},
		{
			name:      "explicit jobType and roleJobInfo",
			taskType:  "dps-train",
			jobs:      `[{"jobId":"job-2","jobType":"dps-train","status":"RUNNING","roleJobInfo":[{"roleJobId":"role-w","roleType":"worker","status":"STOPPING","ignored":"noise"},{"roleJobId":"role-s","roleType":"server"}]}]`,
			wantType:  "dps-train",
			status:    "RUNNING",
			label:     "执行中",
			wantRoles: true,
		},
		{
			name:     "unknown job status",
			taskType: "train",
			jobs:     `[{"jobId":"job-3","status":"STOPPING"}]`,
			wantType: "train",
			status:   "STOPPING",
			label:    "STOPPING",
		},
		{
			name:     "empty page",
			taskType: "train",
			jobs:     "[]",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			count := 1
			if tc.status == "" {
				count = 0
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertBusinessHeader(t, r)
				switch {
				case strings.HasSuffix(r.URL.Path, "/access/check"):
					fmt.Fprint(w, allowPreview(r))
				case strings.HasSuffix(r.URL.Path, "/modelTrain/list"):
					fmt.Fprintf(w, `{"result":{"code":0,"data":{"count":1,"taskInfos":[{"taskId":"task","taskName":"demo","taskType":%q,"businessId":"business-real"}]}}}`, tc.taskType)
				case strings.HasSuffix(r.URL.Path, "/queryJobInstanceByTaskId"):
					fmt.Fprintf(w, `{"result":{"code":0,"count":%d,"jobs":%s}}`, count, tc.jobs)
				default:
					t.Fatalf("unexpected request: %s", r.URL.Path)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			v := compactResult(t, paths, "train", "instance", "list", "task", "--agent")
			items := v["items"].([]any)
			fields := v["fields"].(map[string]any)
			if fields["status"] != "状态（RUNNING=执行中, QUEUE=排队中）" || len(items) != count {
				t.Fatalf("invalid instance page: %v", v)
			}
			if !tc.wantRoles && (fields["roleJobInfo"] != nil || fields["roleJobInfo.status"] != nil) {
				t.Fatalf("unexpected role descriptions: %v", fields)
			}
			if count == 0 {
				return
			}
			row := items[0].(map[string]any)
			for key := range row {
				if fields[key] == nil {
					t.Errorf("missing field description for %s", key)
				}
			}
			if row["jobType"] != tc.wantType || fields["jobType"] == nil {
				t.Fatalf("jobType=%v fields=%v", row["jobType"], fields["jobType"])
			}
			if row["status"] != tc.status {
				t.Fatalf("status=%v fields=%v", row["status"], fields)
			}
			code, table, stderr := run(t, paths, "train", "instance", "list", "task", "-o", "table")
			if code != 0 || !strings.Contains(table, tc.label) || strings.Contains(table, "\x1b[") {
				t.Fatalf("table: %d %s %s", code, table, stderr)
			}
			if !tc.wantRoles {
				if _, ok := row["roleJobInfo"]; ok {
					t.Fatalf("unexpected roleJobInfo: %v", row["roleJobInfo"])
				}
				return
			}
			roles := row["roleJobInfo"].([]any)
			if len(roles) != 2 || roles[0].(map[string]any)["roleJobId"] != "role-w" || roles[0].(map[string]any)["roleType"] != "worker" ||
				roles[0].(map[string]any)["ignored"] != nil || roles[0].(map[string]any)["status"] != "STOPPING" ||
				fields["roleJobInfo"] == nil || fields["roleJobInfo.roleJobId"] == nil || fields["roleJobInfo.status"] != fields["status"] {
				t.Fatalf("roles=%v fields=%v", roles, fields)
			}
		})
	}
}
