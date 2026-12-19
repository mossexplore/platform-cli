package command

import (
	"os"

	"golang.org/x/sys/windows"
)

func openConsole(stdinData bool) (*os.File, *os.File, error) {
	var mode uint32
	if !stdinData && windows.GetConsoleMode(windows.Handle(os.Stdin.Fd()), &mode) != nil {
		return nil, nil, noConsole
	}
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		in.Close()
		return nil, nil, err
	}
	if windows.GetConsoleMode(windows.Handle(in.Fd()), &mode) != nil || mode&windows.ENABLE_LINE_INPUT == 0 || windows.GetConsoleMode(windows.Handle(out.Fd()), &mode) != nil {
		in.Close()
		out.Close()
		return nil, nil, noConsole
	}
	return in, out, nil
}
func flushConsole(in *os.File) error {
	ok, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("FlushConsoleInputBuffer").Call(in.Fd())
	if ok == 0 {
		return err
	}
	return nil
}
