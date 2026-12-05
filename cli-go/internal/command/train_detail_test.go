package command

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTrainDetailNumberedHeadings(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cli-permission/api/v1/access/check":
			assertAccess(t, w, r, "ml train detail")
		case "/ai/backend/modelDev/modelTrain/detailNew":
			fmt.Fprint(w, `{"result":{"code":0,"data":{"taskId":"task-a","name":"training-task","taskInfo":{}}}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	code, out, stderr := run(t, paths, "train", "detail", "task-a", "-o", "table")
	if code != 0 || stderr != "" {
		t.Fatalf("train detail failed: %d %q\n%s", code, stderr, out)
	}
	assertDetailHeadings(t, out, []string{
		"1. 基本信息", "2. 数据集", "3. 输出引用", "4. 组合配置引用", "5. 特征集引用", "6. 参数", "7. 自定义参数",
	})
}

func assertDetailHeadings(t *testing.T, out string, want []string) {
	t.Helper()
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("redirected output contains ANSI codes:\n%s", out)
	}
	var got []string
	for _, line := range strings.Split(out, "\n") {
		text := strings.TrimLeft(line, " ")
		if len(text) > 1 && text[0] >= '1' && text[0] <= '9' && text[1] == '.' {
			got = append(got, line)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("headings = %q, want %q", got, want)
	}
}
