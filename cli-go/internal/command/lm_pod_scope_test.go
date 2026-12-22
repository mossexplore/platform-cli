package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func lmScopedPodServer(t *testing.T, reply func(map[string]any) string) localstate.Paths {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			assertAccess(t, w, r, "ml lm-service pod list")
			return
		}
		assertBusinessHeader(t, r)
		b := readRequest(t, r)
		if r.Method != "POST" || r.URL.Path != lmPodListRoute || b["lmsId"] != "svc" || b["businessId"] != "business-real" || b["quotaType"] != nil || b["lmsGroupName"] != "" {
			t.Errorf("unexpected %s %s %v", r.Method, r.URL.Path, b)
		}
		fmt.Fprint(w, reply(b))
	}))
	t.Cleanup(server.Close)
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "mlops", "")
	saveState(t, paths, server.URL)
	return paths
}

func TestLMPodScopes(t *testing.T) {
	var calls atomic.Int32
	paths := lmScopedPodServer(t, func(b map[string]any) string {
		switch calls.Add(1) {
		case 1:
			if len(b) != 11 || b["lmsClusterId"] != "c" || b["pageSize"] != float64(200) || b["pageIndex"] != float64(1) || b["status"] != "1" {
				t.Error(b)
			}
		case 2:
			if len(b) != 11 || b["lmsGroupId"] != "g" || b["pageSize"] != float64(20) || b["pageIndex"] != float64(2) || b["lmsInstanceName"] != "i" {
				t.Error(b)
			}
		case 3:
			if len(b) != 11 || b["lmsGroupId"] != "g" || b["pageSize"] != float64(200) {
				t.Error(b)
			}
		default:
			t.Error(b)
		}
		return `{"result":{"code":0,"count":24,"lmsPodList":[{"lmsPodName":"target","status":1}]}}`
	})
	for _, flags := range []string{"--lms-cluster-id c --status 异常", "--lms-group-id g --instance-name i --page 2 --page-size 20", "--lms-group-id g"} {
		if code, out, stderr := run(t, paths, strings.Fields("lm-service pod list svc "+flags)...); code != 0 || !strings.Contains(out, "target") || !strings.Contains(out, "共 24 条") {
			t.Fatal(code, out, stderr)
		}
	}
	for _, args := range [][]string{{"--lms-group-id", " "}, {"--lms-cluster-id", ""}, {"--lms-group-id", "g", "--lms-cluster-id", "c"}, {"--all-pages", "--page", "1"}, {"--page-size", "10", "--all-pages"}} {
		if code, _, stderr := run(t, paths, append([]string{"lm-service", "pod", "list", "svc"}, args...)...); code != 2 || calls.Load() != 3 {
			t.Fatal(args, code, stderr)
		}
	}
}

func TestLMPodAllPages(t *testing.T) {
	var calls atomic.Int32
	paths := lmScopedPodServer(t, func(b map[string]any) string {
		page := int(calls.Add(1))
		if len(b) != 11 || b["pageIndex"] != float64(page) || b["pageSize"] != float64(200) || b["lmsGroupId"] != "g" || b["status"] != "0" || b["cceClusterName"] != "az" {
			t.Error(b)
		}
		var rows []string
		for i := (page - 1) * 200; i < min(458, page*200); i++ {
			rows = append(rows, fmt.Sprintf(`{"lmsPodId":"id%d","lmsGroupId":"g","status":0,"extra":true}`, i))
		}
		return fmt.Sprintf(`{"result":{"code":0,"count":458,"lmsPodList":[%s]}}`, strings.Join(rows, ","))
	})
	args := strings.Fields("lm-service pod list svc --lms-group-id g --status 正常 --cluster-name az --all-pages")
	a := compactResult(t, paths, append(args, "--agent")...)
	items := a["items"].([]any)
	if calls.Load() != 3 || a["total"] != float64(458) || a["returnedCount"] != float64(458) || a["pagination"] != "unpaged" || a["pageIndex"] != nil || len(items) != 458 || len(a["columns"].([]any)) != 11 {
		t.Fatal(calls.Load(), len(items))
	}
	for i, item := range items {
		row := item.(map[string]any)
		if row["lmsPodId"] != fmt.Sprintf("id%d", i) || row["display"].(map[string]any)["status"] != "正常" {
			t.Fatal(row)
		}
	}
	calls.Store(0)
	code, out, stderr := run(t, paths, append(args, "-o", "json")...)
	var data struct {
		Items []platform.Record
		Total int
	}
	if code != 0 || json.Unmarshal([]byte(out), &data) != nil || len(data.Items) != 458 || data.Total != 458 || data.Items[457]["extra"] == nil || strings.Contains(out, "pageSize") {
		t.Fatal(code, stderr)
	}
}

func TestLMPodAllPagesIntegrity(t *testing.T) {
	for _, tc := range []struct {
		count      int
		rows, want string
	}{
		{3, `[]`, "条数"}, {3, `[{"lmsPodId":"a"}]`, "重复"}, {4, `[{"lmsPodId":"c"}]`, "总数发生变化"},
		{3, `[{}]`, "缺少 Pod 标识"},
	} {
		items, _, err := allLMPods(func(page int) (platform.Record, error) {
			if page == 1 {
				return platform.Record{"count": []byte("3"), "lmsPodList": []byte(`[{"lmsPodId":"a"},{"lmsPodId":"b"}]`)}, nil
			}
			return platform.Record{"count": []byte(fmt.Sprint(tc.count)), "lmsPodList": []byte(tc.rows)}, nil
		}, 2)
		if err == nil || !strings.Contains(err.Error(), tc.want) || items != nil {
			t.Fatal(tc, err)
		}
	}
	paths := lmScopedPodServer(t, func(b map[string]any) string {
		if len(b) != 10 || b["pageSize"] != float64(200) {
			t.Error(b)
		}
		return `{"result":{"code":0,"count":0,"lmsPodList":[]}}`
	})
	if code, out, stderr := run(t, paths, "lm-service", "pod", "list", "svc", "--all-pages"); code != 0 || !strings.Contains(out, "共 0 条") || strings.Contains(out, "第 1 页") {
		t.Fatal(out, stderr)
	}
}

func TestLMShowID(t *testing.T) {
	const id = "12d3da04-64b3-465e-b8e2-f042f7bb78c6"
	for _, tc := range []struct{ group, list, key, flag string }{
		{"deployment", "lmsClusterList", "lmsClusterId", "--lms-cluster-id"},
		{"group", "lmsGroupList", "lmsGroupId", "--lms-group-id"},
	} {
		paths := lmViewServer(t, tc.group+" list", func(w http.ResponseWriter, _ string, _ map[string]any) {
			fmt.Fprintf(w, `{"result":{"code":0,"count":1,"%s":[{"%s":"%s","status":"Ready"}]}}`, tc.list, tc.key, id)
		})
		t.Setenv("COLUMNS", "80")
		args := []string{"lm-service", tc.group, "list", "svc"}
		for _, show := range []bool{false, true} {
			if show {
				args = append(args, "--show-id")
			}
			code, out, stderr := run(t, paths, args...)
			if code != 0 || strings.Contains(out, id) != show || strings.Contains(out, "--show-id") == show || !strings.Contains(out, "\n       ml lm-service pod list svc "+tc.flag) || strings.Contains(out, "[提示] 添加 --show-id") == show {
				t.Fatal(out, stderr)
			}
			if show && !strings.Contains(out, "│ "+id+" │") {
				t.Fatal(out)
			}
		}
		for _, flags := range [][]string{{"--agent"}, {"-o", "json"}} {
			code, out, stderr := run(t, paths, append(args, flags...)...)
			if code != 0 || !json.Valid([]byte(out)) || !strings.Contains(out, id) || strings.Contains(out, "提示") {
				t.Fatal(out, stderr)
			}
		}
	}
}
