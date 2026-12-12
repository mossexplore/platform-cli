package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/metricsreport"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/mossexplore/platform-cli/cli-go/internal/workflowreport"
	"github.com/spf13/cobra"
)

const continuousJobReportDirectory = `D:\tmp\cli_continuous_jobs`

var continuousDependencyCycles = EnumSpec{
	{Code: "NORMAL", Label: "普通依赖"},
	{Code: "T_PLUS_N", Label: "T+N"},
	{Code: "T_MINUS_N", Label: "T-N"},
	{Code: "FULL_CYCLE", Label: "全周期"},
}

var continuousSwitchEdges = EnumSpec{
	{Code: "primary", Label: "主"},
	{Code: "standby", Label: "备"},
}

var continuousNodeStatuses = EnumSpec{
	{Code: "INIT", Label: "初始状态", Color: "gray"},
	{Code: "RUNNING", Label: "执行中", Color: "blue"},
	{Code: "WAIT", Label: "等待中", Color: "yellow"},
	{Code: "COMPLETED", Label: "执行完成", Color: "green"},
	{Code: "FAILED", Label: "执行失败", Color: "red"},
	{Code: "DEP_FALSE", Label: "依赖不满足", Color: "yellow"},
	{Code: "SKIP", Label: "跳过", Color: "yellow"},
	{Code: "CANCELED", Label: "执行取消", Color: "gray"},
	{Code: "TIMEOUT", Label: "超时", Color: "red"},
	{Code: "LACK_RESOURCE", Label: "资源不足", Color: "yellow"},
	{Code: "QUEUE", Label: "排队中", Color: "yellow"},
	{Code: "QUEUE_TIMEOUT", Label: "排队失败", Color: "red"},
	{Code: "APPLY_FOR_RESOURCE", Label: "等待中", Color: "yellow"},
	{Code: "WAIT_FOR_QUOTA_QUEUE", Label: "等待中", Color: "yellow"},
	{Code: "QUOTA_WAIT_TIMEOUT", Label: "配额等待失败", Color: "red"},
	{Code: "FORCE_STOP", Label: "强制停止", Color: "red"},
	{Code: "TERMINATING", Label: "停止中", Color: "blue"},
}

type latestContinuousJob struct {
	ExperimentID    string            `json:"experimentId"`
	ExperimentName  string            `json:"experimentName"`
	ExperimentJobID string            `json:"experimentJobId,omitempty"`
	Nodes           []platform.Record `json:"nodes"`
	Edges           []platform.Record `json:"edges"`
	Stages          []platform.Record `json:"stages"`
	Outputs         []platform.Record `json:"outputs"`
	Fields          map[string]string `json:"fields"`
}

func newContinuousJob(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "job", Short: "查询持续训练执行记录"}
	latest := &cobra.Command{Use: "latest [EXPERIMENT_ID]", Short: "查询持续训练最近一次执行及模型输出",
		Long:        "查询指定持续训练最近一次执行的节点链路与模型输出，默认生成 HTML 报告。\n\n可通过持续训练 ID 或 --name（当前租户完整名称）指定目标，重名时列出候选项；支持 --mermaid 输出流程图或 --agent 输出结构化数据。\n\n仅 wiserec 管理台可用。",
		Example: "# 按持续训练 ID 查询最近一次执行并生成 HTML 报告\nml model-build continuous job latest EXPERIMENT_ID\n\n" +
			"# 保存 HTML 报告到指定目录\nml model-build continuous job latest EXPERIMENT_ID --output-dir ./reports\n\n" +
			"# 按完整名称查询并输出 Markdown Mermaid 流程图\nml model-build continuous job latest --name EXPERIMENT_NAME --mermaid",
		Annotations: map[string]string{"platform": "wiserec"}}
	name := latest.Flags().String("name", "", "持续训练完整名称（当前租户内），与位置参数 EXPERIMENT_ID 二选一")
	outputDir := latest.Flags().String("output-dir", "", "HTML 报告保存目录（不存在时自动创建），默认 "+continuousJobReportDirectory+"，不可用时回退至当前目录（与 --mermaid、--agent 互斥）")
	setOptionType(latest, "output-dir", "DIR")
	mermaid := latest.Flags().Bool("mermaid", false, "输出 Markdown Mermaid 流程图，不生成 HTML（与 --output-dir、--agent 互斥）")
	_ = latest.MarkFlagDirname("output-dir")
	latest.Args = func(cmd *cobra.Command, args []string) error {
		if *mermaid && (agentRequested(cmd) || cmd.Flags().Changed("output-dir")) {
			return usageError{errors.New("--mermaid 不能与 --agent 或 --output-dir 同时使用")}
		}
		if cmd.Flags().Changed("output-dir") {
			if strings.TrimSpace(*outputDir) == "" {
				return usageError{errors.New("--output-dir 不能为空")}
			}
			if agentRequested(cmd) {
				return usageError{errors.New("--output-dir 仅用于生成 HTML，不能与 --agent 同时使用")}
			}
		}
		if !cmd.Flags().Changed("name") && len(args) == 1 {
			return positional(1)(cmd, args)
		}
		if !cmd.Flags().Changed("name") || len(args) != 0 {
			return usageError{errors.New("请指定持续训练 ID 或 --name，二者必须且只能提供一个")}
		}
		*name = strings.TrimSpace(*name)
		if *name == "" {
			return usageError{errors.New("--name 不能为空")}
		}
		return nil
	}
	latest.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		ctx := cmd.Context()
		var experimentID string
		if len(args) == 1 {
			experimentID = args[0]
		} else {
			candidates, err := findContinuousTrainingByName(ctx, api, *name)
			if err != nil {
				return err
			}
			switch len(candidates) {
			case 0:
				return errors.New("未找到持续训练信息")
			case 1:
				experimentID = strings.TrimSpace(candidates[0].Text("experimentId"))
			default:
				return reportContinuousTrainingCandidates(cmd, candidates)
			}
		}
		payload, err := api.JSON(ctx, http.MethodPost, "/ai/backend/pipeline/job/list", nil, map[string]any{
			"meta": map[string]string{"uuid": localstate.NewID()}, "version": "1.0",
			"data": map[string]any{
				"businessId": api.BusinessID(), "experimentId": experimentID, "pageIndex": 1, "pageSize": 1,
				"sortField": "startPeriod", "sortOrder": "desc", "statusList": []string{"RUNNING", "COMPLETED", "FAILED", "CANCELED"},
			},
		})
		if err != nil {
			return err
		}
		result, err := platform.Result(payload, "查询持续训练最新执行记录", false)
		if err != nil {
			return err
		}
		items, err := responseRecords(result, "data")
		if err != nil {
			return err
		}
		view := latestContinuousJob{
			ExperimentID: experimentID, Nodes: []platform.Record{}, Edges: []platform.Record{}, Stages: []platform.Record{}, Outputs: []platform.Record{},
			Fields: map[string]string{
				"dependCycleType": continuousDependencyCycles.FieldDesc("依赖周期类型"),
				"edgeType":        continuousSwitchEdges.FieldDesc("Switch 主备连线类型"),
				"taskStatus":      continuousNodeStatuses.FieldDesc("任务状态"),
				"outputs":         "模型输出原始记录，包含发布状态和服务状态",
				"outputs.publishStatus.deployInfo.result": continuousPublishStatuses.FieldDesc("发布状态"),
			},
		}
		if len(items) == 0 {
			if agentMode(cmd) {
				return agentResult(cmd, view)
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), "暂无执行记录")
			return err
		}
		view.ExperimentName = items[0].Text("experimentName")
		view.ExperimentJobID = strings.TrimSpace(items[0].Text("experimentJobId"))
		if view.ExperimentJobID == "" {
			return errors.New("最新执行记录缺少有效的 experimentJobId")
		}
		query := url.Values{"businessId": {api.BusinessID()}}
		payload, err = api.JSON(ctx, http.MethodGet, continuousTrainingListPath+"/job/"+url.PathEscape(view.ExperimentJobID), query, nil)
		if err != nil {
			return err
		}
		result, err = platform.Result(payload, "查询持续训练执行链路", false)
		if err != nil {
			return err
		}
		graph := result.Object("data")
		if graph == nil {
			return errors.New("执行链路响应缺少有效的 result.data")
		}
		for _, list := range []struct {
			key   string
			items *[]platform.Record
		}{{"nodes", &view.Nodes}, {"edges", &view.Edges}, {"stages", &view.Stages}} {
			value := bytes.TrimSpace(graph[list.key])
			if len(value) != 0 && string(value) != "null" {
				*list.items, err = responseRecords(graph, list.key)
				if err != nil {
					return err
				}
			}
		}
		view.Outputs, err = queryContinuousOutputs(ctx, api, view.ExperimentJobID)
		if err != nil {
			return err
		}
		if agentMode(cmd) {
			return agentResult(cmd, view)
		}
		diagram, err := buildContinuousJobDiagram(view, result["data"])
		if err != nil {
			return err
		}
		if *mermaid {
			return workflowreport.RenderMermaid(cmd.OutOrStdout(), diagram)
		}
		return saveContinuousJobReport(cmd, diagram, *outputDir)
	})
	group.AddCommand(latest)
	return group
}

func reportContinuousTrainingCandidates(cmd *cobra.Command, candidates []platform.Record) error {
	if err := output.WriteErrorLine(cmd.ErrOrStderr(), "找到多个同名的持续训练，请指定持续训练 ID"); err != nil {
		return err
	}
	var err error
	if agentMode(cmd) {
		total := len(candidates)
		err = agentResult(cmd, continuousTrainingAgentList(candidates, "unpaged", 0, 0, &total))
	} else {
		err = renderContinuousTrainingTable(cmd.OutOrStdout(), candidates)
	}
	if err != nil {
		return err
	}
	return silentExit(1)
}

func buildContinuousJobDiagram(job latestContinuousJob, graph json.RawMessage) (workflowreport.Diagram, error) {
	labels := make(map[string]string, len(continuousDependencyCycles)+len(continuousSwitchEdges))
	for _, cycle := range continuousDependencyCycles {
		labels[cycle.Code] = cycle.Label
	}
	for _, edge := range continuousSwitchEdges {
		labels[edge.Code] = edge.Label
	}
	diagram, err := workflowreport.Build(job.ExperimentID, job.ExperimentName, job.ExperimentJobID, graph, labels,
		func(code string) workflowreport.StatusStyle {
			return workflowreport.StatusStyle{Label: continuousNodeStatuses.Label(code), Color: continuousNodeStatuses.Color(code)}
		})
	if err != nil {
		return diagram, err
	}
	diagram.AddModelOutputs(continuousModelOutputs(job.Outputs))
	return diagram, nil
}

func saveContinuousJobReport(cmd *cobra.Command, diagram workflowreport.Diagram, outputDir string) error {
	id := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, diagram.JobID)
	runes := []rune(id)
	id = string(runes[:min(len(runes), 64)])
	filename := "continuous_job_" + id + "_" + time.Now().In(beijing).Format("20060102-150405")
	render := func(out io.Writer) error {
		return workflowreport.Render(out, diagram)
	}
	save := metricsreport.SaveStandaloneHTMLInDirectory
	directory := outputDir
	if directory == "" {
		directory = continuousJobReportDirectory
		save = metricsreport.SaveStandaloneHTML
	}
	path, err := save(cmd.Context(), directory, filename, render)
	if err != nil {
		return err
	}
	if outputDir == "" && !strings.EqualFold(filepath.Dir(path), continuousJobReportDirectory) {
		fmt.Fprintln(cmd.ErrOrStderr(), "[提示] 默认报告目录不可用，已改存到当前目录")
	}
	if _, err := fmt.Fprintln(cmd.OutOrStdout(), "已生成持续训练执行链路："+path); err != nil {
		return err
	}
	if err := metricsreport.OpenStandaloneHTML(path); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "[提示] 无法自动打开浏览器，请手动打开 %s（%v）\n", path, err)
	}
	return nil
}
