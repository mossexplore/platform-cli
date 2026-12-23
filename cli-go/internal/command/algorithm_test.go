package command

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func TestAlgorithmWiseRec(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	files := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/algo.zip" || r.Header.Get("Cookie") != "" || r.Header.Get("businessid") != "" {
			t.Errorf("unexpected signed download request to %s", r.URL.Path)
		}
		fmt.Fprint(w, "fixture")
	}))
	defer files.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/access/check") {
			fmt.Fprint(w, allowPreview(r))
			return
		}
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case "/ai/backend/mtp/algorithm/downloadurl":
			q := r.URL.Query()
			if r.Method != "GET" || q.Get("algorithmId") != "source" || q.Get("businessId") != "business-real" {
				t.Errorf("download: %s %v", r.Method, q)
			}
			fmt.Fprintf(w, `{"result":{"code":0,"url":"%s/algo.zip"}}`, files.URL)
		case "/ai/backend/modelDev/algorithmWarehouse/copy":
			data, _ := readRequest(t, r)["data"].(map[string]any)
			if r.Method != "POST" || data["srcId"] != "source" || data["businessId"] != "business-real" || data["operator"] != "preview-user" || data["tarName"] != "copy" || data["tarVersion"] != "version" {
				t.Errorf("clone: %v", data)
			}
			fmt.Fprint(w, `{"result":{"code":0,"data":{"id":"new-id"}}}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	defer server.Close()
	// Only the local test profile uses the self-signed fixture server.
	config := fmt.Sprintf(`{"current":"preview","profiles":[{"name":"preview","api_endpoint":%q,"platform_type":"wiserec","verify_ssl":false}],"access_control":{"url":%q}}`, server.URL, server.URL)
	paths, err := localstate.NewPaths(t.TempDir(), []byte(config))
	if err != nil {
		t.Fatal(err)
	}
	saveState(t, paths, server.URL)
	code, tree, stderr := run(t, paths, "tree", "algorithm")
	if code != 0 || strings.Contains(tree, "不支持") || !strings.Contains(tree, "clone") || !strings.Contains(tree, "list") || !strings.Contains(tree, "download") {
		t.Fatal(tree, stderr)
	}
	target := filepath.Join(t.TempDir(), "algo.zip")
	compactResult(t, paths, "algorithm", "download", "source", "--file", target, "--agent")
	if data, err := os.ReadFile(target); err != nil || string(data) != "fixture" {
		t.Fatal(string(data), err)
	}
	result := compactResult(t, paths, "algorithm", "clone", "source", "--name", "copy", "--version", "version", "--yes", "--agent")
	if result["id"] != "new-id" || result["sourceId"] != "source" {
		t.Fatal(result)
	}
}

func TestAlgorithmRejectedOnMLOps(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request on MLOps: %s", r.URL.Path)
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "mlops", "")
	saveState(t, paths, server.URL)
	code, tree, stderr := run(t, paths, "tree", "-l", "0")
	if code != 0 || strings.Contains(tree, "── algorithm ") {
		t.Fatal(tree, stderr)
	}
	for _, args := range []string{"list", "list -A", "download source", "clone source --name copy --version version --yes"} {
		cmd := strings.Fields("algorithm " + args)
		code, _, stderr := run(t, paths, cmd...)
		if code == 0 || !strings.Contains(stderr, "管理台 mlops 不支持命令 ml algorithm "+cmd[1]) {
			t.Errorf("%s: %d %s", args, code, stderr)
		}
	}
}
