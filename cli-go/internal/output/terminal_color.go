package output

import (
	"io"
	"os"
)

const (
	boldCyan  = "\x1b[1;36m"
	boldGreen = "\x1b[1;32m"
	boldRed   = "\x1b[1;31m"
)

func terminalColor(out io.Writer) (bool, func()) {
	if file, ok := out.(*os.File); ok && os.Getenv("NO_COLOR") == "" {
		return enableTerminalColor(file)
	}
	return false, nil
}

func paintANSI(text, color string) string {
	if color == "" || text == "" {
		return text
	}
	return color + text + "\x1b[0m"
}

// WriteErrorLine writes an error message in red when the terminal supports color.
func WriteErrorLine(out io.Writer, message string) error {
	colored, restore := terminalColor(out)
	if restore != nil {
		defer restore()
	}
	line := "[错误] " + message
	if colored {
		line = paintANSI(line, boldRed)
	}
	_, err := io.WriteString(out, line+"\n")
	return err
}
