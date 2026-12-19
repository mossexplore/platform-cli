package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func TestWikiInstallGuide(t *testing.T) {
	data, err := os.ReadFile("../../config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	paths, err := localstate.NewPaths(t.TempDir(), data)
	if err != nil {
		t.Fatal(err)
	}
	bin := wikiStub(t)
	calls := filepath.Join(bin, "calls")
	t.Setenv("WIKI_CALLS", calls)
	t.Setenv("PATH", t.TempDir())
	check := func(scenario string, reinstall bool, ids string) {
		t.Helper()
		args := []string{"wiki", "install-guide", "--agent"}
		if reinstall {
			args = append(args, "--reinstall")
		}
		code, out, stderr := run(t, paths, args...)
		var g wikiGuide
		if code != 0 || json.Unmarshal([]byte(out), &g) != nil || g.Scenario != scenario || g.InstallURL == "" || g.Verify != "ml wiki status" || !strings.Contains(g.Fields["scenario"], scenario+"=") || strings.Contains(out, "private_cookie") {
			t.Fatal(code, out, stderr)
		}
		if scenario == "first_install" || scenario == "reinstall" {
			if g.InstallNotice != "安装wiki-cli需要大概2分钟，请耐心等待" {
				t.Fatal(g.InstallNotice)
			}
			textArgs := []string{"wiki", "install-guide"}
			if reinstall {
				textArgs = append(textArgs, "--reinstall")
			}
			exit, text, _ := run(t, paths, textArgs...)
			line := "\n" + g.InstallNotice + "\n"
			if exit != 0 || strings.Count(text, line) != 1 || strings.Index(text, line) >= strings.Index(text, "npm install") {
				t.Fatal(text)
			}
		} else if g.InstallNotice != "" {
			t.Fatal(scenario, g.InstallNotice)
		}
		var got []string
		for _, s := range g.Steps {
			got = append(got, s.ID)
		}
		if strings.Join(got, ",") != ids {
			t.Fatalf("%s: %v", scenario, g)
		}
		if strings.Contains(ids, "market_install") {
			if len(g.Optional) != 1 || g.Optional[0].ID != "mirror" || g.Warning == "" || !strings.Contains(out, "wiki-cli@1.1.4") || strings.Contains(out, "{version}") {
				t.Fatal(out)
			}
		} else if len(g.Optional) != 0 {
			t.Fatal(g)
		}
	}
	check("first_install", false, "market_install,market_config,install,login")
	if code, out, _ := run(t, paths, "wiki", "install-guide"); code != 0 || !strings.Contains(out, "strict-ssl=false\n") || !strings.Contains(out, "https://tools.example.com/wiki-cli/install") {
		t.Fatal(out)
	}
	if code, out, _ := run(t, paths, "wiki", "get", "https://wiki.abcdef.com/domains/test", "--agent"); code == 0 || !strings.Contains(out, `"install_guide_available":true`) {
		t.Fatal(out)
	}
	t.Setenv("PATH", bin)
	t.Setenv("WIKI_AUTH", "已认证")
	t.Setenv("WIKI_VERSION", "wiki version 1.1.3")
	check("upgrade", false, "market_install,market_config,uninstall_legacy,install")
	code, out, _ := run(t, paths, "wiki", "status", "-o", "json")
	var r wikiResult
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil || r.UpgradeAvailable == nil || !*r.UpgradeAvailable || r.InstalledVersion != "1.1.3" {
		t.Fatal(out)
	}
	t.Setenv("WIKI_VERSION", "wiki version 1.1.4")
	check("current", false, "")
	check("reinstall", true, "market_install,market_config,install")
	t.Setenv("WIKI_AUTH", "未认证")
	check("current", false, "login")
	t.Setenv("WIKI_VERSION", "wiki version 1.1.10")
	check("newer", true, "")
	t.Setenv("WIKI_VERSION", "wiki version 1.1.3-beta")
	check("unknown", true, "")
	if code, out, _ := run(t, paths, "wiki", "install-guide", "--reinstall", "-o", "json"); code != 0 || !strings.Contains(out, "unknown") {
		t.Fatal(out)
	}
	raw, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Fields(string(raw)) {
		if line != "-v" && line != "auth|status" {
			t.Fatal(line)
		}
	}
	if code, out, _ := run(t, kbPaths(t), "wiki", "install-guide"); code != 0 || !strings.Contains(out, "管理员") {
		t.Fatal(out)
	}
}

func TestWikiGuideFallback(t *testing.T) {
	cfg := localstate.WikiSettings{InstallURL: "https://tools.test/help"}
	g := buildWikiGuide(wikiResult{Status: "not_installed"}, cfg, false)
	if g.Scenario != "manual" || len(g.Steps) != 0 || g.InstallURL != cfg.InstallURL {
		t.Fatal(g)
	}
}
