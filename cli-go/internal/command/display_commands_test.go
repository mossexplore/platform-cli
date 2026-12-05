package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestTemplateDetailsNumberedSections(t *testing.T) {
	for _, tc := range []struct {
		group, path, payload string
		headings             []string
	}{
		{"resource", resourcePrefix + "queryDetail", `{"result":{"code":0,"dockerResourceTemplateName":"test-resource"}}`, []string{
			"1. 基本信息", "2. 推理框架", "   2.1 推理框架名称", "   2.2 参数配置", "3. 扩展信息",
			"   3.1 环境变量", "   3.2 Hosts 映射", "   3.3 主机调度", "   3.4 启动参数", "   3.5 自定义启动命令",
		}},
		{"deployment", deployTemplatePrefix + "queryDetail", `{"result":{"code":0,"template":{"deployTemplateName":"test-deploy"}}}`, []string{
			"1. 基本信息", "2. 健康检查参数", "3. 容器资源模板",
		}},
	} {
		t.Run(tc.group, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					assertAccess(t, w, r, "ml "+tc.group+" template detail")
				case tc.path:
					fmt.Fprint(w, tc.payload)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
			saveState(t, paths, server.URL)
			code, out, stderr := run(t, paths, tc.group, "template", "detail", "template-a", "-o", "table")
			if code != 0 || stderr != "" {
				t.Fatalf("template detail failed: %d %q\n%s", code, stderr, out)
			}
			assertDetailHeadings(t, out, tc.headings)
		})
	}
}

func TestNewSampleTaskDisplayAcrossOutputModes(t *testing.T) {
	t.Setenv("COLUMNS", "200")
	const records = `[
		{"taskId":"task-1","taskState":"START","taskSubCategory":"FEATURE_SYNC","taskStateCn":"后端启用","taskSubCategoryCn":"后端类型","other":{"raw":0}},
		{"taskId":"task-2","taskStatus":"STOP","taskStateCn":"","taskSubCategory":"FEATURE_IMPORT_OFFLINE","taskSubCategoryCn":null}
	]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case "/ai/backend/dpp/proxy/featureStore/v2/task/list":
			fmt.Fprintf(w, `{"result":{"code":0,"data":{"total":2,"list":%s}}}`, records)
		default:
			assertAccess(t, w, r, "ml sample-task list")
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)

	code, table, stderr := run(t, paths, "sample-task", "list", "--source", "new", "-o", "table")
	if code != 0 || !strings.Contains(table, "后端启用") || !strings.Contains(table, "后端类型") ||
		!strings.Contains(table, "停止") || !strings.Contains(table, "离线特征导入任务") ||
		strings.Contains(table, "特征同步任务") || strings.Contains(table, "启动") {
		t.Fatalf("wrong table labels: %d %s %s", code, table, stderr)
	}

	agent := compactResult(t, paths, "sample-task", "list", "--source", "new", "--agent")
	rows := agent["items"].([]any)
	first, second := rows[0].(map[string]any), rows[1].(map[string]any)
	if first["taskStateCn"] != "后端启用" || first["taskSubCategoryCn"] != "后端类型" ||
		first["taskState"] != "START" || first["taskSubCategory"] != "FEATURE_SYNC" ||
		second["taskStateCn"] != nil || second["taskSubCategoryCn"] != nil ||
		second["taskStatus"] != "STOP" || second["taskSubCategory"] != "FEATURE_IMPORT_OFFLINE" {
		t.Fatal(rows)
	}
	fields := agent["fields"].(map[string]any)
	if !strings.Contains(fields["taskStatus"].(string), "STOP=停止") ||
		fields["taskSubCategory"] != "任务子类别（FEATURE_SYNC=特征同步任务, FEATURE_IMPORT_OFFLINE=离线特征导入任务）" {
		t.Fatal(fields)
	}

	code, jsonOut, stderr := run(t, paths, "sample-task", "list", "--source", "new", "-o", "json")
	var raw, want map[string]any
	if code != 0 || json.Unmarshal([]byte(jsonOut), &raw) != nil {
		t.Fatalf("invalid JSON: %d %s %s", code, jsonOut, stderr)
	}
	if err := json.Unmarshal([]byte(`{"source":"new","page":1,"pageSize":10,"total":2,"items":`+records+`}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(raw, want) {
		t.Fatalf("raw JSON changed: got %v, want %v", raw, want)
	}
}

func TestSampleEnumHelpIncludesAllAllowedValues(t *testing.T) {
	t.Setenv("TERMINAL_WIDTH", "80")
	t.Setenv("COLUMNS", "80")
	paths := fixtureConfig(t, t.TempDir(), "https://platform.example", "https://access.example", false, "wiserec", "")
	for _, tc := range []struct {
		args  []string
		specs []EnumSpec
	}{
		{[]string{"sample-task", "list", "--help"}, []EnumSpec{sampleLegacyTypes, sampleNewTypes}},
		{[]string{"sample-task", "period", "list", "--help"}, []EnumSpec{sampleStates}},
	} {
		code, help, stderr := run(t, paths, tc.args...)
		if code != 0 || stderr != "" {
			t.Fatalf("help: %d %s %s", code, help, stderr)
		}
		for _, spec := range tc.specs {
			for _, value := range spec {
				if !strings.Contains(help, value.Code) {
					t.Errorf("%v help omitted or split %s:\n%s", tc.args, value.Code, help)
				}
			}
		}
	}
}

func TestScheduledFeatureJobDisplay(t *testing.T) {
	t.Setenv("COLUMNS", "200")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case "/ai/backend/dpp/featuretask/queryScheduleTaskList":
			body := readRequest(t, r)
			if body["taskId"] != "task" || body["source"] != "history" || body["latestFlag"] != "true" {
				t.Errorf("unexpected scheduled job request: %v", body)
			}
			fmt.Fprint(w, `{"result":{"code":0,"count":2,"jobs":[{"jobId":"known","status":"COMPLETED","latestFlag":true},{"jobId":"unknown","status":"STOPPING"}]}}`)
		case "/ai/backend/mtp/traintask/queryDetail":
			fmt.Fprint(w, `{"result":{"code":0,"taskInfo":{"taskId":"task","taskType":"train_fi"}}}`)
		default:
			if strings.HasSuffix(r.URL.Path, "/access/check") {
				fmt.Fprint(w, `{"allowed":true,"username":"preview-user","environment":"preview"}`)
				return
			}
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)

	code, detail, stderr := run(t, paths, "feature-task", "detail", "task", "-o", "table")
	if code != 0 || !strings.Contains(detail, "FI直连任务") {
		t.Fatalf("feature detail: %d %s %s", code, detail, stderr)
	}
	assertDetailHeadings(t, detail, []string{"1. 基本信息", "2. 数据集", "3. 特征集引用", "4. 参数", "5. 自定义参数"})
	code, list, stderr := run(t, paths, "feature-task", "execution", "list", "task", "-o", "table")
	if code != 0 || !strings.Contains(list, "执行完成") || !strings.Contains(list, "STOPPING") || !strings.Contains(list, "是") {
		t.Fatalf("feature execution list: %d %s %s", code, list, stderr)
	}
	assertDetailHeadings(t, list, nil)
	agent := compactResult(t, paths, "feature-task", "execution", "list", "task", "--agent")
	fields := agent["fields"].(map[string]any)
	rows := agent["items"].([]any)
	if !strings.Contains(fields["status"].(string), "COMPLETED=执行完成") ||
		strings.Contains(fields["status"].(string), "STOPPING") ||
		rows[0].(map[string]any)["status"] != "COMPLETED" || rows[1].(map[string]any)["status"] != "STOPPING" {
		t.Fatal(agent)
	}
}

func TestTrainHistoryDetailDisplaysJobAndRoleStatuses(t *testing.T) {
	t.Setenv("COLUMNS", "200")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		switch {
		case strings.HasSuffix(r.URL.Path, "/access/check"):
			assertAccess(t, w, r, "ml train history detail")
		case r.URL.Path == "/ai/backend/mtp/traintask/queryScheduleTaskList":
			fmt.Fprint(w, `{"result":{"code":0,"count":2,"jobs":[
				{"jobId":"ordinary","status":"FAILED"},
				{"jobId":"distributed","jobType":"dps-train","roleJobInfo":[{"roleJobId":"worker","status":"COMPLETED"},{"roleJobId":"server","status":"STOPPING"}]}
			]}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)

	for _, tc := range []struct {
		job    string
		labels []string
	}{
		{"ordinary", []string{"执行失败"}},
		{"distributed", []string{"执行完成", "STOPPING"}},
	} {
		code, table, stderr := run(t, paths, "train", "history", "detail", "task", tc.job, "-o", "table")
		if code != 0 {
			t.Fatalf("history detail: %d %s %s", code, table, stderr)
		}
		for _, label := range tc.labels {
			if !strings.Contains(table, label) {
				t.Errorf("missing %q in %s", label, table)
			}
		}
	}
	code, out, stderr := run(t, paths, "train", "history", "detail", "task", "ordinary", "-o", "json")
	var raw map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &raw) != nil || !reflect.DeepEqual(raw, map[string]any{"jobId": "ordinary", "status": "FAILED"}) {
		t.Fatalf("history detail raw JSON changed: %d %s %s", code, out, stderr)
	}
}
