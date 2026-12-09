package workflowreport

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

const (
	cardWidth  = 192
	cardHeight = 78
	stageInset = 20
	stageTitle = 48
)

var stageOrder = []struct{ id, title string }{
	{"stage-feature-production", "特征生产"},
	{"stage-feature-replenish", "特征回补"},
	{"stage-feature-assembly", "特征装配"},
	{"stage-sample-generation", "样本生成"},
	{"stage-data-sync", "数据同步"},
	{"stage-model-training", "模型训练"},
}

type graphInput struct {
	Nodes  []graphNode
	Edges  []graphEdge
	Stages []graphStage
}

type graphNode struct {
	ID, JobID, TaskID, TaskName, TaskType, Category, ParentGroupID string
	ProcessType, TaskStatus                                        string
	X, Y                                                           *float64
}

type graphEdge struct {
	Source, Target, SourcePort, TargetPort, EdgeType, DependCycleType string
}

type graphStage struct {
	ID, StageID         string
	ChildIDs            []string
	X, Y, Width, Height float64
}

type box struct {
	X, Y, Width, Height float64
}

type point struct {
	X, Y float64
}

type stageView struct {
	box
	Title string
}

type nodeView struct {
	box
	ID, Name, Kind, Process, Status, TaskID, JobID, Stage string
	Ports                                                 map[string]point
}

type edgeView struct {
	Source, Target, Path, Label string
	LabelAt                     point
	Warm                        bool
}

type Diagram struct {
	ExperimentID, ExperimentName, JobID string
	Width, Height                       float64
	Stages                              []stageView
	Nodes                               []nodeView
	Edges                               []edgeView
	SkippedNodes, SkippedEdges          int
}

func Build(experimentID, experimentName, jobID string, raw json.RawMessage, cycleLabels map[string]string) (Diagram, error) {
	diagram := Diagram{ExperimentID: experimentID, ExperimentName: experimentName, JobID: jobID,
		Width: 360, Height: 190, Stages: []stageView{}, Nodes: []nodeView{}, Edges: []edgeView{}}
	var graph graphInput
	if err := json.Unmarshal(raw, &graph); err != nil {
		return diagram, fmt.Errorf("解析执行链路失败：%w", err)
	}
	stages := make(map[string]graphStage, len(stageOrder))
	stageKeys := make(map[string]string, len(stageOrder))
	membership := make(map[string]string)
	for _, spec := range stageOrder {
		stageKeys[spec.id] = spec.id
	}
	for _, stage := range graph.Stages {
		if stageKeys[stage.ID] != stage.ID || stage.ID == "" {
			continue
		}
		stages[stage.ID] = stage
		if stage.StageID != "" {
			stageKeys[stage.StageID] = stage.ID
		}
		for _, child := range stage.ChildIDs {
			if existing, found := membership[child]; found && existing != stage.ID {
				membership[child] = ""
				continue
			}
			membership[child] = stage.ID
		}
	}
	grouped := make(map[string][]graphNode, len(stageOrder))
	seen := make(map[string]bool, len(graph.Nodes))
	for _, node := range graph.Nodes {
		group := stageKeys[node.ParentGroupID]
		member, listed := membership[node.ID]
		if node.ParentGroupID == "" {
			group = member
		}
		if node.ID == "" || seen[node.ID] || group == "" || (listed && member != group) {
			diagram.SkippedNodes++
			continue
		}
		seen[node.ID] = true
		grouped[group] = append(grouped[group], node)
	}
	minStageY := math.Inf(1)
	for group := range grouped {
		minStageY = min(minStageY, stages[group].Y)
	}
	nodes := make(map[string]nodeView, len(graph.Nodes))
	nextX := 24.0
	for _, spec := range stageOrder {
		group := grouped[spec.id]
		if len(group) == 0 {
			continue
		}
		data := stages[spec.id]
		stage, cards := placeStage(spec.title, data, group, nextX, 24+data.Y-minStageY)
		diagram.Stages = append(diagram.Stages, stage)
		diagram.Nodes = append(diagram.Nodes, cards...)
		for _, card := range cards {
			nodes[card.ID] = card
		}
		nextX += stage.Width + 58
		diagram.Width = max(diagram.Width, stage.X+stage.Width+24)
		diagram.Height = max(diagram.Height, stage.Y+stage.Height+26)
	}
	for _, edge := range graph.Edges {
		source, fromOK := nodes[edge.Source].Ports[edge.SourcePort]
		target, toOK := nodes[edge.Target].Ports[edge.TargetPort]
		if !fromOK || !toOK {
			diagram.SkippedEdges++
			continue
		}
		path, labelAt := edgeRoute(source, target, edge.SourcePort, edge.TargetPort)
		diagram.Edges = append(diagram.Edges, edgeView{Source: edge.Source, Target: edge.Target, Path: path,
			Label: cycleLabels[edge.DependCycleType], LabelAt: labelAt, Warm: edge.EdgeType == "warm"})
	}
	return diagram, nil
}

func placeStage(title string, stage graphStage, raw []graphNode, x, y float64) (stageView, []nodeView) {
	absolute, relative := coordinateVotes(stage, raw)
	// Prefer the global coordinate convention if the samples do not distinguish the two.
	useGlobal := relative <= absolute
	positions := make([]point, len(raw))
	var minX, minY, maxX, maxY float64
	for index, node := range raw {
		position := point{0, float64(index * (cardHeight + 20))}
		if node.X != nil && node.Y != nil {
			position = point{*node.X, *node.Y}
			if useGlobal {
				position.X -= stage.X
				position.Y -= stage.Y
			}
		}
		positions[index] = position
		minX, minY = min(minX, position.X), min(minY, position.Y)
		maxX, maxY = max(maxX, position.X+cardWidth), max(maxY, position.Y+cardHeight)
	}
	view := stageView{box: box{X: x, Y: y,
		Width:  max(stage.Width, maxX-minX+2*stageInset),
		Height: max(stage.Height, maxY-minY+stageTitle+stageInset)}, Title: title}
	cards := make([]nodeView, 0, len(raw))
	for index, node := range raw {
		position := positions[index]
		card := nodeView{box: box{X: x + stageInset + position.X - minX, Y: y + stageTitle + position.Y - minY,
			Width: cardWidth, Height: cardHeight}, ID: node.ID, Name: node.TaskName,
			Process: node.ProcessType, Status: node.TaskStatus, TaskID: node.TaskID, JobID: node.JobID, Stage: title}
		switch node.ProcessType {
		case "BATCH":
			card.Process = "批式"
		case "STREAMING":
			card.Process = "流式"
		}
		if node.TaskType == "common" {
			switch node.Category {
			case "model":
				card.Kind, card.Name, card.Process = "output", "输出", ""
			case "warm":
				card.Kind, card.Name, card.Process = "warm", "预热", ""
			}
		}
		if strings.TrimSpace(card.Name) == "" {
			card.Name = card.ID
		}
		card.Ports = cardPorts(card.box, card.Kind == "warm")
		cards = append(cards, card)
	}
	return view, cards
}

func coordinateVotes(stage graphStage, nodes []graphNode) (global, local int) {
	if stage.Width <= 0 || stage.Height <= 0 {
		return 0, 0
	}
	for _, node := range nodes {
		if node.X == nil || node.Y == nil {
			continue
		}
		x, y := *node.X, *node.Y
		if x >= stage.X && x <= stage.X+stage.Width && y >= stage.Y && y <= stage.Y+stage.Height {
			global++
		}
		if x >= 0 && x <= stage.Width && y >= 0 && y <= stage.Height {
			local++
		}
	}
	return global, local
}

func cardPorts(card box, warm bool) map[string]point {
	left, right := point{card.X, card.Y + card.Height/2}, point{card.X + card.Width, card.Y + card.Height/2}
	if warm {
		return map[string]point{"warm-left": left, "warm-right": right}
	}
	ports := map[string]point{"left": left, "right": right}
	for index := 1; index <= 3; index++ {
		x := card.X + float64(index)*card.Width/4
		ports[fmt.Sprintf("top%d", index)] = point{x, card.Y}
		ports[fmt.Sprintf("bottom%d", index)] = point{x, card.Y + card.Height}
	}
	return ports
}

func edgeRoute(from, to point, fromPort, toPort string) (string, point) {
	exit, entry := beyondPort(from, fromPort), beyondPort(to, toPort)
	points := []point{from, exit}
	switch {
	case exit.X != from.X && entry.X != to.X:
		mid := (exit.X + entry.X) / 2
		points = append(points, point{mid, exit.Y}, point{mid, entry.Y})
	case exit.Y != from.Y && entry.Y != to.Y:
		mid := (exit.Y + entry.Y) / 2
		points = append(points, point{exit.X, mid}, point{entry.X, mid})
	case exit.X != from.X:
		mid := (exit.X + entry.X) / 2
		points = append(points, point{mid, exit.Y}, point{mid, entry.Y})
	default:
		mid := (exit.Y + entry.Y) / 2
		points = append(points, point{exit.X, mid}, point{entry.X, mid})
	}
	points = append(points, entry, to)
	var path strings.Builder
	fmt.Fprintf(&path, "M%.2f %.2f", from.X, from.Y)
	labelAt, longest := exit, 0.0
	for index := 1; index < len(points); index++ {
		before, after := points[index-1], points[index]
		if before == after {
			continue
		}
		fmt.Fprintf(&path, " L%.2f %.2f", after.X, after.Y)
		if length := math.Abs(after.X-before.X) + math.Abs(after.Y-before.Y); length > longest && index > 1 && index < len(points)-1 {
			longest = length
			labelAt = point{(before.X + after.X) / 2, (before.Y + after.Y) / 2}
		}
	}
	return path.String(), labelAt
}

func beyondPort(at point, port string) point {
	const lead = 18
	switch {
	case strings.HasPrefix(port, "top"):
		return point{at.X, at.Y - lead}
	case strings.HasPrefix(port, "bottom"):
		return point{at.X, at.Y + lead}
	case strings.HasSuffix(port, "left"):
		return point{at.X - lead, at.Y}
	default:
		return point{at.X + lead, at.Y}
	}
}
