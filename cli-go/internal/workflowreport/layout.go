package workflowreport

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/mattn/go-runewidth"
)

const (
	cardWidth             = 296
	cardHeight            = 78
	specialCardRatio      = 1.5
	nameLineHeight        = 18
	nameLineLimit         = 40
	nameLineWidth         = 32
	stageInset            = 20
	stageSideInset        = 16
	stageTitle            = 58
	stageGap              = 32
	sourceColumnTolerance = 96
	cardColumnGap         = 24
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
	ID, JobID, NodeJobID, TaskID, TaskName, TaskType, Category, ParentGroupID string
	ProcessType, TaskStatus, Period                                           string
	X, Y                                                                      *float64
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

type StatusStyle struct {
	Label, Color string
}

type stageView struct {
	box
	Title string
}

type nodeView struct {
	box
	NodeJobID                                             string `json:"-"`
	Elapsed                                               string `json:",omitempty"`
	ID, Name, Kind, Process, Status, TaskID, JobID, Stage string
	Period, StatusLabel, StatusColor                      string
	NameLines                                             []string
	ports                                                 map[string]point
}

type edgeView struct {
	linkView
	Path, Arrow string
	LabelAt     point
	OutputIndex int `json:",omitempty"`
}

type linkView struct {
	Source, Target, Label, Kind string
}

type ExecutionSummary struct {
	Status                  StatusStyle
	Created, Finished       string
	Started, Ended, Elapsed string
}

type Diagram struct {
	Summary                             ExecutionSummary `json:"-"`
	Subject                             string
	SpecificJob                         bool
	ExperimentID, ExperimentName, JobID string
	Width, Height                       float64
	Stages                              []stageView
	Nodes                               []nodeView
	Edges                               []edgeView
	Outputs                             []outputCardView
	SkippedNodes, SkippedEdges          int
	UnlinkedOutputs                     int
	links                               []linkView
	unresolvedLinks                     int
}

func Build(experimentID, experimentName, jobID string, raw json.RawMessage, edgeLabels map[string]string, styleStatus func(string) StatusStyle) (Diagram, error) {
	diagram := Diagram{ExperimentID: experimentID, ExperimentName: experimentName, JobID: jobID,
		Width: 360, Height: 190, Stages: []stageView{}, Nodes: []nodeView{}, Edges: []edgeView{}, Outputs: []outputCardView{}}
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
	type stageLayout struct {
		stage stageView
		cards []nodeView
	}
	layouts := make([]stageLayout, 0, len(grouped))
	var stageHeight float64
	for _, spec := range stageOrder {
		group := grouped[spec.id]
		if len(group) == 0 {
			continue
		}
		data := stages[spec.id]
		stage, cards := measureStage(spec.title, data, group)
		stage.Y = 24 + data.Y - minStageY
		stageHeight = max(stageHeight, stage.Height)
		layouts = append(layouts, stageLayout{stage: stage, cards: cards})
	}
	nodes := make(map[string]nodeView, len(graph.Nodes))
	nextX := 24.0
	for _, layout := range layouts {
		stage := layout.stage
		stage.X, stage.Height = nextX, stageHeight
		diagram.Stages = append(diagram.Stages, stage)
		for _, card := range layout.cards {
			card.X += stage.X
			card.Y += stage.Y
			if card.Kind != "" {
				card.Width = card.Height * specialCardRatio
				card.X += (cardWidth - card.Width) / 2
			}
			if styleStatus != nil {
				style := styleStatus(card.Status)
				card.StatusLabel, card.StatusColor = style.Label, style.Color
			}
			card.ports = cardPorts(card.box, card.Kind)
			diagram.Nodes = append(diagram.Nodes, card)
			nodes[card.ID] = card
		}
		nextX += stage.Width + stageGap
		diagram.Width = max(diagram.Width, stage.X+stage.Width+24)
		diagram.Height = max(diagram.Height, stage.Y+stage.Height+26)
	}
	for _, edge := range graph.Edges {
		from, hasSource := nodes[edge.Source]
		to, hasTarget := nodes[edge.Target]
		if !hasSource || !hasTarget {
			diagram.unresolvedLinks++
			diagram.SkippedEdges++
			continue
		}
		link := linkView{Source: edge.Source, Target: edge.Target, Label: edgeLabels[edge.DependCycleType]}
		switch edge.EdgeType {
		case "warm", "model":
			link.Kind = edge.EdgeType
		case "primary", "standby":
			link.Label = edgeLabels[edge.EdgeType]
		}
		diagram.links = append(diagram.links, link)
		source, fromOK := from.ports[edge.SourcePort]
		target, toOK := to.ports[edge.TargetPort]
		if !fromOK || !toOK {
			diagram.SkippedEdges++
			continue
		}
		path, arrow, labelAt := edgeRoute(source, target, edge.SourcePort, edge.TargetPort)
		diagram.Edges = append(diagram.Edges, edgeView{linkView: link, Path: path, Arrow: arrow, LabelAt: labelAt})
	}
	return diagram, nil
}

func measureStage(title string, stage graphStage, raw []graphNode) (stageView, []nodeView) {
	absolute, relative := coordinateVotes(stage, raw)
	// Prefer the global coordinate convention if the samples do not distinguish the two.
	useGlobal := relative <= absolute
	positions := make([]point, len(raw))
	minX, minY := math.Inf(1), math.Inf(1)
	for index, node := range raw {
		position := point{math.Inf(1), float64(index * (cardHeight + 20))}
		if node.X != nil && node.Y != nil {
			position = point{*node.X, *node.Y}
			if useGlobal {
				position.X -= stage.X
				position.Y -= stage.Y
			}
		}
		positions[index] = position
		minX, minY = min(minX, position.X), min(minY, position.Y)
	}
	if math.IsInf(minX, 1) {
		minX = 0
	}
	for index := range positions {
		if math.IsInf(positions[index].X, 1) {
			positions[index].X = minX
		}
	}
	columns, columnCount := compactColumns(positions)
	cards := make([]nodeView, 0, len(raw))
	for index, node := range raw {
		position := positions[index]
		card := nodeView{box: box{X: float64(stageSideInset + columns[index]*(cardWidth+cardColumnGap)), Y: stageTitle + position.Y - minY,
			Width: cardWidth, Height: cardHeight}, ID: node.ID, Name: node.TaskName,
			Process: node.ProcessType, Status: node.TaskStatus, Period: node.Period, TaskID: node.TaskID, JobID: node.JobID, Stage: title,
			NodeJobID: strings.TrimSpace(node.NodeJobID)}
		switch strings.ToUpper(node.ProcessType) {
		case "BATCH":
			card.Process = "批式"
		case "STREAM", "STREAMING":
			card.Process = "流式"
		}
		if node.TaskType == "common" {
			switch node.Category {
			case "model":
				card.Kind, card.Name, card.Process = "output", "输出", ""
			case "warm":
				card.Kind, card.Name, card.Process = "warm", "预热", ""
			case "switch":
				card.Kind, card.Name, card.Process = "switch", "Switch", ""
			}
		}
		if strings.TrimSpace(card.Name) == "" {
			card.Name = card.ID
		}
		card.NameLines = wrapTaskName(card.Name)
		card.Height = max(cardHeight, float64(50+len(card.NameLines)*nameLineHeight))
		cards = append(cards, card)
	}
	maxY := separateCards(cards)
	view := stageView{box: box{
		Width:  float64(2*stageSideInset + columnCount*cardWidth + (columnCount-1)*cardColumnGap),
		Height: max(stage.Height, maxY+stageInset)}, Title: title}
	return view, cards
}

func compactColumns(positions []point) ([]int, int) {
	order := make([]int, len(positions))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool { return positions[order[i]].X < positions[order[j]].X })
	columns := make([]int, len(positions))
	column, startX := 0, positions[order[0]].X
	for _, index := range order {
		x := positions[index].X
		// A large gap still delimits one adjacent column in the report.
		if x-startX >= sourceColumnTolerance {
			column++
			startX = x
		}
		columns[index] = column
	}
	return columns, column + 1
}

func wrapTaskName(name string) []string {
	return wrapCardText(name, nameLineWidth)
}

func wrapCardText(name string, lineWidth int) []string {
	var lines []string
	for _, paragraph := range strings.Split(strings.ReplaceAll(name, "\r\n", "\n"), "\n") {
		start, chars, width := 0, 0, 0
		for i, char := range paragraph {
			charWidth := runewidth.RuneWidth(char)
			if chars == nameLineLimit || width+charWidth > lineWidth {
				lines = append(lines, paragraph[start:i])
				start, chars, width = i, 0, 0
			}
			chars++
			width += charWidth
		}
		lines = append(lines, paragraph[start:])
	}
	return lines
}

func separateCards(cards []nodeView) float64 {
	order := make([]int, len(cards))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return cards[order[i]].Y < cards[order[j]].Y })
	var bottom float64
	columnBottoms := make(map[float64]float64)
	for _, index := range order {
		card := &cards[index]
		card.Y = max(card.Y, columnBottoms[card.X])
		cardBottom := card.Y + card.Height
		columnBottoms[card.X] = cardBottom + 12
		bottom = max(bottom, cardBottom)
	}
	return bottom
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

func cardPorts(card box, kind string) map[string]point {
	left, right := point{card.X, card.Y + card.Height/2}, point{card.X + card.Width, card.Y + card.Height/2}
	switch kind {
	case "warm":
		return map[string]point{"warm-left": left, "warm-right": right}
	case "output":
		return map[string]point{"model-left": left, "model-right": right}
	case "switch":
		centerX := card.X + card.Width/2
		return map[string]point{
			"switch-top": {centerX, card.Y}, "switch-bottom": {centerX, card.Y + card.Height},
			"switch-left": left, "switch-right": right,
		}
	}
	ports := map[string]point{"left": left, "right": right}
	for index := 1; index <= 3; index++ {
		x := card.X + float64(index)*card.Width/4
		ports[fmt.Sprintf("top%d", index)] = point{x, card.Y}
		ports[fmt.Sprintf("bottom%d", index)] = point{x, card.Y + card.Height}
	}
	return ports
}

func edgeRoute(from, to point, fromPort, toPort string) (string, string, point) {
	lead := max(12, min(54, math.Hypot(to.X-from.X, to.Y-from.Y)/3))
	exit, entry := beyondPort(from, fromPort, lead), beyondPort(to, toPort, lead)
	tip := beyondPort(to, toPort, 3)
	path := fmt.Sprintf("M%.2f %.2f C%.2f %.2f %.2f %.2f %.2f %.2f", from.X, from.Y, exit.X, exit.Y, entry.X, entry.Y, tip.X, tip.Y)
	// Keep a solid shaft under the chevron so dashed curves also meet the arrow.
	base := beyondPort(to, toPort, 10)
	shaft := beyondPort(to, toPort, 12)
	dx, dy := (entry.X-to.X)/lead, (entry.Y-to.Y)/lead
	arrow := fmt.Sprintf("M%.2f %.2f L%.2f %.2f M%.2f %.2f L%.2f %.2f L%.2f %.2f",
		shaft.X, shaft.Y, tip.X, tip.Y,
		base.X-4*dy, base.Y+4*dx, tip.X, tip.Y, base.X+4*dy, base.Y-4*dx)
	// The cubic Bézier midpoint uses weights 1/8, 3/8, 3/8, 1/8.
	labelAt := point{
		X: (from.X + 3*exit.X + 3*entry.X + tip.X) / 8,
		Y: (from.Y + 3*exit.Y + 3*entry.Y + tip.Y) / 8,
	}
	return path, arrow, labelAt
}

func beyondPort(at point, port string, lead float64) point {
	port = strings.TrimPrefix(port, "switch-")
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
