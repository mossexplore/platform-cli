package command

import (
	"context"
	"fmt"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var trainTaskStatusFilters = filterOptions{
	{Input: "WAIT_FOR_QUOTA_QUEUE", APICode: "WAIT_FOR_QUOTA_QUEUE", Label: "等待配额中"},
	{Input: "QUEUE", APICode: "QUEUE", Label: "排队中"},
	{Input: "INIT", APICode: "INIT", Label: "初始状态"},
	{Input: "RUNNING", APICode: "RUNNING", Label: "执行中"},
}

var trainTaskSortFields = filterOptions{
	{Input: "taskName", APICode: "taskName", Label: "任务名称"},
	{Input: "updateUser", APICode: "updateUser", Label: "修改者"},
	{Input: "updateTime", APICode: "updateTime", Label: "更新时间"},
	{Input: "latestRunTime", APICode: "latestRunTime", Label: "最新执行时间"},
	{Input: "fileSize", APICode: "fileSize", Label: "大小"},
	{Input: "createUser", APICode: "createUser", Label: "创建者"},
}

func newTrainTaskList(options Options, load loadConfig) *cobra.Command {
	var query platform.TrainListQuery
	cmd := trainListCommand("list", "分页查询当前业务下的训练任务", 0, options, load,
		func(ctx context.Context, api *platform.API, cmd *cobra.Command, _ []string, page, size int) (platform.Page, string, string, error) {
			request := query
			request.Page, request.Size, request.AllBusiness = page, size, allBusinessRequested(cmd)
			value, err := api.TrainList(ctx, request)
			return value, "", "", err
		}, trainTaskColumns, "暂无训练任务")
	addAllBusinessFlag(cmd)
	flags := cmd.Flags()
	name := flags.String("name", "", "")
	addExactFlag(cmd, "训练任务")
	statuses := flags.StringArray("status", nil, "")
	taskID := flags.String("task-id", "", "训练任务 ID")
	jobID := flags.String("job-id", "", "执行实例作业 ID（jobId）")
	sortField := flags.String("sort-field", "", "")
	sortOrder := flags.String("sort-order", "", "")
	setOptionHelp(cmd, "status", "训练任务状态，可重复指定", trainTaskStatusFilters.labeledInputs()...)
	setOptionHelp(cmd, "sort-field", "排序字段", trainTaskSortFields.labeledInputs()...)
	setOptionHelp(cmd, "sort-order", "排序方向", listSortOrders.labeledInputs()...)
	cmd.Example = "# 按完整名称精确查询训练任务\nml train list --name TASK_NAME --exact\n\n" +
		"# 查询执行中与排队中的训练任务，按最新执行时间降序排列\nml train list --status RUNNING --status QUEUE --sort-field latestRunTime --sort-order descend\n\n" +
		"# 在全租户范围查询（需超级管理员权限）\nml train list --name TASK_NAME --exact -A"
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if err := positional(0)(cmd, args); err != nil {
			return err
		}
		exactName, err := applyExactName(cmd, *name)
		if err != nil {
			return err
		}
		request := platform.TrainListQuery{Name: exactName, TaskID: strings.TrimSpace(*taskID), JobID: strings.TrimSpace(*jobID)}
		seen := make(map[string]bool, len(*statuses))
		for _, input := range *statuses {
			code, err := trainListFilterValue("status", strings.TrimSpace(input), trainTaskStatusFilters)
			if err != nil {
				return err
			}
			if !seen[code] {
				seen[code] = true
				request.Statuses = append(request.Statuses, code)
			}
		}
		for _, sort := range []struct {
			flag, input string
			target      *string
			options     filterOptions
		}{
			{"sort-field", *sortField, &request.SortField, trainTaskSortFields},
			{"sort-order", *sortOrder, &request.SortOrder, listSortOrders},
		} {
			if flags.Changed(sort.flag) {
				*sort.target, err = trainListFilterValue(sort.flag, sort.input, sort.options)
				if err != nil {
					return err
				}
			}
		}
		query = request
		return nil
	}
	return cmd
}

func trainListFilterValue(flag, input string, options filterOptions) (string, error) {
	option, ok := options.find(input)
	if !ok {
		return "", usageError{fmt.Errorf("--%s 仅支持 %s", flag, strings.Join(options.inputs(), "、"))}
	}
	return option.APICode, nil
}
