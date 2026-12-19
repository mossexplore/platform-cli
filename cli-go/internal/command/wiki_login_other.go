//go:build !windows

package command

import (
	"context"
	"errors"
	"os/exec"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func hideWikiProbe(*exec.Cmd) {}
func startWikiConsole(string) (wikiConsole, error) {
	return wikiConsole{}, errors.New("独立登录窗口仅支持 Windows")
}

func launchWikiInstall(context.Context, *localstate.WikiInstall, string) string { return "platform" }
func WikiInstallWorker(context.Context, string) int                             { return 1 }
