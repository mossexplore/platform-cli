package command

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelSourceShowsLinkedTaskIDBeforeName(t *testing.T) {
	const taskID = "299f236f-33a2-4b27-8a4c-56bdf0c581fe"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			assertAccess(t, w, r, "ml model source")
		case "/ai/backend/mep/models/queryDetail":
			fmt.Fprint(w, `{"result":{"code":0,"sourceId":"source-version"}}`)
		case "/ai/backend/mtp/offlinemodel/version/queryDetail":
			fmt.Fprint(w, `{"result":{"code":0,"jobId":"training-job"}}`)
		case "/ai/backend/mtp/traintask/queryModelTaskDetail":
			if body := readRequest(t, r); body["jobId"] != "training-job" {
				t.Errorf("unexpected request: %v", body)
			}
			fmt.Fprint(w, `{"result":{"code":0,"taskId":"other-id","jobHistoryDetail":{"taskId":"`+taskID+`","taskName":"training-task"}}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	code, out, stderr := run(t, paths, "model", "source", "model-id", "-o", "table")
	assertDetailHeadings(t, out, []string{"1. 输出版本基本信息", "2. 任务基本信息"})
	_, table, found := strings.Cut(out, "2. 任务基本信息\n")
	idIndex, nameIndex := strings.Index(table, "任务id"), strings.Index(table, "任务名称")
	if code != 0 || stderr != "" || !found || idIndex < 0 || nameIndex <= idIndex ||
		!strings.Contains(table[idIndex:nameIndex], taskID) || !strings.Contains(table[nameIndex:], "training-task") {
		t.Fatalf("linked task ID or name in unexpected position: %d %q\n%s", code, stderr, out)
	}
}

func TestModelSourceSingleSection(t *testing.T) {
	var out strings.Builder
	if err := renderModelSource(&out, nil, nil, 0); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "输出版本基本信息\n") {
		t.Fatalf("unexpected single-section output:\n%s", &out)
	}
	assertDetailHeadings(t, out.String(), nil)
}
