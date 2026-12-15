package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var continuousExecColumns = []recordColumn{
	{"JobId", "experimentJobId"}, {"执行状态", "status"}, {"开始周期", "startPeriod"}, {"结束周期", "endPeriod"},
	{"触发方式", "actionType"}, {"周期类型", "intervalType"}, {"周期间隔", "periodStep"}, {"调度策略", "periodPolicy"},
	{"开始时间", "createTime"}, {"结束时间", "statusTime"},
}

var continuousExecEnums = map[string]EnumSpec{
	"status": continuousNodeStatuses,
	"actionType": {
		{Code: "manual", Label: "手动"}, {Code: "schedule", Label: "周期调度"}, {Code: "timer", Label: "定时"},
		{Code: "triger", Label: "触发器"}, {Code: "pipeline", Label: "任务组"}, {Code: "sdk", Label: "工具"},
		{Code: "redo", Label: "重做"}, {Code: "pipeline_timer", Label: "定时任务组"}, {Code: "add_data", Label: "补数据"},
		{Code: "pipeline_manual", Label: "手动任务组"},
	},
	"intervalType": {{Code: "D", Label: "天"}, {Code: "H", Label: "小时"}, {Code: "MINUTE", Label: "分钟"}},
	"periodPolicy": {{Code: "serial", Label: "批式串行"}, {Code: "batch", Label: "批式并行"}, {Code: "stream", Label: "流式"}},
}

var continuousExecStatuses = continuousNodeStatuses.filters("INIT", "RUNNING", "WAIT", "COMPLETED", "FAILED", "CANCELED")
var continuousExecSortFields = filterOptions{
	{Input: "startPeriod", APICode: "startPeriod", Label: "开始周期"},
	{Input: "endPeriod", APICode: "endPeriod", Label: "结束周期"},
	{Input: "createTime", APICode: "createTime", Label: "开始时间"},
	{Input: "statusTime", APICode: "statusTime", Label: "结束时间"},
}
var continuousExecSortOrders = filterOptions{
	{Input: "asc", APICode: "asc", Label: "升序"}, {Input: "desc", APICode: "desc", Label: "降序"},
}

type continuousExecQuery struct {
	Page, Size           int
	SortField, SortOrder string
	Statuses             []string
}

func (q continuousExecQuery) fetch(ctx context.Context, api *platform.API, id, action string) (json.RawMessage, platform.Record, []platform.Record, error) {
	raw, err := api.JSON(ctx, http.MethodPost, "/ai/backend/pipeline/job/list", nil, map[string]any{
		"meta": map[string]string{"uuid": localstate.NewID()}, "version": "1.0",
		"data": map[string]any{"businessId": api.BusinessID(), "experimentId": id, "pageIndex": q.Page, "pageSize": q.Size,
			"sortField": q.SortField, "sortOrder": q.SortOrder, "statusList": q.Statuses},
	})
	if err != nil {
		return nil, nil, nil, err
	}
	result, err := platform.Result(raw, action, false)
	if err != nil {
		return nil, nil, nil, err
	}
	items, err := responseRecords(result, "data")
	return raw, result, items, err
}

func (scope executionScope) list(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: "list [EXPERIMENT_ID]", Short: "分页查询持续训练执行记录",
		Long:        "分页查询持续训练执行记录。\n\n按完整名称查询需有持续训练列表查询权限，重名时列出候选项。",
		Annotations: map[string]string{"platform": "wiserec"},
		Example: `# 按持续训练 ID 查询执行记录
ml model-build ct exec list EXPERIMENT_ID

# 按完整名称查询失败和取消的执行记录
ml model-build ct exec list --name EXPERIMENT_NAME --status FAILED --status CANCELED

# 按开始周期降序查询
ml model-build ct exec list EXPERIMENT_ID --sort-field startPeriod --sort-order desc`}
	if scope == trialExec {
		cmd.Use = "list TRIAL_ID"
		cmd.Short = "分页查询 Trial 执行记录"
		cmd.Long = ""
		cmd.Example = `# 查询 Trial 执行记录
ml model-build exp trial exec list TRIAL_ID

# 查询失败和取消的执行记录
ml model-build exp trial exec list TRIAL_ID --status FAILED --status CANCELED

# 按开始时间降序查询
ml model-build exp trial exec list TRIAL_ID --sort-field createTime --sort-order desc`
	}
	name := scope.selector(cmd)
	flags := cmd.Flags()
	statuses := flags.StringArray("status", nil, "")
	field := flags.String("sort-field", "", "")
	order := flags.String("sort-order", "", "")
	setOptionHelp(cmd, "status", "执行状态，可重复指定", continuousExecStatuses.labeledInputs()...)
	setOptionHelp(cmd, "sort-field", "排序字段", continuousExecSortFields.labeledInputs()...)
	setOptionHelp(cmd, "sort-order", "排序方向", continuousExecSortOrders.labeledInputs()...)
	page, size := pagination(cmd, 10, continuousTrainingMaxPageSize)
	outputFlag(cmd)
	var q continuousExecQuery
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if err := checkExecutionSelector(cmd, args, name); err != nil {
			return err
		}
		if *page < 1 {
			return usageError{errors.New("--page 必须为正整数")}
		}
		if *size < 1 || *size > continuousTrainingMaxPageSize {
			return usageError{fmt.Errorf("--page-size 必须在 1 到 %d 之间", continuousTrainingMaxPageSize)}
		}
		q = continuousExecQuery{Page: *page, Size: *size, Statuses: []string{}}
		for _, input := range *statuses {
			code, err := trainListFilterValue("status", strings.TrimSpace(input), continuousExecStatuses)
			if err != nil {
				return err
			}
			if !slices.Contains(q.Statuses, code) {
				q.Statuses = append(q.Statuses, code)
			}
		}
		var err error
		if flags.Changed("sort-field") {
			q.SortField, err = trainListFilterValue("sort-field", *field, continuousExecSortFields)
			if err != nil {
				return err
			}
		}
		if flags.Changed("sort-order") {
			q.SortOrder, err = trainListFilterValue("sort-order", *order, continuousExecSortOrders)
		}
		return err
	}
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		id, err := resolveExecutionID(cmd, args, api, name)
		if err != nil {
			return err
		}
		raw, result, items, err := q.fetch(cmd.Context(), api, id, scope.describe("查询", "执行记录"))
		if err != nil {
			return err
		}
		total := continuousTrainingTotal(result["total"], q.Page, q.Size, len(items))
		out := cmd.OutOrStdout()
		if agentMode(cmd) {
			return agentResult(cmd, q.agentList(items, total, scope, id))
		}
		if format == "json" {
			return output.JSON(out, raw)
		}
		if len(items) == 0 {
			_, err = fmt.Fprintln(out, scope.describe("暂无", "执行记录"))
			return err
		}
		headers, rows := recordTableRows(continuousExecColumns, items, func(row platform.Record, key string) string {
			if spec, ok := continuousExecEnums[key]; ok {
				return spec.Label(fieldText(row[key]))
			}
			return trainValue(row, key)
		})
		// Execution IDs can exceed the standard 36-cell ID column.
		color := func(row, col int) string {
			if continuousExecColumns[col].key == "status" {
				return continuousNodeStatuses.Color(fieldText(items[row]["status"]))
			}
			return ""
		}
		if scope == trialExec {
			err = output.ColoredTable(out, headers, rows, color)
		} else {
			err = output.ColoredTableWithFlexibleID(out, headers, rows, color)
		}
		if err != nil {
			return err
		}
		if total != nil {
			_, err = fmt.Fprintf(out, "第 %d 页 · 每页 %d 条 · 共 %d 条\n", q.Page, q.Size, *total)
		} else {
			_, err = fmt.Fprintf(out, "第 %d 页 · 本页 %d 条\n", q.Page, len(items))
		}
		return err
	})
	return cmd
}

func (q continuousExecQuery) agentList(items []platform.Record, total *int, scope executionScope, id string) map[string]any {
	// Preserve millisecond timestamps in the execution record contract.
	keys := columnKeys(continuousExecColumns, "experimentId")
	rows := make([]platform.Record, 0, len(items))
	for _, item := range items {
		row := platform.Record{}
		for _, key := range keys {
			if hasAgentValue(item[key]) {
				row[key] = item[key]
			}
		}
		if scope == trialExec && !hasAgentValue(row["experimentId"]) {
			_ = row.Put("experimentId", id)
		}
		rows = append(rows, row)
	}
	fields := agentFields(continuousExecColumns, map[string]string{
		"experimentId": scope.subject() + " ID", "experimentJobId": "执行记录 ID",
		"createTime": "开始时间（毫秒时间戳）", "statusTime": "结束时间（毫秒时间戳）",
	})
	for key, spec := range continuousExecEnums {
		spec.describeField(fields, rows, key)
	}
	return output.AgentList(rows, fields, "paged", q.Page, q.Size, total)
}
