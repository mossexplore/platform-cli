package workflowreport

import (
	"bytes"
	"strings"
	"testing"
)

func TestRenderMermaidKeepsWorkflowRelationships(t *testing.T) {
	raw := []byte(`{
		"nodes":[
			{"id":"taskA","taskName":"同名任务","parentGroupId":"stage-sample-generation","processType":"batch","period":"2026-12-10 09:00","taskStatus":"RUNNING"},
			{"id":"taskB","taskName":"同名任务","parentGroupId":"stage-model-training"},
			{"id":"model","taskType":"common","category":"model","parentGroupId":"stage-model-training"},
			{"id":"warm","taskType":"common","category":"warm","parentGroupId":"stage-model-training"},
			{"id":"switch","taskType":"common","category":"switch","parentGroupId":"stage-model-training"},
			{"id":"escape","taskName":"引号\" [] ` + "```" + ` \n<svg> # &","parentGroupId":"stage-model-training"},
			{"id":"unassigned","taskName":"未归属"}
		],
		"edges":[
			{"source":"taskA","target":"taskB","dependCycleType":"NORMAL"},
			{"source":"taskB","target":"model","edgeType":"model","dependCycleType":"FULL_CYCLE"},
			{"source":"taskB","target":"warm","edgeType":"warm","dependCycleType":"T_PLUS_N"},
			{"source":"switch","target":"taskB","edgeType":"primary"},
			{"source":"switch","target":"taskA","edgeType":"standby"},
			{"source":"unassigned","target":"taskA"}
		]
	}`)
	labels := map[string]string{"NORMAL": "普通依赖", "FULL_CYCLE": "全周期", "T_PLUS_N": "T+N", "primary": "主", "standby": "备"}
	report, err := Build("exp", "", "run", raw, labels, func(code string) StatusStyle {
		return StatusStyle{Label: map[string]string{"RUNNING": "执行中"}[code]}
	})
	if err != nil {
		t.Fatal(err)
	}
	report.AddModelOutputs([]ModelOutput{
		{ModelName: "model-a", ModelVersion: "v1", ServiceStatus: StatusStyle{Label: "更新成功"}},
		{ModelName: "model-b", ModelVersion: "v2", OutputNodeID: "unknown"},
	})
	var out bytes.Buffer
	if err := RenderMermaid(&out, report); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, line := range []string{
		"```mermaid\nflowchart LR",
		`subgraph stage_1 ["样本生成"]`,
		`subgraph stage_2 ["模型训练"]`,
		`task_1["同名任务<br/>#91;批式#93;<br/>#91;最新周期：2026-12-10 09:00#93;<br/>#91;执行中#93;"]`,
		`task_2["同名任务<br/>#91;-#93;<br/>#91;最新周期：-#93;<br/>#91;-#93;"]`,
		`task_3["输出"]`,
		`task_4["预热"]`,
		`task_5["Switch"]`,
		`task_1 -->|"普通依赖"| task_2`,
		`task_2 -->|"全周期"| task_3`,
		`task_2 -. "T+N" .-> task_4`,
		`task_5 -->|"主"| task_2`,
		`task_5 -->|"备"| task_1`,
		`task_3 -.-> result_1`,
		`服务状态：更新成功`,
		`服务状态：-<br/>归属未确认`,
		`引号#34; #91;#93; #96;#96;#96;  #60;svg#62; #35; #38;`,
		`有 1 个节点的归属、1 条连线的端点无法确认`,
	} {
		if !strings.Contains(got, line) {
			t.Errorf("missing %q from Mermaid:\n%s", line, got)
		}
	}
	if strings.Contains(got, "task_3 -.-> result_2") || strings.Count(got, "```") != 2 {
		t.Fatal(got)
	}
}
