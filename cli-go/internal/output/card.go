package output

import (
	"io"
	"strings"
)

// TerminalWidth uses the same width as Table, including the COLUMNS override.
func TerminalWidth(out io.Writer) int { return terminalWidth(out) }

// WrapCell folds long values before measuring a column that must keep its
// progress bar on a separate line.
func WrapCell(value string, width int) string {
	return progressCells.Wrap(cleanCell(value), max(2, width))
}

type CardLine struct {
	Text, Progress, Color string
}

// Card renders one record. Empty lines separate groups, and colors are applied
// after wrapping so escape sequences never count towards the line width.
func Card(out io.Writer, width int, lines []CardLine) error {
	enabled, restore := terminalColor(out)
	if restore != nil {
		defer restore()
	}
	t := textTable{measure: progressCells, widths: []int{max(2, width-4)}, wrap: progressCells.Wrap}
	t.border("┌", "", "┐", "─")
	for _, line := range lines {
		if line.Text == "" {
			t.border("├", "", "┤", "─")
			continue
		}
		text := cleanCell(line.Text)
		color := ""
		if enabled {
			color = semanticColors[line.Color]
		}
		if line.Progress == "" {
			t.row([]string{text}, "│", color, nil)
			continue
		}
		// Align bars on the right when possible, otherwise give them their own line.
		progress := cleanCell(line.Progress)
		gap := t.widths[0] - progressCells.StringWidth(text) - progressCells.StringWidth(progress)
		if gap >= 2 && !strings.ContainsAny(text+progress, "\n") {
			t.text.WriteString("│ " + text + strings.Repeat(" ", gap) + paintANSI(progress, color) + " │\n")
		} else {
			t.row([]string{text}, "│", "", nil)
			t.row([]string{progress}, "│", color, nil)
		}
	}
	t.border("└", "", "┘", "─")
	_, err := io.WriteString(out, t.text.String())
	return err
}
