package command

import (
	"os"

	"golang.org/x/sys/unix"
)

func flushConsole(in *os.File) error { return unix.IoctlSetPointerInt(int(in.Fd()), unix.TIOCFLUSH, 1) }
