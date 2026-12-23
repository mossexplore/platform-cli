package command

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelPublishList(t *testing.T) {
	t.Setenv("COLUMNS", "240")
	for _, tc := range []struct{ flags, input, model string }{
		{"", "", ""}, {"--name abc", "abc", "abc"}, {"--name abc --exact", "abc\nabc", "abc,abc"},
		{"--name abc --name def", "abc\ndef", "abc,def"}, {"--name abc --name def --exact", "abc\ndef", "abc,def"},
	} {
		t.Run(tc.flags, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/access/check") {
					assertAccess(t, w, r, "ml model-publish list")
					return
				}
				assertBusinessHeader(t, r)
				b := readRequest(t, r)
				if r.Method != "POST" || r.URL.Path != "/ai/backend/mtp/offlinemodel/queryList" || b["businessId"] != "business-real" || b["modelName"] != tc.model || b["inputName"] != tc.input || b["updater"] != "user" || b["thresholdFlag"] != "ALL" || b["pageIndex"] != 1.0 || b["pageSize"] != 10.0 || len(b) != 20 {
					t.Errorf("body: %v", b)
				}
				fmt.Fprint(w, `{"result":{"code":0,"count":23,"models":[{"modelId":"550e8400-e29b-41d4-a716-446655440000","businessId":"business-real","updateTime":"2025-06-16T06:01:34.000Z","fileSize":4096}]}}`)
			}))
			defer server.Close()
			paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "mlops", "")
			saveState(t, paths, server.URL)
			args := append([]string{"model-publish", "list", "--updater", "user"}, strings.Fields(tc.flags)...)
			code, out, err := run(t, paths, args...)
			if code != 0 || !strings.Contains(out, "550e8400-e29b-41d4-a716-446655440000") || !strings.Contains(out, "2025-06-16 14:01:34") || !strings.Contains(out, "4.00K") {
				t.Fatalf("%s %s", out, err)
			}
			result := compactResult(t, paths, append(args, "--agent")...)
			if result["total"] != 23.0 || result["items"].([]any)[0].(map[string]any)["businessId"] != "business-real" {
				t.Fatal(result)
			}
		})
	}
}

func TestModelPublishVersions(t *testing.T) {
	t.Setenv("COLUMNS", "240")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			assertAccess(t, w, r, "ml model-publish version list")
			return
		}
		assertBusinessHeader(t, r)
		b := readRequest(t, r)
		if r.Method != "POST" || r.URL.Path != "/ai/backend/mtp/offlinemodel/version/queryList" || b["modelId"] != "out1" || b["businessId"] != "business-real" || b["allStatus"] != true || b["pageIndex"] != 2.0 || b["pageSize"] != 200.0 || len(b) != 5 {
			t.Errorf("body: %v", b)
		}
		fmt.Fprint(w, `{"result":{"code":0,"count":206,"models":[
 {"modelId":"out1","versionId":"ver","businessId":"biz","exportType":"stream","status":0,"uploadStatus":0,"fullData":true,"dependVersion":null,"createTime":"2024-11-25T05:55:50.000Z","fileSize":4096,"extra":"preserved"},
 {"exportType":null,"status":1,"dependVersion":false,"uploadStatus":1},
 {"status":2,"dependVersion":0,"uploadStatus":2},{"status":8,"uploadStatus":3},
 {"status":null,"uploadStatus":4,"dependVersion":"base"},{"uploadStatus":7}]}}`)
	}))
	defer server.Close()
	for _, manager := range []string{"wiserec", "mlops"} {
		paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, manager, "")
		saveState(t, paths, server.URL)
		args := strings.Fields("model-publish version list out1 --page 2 --page-size 200")
		code, out, err := run(t, paths, args...)
		for _, s := range []string{"流式", "批式", "完成", "上传中", "上传失败", "待处理", "取消", "未发布", "已发布", "训练失败", "未知", "全量", "2024-11-25 13:55:50", "4.00K"} {
			if code != 0 || !strings.Contains(out, s) || strings.Count(out, "增量") != 3 || strings.Count(out, "全量") != 1 || strings.Count(out, "未知") != 4 || strings.Contains(out, "未知（") {
				t.Fatalf("missing %s: %s %s", s, out, err)
			}
		}
		result := compactResult(t, paths, append(args, "--agent")...)
		row := result["items"].([]any)[0].(map[string]any)
		if val, ok := row["dependVersion"]; !ok || val != nil || row["versionId"] != "ver" || row["modelId"] != "out1" || row["businessId"] != "biz" || !strings.Contains(fmt.Sprint(result["fields"]), "0=未发布") {
			t.Fatal(result)
		}
		items := result["items"].([]any)
		unknown := items[3].(map[string]any)
		if _, present := unknown["dependVersion"]; present || unknown["status"] != 8.0 || unknown["display"].(map[string]any)["status"] != "未知" || row["display"].(map[string]any)["dependVersion"] != "全量" || !strings.Contains(fmt.Sprint(result["fields"]), "4=取消") {
			t.Fatal(result)
		}
		code, out, err = run(t, paths, append(args, "-o", "json")...)
		if code != 0 || !strings.Contains(out, "preserved") || !strings.Contains(out, "05:55:50.000Z") {
			t.Fatal(out, err)
		}
	}
	for _, tc := range []struct{ key, code, label, color string }{
		{"uploadStatus", "0", "完成", "green"}, {"uploadStatus", "1", "上传中", "blue"},
		{"uploadStatus", "2", "上传失败", "red"}, {"uploadStatus", "3", "待处理", "orange"},
		{"uploadStatus", "4", "取消", "gray"}, {"uploadStatus", "7", "未知", "gray"},
		{"status", "0", "未发布", "yellow"}, {"status", "1", "已发布", "green"},
		{"status", "2", "训练失败", "red"}, {"status", "8", "未知", "gray"},
	} {
		spec := publishEnums[tc.key]
		if spec.Label(tc.code) != tc.label || spec.Color(tc.code) != tc.color {
			t.Errorf("%s %s: got %+v", tc.key, tc.code, spec.option(tc.code))
		}
	}
}

func TestModelPublishValidation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			fmt.Fprintln(w, allowPreview(r))
			return
		}
		fmt.Fprint(w, `{"result":{"code":0,"count":0,"models":[]}}`)
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "mlops", "")
	saveState(t, paths, server.URL)
	code, out, err := run(t, paths, "tree", "--all", "-l", "0")
	if code != 0 || !strings.Contains(out, "model-publish  管理模型发布") || !strings.Contains(out, "list  分页查询指定输出的版本列表") {
		t.Fatal(out, err)
	}
	t.Log(out)
	for _, tc := range []struct{ args, empty string }{{"list", "暂无模型发布记录"}, {"version list id", "暂无输出版本"}} {
		if code, out, err := run(t, paths, strings.Fields("model-publish "+tc.args)...); code != 0 || !strings.Contains(out, tc.empty) {
			t.Errorf("empty: %s %s", out, err)
		}
	}
	for _, args := range [][]string{{"list", "--exact"}, {"list", "--name", "a,b"}, {"list", "--name", "a\nb"}, {"list", "--name", " "}, {"version", "list"}, {"version", "list", "id", "-A"}, {"list", "--page", "0"}, {"version", "list", "id", "--page-size", "201"}} {
		if code, _, err := run(t, paths, append([]string{"model-publish"}, args...)...); code != 2 {
			t.Errorf("accepted %q %s", args, err)
		}
	}
}
