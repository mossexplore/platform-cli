package command

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func TestKBSearchBatch(t *testing.T) {
	for _, tc := range []struct{ name, scope, content, deny, want string }{
		{"all", "all", "2", "", "kb_search,kb_list,kb_page_show,gateway"},
		{"confirm", "all", "1", "", "kb_search,kb_list,kb_page_show,approved,kb_search,kb_list,kb_page_show,executing,gateway,succeeded"},
		{"summary", "all", "0", "", "kb_search,kb_list,gateway"},
		{"default", "single", "1", "", "kb_search,kb_page_show,gateway"},
		{"terms", "single", "0", "", "kb_search,gateway"},
		{"denied", "all", "1", "kb_list", "kb_search,kb_list"},
		{"denied-page", "all", "1", "kb_page_show", "kb_search,kb_list,kb_page_show"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var calls []string
			deadline := time.Now().UTC().Add(9 * time.Minute).Format(time.RFC3339)
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				assertBusinessHeader(t, r)
				if r.Header.Get("Cookie") != "" || r.Header.Get("csrftoken") != "" {
					t.Error("leaked credentials")
				}
				switch r.URL.Path {
				case "/cli-permission/api/v1/access/check":
					body := readRequest(t, r)
					path := body["command"].(string)
					action := strings.ReplaceAll(strings.TrimPrefix(path, "ml "), " ", "_")
					calls = append(calls, action)
					if action == tc.deny {
						fmt.Fprint(w, `{"allowed":false,"reason":"COMMAND_DISABLED"}`)
						return
					}
					var response map[string]any
					if err := json.Unmarshal([]byte(allowResponse("preview-user", "preview", "https://platform.test")), &response); err != nil {
						t.Error(err)
					}
					if tc.name == "confirm" {
						response["command_policy"].(map[string]any)["confirm"] = []string{"ml kb page show"}
						if action == "kb_page_show" {
							response["require_confirm"] = true
							response["command"] = path
							response["confirmation_id"] = "confirm-page"
							response["execution_channel"] = "terminal"
							response["business_id"] = "business-real"
							response["expires_at"] = deadline
							response["grant_revision"] = 3
							if body["confirmation_id"] == nil {
								response["reason"] = "CONFIRM_REQUIRED"
								json.NewEncoder(w).Encode(response)
								return
							}
							response["reason"] = "CONFIRM_APPROVED"
						}
					}
					response["kb_ticket"] = map[string]any{"ticket_id": action, "sig": "signed", "action": action, "username": "preview-user", "environment": "preview", "ak": "test", "exp": time.Now().Unix() + 300}
					json.NewEncoder(w).Encode(response)
				case "/cli-permission/api/v1/access/confirm-report":
					body := readRequest(t, r)
					if body["confirmation_id"] != "confirm-page" {
						t.Error(body)
					}
					status, _ := body["decision"].(string)
					if status == "" {
						status, _ = body["execution_status"].(string)
					}
					calls = append(calls, status)
					fmt.Fprint(w, `{"recorded":true}`)
				case "/v1/kb/search/batch":
					calls = append(calls, "gateway")
					q := r.URL.Query()
					if q.Get("scope") != tc.scope || strings.Join(q["q"], ",") != "OOM,C++" || q.Get("include_content") != tc.content || (q.Get("kb") == "default") != (tc.scope == "single") {
						t.Error(q)
					}
					for prefix, action := range map[string]string{"": "kb_search", "List-": "kb_list", "Page-": "kb_page_show"} {
						want := action
						if !strings.Contains(tc.want, action) {
							want = ""
						}
						for _, key := range []string{"Action", "Ticket-ID"} {
							if r.Header.Get("X-KB-"+prefix+key) != want {
								t.Error(key, action)
							}
						}
					}
					page := ""
					if tc.content != "0" {
						page = `,"content":"正文","source_refs":["source"]`
					}
					fmt.Fprintf(w, `{"coverage_complete":true,"scope":%q,"planned_kb_count":1,"successful_kb_count":1,"failed_kb_count":0,"results":[{"kb_id":"kb","kb_name":"示例","status":"ok","hit_count":1,"items":[{"slug":"x","title":"标题"%s}]}]}`, tc.scope, page)
				default:
					t.Error(r.URL)
				}
			}))
			defer server.Close()
			dir := t.TempDir()
			ca := filepath.Join(dir, "ca.pem")
			if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
				t.Fatal(err)
			}
			paths, err := localstate.NewPaths(dir, []byte(fmt.Sprintf(`{"current":"preview","profiles":[{"name":"preview","api_endpoint":"https://platform.test"}],"access_control":{"url":%q,"ca_source":"custom","ca_file":%q},"knowledge_base":{"enable":true,"default_kb":"default","url":%q}}`, server.URL, ca, server.URL)))
			if err != nil {
				t.Fatal(err)
			}
			saveState(t, paths, "https://platform.test")
			args := []string{"kb", "search", "OOM", "C++", "OOM", "--include-content", tc.content, "--agent"}
			if tc.scope == "all" {
				args = append(args, "--all-kb")
			}
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), Options{Version: "1.2.3", Args: args, Paths: func() (localstate.Paths, error) { return paths, nil }, KBSettings: paths.KBSettings, Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr, checkShell: func() bool { return true },
				confirmControlled: func(_ context.Context, q platform.Challenge) (string, error) {
					if tc.name != "confirm" || !strings.Contains(q.Impact, "ml kb page show") {
						t.Error(q)
					}
					return "approved", nil
				}})
			out := stdout.String()
			mu.Lock()
			defer mu.Unlock()
			if strings.Join(calls, ",") != tc.want || (code == 0) != (tc.deny == "") {
				t.Fatal(code, calls, out, stderr.String())
			}
			if code == 0 {
				var result struct {
					Results []struct {
						Items []struct {
							Content string
							Refs    []string `json:"source_refs"`
						}
					}
				}
				if err := json.Unmarshal(stdout.Bytes(), &result); err != nil || len(result.Results) != 1 || len(result.Results[0].Items) != 1 {
					t.Fatal(out)
				}
				item := result.Results[0].Items[0]
				if tc.content == "0" && (item.Content != "" || len(item.Refs) != 0) || tc.content != "0" && (item.Content != "正文" || strings.Join(item.Refs, ",") != "source") {
					t.Fatal(out)
				}
			}
		})
	}
}

func TestKBSearchArgsAndHelp(t *testing.T) {
	p := kbPaths(t)
	for _, args := range [][]string{{}, {" "}, {"a", "b", "c", "d"}, {"q", "--limit", "0"}, {"q", "--limit", "21"}, {"q", "--include-content", "4"}, {"q", "--include-content", "-1"}, {"q", "--include-content", "2", "--limit", "1"}, {"q", "--kb", "a", "--all-kb"}, {"q", "--agent", "-o", "json"}, {strings.Repeat("字", 513)}} {
		code, _, err := run(t, p, append([]string{"kb", "search"}, args...)...)
		if code == 0 || strings.Contains(err, "登录") {
			t.Fatal(args, err)
		}
	}
	for _, width := range []string{"80", "160"} {
		t.Setenv("TERMINAL_WIDTH", width)
		code, out, err := run(t, p, "kb", "search", "--help")
		if code != 0 || !strings.Contains(out, "QUERY...") || !strings.Contains(out, "--all-kb") || !strings.Contains(out, "--include-content") || strings.Contains(out, "…") {
			t.Fatal(code, out, err)
		}
		t.Log(out)
	}
	code, out, err := run(t, p, "tree", "--all", "--level", "0")
	if code != 0 || !strings.Contains(out, "按关键词检索已发布的知识库页面") {
		t.Fatal(err)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.ContainsAny(line, "├└") {
			r, _ := utf8.DecodeLastRuneInString(strings.TrimSpace(line))
			if unicode.IsPunct(r) {
				t.Errorf("tree punctuation: %s", line)
			}
		}
	}
}

func TestKBSearchBatchOutput(t *testing.T) {
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	good := `{"scope":"all","coverage_complete":true,"planned_kb_count":1,"successful_kb_count":1,"failed_kb_count":0,"results":[{"kb_id":"a","kb_name":"库","status":"ok","window_full":true,"items":[{"slug":"x","title":"示例","content":"部分正文","source_refs":["ref"],"truncated":true},{"slug":"y","preview_omitted":true}]}]}`
	for _, raw := range []string{
		`{"items":[]}`,
		`{"scope":"all","coverage_complete":true,"results":[]}`,
		strings.Replace(good, `"failed_kb_count":0,`, "", 1),
		strings.Replace(good, "true", "false", 1),
		strings.Replace(good, "ok", "failed", 1),
	} {
		if writeKBBatch(cmd, "table", []byte(raw), "all") == nil || out.Len() != 0 {
			t.Fatal(out.String())
		}
	}
	empty := `{"scope":"all","coverage_complete":true,"planned_kb_count":0,"successful_kb_count":0,"failed_kb_count":0,"results":[]}`
	if err := writeKBBatch(cmd, "table", []byte(empty), "all"); err != nil || !strings.Contains(out.String(), "没有可见") {
		t.Fatal(out.String(), err)
	}
	out.Reset()
	if err := writeKBBatch(cmd, "table", []byte(good), "all"); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"已截断", "来源 ref", "窗口已满", "y 的正文或来源不完整"} {
		if !strings.Contains(out.String(), token) {
			t.Fatal(out.String())
		}
	}
}
