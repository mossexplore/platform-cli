package output

import (
	"io"
	"os"
	"strconv"
	"strings"
)

const (
	boldCyan       = "\x1b[1;36m"
	boldBrightCyan = "\x1b[1;96m"
	boldGreen      = "\x1b[1;32m"
	boldYellow     = "\x1b[1;33m"
	boldRed        = "\x1b[1;31m"
)

// BeginConsoleColor enables terminal styling for an interactive prompt.
// Call the non-nil restore function before closing the console.
func BeginConsoleColor(out *os.File) (bool, func()) {
	return terminalColor(out)
}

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

// WriteSectionHeading prints a numbered heading, using color only on a color-capable terminal.
func WriteSectionHeading(out io.Writer, title string, section ...int) error {
	if len(section) == 0 {
		_, err := io.WriteString(out, title+"\n")
		return err
	}
	numbers := make([]string, len(section))
	for i, number := range section {
		numbers[i] = strconv.Itoa(number)
	}
	line := strings.Join(numbers, ".")
	color := boldBrightCyan
	if len(section) == 1 {
		line += ". " + title
	} else {
		line = "   " + line + " " + title
		color = "\x1b[96m"
	}
	colored, restore := terminalColor(out)
	if restore != nil {
		defer restore()
	}
	if colored {
		line = paintANSI(line, color)
	}
	_, err := io.WriteString(out, line+"\n")
	return err
}

func orangeColor() string {
	term := os.Getenv("TERM")
	if term == "linux" || term == "vt100" || term == "xterm" && os.Getenv("COLORTERM") == "" {
		return boldYellow
	}
	return "\x1b[1;38;5;208m"
}

// WriteHint separates a table from its hint and highlights only the prefix.
func WriteHint(out io.Writer, message string) error {
	colored, restore := terminalColor(out)
	if restore != nil {
		defer restore()
	}
	prefix := "[提示]"
	if colored {
		prefix = paintANSI(prefix, semanticColors["orange"])
	}
	message = strings.ReplaceAll(message, "\n", "\n       ")
	_, err := io.WriteString(out, "\n"+prefix+" "+message+"\n")
	return err
}

// WriteCommandHint keeps the command on a separate line aligned with the description.
func WriteCommandHint(out io.Writer, description, command string) error {
	return WriteHint(out, description+"\n"+command)
}

// WriteErrorLine writes an error message in red when the terminal supports color.
func WriteErrorLine(out io.Writer, message string) error {
	return writeDiagnostic(out, "[错误] "+message, boldRed)
}

// WriteWarningLine writes a warning in yellow when the terminal supports color.
func WriteWarningLine(out io.Writer, message string) error {
	return writeDiagnostic(out, "[警告] "+message, boldYellow)
}

func writeDiagnostic(out io.Writer, line, color string) error {
	colored, restore := terminalColor(out)
	if restore != nil {
		defer restore()
	}
	if colored {
		line = paintANSI(line, color)
	}
	_, err := io.WriteString(out, line+"\n")
	return err
}

type TreeStyle struct {
	Dim, Bold, Command, Supported, Blocked string
}

// BeginTreeColor returns ANSI styles for command tree output when out is a color-capable terminal.
func BeginTreeColor(out io.Writer) (TreeStyle, func()) {
	colored, restore := terminalColor(out)
	if !colored {
		return TreeStyle{}, restore
	}
	return TreeStyle{
		Dim:       "\x1b[2m",
		Bold:      "\x1b[1m",
		Command:   boldCyan,
		Supported: boldGreen,
		Blocked:   boldRed,
	}, restore
}

// Paint wraps text with an ANSI color escape when color is non-empty.
func Paint(text, color string) string {
	return paintANSI(text, color)
}
