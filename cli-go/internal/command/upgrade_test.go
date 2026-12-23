package command

import (
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestUpgradeCheckScopeAndOutput(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		q := r.URL.Query()
		if r.Method != "GET" || r.URL.Path != "/cli-permission/api/cli/version/latest" || r.Header.Get("businessid") != "business-real" ||
			r.Header.Get("X-CLI-Version") != "1.2.3" || q.Get("username") != "preview-user" || q.Get("environment") != "preview" || q.Get("platform_origin") != "https://platform.example.test" || r.Header.Get("Cookie") != "" {
			t.Errorf("wrong scope: %v %v", r.URL, r.Header)
		}
		fmt.Fprint(w, `{"current_version":"1.2.3","recommended_version":"1.2.10","minimum_version":"1.2.4","upgrade_required":true,"upgrade_url":"https://example.test/download?sig=secret"}`)
	}))
	defer server.Close()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", ca)
	const origin = "https://platform.example.test"
	paths := fixtureConfig(t, t.TempDir(), origin, server.URL, false, "wiserec", "")
	saveState(t, paths, origin)
	code, out, stderr := run(t, paths, "upgrade", "--check", "--agent")
	var got map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &got) != nil || got["status"] != "available" || got["upgrade_required"] != true || got["upgrade_available"] != true || strings.Contains(out+stderr, "secret") || got["upgrade_url"] != nil || got["task_id"] != nil {
		t.Fatal(code, out, stderr)
	}
	code, out, stderr = run(t, paths, "upgrade", "--check")
	if code != 0 || !strings.Contains(out, "1.2.10") || strings.Contains(out+stderr, "secret") {
		t.Fatal(code, out, stderr)
	}
	code, _, stderr = run(t, paths, "upgrade", "--check", "--force")
	if code == 0 || hits.Load() != 2 || !strings.Contains(stderr, "force") {
		t.Fatal(code, stderr, hits.Load())
	}
}

func TestUpgradeSameVersionAndDenied(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"current_version":"1.2.3","recommended_version":"1.2.3.0","upgrade_url":"https://example.test/file?sig=secret"}`)
	}))
	defer server.Close()
	const origin = "https://platform.example.test"
	paths := fixtureConfig(t, t.TempDir(), origin, server.URL, false, "wiserec", "")
	saveState(t, paths, origin)
	code, out, stderr := run(t, paths, "upgrade", "--agent")
	if code != 0 || !strings.Contains(out, `"status":"current"`) || strings.Contains(out+stderr, "secret") {
		t.Fatal(code, out, stderr)
	}
	code, out, stderr = run(t, paths, "upgrade", "--force", "--agent")
	if code == 0 || !strings.Contains(stderr, "HTTPS") || strings.Contains(out+stderr, "secret") {
		t.Fatal(code, out, stderr)
	}
}
