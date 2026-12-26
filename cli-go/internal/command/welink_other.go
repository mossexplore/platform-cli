//go:build !windows

package command

import (
	"context"
	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func startWLLogin(path string) (wikiConsole, error)                   { return startWikiConsole(path) }
func installWL(context.Context, localstate.WeLinkSettings, bool) bool { return false }
