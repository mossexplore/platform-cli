package command

import (
	"compress/gzip"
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

func TestUpgradeDiagnose(t *testing.T) {
	const origin = "https://platform.example.test"
	const secret = "private-signature"
	var hits atomic.Int32
	var mode atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cli-permission/api/cli/version/latest" {
			if r.Header.Get("businessid") != "business-real" {
				t.Error("missing scoped business")
			}
			fmt.Fprintf(w, `{"current_version":"1.2.3","recommended_version":"1.2.3","upgrade_url":"%s/object/%%61?Signature=a%%2bb&token=%s"}`, "https://"+r.Host, secret)
			return
		}
		if r.Referer() != "" || r.Header.Get("businessid") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("credential on signed download")
		}
		if r.URL.Path == "/object/a" {
			if r.RequestURI != "/object/%61?Signature=a%2bb&token="+secret {
				t.Error("changed signed request")
			}
			http.Redirect(w, r, "/package", http.StatusFound)
			return
		}
		if r.URL.Path != "/package" {
			t.Error("unexpected request")
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		switch mode.Load() {
		case 0:
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Encoding", "gzip")
			compressed := gzip.NewWriter(w)
			compressed.Write([]byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1, 0})
			compressed.Close()
		case 1:
			w.Header().Set("Content-Type", "text/html; name="+secret)
			fmt.Fprint(w, "<!DOCTYPE html><html>"+secret)
		case 3:
			w.Header().Set("Content-Encoding", "gzip")
			fmt.Fprint(w, "uncompressed data "+secret)
		case 2:
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(403)
			fmt.Fprint(w, "<Error><Code>SignatureDoesNotMatch</Code><Message>"+secret+"</Message></Error>")
		}
	}))
	defer server.Close()
	base := server.URL
	ca := filepath.Join(t.TempDir(), "cert.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", ca)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	old := http.DefaultTransport
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = old }()
	paths := fixtureConfig(t, t.TempDir(), origin, server.URL, false, "wiserec", "")
	saveState(t, paths, origin)
	dir := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, dir)
	}
	for _, tc := range []struct {
		mode int32
		want string
	}{{0, "gzip（已自动解压）"}, {1, "HTML 网页"}, {2, "SignatureDoesNotMatch"}, {3, "Gzip 格式错误"}} {
		mode.Store(tc.mode)
		for _, agent := range []bool{false, true} {
			args := []string{"upgrade", "--diagnose"}
			if agent {
				args = append(args, "--agent")
			}
			code, out, stderr := run(t, paths, args...)
			if (code == 0) != (tc.mode == 0) || !strings.Contains(out, tc.want) || strings.Contains(out+stderr, secret) || strings.Contains(out+stderr, base) || strings.Contains(out, "task_id") {
				t.Fatal(code, out, stderr)
			}
			if agent {
				var result struct {
					Download struct {
						Redirects int  `json:"redirects"`
						Header    bool `json:"msi_header_matched"`
					} `json:"download"`
					Error map[string]any `json:"error"`
				}
				if json.Unmarshal([]byte(out), &result) != nil || result.Download.Redirects != 1 || result.Download.Header != (tc.mode == 0) || (result.Error != nil) != (tc.mode != 0) {
					t.Fatal(out)
				}
			}
		}
	}
	for _, flag := range []string{"--check", "--force"} {
		if code, _, _ := run(t, paths, "upgrade", flag, "--diagnose"); code == 0 {
			t.Fatal(flag)
		}
	}
	if hits.Load() != 8 {
		t.Fatalf("unexpected download count %d", hits.Load())
	}
	if leftovers, err := filepath.Glob(filepath.Join(dir, "ml-upgrade-check-*")); err != nil || len(leftovers) > 0 {
		t.Fatal(leftovers, err)
	}
}
