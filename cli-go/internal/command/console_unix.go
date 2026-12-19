//go:build linux || darwin

package command

import (
	"os"

	"golang.org/x/term"
)

func independentShell() bool { return !hasDSHAncestor() }
func openConsole(stdinData bool) (*os.File, *os.File, error) {
	if !stdinData && !term.IsTerminal(int(os.Stdin.Fd())) {
		return nil, nil, noConsole
	}
	in, err := os.OpenFile("/dev/tty", os.O_RDONLY, 0)
	if err != nil {
		return nil, nil, err
	}
	out, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		in.Close()
		return nil, nil, err
	}
	return in, out, nil
}
