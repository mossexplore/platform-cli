package command

import (
	"strings"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/mattn/go-runewidth"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

// SGR styles are fixed here. Configuration selects a tone, never an escape sequence.
const (
	cardEdge    = "38;2;100;115;135"
	cardMuted   = "38;2;173;185;201"
	cardStatus  = "1;38;2;255;204;112"
	cardPath    = "1;38;2;147;213;255"
	cardArrow   = "1;38;2;142;226;193"
	cardInfo    = "1;38;2;143;202;255;48;2;24;52;81"
	cardSuccess = "1;38;2;146;237;198;48;2;29;64;54"
)

func approvalTone(tone string) string {
	switch tone {
	case "warning":
		return "1;38;2;255;210;128;48;2;72;51;28"
	case "danger":
		return "1;38;2;255;161;161;48;2;76;32;40"
	case "success":
		return cardSuccess
	case "info":
		return cardInfo
	default:
		return "1;38;2;219;224;232;48;2;55;63;75"
	}
}

type approvalCard struct {
	columns            int
	color, inlineInput bool
}

func (c approvalCard) paint(style, text string) string {
	if !c.color || style == "" || text == "" {
		return text
	}
	return "\x1b[" + style + "m" + text + "\x1b[0m"
}

// Measure unstyled grapheme clusters. In particular, a CJK character takes
// two columns, whereas the box characters and status dot take one.
var cardCells = runewidth.Condition{EastAsianWidth: false}

func (c approvalCard) render(q platform.Challenge, parts []string, tone string) string {
	var b, line strings.Builder
	edge := func(s string) string { return c.paint(cardEdge, s) }
	framed := c.columns >= 18
	width := max(2, c.columns)
	if framed {
		width -= 6
		b.WriteString(edge("╭─ ") + c.paint(cardStatus, "● 等待确认") + edge(" "+strings.Repeat("─", c.columns-15)+"╮") + "\n")
	}
	used := 0
	flush := func() {
		if framed {
			b.WriteString(edge("│  "))
		}
		b.WriteString(line.String())
		if framed {
			b.WriteString(strings.Repeat(" ", width-used) + edge("  │"))
		}
		b.WriteByte('\n')
		line.Reset()
		used = 0
	}
	// Prefer a break before a complete tag or argument. Split an oversized
	// token only when it cannot fit on an empty line.
	add := func(value, style string, space bool) {
		value = safeText(value)
		gap := 0
		if space && used > 0 {
			gap = 1
		}
		if used > 0 && used+gap+cardCells.StringWidth(value) > width {
			flush()
		}
		if space && used > 0 {
			line.WriteByte(' ')
			used++
		}
		start := 0
		g := graphemes.FromString(value)
		for g.Next() {
			n := cardCells.StringWidth(g.Value())
			if used+n > width {
				line.WriteString(c.paint(style, value[start:g.Start()]))
				flush()
				start = g.Start()
			}
			used += n
		}
		line.WriteString(c.paint(style, value[start:]))
	}
	row := func(s, style string) { add(s, style, false); flush() }
	if framed {
		flush()
	} else {
		row("等待确认", cardStatus)
	}
	tag := func(s, style string) {
		if c.color {
			add(" "+s+" ", style, true)
		} else {
			add("["+s+"]", "", true)
		}
	}
	add(q.Title, "1", false)
	tag(q.Environment+"环境", approvalTone(tone))
	tag(q.Tenant+"租户", cardInfo)
	flush()
	flush()
	// Reserve room for the executable even when the rest of the command
	// spans many rows. On narrow screens wrap the label before its suffix.
	const label = "将执行CLI命令："
	const suffix = "CLI命令："
	if width >= cardCells.StringWidth(label+" ml") {
		add(label, cardMuted, false)
	} else if width >= cardCells.StringWidth(suffix+" ml") {
		row("将执行", cardMuted)
		add(suffix, cardMuted, false)
	} else {
		row("将执行CLI命令", cardMuted)
		add("：", cardMuted, false)
	}
	path := strings.Fields(q.Command)
	for i, part := range parts {
		style := ""
		if i < len(path) && part == path[i] {
			style = cardPath
		}
		add(part, style, true)
	}
	flush()
	if q.Target != "" {
		row("操作对象："+q.Target, "")
	}
	if q.Impact != "" {
		row("影响范围："+q.Impact, "")
	}
	for _, item := range q.Items {
		row("  "+item, "")
	}
	row(strings.Repeat("─", width), cardEdge)
	add("输入", "", false)
	add(" yes ", cardSuccess, false)
	add("并按回车确认执行", "", false)
	add("，其他输入将取消。", cardMuted, false)
	flush()
	arrow := c.paint(cardArrow, "❯") + " "
	if framed {
		if c.inlineInput {
			row("❯", cardArrow)
		}
		b.WriteString(edge("╰" + strings.Repeat("─", c.columns-2) + "╯"))
		if c.inlineInput {
			// Position the console's native line editor after the arrow.
			b.WriteString("\r\x1b[1A\x1b[5C")
			return b.String()
		}
		b.WriteByte('\n')
	}
	b.WriteString(arrow)
	return b.String()
}
