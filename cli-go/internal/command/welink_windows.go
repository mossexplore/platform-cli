package command

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"golang.org/x/sys/windows"
)

func startWLLogin(path string) (wikiConsole, error) {
	app, line, e := wikiLoginCommand(path)
	if e != nil {
		return wikiConsole{}, e
	}
	return startWikiProcess(app, strings.Replace(line, "echo wiki auth login", "echo welink-cli auth login", 1), windows.CREATE_NEW_CONSOLE)
}
func installWL(ctx context.Context, cfg localstate.WeLinkSettings, reinstall bool) bool {
	node, e := exec.LookPath("node.exe")
	if e != nil {
		return false
	}
	npm, e := exec.LookPath("npm.cmd")
	if e != nil {
		return false
	}
	i := cfg.Install
	pkg := "@welink/welink-cli"
	if i.Version != "" {
		pkg += "@" + i.Version
	}
	args := []string{node, filepath.Join(filepath.Dir(npm), "node_modules", "npm", "bin", "npm-cli.js"), "install", "-g", pkg, "--registry=" + i.Registry}
	if i.StrictSSL != nil && !*i.StrictSSL {
		args = append(args, "--strict-ssl=false")
	} else {
		args = append(args, "--strict-ssl=true")
	}
	if reinstall {
		args = append(args, "--force")
	}
	win, e := startWikiProcess(node, windows.ComposeCommandLine(args), windows.CREATE_NEW_CONSOLE)
	if e != nil {
		return false
	}
	timer := time.NewTimer(time.Duration(i.Timeout) * time.Second)
	defer timer.Stop()
	select {
	case <-win.exited:
		win.close(false)
		return *win.exitCode == 0
	case <-ctx.Done():
	case <-timer.C:
	}
	win.close(true)
	return false
}
