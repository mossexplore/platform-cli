package output

import (
	"strings"
	"testing"
)

func TestHelpPanelsAndRequiredMarker(t *testing.T) {
	arguments := []HelpRow{{Label: "service_id", Value: "TEXT", Required: true, Description: []string{"服务 ID", "[required]"}}}
	options := []HelpRow{
		{Label: "--pod-ip", Value: "TEXT", Required: true, Description: []string{"Pod IP", "[required]"}},
		{Label: "--help", Description: []string{"Show this message and exit."}},
	}
	const redMarker = "\x1b[31m*\x1b[0m"
	for _, width := range []int{24, 34, 48, 80, 120} {
		text := renderHelp("ml service host mock", "[OPTIONS] SERVICE_ID", "使用样例报文测试指定主机", arguments, options, nil, width, width, helpStyle{marker: "\x1b[31m"})
		if !strings.Contains(text, "\n╭─ Arguments ") || !strings.Contains(text, "\n╭─ Options ") ||
			strings.Count(text, "╰") != 2 || strings.Count(text, redMarker) != 2 ||
			strings.Contains(text, "╭─ Commands ") {
			t.Fatalf("unexpected %d-column help:\n%s", width, text)
		}
		if strings.Index(text, "使用样例") > strings.Index(text, "Usage: ") {
			t.Fatalf("expected intro before Usage in %d-column help:\n%s", width, text)
		}
		lines := strings.Split(strings.TrimSuffix(text, "\n\n"), "\n")
		for _, line := range lines {
			isPanel := strings.HasPrefix(line, "╭") || strings.HasPrefix(line, "│") || strings.HasPrefix(line, "╰")
			if isPanel {
				if helpLineWidth(line) != width {
					t.Fatalf("misaligned %d-column panel line: %q", width, line)
				}
			} else {
				if strings.HasSuffix(line, " ") {
					t.Fatalf("trailing spaces in non-panel line: %q", line)
				}
				if helpLineWidth(line) > width {
					t.Fatalf("overflowing %d-column line (%d): %q", width, helpLineWidth(line), line)
				}
			}
		}
	}
}

func TestWrapHelpCJKAndNoTruncation(t *testing.T) {
	intro := "按持续训练 ID 或完整名称查询最近一次执行及模型输出，默认生成 HTML 链路报告。使用 --mermaid 输出 Markdown 流程图。"
	lines := wrapHelp(intro, 40, true)
	if len(lines) < 2 {
		t.Fatalf("expected wrapped lines, got %q", lines)
	}
	for _, line := range lines {
		if strings.Contains(line, "…") {
			t.Fatalf("unexpected truncation in wrapped line: %q", line)
		}
		if helpCells.StringWidth(line) > 40 {
			t.Fatalf("line exceeds width 40 (%d): %q", helpCells.StringWidth(line), line)
		}
		runes := []rune(line)
		if len(runes) > 0 && isClosingPunct(runes[0]) {
			t.Fatalf("closing punctuation at line start: %q", line)
		}
	}
	joined := strings.Join(lines, "")
	for _, want := range []string{"HTML", "--mermaid", "Markdown", "链路报告。"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("token %q was broken or lost across lines: %q", want, lines)
		}
	}

	options := []HelpRow{
		{Label: "--name", Value: "TEXT", Description: []string{"持续训练完整名称（当前租户内），与位置参数 EXPERIMENT_ID 二选一"}},
	}
	rendered := renderHelp("ml model-build continuous job latest", "[OPTIONS]", "", nil, options, nil, 80, 80, helpStyle{})
	if strings.Contains(rendered, "…") {
		t.Fatalf("description cell was truncated:\n%s", rendered)
	}
}
