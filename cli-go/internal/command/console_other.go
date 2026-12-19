//go:build !linux && !darwin && !windows

package command

import "os"

func independentShell() bool                       { return false }
func openConsole(bool) (*os.File, *os.File, error) { return nil, nil, noConsole }
func flushConsole(*os.File) error                  { return noConsole }
