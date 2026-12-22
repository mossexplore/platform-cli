package output

import (
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/mattn/go-runewidth"
	"golang.org/x/term"
)

var cells = runewidth.NewCondition()

// Progress bars and box borders occupy one cell per glyph in the target
// terminals. A CJK locale can otherwise count █ and ▊ twice but ░ only once.
var progressCells = &runewidth.Condition{StrictEmojiNeutral: true}

// Table renders a text table, keeping each line in the specified columns intact.
func Table(out io.Writer, headers []string, rows [][]string, unwrappedColumns ...int) error {
	style := tableStyle{unwrappedColumns: unwrappedColumns}
	_, err := io.WriteString(out, tableText(headers, rows, terminalWidth(out), style))
	return err
}

// ColoredTable applies semantic colors after laying out the cell text.
func ColoredTable(out io.Writer, headers []string, rows [][]string, cellColor func(row, column int) string, unwrappedColumns ...int) error {
	return coloredTable(out, headers, rows, cellColor, tableStyle{unwrappedColumns: unwrappedColumns})
}

// LineColoredTable applies a semantic color to individual lines of a multiline cell.
func LineColoredTable(out io.Writer, headers []string, rows [][]string, color func(row, column, line int) string, unwrapped ...int) error {
	return lineColoredTable(out, headers, rows, color, false, unwrapped)
}

// LineColoredIDTable keeps the first ID at 36 cells even when its title omits "ID".
func LineColoredIDTable(out io.Writer, headers []string, rows [][]string, color func(row, column, line int) string, unwrapped ...int) error {
	return lineColoredTable(out, headers, rows, color, true, unwrapped)
}

func lineColoredTable(out io.Writer, headers []string, rows [][]string, color func(row, column, line int) string, firstID bool, unwrapped []int) error {
	enabled, restore := terminalColor(out)
	if restore != nil {
		defer restore()
	}
	style := tableStyle{unwrappedColumns: unwrapped, measure: progressCells, firstID: firstID}
	if enabled {
		style.lineColor = color
	}
	_, err := io.WriteString(out, tableText(headers, rows, terminalWidth(out), style))
	return err
}

// ColoredTableWithFlexibleID keeps the first ID column at least 36 cells wide
// and expands it to fit the longest ID on this page.
func ColoredTableWithFlexibleID(out io.Writer, headers []string, rows [][]string, cellColor func(row, column int) string) error {
	return coloredTable(out, headers, rows, cellColor, tableStyle{flexibleID: true})
}

func coloredTable(out io.Writer, headers []string, rows [][]string, cellColor func(row, column int) string, style tableStyle) error {
	color, restore := terminalColor(out)
	if restore != nil {
		defer restore()
	}
	if color {
		style.cellColor = cellColor
	}
	_, err := io.WriteString(out, tableText(headers, rows, terminalWidth(out), style))
	return err
}

var semanticColors = map[string]string{
	"green":  boldGreen,
	"orange": orangeColor(),
	"red":    boldRed,
	"yellow": "\x1b[1;33m",
	"blue":   "\x1b[1;34m",
	"gray":   "\x1b[90m",
}

// HighlightedTable colors the header and the selected row on a color-capable terminal.
func HighlightedTable(out io.Writer, headers []string, rows [][]string, selected int) error {
	color, restore := terminalColor(out)
	if restore != nil {
		defer restore()
	}
	style := tableStyle{selected: selected}
	if color {
		style.header, style.highlight = boldCyan, boldGreen
	}
	_, err := io.WriteString(out, tableText(headers, rows, terminalWidth(out), style))
	return err
}

type tableStyle struct {
	measure             *runewidth.Condition
	header, highlight   string
	selected            int
	firstID, flexibleID bool
	unwrappedColumns    []int
	cellColor           func(row, column int) string
	lineColor           func(row, column, line int) string
}

func terminalWidth(out io.Writer) int {
	limit := 80
	if file, ok := out.(*os.File); ok {
		if width, _, err := term.GetSize(int(file.Fd())); err == nil && width > 0 {
			limit = width
		}
	}
	if columns, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && columns > 0 {
		limit = columns
	}
	return limit
}

func (s tableStyle) cellWidths() *runewidth.Condition {
	if s.measure != nil {
		return s.measure
	}
	return cells
}

func tableText(headers []string, rows [][]string, limit int, style tableStyle) string {
	if len(headers) == 0 {
		return "\n"
	}
	measure := style.cellWidths()
	table := textTable{widths: tableWidths(headers, rows, limit, style), keepFirst: style.firstID || idColumn(headers[0]), wrap: measure.Wrap, measure: measure}
	table.border("┏", "┳", "┓", "━")
	table.row(headers, "┃", style.header, nil)
	table.border("┡", "╇", "┩", "━")
	for index, row := range rows {
		color := ""
		if index == style.selected {
			color = style.highlight
		}
		var cellColor func(int, int) string
		if style.cellColor != nil {
			cellColor = func(column, line int) string { return semanticColors[style.cellColor(index, column)] }
		}
		if style.lineColor != nil {
			cellColor = func(column, line int) string { return semanticColors[style.lineColor(index, column, line)] }
		}
		table.row(row, "│", color, cellColor)
	}
	table.border("└", "┴", "┘", "─")
	return table.text.String()
}

type textTable struct {
	measure   *runewidth.Condition
	text      strings.Builder
	widths    []int
	keepFirst bool
	wrap      func(string, int) string
}

func (t *textTable) border(start, join, end, line string) {
	t.text.WriteString(start)
	for i, width := range t.widths {
		if i > 0 {
			t.text.WriteString(join)
		}
		t.text.WriteString(strings.Repeat(line, width+2))
	}
	t.text.WriteString(end + "\n")
}

func (t *textTable) row(row []string, bar, color string, cellColor func(int, int) string) {
	columns := make([][]string, len(t.widths))
	height := 1
	for i, value := range row {
		lines := cleanCell(value)
		if i != 0 || !t.keepFirst {
			lines = t.wrap(lines, t.widths[i])
		}
		columns[i] = strings.Split(lines, "\n")
		height = max(height, len(columns[i]))
	}
	for line := 0; line < height; line++ {
		t.text.WriteString(bar)
		for i, column := range columns {
			value := ""
			if line < len(column) {
				value = column[line]
			}
			padding := strings.Repeat(" ", max(0, t.widths[i]-t.measure.StringWidth(value)))
			paint := color
			if cellColor != nil && value != "" {
				paint = cellColor(i, line)
			}
			t.text.WriteString(paintANSI(" "+value+padding+" ", paint))
			t.text.WriteString(bar)
		}
		t.text.WriteByte('\n')
	}
}

func tableWidths(headers []string, rows [][]string, limit int, style tableStyle) []int {
	measure := style.cellWidths()
	widths := make([]int, len(headers))
	minimums := make([]int, len(headers))
	for i, header := range headers {
		minimums[i] = max(2, measure.StringWidth(cleanCell(header)))
		widths[i] = minimums[i]
	}
	for _, row := range rows {
		for i, value := range row {
			for _, line := range strings.Split(cleanCell(value), "\n") {
				widths[i] = max(widths[i], measure.StringWidth(line))
			}
		}
	}
	if style.firstID || idColumn(headers[0]) {
		if style.flexibleID {
			widths[0] = max(36, widths[0])
		} else {
			widths[0] = 36
		}
		minimums[0] = widths[0]
	}
	for _, index := range style.unwrappedColumns {
		minimums[index] = widths[index]
	}
	remaining := 1 + 3*len(widths) - limit
	for _, width := range widths {
		remaining += width
	}
	for remaining > 0 {
		largest, space := 0, 0
		for i, width := range widths {
			if width-minimums[i] > space {
				largest, space = i, width-minimums[i]
			}
		}
		if space == 0 {
			break
		}
		reduce := min(space, max(1, remaining/len(widths)))
		widths[largest] -= reduce
		remaining -= reduce
	}
	return widths
}

func idColumn(header string) bool {
	if strings.HasSuffix(header, "）") {
		header, _, _ = strings.Cut(header, "（")
	}
	return strings.HasSuffix(strings.ToLower(strings.ReplaceAll(header, " ", "")), "id")
}

func cleanCell(value string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsControl(char) && char != '\n' {
			return ' '
		}
		return char
	}, value)
}
