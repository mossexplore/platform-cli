//go:build !windows

package command

import "io"

func confirmationPipe() string                          { return "" }
func hasDSHAncestor() bool                              { return false }
func openConfirmationPipe() (io.ReadWriteCloser, error) { return nil, pluginRequired }
