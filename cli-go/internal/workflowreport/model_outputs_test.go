package workflowreport

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestModelOutputsLinkFromOutputNode(t *testing.T) {
	raw := []byte(`{"nodes":[{"id":"output","taskType":"common","category":"model","parentGroupId":"stage-model-training"}]}`)
	report, err := Build("experiment", "", "run", raw, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	originalWidth := report.Width
	report.AddModelOutputs(nil)
	if report.Width != originalWidth || len(report.Outputs) != 0 {
		t.Fatal(report)
	}
	name := strings.Repeat("model-name-", 8)
	report.AddModelOutputs([]ModelOutput{
		{ModelName: name, ModelVersion: "v1", PublishStatus: OutputStatus{Label: "成功", Color: "green"}},
		{ModelName: "model-b", ModelVersion: "v2", ServiceStatus: OutputStatus{Label: "全部失败", Color: "red"}},
	})
	if len(report.Outputs) != 2 || len(report.Edges) != 2 || report.UnlinkedOutputs != 0 {
		t.Fatal(report)
	}
	source := report.Nodes[0].ports["model-right"]
	for i, card := range report.Outputs {
		edge := report.Edges[i]
		if card.X <= originalWidth || card.Width != 2*report.Nodes[0].Width || len(card.Rows) != 6 ||
			card.SourceID != "output" || card.Index != i+1 || edge.OutputIndex != card.Index || report.Width <= card.X+card.Width ||
			report.Height <= card.Y+card.Height || edge.Kind != "model-output" || edge.Source != "output" ||
			!strings.HasPrefix(edge.Path, fmt.Sprintf("M%.2f %.2f", source.X, source.Y)) ||
			!strings.HasSuffix(edge.Path, fmt.Sprintf(" %.2f %.2f", card.X-3, card.Y+card.Height/2)) {
			t.Fatal(card, edge)
		}
	}
	first, second := report.Outputs[0], report.Outputs[1]
	if first.Y+first.Height >= second.Y || first.Rows[0].Value != name ||
		strings.Join(first.Rows[0].Lines, "") != name || first.Rows[2].Value != "-" {
		t.Fatal(first, second)
	}
	var html bytes.Buffer
	if err := Render(&html, report); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"MEP 模型名", "服务状态", "全部失败", ".edge.model-output .edge-line"} {
		if !strings.Contains(html.String(), want) {
			t.Errorf("HTML missing %q", want)
		}
	}
}

func TestModelOutputsWithoutUniqueLink(t *testing.T) {
	raw := []byte(`{"nodes":[
		{"id":"output-a","taskType":"common","category":"model","parentGroupId":"stage-model-training"},
		{"id":"output-b","taskType":"common","category":"model","parentGroupId":"stage-model-training"}
	]}`)
	report, err := Build("experiment", "", "run", raw, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	report.AddModelOutputs([]ModelOutput{
		{ModelName: "ambiguous"},
		{ModelName: "explicit", OutputNodeID: "output-b"},
		{ModelName: "unmatched", OutputNodeID: "unknown"},
	})
	if len(report.Outputs) != 3 || len(report.Edges) != 1 || report.Edges[0].Source != "output-b" || report.UnlinkedOutputs != 2 {
		t.Fatal(report)
	}

	empty, err := Build("experiment", "", "run", []byte(`{}`), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	empty.AddModelOutputs([]ModelOutput{{ModelName: "unlinked"}})
	var html bytes.Buffer
	if err := Render(&html, empty); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html.String(), `id="graph"`) || !strings.Contains(html.String(), "无法确认 1 张卡片对应的「输出」节点") {
		t.Fatal("HTML is missing the unlinked output")
	}
}
