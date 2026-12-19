package command

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"golang.org/x/sys/windows"
)

// The parent receives only a bounded exit code. No executable command or
// registry is passed by the caller, and no log or script file is shared.
const installExitBase = 40

func launchWikiInstall(ctx context.Context, g *localstate.WikiInstall, current string) string {
	exe, err := os.Executable()
	if err != nil {
		return "console"
	}
	line := windows.ComposeCommandLine([]string{exe, WikiInstallWorkerArg, "--yes", current})
	w, err := startWikiProcess(exe, line, windows.CREATE_NEW_CONSOLE)
	if err != nil {
		return "console"
	}
	// The worker owns the step deadline. Allow it to print a timeout and
	// leave the console open for inspection before enforcing a hard stop.
	timer := time.NewTimer(time.Duration(g.TimeoutSeconds)*time.Second + 10*time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		w.close(true)
		return "console"
	case <-timer.C:
		w.close(true)
		return "timeout"
	case <-w.exited:
		code := *w.exitCode
		if code == 0 {
			w.close(false)
			return ""
		}
		if code >= installExitBase && code < installExitBase+uint32(len(installFailures)) {
			w.close(false)
			return installFailures[code-installExitBase].Code
		}
		w.close(true)
		return "console"
	}
}

// WikiInstallWorker runs in its own console and reads only the packaged config.
func WikiInstallWorker(parent context.Context, expected string) int {
	p, err := localstate.DefaultPaths()
	if err != nil {
		return 1
	}
	cfg, err := p.WikiSettings()
	if err != nil || !cfg.Install.Enabled() {
		return 1
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(cfg.Install.TimeoutSeconds)*time.Second)
	defer cancel()
	fmt.Println("wiki-cli 自动安装", cfg.Install.Version)
	step := installInConsole(ctx, cfg, expected)
	if step == "" {
		fmt.Println("wiki-cli 安装并验证成功")
		return 0
	}
	fmt.Println("\n安装失败，已停止后续步骤。", installFailures.Label(step))
	fmt.Println(installFailureText(cfg.InstallURL))
	fmt.Println("完成后请执行 ml wiki status")
	// A separate CMD holds the same console, without delaying the Agent result.
	system, err := windows.GetSystemDirectory()
	if err == nil {
		pause := exec.Command(filepath.Join(system, "cmd.exe"), "/d", "/c", "pause")
		pause.Stdin, pause.Stdout, pause.Stderr = os.Stdin, os.Stdout, os.Stderr
		if pause.Start() == nil {
			_ = pause.Process.Release()
		}
	}
	for i, f := range installFailures {
		if f.Code == step {
			return installExitBase + i
		}
	}
	return 1
}

func installInConsole(ctx context.Context, cfg localstate.WikiSettings, expected string) string {
	// Avoid running npx in a project with local packages or project npm config.
	tmp, err := os.MkdirTemp("", "ml-wiki-install-")
	if err != nil {
		return "prerequisites"
	}
	defer os.RemoveAll(tmp)
	old, err := os.Getwd()
	if err != nil || os.Chdir(tmp) != nil {
		return "prerequisites"
	}
	defer os.Chdir(old)
	pre := runWiki(ctx, "install", "", cfg)
	if ctx.Err() != nil {
		return "timeout"
	}
	if expected == "" {
		if pre.Status != "not_installed" {
			return "version_check"
		}
	} else if cmp, ok := localstate.CompareWikiVersions(expected, cfg.Install.Version); !ok || cmp > 0 || pre.InstalledVersion != expected {
		return "version_check"
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return "console"
	}
	shell := filepath.Join(system, "cmd.exe")
	tools := map[string]string{}
	for _, tool := range []string{"node", "npm", "npx"} {
		path, err := exec.LookPath(tool)
		if err != nil || !filepath.IsAbs(path) || strings.ContainsAny(path, "%\"\r\n") {
			return "prerequisites"
		}
		tools[tool] = path
	}
	run := func(ctx context.Context, s installStep) error {
		// All arguments come from the fixed plan and the validated literal registry.
		line := windows.EscapeArg(shell) + ` /d /v:off /s /c ""` + tools[s.program] + `" ` + strings.Join(s.args, " ") + `"`
		child, err := startWikiProcess(shell, line, 0)
		if err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			child.close(true)
			return ctx.Err()
		case <-child.exited:
			failed := *child.exitCode != 0
			child.close(failed)
			if failed {
				return errors.New("安装步骤失败")
			}
			return nil
		}
	}
	return executeWikiInstall(ctx, os.Stdout, cfg.Install, expected, run, func(ctx context.Context) string {
		return runWiki(ctx, "install", "", cfg).InstalledVersion
	})
}
