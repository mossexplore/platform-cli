package command

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestApprovalCardLayout(t *testing.T) {
	q := platform.Challenge{Command: "ml component-pkg list", Environment: "product", Tenant: "推荐平台", Plan: platform.Plan{Title: "允许查询组件包列表吗？"}}
	parts := displayCommandParts([]string{"component-pkg", "list", "--name", "recommendation-ranking", "--type", "java", "--page-size", "50"})
	card := approvalCard{columns: 96, color: true, inlineInput: true}
	text := card.render(q, parts, "warning")
	for _, s := range []string{card.paint(cardStatus, "● 等待确认"), card.paint("1", q.Title), card.paint(approvalTone("warning"), " product环境 "), card.paint(cardInfo, " 推荐平台租户 "), card.paint(cardPath, "ml"), card.paint(cardSuccess, " yes "), card.paint(cardArrow, "❯")} {
		if !strings.Contains(text, s) {
			t.Errorf("missing %q in %q", s, text)
		}
	}
	if !strings.HasSuffix(text, "\r\x1b[1A\x1b[5C") {
		t.Fatal("cursor must be in the input row")
	}
	sgr := regexp.MustCompile("\x1b\\[[0-9;]*m")
	plain := sgr.ReplaceAllString(strings.Split(text, "\r")[0], "")
	t.Log("\n" + plain)
	rows := strings.Split(plain, "\n")
	if len(rows) < 5 || !strings.HasPrefix(rows[1], "│  "+q.Title) || strings.Trim(rows[2], " │") != "" {
		t.Fatalf("expected the title directly below the border and a blank row after it:\n%s", plain)
	}
	if !strings.Contains(rows[3], "将执行CLI命令： "+strings.Join(parts[:len(parts)-2], " ")) || strings.Trim(rows[4], " │") != "--page-size 50" {
		t.Fatalf("expected the overflowing option and value on the next line:\n%s", plain)
	}
	short := (approvalCard{columns: 79}).render(q, parts[:3], "")
	if !strings.Contains(short, "将执行CLI命令： ml component-pkg list") {
		t.Fatal(short)
	}
	if strings.Contains(plain, "影响范围") || strings.Contains(plain, "60 秒") {
		t.Fatal(plain)
	}
	q.Title = strings.Repeat("允许查询全部租户的组件包列表吗？", 4)
	q.Tenant = strings.Repeat("测试租户", 10)
	q.Target = "训练任务"
	q.Impact = "取消运行"
	q.Items = []string{"12345678-1234-1234-1234-123456789012"}
	parts = append(parts, strings.Repeat("测a", 128), "--yes")
	for _, cols := range []int{18, 23, 39, 59, 79, 96} {
		for _, color := range []bool{false, true} {
			raw := (approvalCard{columns: cols, color: color}).render(q, parts, "")
			rows := strings.Split(sgr.ReplaceAllString(raw, ""), "\n")
			var joined strings.Builder
			for _, row := range rows[:len(rows)-1] {
				if w := cardCells.StringWidth(row); w != cols {
					t.Fatalf("want %d, got %d in %q", cols, w, row)
				}
				joined.WriteString(strings.Trim(row, " │"))
			}
			for _, want := range []string{q.Title, q.Tenant, q.Items[0], parts[len(parts)-2], "--yes", "操作对象：训练任务", "影响范围：取消运行"} {
				if !strings.Contains(joined.String(), want) {
					t.Fatalf("lost %q in %s", want, raw)
				}
			}
			if !color && (strings.Contains(raw, "\x1b") || !strings.Contains(joined.String(), "[product环境]") || !strings.HasSuffix(raw, "❯ ")) {
				t.Fatal(raw)
			}
		}
	}
}

func TestLongCommandStartsImmediatelyAfterLabel(t *testing.T) {
	q := platform.Challenge{Command: "ml model-build ct exec list", Plan: platform.Plan{Title: "允许查询持续训练执行记录吗？"}}
	parts := displayCommandParts([]string{"model-build", "ct", "exec", "list", "--name", strings.Repeat("训练", 100), "--agent"})
	sgr := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for cols := 5; cols <= 96; cols++ {
		for _, color := range []bool{false, true} {
			text := sgr.ReplaceAllString((approvalCard{columns: cols, color: color}).render(q, parts, ""), "")
			want := "： ml"
			if cols >= 24 {
				want = "将执行CLI命令： ml"
			}
			if cols >= 49 {
				want += " model-build ct exec list"
			}
			if !strings.Contains(text, want) || strings.Count(text, "训") != 101 {
				t.Fatalf("width %d: long command must start inline and remain complete:\n%s", cols, text)
			}
		}
	}
}

func TestApprovalCardUntrustedText(t *testing.T) {
	q := platform.Challenge{Tenant: "测试\x1b[2J", Environment: "test\r", Plan: platform.Plan{Title: "确认\n", Items: []string{"\u202e"}}}
	parts := displayCommandParts([]string{"jupyter", "exec", "--token", "secret1", "--command=secret2", "--name", "foo bar"})
	if !strings.Contains(strings.Join(parts, " "), "foo bar") {
		t.Fatal(parts)
	}
	for _, cols := range []int{1, 16, 80} {
		text := (approvalCard{columns: cols}).render(q, parts, "\x1b[2J")
		for _, s := range []string{"\x1b", "\r", "\u202e", "secret1", "secret2"} {
			if strings.Contains(text, s) {
				t.Fatalf("unsafe output %q", text)
			}
		}
	}
	if approvalTone("custom") != approvalTone("neutral") || approvalTone("danger") == approvalTone("") {
		t.Fatal("invalid environment color fallback")
	}
}
