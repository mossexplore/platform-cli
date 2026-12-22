package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
)

func TestTableHighlightColorsWrappedCellsAndLeavesBordersPlain(t *testing.T) {
	headers := []string{"环境", "地址"}
	rows := [][]string{
		{"其他", "test"},
		{"当前", "https://preview.example.test/path"},
	}
	style := tableStyle{header: boldCyan, highlight: boldGreen, selected: 1}
	colored := tableText(headers, rows, 24, style)
	lines := strings.Split(colored, "\n")
	if len(lines) < 7 {
		t.Fatalf("expected the active row to wrap:\n%s", colored)
	}
	if !strings.HasPrefix(lines[1], "┃"+boldCyan) || strings.Count(lines[1], boldCyan) != len(headers) {
		t.Fatalf("header cells should be cyan with plain dividers:\n%s", colored)
	}
	if strings.Contains(lines[3], "\x1b[") || !strings.Contains(lines[3], "其他") {
		t.Fatalf("the other environment should have plain cells: %q", lines[3])
	}
	for _, line := range lines[4 : len(lines)-2] {
		if !strings.HasPrefix(line, "│"+boldGreen) || strings.Count(line, boldGreen) != len(headers) {
			t.Fatalf("each line of the active environment should be green: %q", line)
		}
	}
	stripColor := strings.NewReplacer(boldCyan, "", boldGreen, "", "\x1b[0m", "")
	if stripColor.Replace(colored) != tableText(headers, rows, 24, tableStyle{}) {
		t.Fatalf("color changed the text or wrapping:\n%s", colored)
	}

	t.Setenv("COLUMNS", "24")
	var redirected bytes.Buffer
	if err := HighlightedTable(&redirected, headers, rows, 1); err != nil {
		t.Fatal(err)
	}
	if redirected.String() != tableText(headers, rows, 24, tableStyle{}) {
		t.Fatalf("redirected table should be plain text:\n%s", &redirected)
	}
}

func TestTableColorsOnlyStatusWithoutChangingCellLayout(t *testing.T) {
	const id = "12345678-1234-1234-1234-123456789abc"
	headers := []string{"作业 ID", "状态", "描述"}
	rows := [][]string{{id, "执行完成", "长描述会换行，但第一列 ID 保持完整"}}
	colorStatus := func(row, column int) string {
		if column == 1 {
			return "green"
		}
		return ""
	}
	plain := tableText(headers, rows, 60, tableStyle{})
	colored := tableText(headers, rows, 60, tableStyle{cellColor: colorStatus})
	stripColor := strings.NewReplacer(boldGreen, "", "\x1b[0m", "")
	if !strings.Contains(colored, boldGreen) || strings.Contains(colored, boldGreen+" "+id) ||
		!strings.Contains(colored, id) || stripColor.Replace(colored) != plain {
		t.Fatalf("status color affected table layout:\n%s", colored)
	}
	t.Setenv("COLUMNS", "60")
	t.Setenv("NO_COLOR", "1")
	var redirected bytes.Buffer
	if err := ColoredTable(&redirected, headers, rows, colorStatus); err != nil {
		t.Fatal(err)
	}
	if redirected.String() != plain {
		t.Fatalf("NO_COLOR output differs from plain text:\n%s", redirected.String())
	}
}

func TestTableRendersGrayStatus(t *testing.T) {
	colored := tableText([]string{"状态"}, [][]string{{"初始状态"}}, 80,
		tableStyle{cellColor: func(_, _ int) string { return "gray" }})
	if !strings.Contains(colored, "\x1b[90m 初始状态 \x1b[0m") {
		t.Fatalf("initial status lacks gray color: %q", colored)
	}
}

func TestAnnotatedIDColumn(t *testing.T) {
	const id = "12345678-1234-1234-1234-123456789abc"
	for _, title := range []string{"持续训练ID（experimentId）", "Trial ID（experimentId）"} {
		headers := []string{title, "名称"}
		rows := [][]string{{id, strings.Repeat("长名称", 20)}}
		if tableWidths(headers, rows, 48, tableStyle{})[0] != 36 ||
			!strings.Contains(tableText(headers, rows, 48, tableStyle{}), "│ "+id+" │") {
			t.Fatalf("first column must keep the full ID for %q", title)
		}
	}
}

func TestTableFlexibleIDWidth(t *testing.T) {
	headers := []string{"JobId", "状态"}
	for _, length := range []int{12, 36, 46, 51} {
		rows := [][]string{{"short", "等待中"}, {strings.Repeat("a", length), "执行中"}}
		if got := tableWidths(headers, rows, 40, tableStyle{flexibleID: true})[0]; got != max(36, length) {
			t.Errorf("length %d: got width %d", length, got)
		}
		for _, style := range []tableStyle{{}, {unwrappedColumns: []int{0}}} {
			if got := tableWidths(headers, rows, 40, style)[0]; got != 36 {
				t.Errorf("fixed ID width changed to %d", got)
			}
		}
	}
}

func TestLineColoredTable(t *testing.T) {
	headers := []string{"CPU占比"}
	rows := [][]string{{"95/100\n█████████▌ 95.00%"}}
	color := func(row, col, line int) string {
		if line == 1 {
			return "red"
		}
		return ""
	}
	text := tableText(headers, rows, 80, tableStyle{lineColor: color})
	if strings.Count(text, boldRed) != 1 || !strings.Contains(text, boldRed+" █████████▌") {
		t.Fatal(text)
	}
	var buf bytes.Buffer
	if err := LineColoredTable(&buf, headers, rows, color, 0); err != nil || strings.Contains(buf.String(), "\x1b") {
		t.Fatal(err, buf.String())
	}
}

func TestProgressLayoutUnderCJKLocale(t *testing.T) {
	original := cells
	defer func() { cells = original }()
	cells = &runewidth.Condition{EastAsianWidth: true, StrictEmojiNeutral: true}
	terminal := runewidth.Condition{StrictEmojiNeutral: true}
	t.Setenv("COLUMNS", "340")
	headers := []string{"集群名称", "环境", "集群类型", "CPU占比", "GPU占比", "NPU占比", "内存占比", "区域"}
	rows := [][]string{{"demo", "默认环境（北京）", "CCE-Turbo", "15119.69/15574.65\n█████████▊ 97.08%", "0.0/0.0\n░░░░░░░░░░ 0.00%", "0.0/0.0\n░░░░░░░░░░ 0.00%", "49957.16/58553.57\n████████▌░ 85.32%", "北京二"}}
	var buf bytes.Buffer
	if err := LineColoredTable(&buf, headers, rows, nil, 3, 4, 5, 6); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(buf.String(), "\n")
	values, bars := strings.Split(lines[3], "│"), strings.Split(lines[4], "│")
	if len(values) != len(headers)+2 || len(bars) != len(values) {
		t.Fatal(buf.String())
	}
	for i, part := range values {
		if terminal.StringWidth(part) != terminal.StringWidth(bars[i]) {
			t.Fatalf("misaligned column %d:\n%s", i, buf.String())
		}
	}
	bar := "█████████▊ 97.08%"
	if WrapCell(bar, 17) != bar {
		t.Fatal("progress split across lines")
	}
	buf.Reset()
	if err := Card(&buf, 80, []CardLine{{Text: "CPU占比：15119.69/15574.65", Progress: bar}}); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
		if terminal.StringWidth(line) != 80 {
			t.Fatal(line)
		}
	}
}
