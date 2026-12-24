package command

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/spf13/cobra"
)

func kbPaths(t *testing.T) localstate.Paths {
	t.Helper()
	paths, err := localstate.NewPaths(t.TempDir(), []byte(`{"current":"preview","profiles":[{"name":"preview","api_endpoint":"https://platform.test"}],"access_control":{"url":"https://permission.test"},"knowledge_base":{"enable":true,"url":"https://kb.test"}}`))
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestKBTreeAndLocalOverride(t *testing.T) {
	p := kbPaths(t)
	for _, enabled := range []bool{true, false} {
		raw := fmt.Sprintf(`{"enable":%t,"url":"https://other.test","default_kb":"example"}`, enabled)
		if err := os.WriteFile(filepath.Join(p.Dir, "kb.json"), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := p.KBSettings()
		if err != nil || cfg.URL != "https://kb.test" || cfg.Default != "example" {
			t.Fatal(cfg, err)
		}
		for _, args := range [][]string{{"tree", "--all"}, {"--help"}, {"--agent", "tree", "--all"}} {
			code, out, stderr := run(t, p, args...)
			if code != 0 || strings.Contains(out, "查询共享 Wiki 知识库") != enabled {
				t.Fatalf("%v: %s %s", args, out, stderr)
			}
		}
	}
}

func TestKBReadUsesOneAdmission(t *testing.T) {
	paths := kbPaths(t)
	saveState(t, paths, "https://platform.test")
	for _, mode := range []string{"signed", "legacy", "redirect"} {
		original := http.DefaultTransport
		transport := original.(*http.Transport).Clone()
		var visited []string
		transport.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				r, err := http.ReadRequest(bufio.NewReader(server))
				if err != nil {
					t.Error(err)
					return
				}
				visited = append(visited, r.Host+r.URL.Path)
				if r.Header.Get("businessid") != "business-real" || r.Header.Get("Cookie") != "" || r.Header.Get("csrftoken") != "" {
					t.Error("incorrect business or credential headers")
				}
				status := "200 OK"
				body := `{"items":[]}`
				switch r.Host {
				case "permission.test":
					audit := readRequest(t, r)
					if audit["full_command"] != "ml kb search "+quoteCommandArg("查询")+" -o json" {
						t.Error("missing complete search command")
					}
					ticket := ""
					if mode != "legacy" {
						ticket = `,"kb_ticket":{"ticket_id":"fixture","sig":"signed","action":"kb_search","username":"preview-user","environment":"preview","ak":"test","exp":1800000000}`
					}
					body = strings.TrimSuffix(allowResponse("preview-user", "preview", "https://platform.test"), "}") + ticket + "}"
				case "kb.test":
					if mode == "redirect" {
						status = "302 Found"
						body = ""
					}
					if r.Header.Get("X-KB-Action") != "kb_search" || r.URL.Query().Get("q") != "查询" {
						t.Error("incorrect gateway query")
					}
				default:
					t.Error("unexpected destination", r.Host)
				}
				fmt.Fprintf(server, "HTTP/1.1 %s\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", status, len(body), body)
			}()
			return client, nil
		}
		http.DefaultTransport = transport
		code, out, stderr := run(t, paths, "kb", "search", "查询", "-o", "json")
		http.DefaultTransport = original
		want := "permission.test/cli-permission/api/v1/access/check"
		if mode == "legacy" {
			if code == 0 || !strings.Contains(stderr, "票据") {
				t.Fatal(code, stderr)
			}
		} else {
			want += ",kb.test/v1/kb/search"
			if mode == "redirect" {
				if code == 0 || !strings.Contains(stderr, "302") || !strings.Contains(stderr, "重定向") {
					t.Fatal(code, stderr)
				}
			} else if code != 0 || !strings.Contains(out, "items") {
				t.Fatal(code, out, stderr)
			}
		}
		if strings.Join(visited, ",") != want {
			t.Fatalf("requests: %v", visited)
		}
	}
}

func TestKBMalformedOverride(t *testing.T) {
	p := kbPaths(t)
	path := filepath.Join(p.Dir, "kb.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"kb", "list"}, {"kb", "search", "term"}} {
		code, _, stderr := run(t, p, args...)
		if code == 0 || !strings.Contains(stderr, path) {
			t.Fatal(code, stderr)
		}
	}
}
func TestKBPageTable(t *testing.T) {
	t.Setenv("COLUMNS", "45")
	slug := "summary/00000000-0000-4000-8000-000000000000"
	var out bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&out)
	raw := fmt.Sprintf(`{"page":2,"page_size":10,"total":21,"items":[{"slug":%q,"new_field":true,"rank":1}]}`, slug)
	if err := writeKBResult(cmd, "pages", "table", []byte(raw)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), slug) || !strings.Contains(out.String(), "第 2 页，每页 10 条，共 21 条") {
		t.Fatal(out.String())
	}
}

func TestKBListTypes(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	const public = `{"id":"` + id + `","name":"同名","kb_type":"public"}`
	const preview = `{"name":"同名","kb_type":"preview"}`
	t.Setenv("COLUMNS", "80")
	for _, tc := range []struct {
		name, items              string
		public, preview, unknown int
	}{
		{"mixed", public + "," + preview + "," + preview, 1, 2, 0},
		{"public", public, 1, 0, 0},
		{"preview", preview, 0, 1, 0},
		{"legacy", `{"name":"同名"},{"name":"其他","kb_type":"future"}`, 0, 0, 2},
		{"empty", "", 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			cmd := &cobra.Command{}
			cmd.SetOut(&out)
			if err := writeKBResult(cmd, "list", "table", []byte(`{"items":[`+tc.items+`]}`)); err != nil {
				t.Fatal(err)
			}
			table, hint, ok := strings.Cut(out.String(), "\n\n[提示] ")
			if ok != (tc.preview > 0) || strings.Count(out.String(), "[提示]") > 1 ||
				ok && !strings.Contains(hint, "移至正式知识库") || strings.Contains(out.String(), "\x1b") {
				t.Fatal(out.String())
			}
			if strings.Count(table, "正式") != tc.public || strings.Count(table, "灰度") != tc.preview ||
				strings.Count(table, "│ - ") != tc.unknown || tc.public > 0 && !strings.Contains(table, id) {
				t.Fatal(table)
			}
		})
	}
}

func TestKBListMachineOutput(t *testing.T) {
	for _, agent := range []bool{false, true} {
		var out bytes.Buffer
		cmd := &cobra.Command{}
		cmd.SetOut(&out)
		if agent {
			cmd.SetOut(&output.AgentWriter{Writer: &out})
		}
		raw := []byte(`{"items":[{"kb_type":"preview","extra":true},{"name":"旧库"}]}`)
		if err := writeKBResult(cmd, "list", "json", raw); err != nil {
			t.Fatal(err)
		}
		var got struct {
			Items   []map[string]any
			Fields  map[string]string
			Columns []agentColumn
		}
		if err := json.Unmarshal(out.Bytes(), &got); err != nil || len(got.Items) != 2 || got.Items[0]["kb_type"] != "preview" || got.Items[1]["kb_type"] != nil {
			t.Fatal(out.String(), err)
		}
		if agent {
			if len(got.Columns) != 5 || got.Columns[2].Key != "kb_type" || got.Fields["kb_type"] != "知识库类型（public=正式, preview=灰度）" {
				t.Fatal(out.String())
			}
		} else if got.Items[0]["extra"] != true {
			t.Fatal(out.String())
		}
	}
}
