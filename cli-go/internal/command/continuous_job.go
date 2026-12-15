package command

import (
	"bytes"
	"context"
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

type continuousJobDetail struct {
	ExperimentID    string               `json:"experimentId"`
	ExperimentName  string               `json:"experimentName"`
	ExperimentJobID string               `json:"experimentJobId,omitempty"`
	Execution       *continuousExecution `json:"execution"`
	Nodes           []platform.Record    `json:"nodes"`
	Edges           []platform.Record    `json:"edges"`
	Stages          []platform.Record    `json:"stages"`
	Outputs         []platform.Record    `json:"outputs"`
	Fields          map[string]string    `json:"fields"`
}

type executionScope string

const (
	trainingExec executionScope = "model-build ct exec"
	trialExec    executionScope = "model-build exp trial exec"
)

func (scope executionScope) subject() string {
	if scope == trialExec {
		return "Trial"
	}
	return "持续训练"
}

func (scope executionScope) describe(prefix, suffix string) string {
	if scope == trialExec {
		return prefix + " Trial " + suffix
	}
	return prefix + "持续训练" + suffix
}

func (scope executionScope) command(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "exec", Short: scope.describe("查询", "执行记录")}
	detail := scope.detail(options, load, false)
	detail.AddCommand(scope.detail(options, load, true))
	logs := &cobra.Command{Use: "logs", Short: "查询执行链路节点日志"}
	logs.AddCommand(scope.logShow(options, load))
	group.AddCommand(detail, scope.list(options, load), logs)
	return group
}

func (scope executionScope) selector(cmd *cobra.Command) *string {
	if scope == trialExec {
		return nil
	}
	return cmd.Flags().String("name", "", "持续训练完整名称（当前租户内），与位置参数 EXPERIMENT_ID 二选一")
}

func checkExecutionSelector(cmd *cobra.Command, args []string, name *string) error {
	if name == nil {
		return positional(1)(cmd, args)
	}
	if !cmd.Flags().Changed("name") && len(args) == 1 {
		return positional(1)(cmd, args)
	}
	if !cmd.Flags().Changed("name") || len(args) != 0 {
		return usageError{errors.New("请指定持续训练 ID 或 --name，二者必须且只能提供一个")}
	}
	if strings.TrimSpace(*name) == "" {
		return usageError{errors.New("--name 不能为空")}
	}
	return nil
}

func resolveExecutionID(cmd *cobra.Command, args []string, api *platform.API, name *string) (string, error) {
	if len(args) == 1 {
		return args[0], nil
	}
	candidates, err := findContinuousTrainingByName(cmd.Context(), api, strings.TrimSpace(*name))
	if err != nil {
		return "", err
	}
	switch len(candidates) {
	case 0:
		return "", errors.New("未找到持续训练信息")
	case 1:
		return strings.TrimSpace(candidates[0].Text("experimentId")), nil
	default:
		return "", reportContinuousTrainingCandidates(cmd, candidates)
	}
}

func (scope executionScope) detail(options Options, load loadConfig, latest bool) *cobra.Command {
	cmd := &cobra.Command{Use: "detail JOB_ID", Short: "查询指定执行记录的执行链路与模型输出",
		Long: "查询指定执行记录的执行链路与模型输出，默认保存 HTML 报告并在浏览器中打开。\n\n可用 latest 子命令按持续训练 ID 或完整名称查询最新执行详情。",
		Example: `# 按执行记录 ID 查看 HTML 报告
ml model-build ct exec detail JOB_ID

# 输出指定执行记录的流程图
ml model-build ct exec detail JOB_ID --mermaid

# 查询持续训练最新执行详情
ml model-build ct exec detail latest EXPERIMENT_ID`,
		Annotations: map[string]string{"platform": "wiserec"}}
	var name *string
	if latest && scope == trainingExec {
		cmd.Use = "latest [EXPERIMENT_ID]"
		cmd.Short = "查询持续训练的最新执行详情"
		cmd.Long = "查询持续训练最近一次执行的节点链路与模型输出，默认保存 HTML 报告并在浏览器中打开。\n\n按开始周期降序，从执行中、执行完成、执行失败和执行取消的记录中取第一条。按完整名称查询需有持续训练列表查询权限，重名时列出候选项。"
		cmd.Example = `# 按持续训练 ID 查询最新执行详情
ml model-build ct exec detail latest EXPERIMENT_ID

# 指定本地报告目录
ml model-build ct exec detail latest EXPERIMENT_ID --output-dir DIR

# 按完整名称查询并输出流程图
ml model-build ct exec detail latest --name EXPERIMENT_NAME --mermaid`
	}
	if scope == trialExec {
		cmd.Long = "查询指定 Trial 执行记录的执行链路与模型输出，默认保存 HTML 报告并在浏览器中打开。\n\n可用 latest 子命令按 Trial ID 查询最新执行详情。"
		cmd.Example = `# 查看指定执行记录的 HTML 报告
ml model-build exp trial exec detail JOB_ID

# 输出执行链路图
ml model-build exp trial exec detail JOB_ID --mermaid`
		if latest {
			cmd.Use = "latest TRIAL_ID"
			cmd.Short = "查询 Trial 的最新执行详情"
			cmd.Long = "查询 Trial 最近一次执行的节点链路与模型输出，默认保存 HTML 报告并在浏览器中打开。\n\n按开始周期降序，从执行中、执行完成、执行失败和执行取消的记录中取第一条。"
			cmd.Example = `# 查看 Trial 的最新执行详情
ml model-build exp trial exec detail latest TRIAL_ID

# 获取最新执行的结构化数据
ml model-build exp trial exec detail latest TRIAL_ID --agent`
		}
	}
	if latest {
		name = scope.selector(cmd)
	}
	cmd.Long += "\n\n使用 --agent 可获取整体执行状态、实际执行起止时间和耗时。无法获取的执行时间或耗时为 null。"
	outputDir := cmd.Flags().String("output-dir", "", "HTML 报告本地保存目录（不存在时自动创建），默认 "+continuousJobReportDirectory+"，不可用时回退至当前目录（与 --mermaid、--agent 互斥）")
	setOptionType(cmd, "output-dir", "DIR")
	mermaid := cmd.Flags().Bool("mermaid", false, "输出 Markdown Mermaid 流程图，不生成 HTML（与 --output-dir、--agent 互斥）")
	_ = cmd.MarkFlagDirname("output-dir")
	cmd.Args = func(cmd *cobra.Command, args []string) error {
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

		if latest {
			return checkExecutionSelector(cmd, args, name)
		}
		return validateContinuousJobID(cmd, args)
	}
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		ctx := cmd.Context()
		view := continuousJobDetail{
			Nodes: []platform.Record{}, Edges: []platform.Record{}, Stages: []platform.Record{}, Outputs: []platform.Record{},
			Fields: map[string]string{
				"dependCycleType":       continuousDependencyCycles.FieldDesc("依赖周期类型"),
				"edgeType":              continuousSwitchEdges.FieldDesc("Switch 主备连线类型"),
				"taskStatus":            continuousNodeStatuses.FieldDesc("任务状态"),
				"execution.status":      continuousNodeStatuses.FieldDesc("流水线整体执行状态"),
				"execution.createTime":  "用户创建流水线的开始时间，不用于计算任务执行耗时",
				"execution.statusTime":  "用户创建流水线的结束时间，不用于计算任务执行耗时",
				"execution.beginTime":   "实际执行开始时间（最早的任务开始时间，毫秒时间戳）",
				"execution.endTime":     "实际执行结束时间（最晚的任务结束时间，毫秒时间戳）",
				"execution.elapsedTime": "实际执行耗时（毫秒）",
				"outputs":               "模型输出原始记录，包含发布状态和服务状态",
				"outputs.publishStatus.deployInfo.result": continuousPublishStatuses.FieldDesc("发布状态"),
			},
		}

		if scope == trialExec {
			view.Fields["experimentId"] = "Trial ID"
			view.Fields["experimentName"] = "Trial 名称"
		}
		if latest {
			permissions := []string{localstate.LegacyContinuousLatest}
			if scope == trialExec {
				permissions = []string{string(scope) + " list", string(scope) + " detail"}
			}
			for _, path := range permissions {
				if err := api.RequireRelatedCommand(ctx, path); err != nil {
					return err
				}
			}
			experimentID, err := resolveExecutionID(cmd, args, api, name)
			if err != nil {
				return err
			}
			view.ExperimentID = experimentID
			q := continuousExecQuery{Page: 1, Size: 1, SortField: "startPeriod", SortOrder: "desc", Statuses: []string{"RUNNING", "COMPLETED", "FAILED", "CANCELED"}}
			_, _, items, err := q.fetch(ctx, api, experimentID, scope.describe("查询", "最新执行记录"))
			if err != nil {
				return err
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
		} else {
			view.ExperimentJobID = args[0]
		}
		result, err := scope.graph(ctx, api, view.ExperimentJobID)
		if err != nil {
			return err
		}
		graph := result.Object("data")
		if graph == nil {
			return errors.New("执行链路响应缺少有效的 result.data")
		}
		if !latest {
			view.ExperimentID = graph.Text("experimentId")
			view.ExperimentName = graph.Text("experimentName")
		}
		if scope == trialExec && view.ExperimentName == "" {
			view.ExperimentName = graph.Text("experimentName")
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
		view.Outputs, err = scope.outputs(ctx, api, view.ExperimentJobID)
		if err != nil {
			return err
		}
		if !*mermaid {
			view.Execution = queryContinuousExecution(ctx, api, view, graph)
		}
		if agentMode(cmd) {
			return agentResult(cmd, view)
		}
		diagram, err := buildContinuousJobDiagram(view, result["data"])
		if err != nil {
			return err
		}
		diagram.SpecificJob = !latest
		diagram.Subject = scope.subject()
		if *mermaid {
			return workflowreport.RenderMermaid(cmd.OutOrStdout(), diagram)
		}
		view.Execution.applyToDiagram(&diagram)
		return scope.saveReport(cmd, diagram, *outputDir)
	})
	return cmd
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

func continuousStatusStyle(code string) workflowreport.StatusStyle {
	return workflowreport.StatusStyle{Label: continuousNodeStatuses.Label(code), Color: continuousNodeStatuses.Color(code)}
}

func buildContinuousJobDiagram(job continuousJobDetail, graph json.RawMessage) (workflowreport.Diagram, error) {
	labels := make(map[string]string, len(continuousDependencyCycles)+len(continuousSwitchEdges))
	for _, cycle := range continuousDependencyCycles {
		labels[cycle.Code] = cycle.Label
	}
	for _, edge := range continuousSwitchEdges {
		labels[edge.Code] = edge.Label
	}
	diagram, err := workflowreport.Build(job.ExperimentID, job.ExperimentName, job.ExperimentJobID, graph, labels,
		continuousStatusStyle)
	if err != nil {
		return diagram, err
	}
	diagram.AddModelOutputs(continuousModelOutputs(job.Outputs))
	return diagram, nil
}

func (scope executionScope) saveReport(cmd *cobra.Command, diagram workflowreport.Diagram, outputDir string) error {
	id := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, diagram.JobID)
	runes := []rune(id)
	id = string(runes[:min(len(runes), 64)])
	prefix := "continuous_job_"
	if scope == trialExec {
		prefix = "trial_job_"
	}
	filename := prefix + id + "_" + time.Now().In(beijing).Format("20060102-150405")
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
	if _, err := fmt.Fprintln(cmd.OutOrStdout(), scope.describe("已生成", "执行链路：")+path); err != nil {
		return err
	}
	if err := metricsreport.OpenStandaloneHTML(path); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "[提示] 无法自动打开浏览器，请手动打开 %s（%v）\n", path, err)
	}
	return nil
}

func (scope executionScope) graph(ctx context.Context, api *platform.API, jobID string) (platform.Record, error) {
	query := url.Values{"businessId": {api.BusinessID()}}
	payload, err := api.JSON(ctx, http.MethodGet, continuousTrainingListPath+"/job/"+url.PathEscape(jobID), query, nil)
	if err != nil {
		return nil, err
	}
	return platform.Result(payload, scope.describe("查询", "执行链路"), false)
}

func validateContinuousJobID(cmd *cobra.Command, args []string) error {
	if err := positional(1)(cmd, args); err != nil {
		return err
	}
	if args[0] == "." || args[0] == ".." || strings.ContainsAny(args[0], `/\`) {
		return usageError{errors.New("执行记录 ID 无效")}
	}
	return nil
}
