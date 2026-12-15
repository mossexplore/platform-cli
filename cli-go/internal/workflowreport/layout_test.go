package workflowreport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWorkflowLayoutAndHTML(t *testing.T) {
	raw := []byte(`{
		"stages":[
			{"id":"stage-model-training","stageId":"training","x":780,"y":65,"width":450,"height":340,"childIds":["train","warm","model"]},
			{"id":"stage-feature-production","x":0,"y":30,"width":1000,"height":1000,"childIds":[]},
			{"id":"stage-sample-generation","stageId":"samples","x":320,"y":30,"width":330,"height":420,"childIds":["sample"]}
		],
		"nodes":[
			{"id":"warm","taskType":"common","category":"warm","taskName":"Warm","parentGroupId":"stage-model-training","x":1010,"y":220},
			{"id":"train","taskName":"训练</script><script>unsafe()</script>","processType":"Batch","parentGroupId":"stage-model-training","x":810,"y":84},
			{"id":"sample","taskName":"样本","processType":"StReAm","period":"20261210","taskStatus":"RUNNING","x":16,"y":20},
			{"id":"model","taskType":"common","category":"model","taskName":"Model","parentGroupId":"training","x":810,"y":205},
			{"id":"unassigned","taskName":"not shown","parentGroupId":"unknown"}
		],
		"edges":[
			{"source":"sample","sourcePort":"right","target":"train","targetPort":"left","dependCycleType":"T_PLUS_N"},
			{"source":"train","sourcePort":"bottom2","target":"warm","targetPort":"warm-left","edgeType":"warm","dependCycleType":"NORMAL"},
			{"source":"train","sourcePort":"bottom1","target":"model","targetPort":"model-left","edgeType":"model","dependCycleType":"FULL_CYCLE"},
			{"source":"train","sourcePort":"top3","target":"model","targetPort":"model-right","edgeType":"model","dependCycleType":"T_MINUS_N"},
			{"source":"train","sourcePort":"bottom1","target":"warm","targetPort":"top2"}
		]
	}`)
	report, err := Build("exp-id", "示例", "job-id", raw, map[string]string{
		"NORMAL": "普通依赖", "T_PLUS_N": "T+N", "T_MINUS_N": "T-N", "FULL_CYCLE": "全周期",
	}, func(status string) StatusStyle {
		return map[string]StatusStyle{"RUNNING": {Label: "执行中", Color: "blue"}}[status]
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Stages) != 2 || report.Stages[0].Title != "样本生成" || report.Stages[1].Title != "模型训练" ||
		report.Stages[0].X >= report.Stages[1].X || report.Stages[1].Y-report.Stages[0].Y != 35 {
		t.Fatal(report.Stages)
	}
	for index, stage := range report.Stages {
		if stage.Width != []float64{328, 648}[index] || stage.Height != 420 {
			t.Fatalf("unexpected stage size: %+v", stage)
		}
	}
	if report.Stages[0].X+report.Stages[0].Width >= report.Stages[1].X ||
		report.Width <= report.Stages[1].X+report.Stages[1].Width ||
		report.Height <= report.Stages[1].Y+report.Stages[1].Height {
		t.Fatalf("stage spacing or diagram bounds are incorrect: %+v", report.Stages)
	}
	if len(report.Nodes) != 4 || report.SkippedNodes != 1 || len(report.Edges) != 4 || report.SkippedEdges != 1 {
		t.Fatal(report)
	}
	sample, warm, training, model := report.Nodes[0], report.Nodes[1], report.Nodes[2], report.Nodes[3]
	if model.Width != 117 || warm.Width != 117 || sample.Width != cardWidth ||
		model.X+model.Width/2 != training.X+training.Width/2 {
		t.Fatalf("unexpected special node size or alignment: %+v %+v", model, warm)
	}
	if sample.Y != report.Stages[0].Y+58 || training.Y != report.Stages[1].Y+58 || warm.Y-training.Y != 136 {
		t.Fatalf("unexpected node spacing: sample=%g, training=%g, warm=%g", sample.Y, training.Y, warm.Y)
	}
	if sample.Process != "流式" || sample.Period != "20261210" || sample.StatusLabel != "执行中" || sample.StatusColor != "blue" || sample.X != report.Stages[0].X+stageSideInset ||
		training.Process != "批式" || training.X != report.Stages[1].X+stageSideInset ||
		model.Name != "输出" || model.Kind != "output" || len(model.ports) != 2 ||
		model.ports["model-left"] != (point{model.X, model.Y + model.Height/2}) ||
		model.ports["model-right"] != (point{model.X + model.Width, model.Y + model.Height/2}) ||
		warm.Name != "预热" || warm.Kind != "warm" || len(warm.ports) != 2 || warm.ports["warm-right"].X <= warm.ports["warm-left"].X {
		t.Fatal(report.Nodes)
	}
	for i, edge := range []struct{ label, kind string }{
		{"T+N", ""}, {"普通依赖", "warm"}, {"全周期", "model"}, {"T-N", "model"},
	} {
		if report.Edges[i].Label != edge.label || !strings.Contains(report.Edges[i].Path, " C") || strings.Contains(report.Edges[i].Path, " L") || report.Edges[i].Kind != edge.kind {
			t.Fatal(report.Edges)
		}
	}
	for index, port := range []string{"model-left", "model-right"} {
		tip := beyondPort(model.ports[port], port, 3)
		edge := report.Edges[2+index]
		if !strings.HasSuffix(edge.Path, fmt.Sprintf(" %.2f %.2f", tip.X, tip.Y)) ||
			!strings.Contains(edge.Arrow, fmt.Sprintf(" L%.2f %.2f", tip.X, tip.Y)) {
			t.Fatal(edge)
		}
	}
	from, to := sample.ports["right"], beyondPort(training.ports["left"], "left", 3)
	if path := report.Edges[0].Path; !strings.HasPrefix(path, fmt.Sprintf("M%.2f %.2f", from.X, from.Y)) ||
		!strings.HasSuffix(path, fmt.Sprintf(" %.2f %.2f", to.X, to.Y)) {
		t.Fatal(report.Edges[0])
	}
	var html bytes.Buffer
	if err := Render(&html, report); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html.String(), "</script><script>unsafe()") {
		t.Fatal("task name was able to exit the script element")
	}
	if strings.Contains(html.String(), `"Ports":`) || strings.Contains(html.String(), `"circle"`) {
		t.Fatal("HTML should not render connection points")
	}
	for _, want := range []string{"最新执行详情", "job-id", "T+N", "全周期", "edge-arrow", "最新周期", "执行中", `id="graph"`} {
		if !strings.Contains(html.String(), want) {
			t.Errorf("HTML missing %q", want)
		}
	}
	report.SpecificJob = true
	html.Reset()
	if err := Render(&html, report); err != nil || strings.Contains(html.String(), "最新执行详情") || !strings.Contains(html.String(), "持续训练 · 执行详情") {
		t.Fatalf("incorrect title for specific job: %v", err)
	}
	report.Subject = "Trial"
	report.ExperimentID = "trial-id"
	for _, latest := range []bool{false, true} {
		report.SpecificJob = !latest
		html.Reset()
		if err := Render(&html, report); err != nil || !strings.Contains(html.String(), "Trial · ") || !strings.Contains(html.String(), "<dt>Trial ID</dt><dd>trial-id</dd>") || strings.Contains(html.String(), "最新执行详情") != latest {
			t.Fatalf("incorrect Trial report: %v", err)
		}
	}
}

func TestSixStagesUseCompactNodeBounds(t *testing.T) {
	var graph graphInput
	wantWidths := []float64{328, 328, 648, 328, 648, 328}
	for i, spec := range stageOrder {
		x, y := float64(i*680+100), 100.0
		graph.Stages = append(graph.Stages, graphStage{ID: spec.id, X: x - 100, Width: 640, Height: 320})
		graph.Nodes = append(graph.Nodes, graphNode{ID: spec.id, ParentGroupID: spec.id, X: &x, Y: &y})
		if wantWidths[i] == 648 {
			farX := x + 420
			graph.Nodes = append(graph.Nodes, graphNode{ID: spec.id + "-right", ParentGroupID: spec.id, X: &farX, Y: &y})
		} else {
			nearX, lowerY := x+12, y+100
			graph.Nodes = append(graph.Nodes, graphNode{ID: spec.id + "-lower", ParentGroupID: spec.id, X: &nearX, Y: &lowerY})
		}
	}
	raw, err := json.Marshal(graph)
	if err != nil {
		t.Fatal(err)
	}
	report, err := Build("experiment", "", "job", raw, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Stages) != 6 || report.Width != 2816 {
		t.Fatalf("expected six compact modules, got %d modules in %g units", len(report.Stages), report.Width)
	}
	for i, stage := range report.Stages {
		first, second := report.Nodes[2*i], report.Nodes[2*i+1]
		if stage.Title != stageOrder[i].title || stage.Width != wantWidths[i] ||
			first.X != stage.X+stageSideInset || second.X+second.Width != stage.X+stage.Width-stageSideInset {
			t.Fatalf("module %d and its nodes do not fit: %+v, %+v, %+v", i, stage, first, second)
		}
		if wantWidths[i] == 648 && (second.X-first.X != cardWidth+cardColumnGap || second.Y != first.Y) {
			t.Fatalf("module %d should contain two adjacent columns: %+v, %+v", i, first, second)
		}
	}
}

func TestWorkflowShowsFullTaskName(t *testing.T) {
	name := strings.Repeat("a", 41) + strings.Repeat("模型", 45) + " complete"
	x, top, next := 0.0, 0.0, 98.0
	stageID := "stage-model-training"
	graph := graphInput{Nodes: []graphNode{
		{ID: "long", TaskName: name, ParentGroupID: stageID, X: &x, Y: &top},
		{ID: "next", ParentGroupID: stageID, X: &x, Y: &next},
	}}
	raw, err := json.Marshal(graph)
	if err != nil {
		t.Fatal(err)
	}
	report, err := Build("example", "", "job", raw, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	long, following := report.Nodes[0], report.Nodes[1]
	if len(long.NameLines) <= 3 || strings.Join(long.NameLines, "") != name || len(long.NameLines[0]) != nameLineWidth {
		t.Fatalf("task name was not fully wrapped: %q", long.NameLines)
	}
	for _, line := range long.NameLines {
		if utf8.RuneCountInString(line) > 40 {
			t.Fatalf("line exceeds 40 characters: %q", line)
		}
	}
	if long.Height <= cardHeight || following.Y <= long.Y+long.Height || report.Stages[0].Y+report.Stages[0].Height <= following.Y+following.Height {
		t.Fatalf("the expanded node or its following node does not fit: %+v %+v", long, following)
	}
}

func TestWorkflowSwitch(t *testing.T) {
	raw := json.RawMessage(`{
		"nodes":[
			{"id":"switch","taskName":"Switch","taskType":"common","category":"switch","processType":"BATCH","parentGroupId":"stage-model-training","x":250,"y":200},
			{"id":"task","parentGroupId":"stage-model-training","x":0,"y":0}
		],
		"edges":[
			{"source":"task","sourcePort":"bottom2","target":"switch","targetPort":"switch-top","edgeType":"primary","dependCycleType":"NORMAL"},
			{"source":"switch","sourcePort":"switch-bottom","target":"task","targetPort":"top2","edgeType":"standby"},
			{"source":"switch","sourcePort":"switch-left","target":"task","targetPort":"right"},
			{"source":"task","sourcePort":"left","target":"switch","targetPort":"switch-right"}
		]
	}`)
	report, err := Build("exp-id", "", "job-id", raw, map[string]string{
		"primary": "主", "standby": "备", "NORMAL": "普通依赖",
	}, nil)
	if err != nil || len(report.Nodes) != 2 || len(report.Edges) != 4 {
		t.Fatal(report, err)
	}
	node := report.Nodes[0]
	if node.Kind != "switch" || node.Name != "Switch" || node.Process != "" || len(node.ports) != 4 ||
		node.Width != 117 || node.Height != 78 {
		t.Fatal(node)
	}
	for _, port := range []struct {
		name string
		at   point
		out  point
	}{
		{"switch-top", point{node.X + node.Width/2, node.Y}, point{0, -12}},
		{"switch-bottom", point{node.X + node.Width/2, node.Y + node.Height}, point{0, 12}},
		{"switch-left", point{node.X, node.Y + node.Height/2}, point{-12, 0}},
		{"switch-right", point{node.X + node.Width, node.Y + node.Height/2}, point{12, 0}},
	} {
		if node.ports[port.name] != port.at ||
			beyondPort(port.at, port.name, 12) != (point{port.at.X + port.out.X, port.at.Y + port.out.Y}) {
			t.Fatalf("incorrect switch port: %s", port.name)
		}
	}
	if report.Edges[0].Label != "主" || report.Edges[1].Label != "备" {
		t.Fatal(report.Edges)
	}
	var html bytes.Buffer
	if err := Render(&html, report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html.String(), ".node.switch .card") ||
		!strings.Contains(html.String(), `"Kind":"switch"`) ||
		!strings.Contains(html.String(), `"Label":"主"`) || !strings.Contains(html.String(), `"Label":"备"`) {
		t.Fatal("HTML is missing the switch node style or edge labels")
	}
}
