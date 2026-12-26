//go:build !windows

package command

import (
	"context"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func startMessageLogin(path string) (wikiConsole, error)                    { return startWikiConsole(path) }
func installMessage(context.Context, localstate.MessageSettings, bool) bool { return false }
