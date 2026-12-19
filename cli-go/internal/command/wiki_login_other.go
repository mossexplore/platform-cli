//go:build !windows

package command

import (
	"errors"
	"os/exec"
)

func hideWikiProbe(*exec.Cmd) {}
func startWikiConsole(string) (wikiConsole, error) {
	return wikiConsole{}, errors.New("独立登录窗口仅支持 Windows")
}
