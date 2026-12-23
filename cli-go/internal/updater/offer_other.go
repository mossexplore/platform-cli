//go:build !windows

package updater

import (
	"context"
	"errors"
	"io"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

func Offer(context.Context, io.Reader, io.Writer, io.Writer, func() (localstate.Paths, error), string, string) {
}

func stageUpgrade(context.Context, localstate.Paths, io.Writer, Result, string, bool) error {
	return errors.New("自动安装仅支持 Windows x64 的 MSI 安装")
}
