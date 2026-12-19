package command

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWikiInstallWindowsCommands(t *testing.T) {
	_, cfg := installConfig(t)
	t.Setenv("WIKI_SOURCE", filepath.Join(wikiStub(t), "wiki.exe"))
	t.Setenv("WIKI_VERSION", "wiki version "+cfg.Install.Version)
	t.Setenv("PATHEXT", ".EXE;.CMD")
	for _, failure := range []string{"market_config", ""} {
		bin := filepath.Join(t.TempDir(), "test bin")
		if err := os.Mkdir(bin, 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		calls := filepath.Join(bin, "calls")
		t.Setenv("WIKI_CALLS", calls)
		log := "@echo off\r\n" + `>>"%WIKI_CALLS%" echo %*` + "\r\n"
		npm := log
		if failure != "" {
			npm += `if "%1"=="config" exit /b 1` + "\r\n"
		}
		for name, body := range map[string]string{"node.exe": "", "npm.cmd": npm + "exit /b 0\r\n", "npx.cmd": log + `copy /Y "%WIKI_SOURCE%" "%~dp0wiki.exe" >nul` + "\r\n"} {
			if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		step := installInConsole(ctx, cfg, "")
		cancel()
		data, err := os.ReadFile(calls)
		if err != nil || step != failure {
			t.Fatal(step, err, string(data))
		}
		want := []string{"install @aimarket/agentcenter -g --@aimarket:registry=" + cfg.Install.MarketRegistry, "config set @aimarket:registry=" + cfg.Install.MarketRegistry}
		if failure == "" {
			want = append(want, "--yes @aimarket/agentcenter cli add wiki-cli@"+cfg.Install.Version, "-v")
		}
		if strings.TrimSpace(strings.ReplaceAll(string(data), "\r", "")) != strings.Join(want, "\n") {
			t.Fatal(string(data))
		}
	}
}
