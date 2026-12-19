package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/spf13/cobra"
)

func installConfig(t *testing.T) (localstate.Paths, localstate.WikiSettings) {
	t.Helper()
	data, err := os.ReadFile("../../config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	paths, err := localstate.NewPaths(t.TempDir(), data)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := paths.WikiSettings()
	if err != nil || !cfg.Install.Enabled() {
		t.Fatal(err)
	}
	return paths, cfg
}

func TestWikiInstallPlan(t *testing.T) {
	_, cfg := installConfig(t)
	g := cfg.Install
	for _, tc := range []struct {
		current string
		legacy  bool
	}{{"", false}, {"1.1.3", true}, {"1.1.4", false}, {"1.1.10", false}, {"1.1.3-beta", false}} {
		var ids []string
		for _, s := range wikiInstallPlan(g, tc.current) {
			ids = append(ids, s.id)
			if strings.Contains(strings.Join(s.args, " "), "strict-ssl") {
				t.Fatal(s)
			}
		}
		want := "market_install,market_config,install"
		if tc.legacy {
			want = "market_install,market_config,uninstall_legacy,install"
		}
		if strings.Join(ids, ",") != want {
			t.Fatal(tc, ids)
		}
	}
	for _, failure := range []string{"market_install", "market_config", "uninstall_legacy", "install", "verify", "timeout", ""} {
		t.Run("stop_"+failure, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var out bytes.Buffer
			stopped := false
			result := executeWikiInstall(ctx, &out, g, "1.1.2", func(_ context.Context, s installStep) error {
				if stopped {
					t.Fatal("continued after failure")
				}
				if s.id == failure {
					stopped = true
					return errors.New("private log")
				}
				if failure == "timeout" {
					cancel()
					stopped = true
				}
				return nil
			}, func(context.Context) string {
				if stopped {
					t.Fatal("verified after failure")
				}
				if failure == "verify" {
					return "1.1.3"
				}
				return g.Version
			})
			if result != failure || strings.Count(out.String(), wikiInstallNotice) != 1 || !strings.HasPrefix(out.String(), wikiInstallNotice+"\n") || strings.Contains(out.String(), "private log") {
				t.Fatal(result, out.String())
			}
			if failure == "" && (!strings.Contains(out.String(), "wiki-cli@"+g.Version) || strings.Count(out.String(), g.MarketRegistry) != 2) {
				t.Fatal(out.String())
			}
		})
	}
}

func TestWikiInstallCommand(t *testing.T) {
	p, cfg := installConfig(t)
	bin := wikiStub(t)
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	t.Setenv("WIKI_CALLS", filepath.Join(t.TempDir(), "calls"))
	t.Setenv("WIKI_AUTH", "未认证")
	for _, args := range [][]string{{"--agent"}, {"-o", "json"}, {"--reinstall", "--agent"}} {
		code, out, e := run(t, p, append([]string{"wiki", "install"}, args...)...)
		if code == 0 || !strings.Contains(out, "confirmation_required") || strings.Contains(out, cfg.Install.MarketRegistry) {
			t.Fatal(code, out, e)
		}
	}
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())
	cmd.SetIn(strings.NewReader("n\n"))
	cmd.SetErr(&bytes.Buffer{})
	if result := installWiki(cmd, cfg, false, false, func(context.Context, *localstate.WikiInstall, string) string {
		t.Fatal("launched after cancellation")
		return ""
	}); result.Status != "cancelled" {
		t.Fatal(result)
	}
	if code, out, _ := run(t, p, "wiki", "get", "https://wiki.abcdef.com/domains/test", "--agent"); code == 0 || !strings.Contains(out, `"install_available":true`) {
		t.Fatal(out)
	}
	if _, out, _ := run(t, p, "wiki", "--help"); strings.Contains(out, "install-guide") {
		t.Fatal(out)
	}
	for _, args := range [][]string{{"extra"}, {"--agent", "-o", "json"}, {"-o", "text"}} {
		if code, _, _ := run(t, p, append([]string{"wiki", "install"}, args...)...); code == 0 {
			t.Fatal(args)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("WIKI_VERSION", "wiki version 1.1.4")
	for _, v := range []string{"1.1.4", "1.1.10"} {
		t.Setenv("WIKI_VERSION", "wiki version "+v)
		if code, out, _ := run(t, p, "wiki", "install", "--agent"); code != 0 || !strings.Contains(out, "already_installed") {
			t.Fatal(out)
		}
	}
	t.Setenv("WIKI_VERSION", "wiki version 1.1.3-beta")
	code, out, _ := run(t, p, "wiki", "install", "--agent", "--yes")
	var r installResult
	if code == 0 || json.Unmarshal([]byte(out), &r) != nil || r.Status != "install_failed" || r.FailedStep != "version_check" || r.InstallURL != cfg.InstallURL || r.Verify != "ml wiki status" || r.Fields["failed_step"] == "" {
		t.Fatal(out)
	}
	if code, out, _ := run(t, kbPaths(t), "wiki", "install", "--yes"); code == 0 || !strings.Contains(out, "管理员") {
		t.Fatal(out)
	}
}

func TestWikiInstallConfirmed(t *testing.T) {
	_, cfg := installConfig(t)
	bin := wikiStub(t)
	t.Setenv("WIKI_CALLS", filepath.Join(t.TempDir(), "calls"))
	t.Setenv("WIKI_AUTH", "未认证")
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())
	for _, tc := range []struct {
		version       string
		reinstall     bool
		failure, want string
	}{
		{"", false, "", "install_success"}, {"1.1.3", false, "", "install_success"}, {"1.1.4", true, "", "install_success"}, {"1.1.4", false, "", "already_installed"}, {"1.1.10", true, "", "already_installed"}, {"", false, "market_config", "install_failed"}, {"", false, "console", "install_failed"}, {"", false, "timeout", "install_failed"}, {"", false, "verify", "install_failed"},
	} {
		t.Setenv("PATH", bin)
		if tc.version == "" {
			t.Setenv("PATH", t.TempDir())
		}
		t.Setenv("WIKI_VERSION", "wiki version "+tc.version)
		calls := 0
		result := installWiki(cmd, cfg, tc.reinstall, true, func(ctx context.Context, g *localstate.WikiInstall, old string) string {
			calls++
			if old != tc.version {
				t.Fatal(old)
			}
			if tc.failure == "verify" {
				return ""
			}
			if tc.failure != "" {
				return tc.failure
			}
			t.Setenv("PATH", bin)
			t.Setenv("WIKI_VERSION", "wiki version "+g.Version)
			return ""
		})
		if result.Status != tc.want || result.FailedStep != tc.failure || calls > 1 || (calls == 0) != (tc.want == "already_installed") {
			t.Fatal(tc, result, calls)
		}
		if tc.want == "install_success" && (result.Authenticated == nil || *result.Authenticated || result.Version != cfg.Install.Version) {
			t.Fatal(result)
		}
	}
}

func TestWikiInstallLegacyGuide(t *testing.T) {
	p, err := localstate.NewPaths(t.TempDir(), []byte(`{"current":"dev","profiles":[{"name":"dev","api_endpoint":"https://platform.test"}],"access_control":{"url":"https://permission.test"},"wiki":{"cli_install_url":"https://tools.test/help","cli_install":{"version":"1.1.4","steps":[{"commands":["never"]}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	code, out, stderr := run(t, p, "wiki", "install", "--agent", "--yes")
	var r installResult
	if code == 0 || json.Unmarshal([]byte(out), &r) != nil || r.Status != "install_failed" || r.FailedStep != "configuration" || r.InstallURL != "https://tools.test/help" || r.Verify != "ml wiki status" || strings.Contains(out+stderr, "never") {
		t.Fatal(code, out, stderr)
	}
}
