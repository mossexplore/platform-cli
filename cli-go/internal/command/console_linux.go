package command

import (
	"os"

	"golang.org/x/sys/unix"
)

func flushConsole(in *os.File) error {
	return unix.IoctlSetInt(int(in.Fd()), unix.TCFLSH, unix.TCIFLUSH)
}
