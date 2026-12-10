package workflowreport

import (
	"fmt"
	"io"
	"strings"
	"unicode"
)

// RenderMermaid writes the workflow as a fenced Mermaid diagram for Markdown clients.
func RenderMermaid(out io.Writer, diagram Diagram) error {
	var text strings.Builder
	if len(diagram.Nodes) == 0 && len(diagram.Outputs) == 0 {
		text.WriteString("暂无执行链路\n")
	} else {
		writeMermaidGraph(&text, diagram)
	}
	if diagram.SkippedNodes != 0 || diagram.unresolvedLinks != 0 {
		fmt.Fprintf(&text, "\n> 有 %d 个节点的归属、%d 条连线的端点无法确认。\n", diagram.SkippedNodes, diagram.unresolvedLinks)
	}
	if diagram.UnlinkedOutputs != 0 {
		fmt.Fprintf(&text, "\n> 有 %d 条模型输出的归属未确认。\n", diagram.UnlinkedOutputs)
	}
	_, err := io.WriteString(out, text.String())
	return err
}

func writeMermaidGraph(text *strings.Builder, diagram Diagram) {
	text.WriteString("```mermaid\nflowchart LR\n")
	ids := make(map[string]string, len(diagram.Nodes))
	stageNodes := make(map[string][]nodeView, len(diagram.Stages))
	for i, node := range diagram.Nodes {
		ids[node.ID] = fmt.Sprintf("task_%d", i+1)
		stageNodes[node.Stage] = append(stageNodes[node.Stage], node)
	}
	for i, stage := range diagram.Stages {
		fmt.Fprintf(text, "  subgraph stage_%d [\"%s\"]\n", i+1, mermaidText(stage.Title))
		for _, node := range stageNodes[stage.Title] {
			fmt.Fprintf(text, "    %s[\"%s\"]\n", ids[node.ID], mermaidNodeLabel(node))
		}
		text.WriteString("  end\n")
	}
	for _, output := range diagram.Outputs {
		lines := make([]string, 0, len(output.Rows)+1)
		for _, row := range output.Rows {
			lines = append(lines, mermaidText(row.Label+"："+row.Value))
		}
		if output.SourceID == "" {
			lines = append(lines, "归属未确认")
		}
		fmt.Fprintf(text, "  result_%d[\"%s\"]\n", output.Index, strings.Join(lines, "<br/>"))
	}
	for _, link := range diagram.links {
		from, to := ids[link.Source], ids[link.Target]
		switch {
		case link.Kind == "warm" && link.Label != "":
			fmt.Fprintf(text, "  %s -. \"%s\" .-> %s\n", from, mermaidText(link.Label), to)
		case link.Kind == "warm":
			fmt.Fprintf(text, "  %s -.-> %s\n", from, to)
		case link.Label != "":
			fmt.Fprintf(text, "  %s -->|\"%s\"| %s\n", from, mermaidText(link.Label), to)
		default:
			fmt.Fprintf(text, "  %s --> %s\n", from, to)
		}
	}
	for _, output := range diagram.Outputs {
		if source, ok := ids[output.SourceID]; ok {
			fmt.Fprintf(text, "  %s -.-> result_%d\n", source, output.Index)
		}
	}
	text.WriteString("```\n")
}

func mermaidNodeLabel(node nodeView) string {
	name := mermaidText(node.Name)
	if node.Kind != "" {
		return name
	}
	status := node.StatusLabel
	if status == "" {
		status = node.Status
	}
	return strings.Join([]string{
		name,
		mermaidBracket(node.Process, ""),
		mermaidBracket(node.Period, "最新周期："),
		mermaidBracket(status, ""),
	}, "<br/>")
}

func mermaidBracket(value, prefix string) string {
	if strings.TrimSpace(value) == "" {
		value = "-"
	}
	return mermaidText("[" + prefix + value + "]")
}

func mermaidText(value string) string {
	var escaped strings.Builder
	for _, char := range value {
		switch {
		case unicode.IsControl(char):
			escaped.WriteByte(' ')
		case strings.ContainsRune("\"'&#<>`|\\[]", char):
			fmt.Fprintf(&escaped, "#%d;", char)
		default:
			escaped.WriteRune(char)
		}
	}
	return escaped.String()
}
