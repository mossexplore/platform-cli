package output

import (
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/mattn/go-runewidth"
)

// Rich treats East Asian ambiguous characters, including panel borders, as one cell.
var helpCells = runewidth.Condition{StrictEmojiNeutral: true}

type HelpRow struct {
	Label, Short, Value string
	Description         []string
	Required, Wrap      bool
}

type HelpGroup struct {
	Title string
	Rows  []HelpRow
}

type HelpDoc struct {
	Path, Syntax, Intro string
	Arguments, Options  []HelpRow
	Commands            []HelpGroup
	Examples, Footer    string
}

type helpStyle struct {
	dim, bold, label, toggle, marker, required, yellow, usage string
}

func WriteHelp(out io.Writer, path, syntax, intro string, arguments, options, commands []HelpRow) error {
	var groups []HelpGroup
	if len(commands) > 0 {
		groups = []HelpGroup{{Title: "Commands", Rows: commands}}
	}
	return WriteHelpDoc(out, HelpDoc{
		Path: path, Syntax: syntax, Intro: intro,
		Arguments: arguments, Options: options, Commands: groups,
	})
}

func WriteHelpDoc(out io.Writer, doc HelpDoc) error {
	style := helpStyle{}
	color, restore := terminalColor(out)
	if restore != nil {
		defer restore()
	}
	if color {
		style = helpStyle{
			dim: "\x1b[2m", bold: "\x1b[1m", label: boldCyan, toggle: boldGreen,
			marker: "\x1b[31m", required: "\x1b[2;31m", yellow: "\x1b[1;33m", usage: "\x1b[1;33m",
		}
	}
	terminal := terminalWidth(out)
	width := terminal
	if explicit, err := strconv.Atoi(os.Getenv("TERMINAL_WIDTH")); err == nil && explicit > 0 {
		width = explicit
	}
	_, err := io.WriteString(out, renderHelpDoc(doc, width, terminal, style))
	return err
}

type helpText struct {
	strings.Builder
	width int
	style helpStyle
}

func renderHelp(path, syntax, intro string, arguments, options, commands []HelpRow, width, terminal int, style helpStyle) string {
	var groups []HelpGroup
	if len(commands) > 0 {
		groups = []HelpGroup{{Title: "Commands", Rows: commands}}
	}
	return renderHelpDoc(HelpDoc{
		Path: path, Syntax: syntax, Intro: intro,
		Arguments: arguments, Options: options, Commands: groups,
	}, width, terminal, style)
}

func renderHelpDoc(doc HelpDoc, width, terminal int, style helpStyle) string {
	h := helpText{width: max(width, 24), style: style}
	h.line("")
	if doc.Intro != "" {
		for _, line := range wrapHelp(doc.Intro, h.width-2, true) {
			if line == "" {
				h.line("")
			} else {
				h.line(" " + line)
			}
		}
		h.line("")
	}
	for i, line := range wrapHelp(helpUsage(doc.Path, doc.Syntax, terminal), h.width-2, true) {
		colored := paintANSI(line, style.bold)
		if i == 0 {
			colored = paintANSI("Usage: ", style.usage) + paintANSI(strings.TrimPrefix(line, "Usage: "), style.bold)
		}
		h.line(" " + colored)
	}
	h.line("")
	h.panel("Arguments", doc.Arguments, false, 0)
	h.panel("Options", doc.Options, false, 0)
	minCommandLabel := 0
	for _, group := range doc.Commands {
		for _, row := range group.Rows {
			minCommandLabel = max(minCommandLabel, helpCells.StringWidth(row.Label)+1)
		}
	}
	for _, group := range doc.Commands {
		h.panel(group.Title, group.Rows, true, minCommandLabel)
	}
	if examples := strings.TrimSpace(doc.Examples); examples != "" {
		h.line("")
		h.line(" " + paintANSI("Examples:", style.usage))
		for _, raw := range strings.Split(examples, "\n") {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" {
				h.line("")
				continue
			}
			if strings.HasPrefix(trimmed, "#") {
				comment := strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
				for _, line := range wrapHelp(comment, max(1, h.width-6), true) {
					h.line("   " + paintANSI("# "+line, style.dim))
				}
				continue
			}
			h.line("   " + trimmed)
		}
	}
	if footer := strings.TrimSpace(doc.Footer); footer != "" {
		h.line("")
		for _, line := range wrapHelp(footer, h.width-2, true) {
			h.line(" " + paintANSI(line, style.dim))
		}
	}
	h.WriteByte('\n')
	return h.String()
}

func (h *helpText) line(line string) {
	h.WriteString(strings.TrimRight(line, " \t"))
	h.WriteByte('\n')
}

func (h *helpText) panel(title string, rows []HelpRow, commands bool, minLabelWidth int) {
	if len(rows) == 0 {
		return
	}
	inner := h.width - 4
	columns := make([][]helpCell, 0, len(rows))
	hasMarker := false
	for _, row := range rows {
		hasMarker = hasMarker || row.Required
	}
	for _, row := range rows {
		columns = append(columns, h.cells(row, title, commands, hasMarker))
	}
	widths := helpColumnWidths(columns, inner, commands, minLabelWidth)
	top := "╭─ " + title + " "
	h.WriteString(paintANSI(top+strings.Repeat("─", max(0, h.width-1-helpCells.StringWidth(top)))+"╮", h.style.dim) + "\n")
	border := paintANSI("│", h.style.dim)
	for _, row := range columns {
		wrapped := make([][]string, len(row))
		height := 1
		for i, cell := range row {
			left, right := cellPadding(i, len(row))
			width := max(1, widths[i]-left-right)
			wrapped[i] = cell.wrap(width, h.style)
			height = max(height, len(wrapped[i]))
		}
		for line := range height {
			h.WriteString(border + " ")
			for i, lines := range wrapped {
				part := ""
				if line < len(lines) {
					part = lines[line]
				}
				left, _ := cellPadding(i, len(row))
				h.WriteString(strings.Repeat(" ", left) + part)
				h.WriteString(strings.Repeat(" ", max(0, widths[i]-left-helpLineWidth(part))))
			}
			h.WriteString(" " + border + "\n")
		}
	}
	h.WriteString(paintANSI("╰"+strings.Repeat("─", h.width-2)+"╯", h.style.dim) + "\n")
}

type helpCell struct {
	text, color string
	fold        bool
	description []string
}

func (h *helpText) cells(row HelpRow, title string, commands, marker bool) []helpCell {
	label := helpCell{text: row.Label, color: h.style.label, fold: row.Wrap}
	if row.Wrap {
		label.text = strings.ReplaceAll(label.text, ",", ", ")
	}
	description := helpCell{description: row.Description, fold: true}
	if commands {
		return []helpCell{label, description}
	}
	short := helpCell{text: row.Short, color: h.style.toggle}
	if title == "Arguments" {
		label, short = helpCell{}, helpCell{text: row.Label}
	}
	columns := []helpCell{label, short, {}, {}, {text: row.Value, color: h.style.yellow, fold: true}, description}
	if marker {
		star := helpCell{color: h.style.marker}
		if row.Required {
			star.text = "*"
		}
		columns = append([]helpCell{star}, columns...)
	}
	return columns
}

func cellPadding(index, count int) (left, right int) {
	if index > 0 {
		left = 1
	}
	if index < count-1 {
		right = 1
	}
	return
}

func helpColumnWidths(rows [][]helpCell, width int, commands bool, minLabelWidth int) []int {
	count := len(rows[0])
	widths := make([]int, count)
	for _, row := range rows {
		for i, cell := range row {
			left, right := cellPadding(i, count)
			widths[i] = max(widths[i], min(width, helpCells.StringWidth(cell.text)+left+right))
		}
	}
	// Like Typer's Rich tables, the description column fills the available
	// space. When it reaches the width of its neighbors, they wrap as well.
	if commands {
		if minLabelWidth > widths[0] {
			widths[0] = min(minLabelWidth, width-2)
		}
		widths[0] = min(widths[0], width-2)
		widths[1] = width - widths[0]
		return widths
	}
	widths[count-1] = width
	total := sumHelpWidths(widths)
	for total > width {
		largest, second := 0, 0
		for _, current := range widths {
			if current > largest {
				largest, second = current, largest
			} else if current < largest {
				second = max(second, current)
			}
		}
		equal := 0
		for _, current := range widths {
			if current == largest {
				equal++
			}
		}
		excess := total - width
		for i, current := range widths {
			if current == largest {
				reduce := min(current-3, largest-second, int(math.RoundToEven(float64(excess)/float64(equal))))
				widths[i] -= reduce
				excess -= reduce
				equal--
			}
		}
		next := sumHelpWidths(widths)
		if next == total {
			break
		}
		total = next
	}
	return widths
}

func sumHelpWidths(widths []int) int {
	total := 0
	for _, width := range widths {
		total += width
	}
	return total
}

func (c helpCell) wrap(width int, style helpStyle) []string {
	if c.description == nil {
		lines := wrapHelp(c.text, width, c.fold)
		for i, line := range lines {
			lines[i] = paintANSI(line, c.color)
		}
		return lines
	}

	var lines []string
	row := ""
	rowWidth := 0
	for _, part := range c.description {
		color := ""
		switch {
		case part == "[required]":
			color = style.required
		case strings.HasPrefix(part, "[default: "):
			color = style.dim
		case strings.HasPrefix(part, "[env var: "):
			color = style.yellow
		}
		partWidth := helpCells.StringWidth(part)
		if rowWidth > 0 && rowWidth+1+partWidth <= width {
			row += " " + paintANSI(part, color)
			rowWidth += 1 + partWidth
			continue
		}
		if rowWidth > 0 {
			lines = append(lines, row)
		}
		wrapped := wrapHelp(part, width, c.fold)
		for _, line := range wrapped[:len(wrapped)-1] {
			lines = append(lines, paintANSI(line, color))
		}
		last := wrapped[len(wrapped)-1]
		row = paintANSI(last, color)
		rowWidth = helpCells.StringWidth(last)
		// Rich puts a wrapped description and its annotations in separate rows.
		if len(wrapped) > 1 {
			lines = append(lines, row)
			row, rowWidth = "", 0
		}
	}
	if rowWidth > 0 {
		lines = append(lines, row)
	}
	return lines
}

var helpEscape = regexp.MustCompile("\\x1b\\[[0-9;]*m")

func helpLineWidth(line string) int {
	return helpCells.StringWidth(helpEscape.ReplaceAllString(line, ""))
}

func helpUsage(path, syntax string, terminal int) string {
	width := max(50, min(terminal, 80)-2)
	prefix := "Usage: " + path + " "
	indent := len(prefix)
	first := prefix
	if width < indent+20 {
		indent = len("Usage: ") + 4
		first = prefix + "\n" + strings.Repeat(" ", indent)
	}
	lines := wrapHelp(syntax, width-indent, true)
	return first + strings.Join(lines, "\n"+strings.Repeat(" ", indent))
}

func isOpeningPunct(r rune) bool {
	return strings.ContainsRune("（【《“‘", r)
}

func isClosingPunct(r rune) bool {
	return strings.ContainsRune("，。、；：？！）】》”’…", r)
}

func isASCIITokenRune(r rune) bool {
	return r > ' ' && r < 0x7f
}

// tokenizeHelp splits a single line into CJK-aware wrapping tokens.
// Leading indentation spaces on a line are preserved as an initial token when present,
// ASCII words/flags/paths stay together, and CJK characters break naturally while
// keeping opening/closing punctuation attached to adjacent characters.
func tokenizeHelp(paragraph string) []string {
	runes := []rune(paragraph)
	var raw []string
	for i := 0; i < len(runes); {
		r := runes[i]
		if r == ' ' || r == '\t' {
			start := i
			for i < len(runes) && (runes[i] == ' ' || runes[i] == '\t') {
				i++
			}
			raw = append(raw, string(runes[start:i]))
			continue
		}
		if isASCIITokenRune(r) {
			start := i
			for i < len(runes) && isASCIITokenRune(runes[i]) {
				i++
			}
			raw = append(raw, string(runes[start:i]))
			continue
		}
		raw = append(raw, string(r))
		i++
	}
	if len(raw) == 0 {
		return nil
	}
	// Attach opening punctuation to the next non-space token, and closing punctuation to the previous non-space token.
	tokens := make([]string, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		tok := raw[i]
		rs := []rune(tok)
		if len(rs) == 1 && isOpeningPunct(rs[0]) && i+1 < len(raw) && strings.TrimSpace(raw[i+1]) != "" {
			raw[i+1] = tok + raw[i+1]
			continue
		}
		if len(rs) == 1 && isClosingPunct(rs[0]) && len(tokens) > 0 && strings.TrimSpace(tokens[len(tokens)-1]) != "" {
			tokens[len(tokens)-1] += tok
			continue
		}
		tokens = append(tokens, tok)
	}
	return tokens
}

func wrapHelp(text string, width int, fold bool) []string {
	var lines []string
	for _, paragraph := range strings.Split(text, "\n") {
		if paragraph == "" {
			lines = append(lines, "")
			continue
		}
		// Preserve intentional leading spaces (e.g. Usage continuation indent).
		lead := ""
		trimmed := strings.TrimLeft(paragraph, " \t")
		if len(trimmed) < len(paragraph) {
			lead = paragraph[:len(paragraph)-len(trimmed)]
		}
		current := lead
		used := helpCells.StringWidth(lead)
		pendingSpace := ""
		for _, tok := range tokenizeHelp(trimmed) {
			if strings.TrimSpace(tok) == "" {
				if strings.TrimSpace(current) != "" {
					pendingSpace = " "
				}
				continue
			}
			spaceWidth := 0
			if pendingSpace != "" {
				spaceWidth = 1
			}
			tokWidth := helpCells.StringWidth(tok)
			if strings.TrimSpace(current) != "" && used+spaceWidth+tokWidth > width {
				lines = append(lines, helpFit(current, width, fold))
				current, used, pendingSpace = "", 0, ""
				spaceWidth = 0
			}
			if tokWidth > width && fold {
				pieces := strings.Split(helpCells.Wrap(tok, max(2, width)), "\n")
				for _, piece := range pieces[:len(pieces)-1] {
					lines = append(lines, strings.TrimRight(piece, " \t"))
				}
				tok = pieces[len(pieces)-1]
				tokWidth = helpCells.StringWidth(tok)
			}
			if pendingSpace != "" {
				current += pendingSpace
				used += spaceWidth
				pendingSpace = ""
			}
			current += tok
			used += tokWidth
		}
		lines = append(lines, helpFit(current, width, fold))
	}
	return lines
}

func helpFit(text string, width int, fold bool) string {
	text = strings.TrimRight(text, " \t")
	if helpCells.StringWidth(text) <= width {
		return text
	}
	if fold {
		return helpCells.Truncate(text, width, "")
	}
	head := helpCells.Truncate(text, width-1, "")
	return head + strings.Repeat(" ", max(0, width-1-helpCells.StringWidth(head))) + "…"
}
