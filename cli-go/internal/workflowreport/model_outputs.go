package workflowreport

import "strings"

type OutputStatus struct {
	Label, Color string
}

type ModelOutput struct {
	ModelName, ModelVersion, TargetModelName, ServiceName, OutputNodeID string
	PublishStatus, ServiceStatus                                        OutputStatus
}

type outputCardView struct {
	box
	Index          int
	Name, SourceID string
	Rows           []outputRow
}

type outputRow struct {
	Label, Value, Color string
	Lines               []string
}

const (
	outputCardWidth   = 2 * specialCardRatio * cardHeight
	outputCardSpacing = 18
	outputRowHeight   = 18
	outputLineWidth   = 20
)

// AddModelOutputs appends the output cards to the right of the existing workflow.
func (diagram *Diagram) AddModelOutputs(outputs []ModelOutput) {
	if len(outputs) == 0 {
		return
	}
	ports := make(map[string]point)
	var soleID string
	for _, node := range diagram.Nodes {
		if port, ok := node.ports["model-right"]; ok {
			ports[node.ID] = port
			soleID = node.ID
		}
	}
	x := 24.0
	if len(diagram.Nodes) > 0 {
		x = diagram.Width + 48
	}
	y := float64(24 + stageTitle)
	for _, output := range outputs {
		card := makeOutputCard(x, y, output)
		card.Index = len(diagram.Outputs) + 1
		sourceID := output.OutputNodeID
		if sourceID == "" && len(ports) == 1 {
			sourceID = soleID
		}
		source, linked := ports[sourceID]
		if linked {
			card.SourceID = sourceID
			target := point{card.X, card.Y + card.Height/2}
			path, arrow, _ := edgeRoute(source, target, "model-right", "left")
			diagram.Edges = append(diagram.Edges, edgeView{
				Source: sourceID, Path: path, Arrow: arrow, Kind: "model-output", OutputIndex: card.Index,
			})
		} else {
			diagram.UnlinkedOutputs++
		}
		diagram.Outputs = append(diagram.Outputs, card)
		y += card.Height + outputCardSpacing
	}
	diagram.Width = max(diagram.Width, x+outputCardWidth+24)
	diagram.Height = max(diagram.Height, y-outputCardSpacing+26)
}

func makeOutputCard(x, y float64, output ModelOutput) outputCardView {
	card := outputCardView{box: box{X: x, Y: y, Width: outputCardWidth, Height: 24}}
	card.Name = strings.TrimSpace(strings.TrimSpace(output.ModelName) + " " + strings.TrimSpace(output.ModelVersion))
	if card.Name == "" {
		card.Name = "输出详情"
	}
	for _, field := range []struct{ label, value, color string }{
		{"模型名称", output.ModelName, ""},
		{"模型版本", output.ModelVersion, ""},
		{"MEP 模型名", output.TargetModelName, ""},
		{"发布状态", output.PublishStatus.Label, output.PublishStatus.Color},
		{"服务名称", output.ServiceName, ""},
		{"服务状态", output.ServiceStatus.Label, output.ServiceStatus.Color},
	} {
		value := field.value
		if strings.TrimSpace(value) == "" {
			value = "-"
		}
		lines := wrapCardText(value, outputLineWidth)
		card.Rows = append(card.Rows, outputRow{Label: field.label, Value: value, Color: field.color, Lines: lines})
		card.Height += float64(len(lines) * outputRowHeight)
	}
	return card
}
