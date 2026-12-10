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
	Rows []outputRow
}

type outputRow struct {
	Label, Color string
	Lines        []string
}

const (
	outputCardWidth   = 408
	outputCardSpacing = 18
	outputRowHeight   = 18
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
	y := 62.0
	for _, output := range outputs {
		card := makeOutputCard(x, y, output)
		diagram.Outputs = append(diagram.Outputs, card)
		sourceID := output.OutputNodeID
		if sourceID == "" && len(ports) == 1 {
			sourceID = soleID
		}
		source, linked := ports[sourceID]
		if linked {
			target := point{card.X, card.Y + card.Height/2}
			path, arrow, _ := edgeRoute(source, target, "model-right", "left")
			diagram.Edges = append(diagram.Edges, edgeView{Source: sourceID, Path: path, Arrow: arrow, Kind: "model-output"})
		} else {
			diagram.UnlinkedOutputs++
		}
		y += card.Height + outputCardSpacing
	}
	diagram.Width = max(diagram.Width, x+outputCardWidth+24)
	diagram.Height = max(diagram.Height, y-outputCardSpacing+26)
}

func makeOutputCard(x, y float64, output ModelOutput) outputCardView {
	card := outputCardView{box: box{X: x, Y: y, Width: outputCardWidth, Height: 24}}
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
		lines := wrapTaskName(value)
		card.Rows = append(card.Rows, outputRow{Label: field.label, Color: field.color, Lines: lines})
		card.Height += float64(len(lines) * outputRowHeight)
	}
	return card
}
