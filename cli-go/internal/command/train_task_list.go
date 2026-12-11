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
	cmd := trainListCommand("list", "分页查询训练任务，支持筛选和排序", 0, options, load,
		func(ctx context.Context, api *platform.API, cmd *cobra.Command, _ []string, page, size int) (platform.Page, string, string, error) {
			request := query
			request.Page, request.Size, request.AllBusiness = page, size, allBusinessRequested(cmd)
			value, err := api.TrainList(ctx, request)
			return value, "", "", err
		}, trainTaskColumns, "暂无训练任务")
	addAllBusinessFlag(cmd)
	flags := cmd.Flags()
	flags.Lookup(allBusinessFlag).Usage = "全租户，需超管或只读超管"
	name := flags.String("name", "", "")
	addExactFlag(cmd, "任务")
	statuses := flags.StringArray("status", nil, "")
	taskID := flags.String("task-id", "", "")
	jobID := flags.String("job-id", "", "")
	sortField := flags.String("sort-field", "", "")
	sortOrder := flags.String("sort-order", "", "")
	setOptionHelp(cmd, "status", "按任务状态筛选，可重复指定，省略时查全部状态", trainTaskStatusFilters.labeledInputs())
	setOptionHelp(cmd, "task-id", "按任务 ID 筛选，省略时不限")
	setOptionHelp(cmd, "job-id", "按工作实例 ID 筛选，省略时不限")
	setOptionHelp(cmd, "sort-field", "排序字段，省略时不提交此字段", trainTaskSortFields.labeledInputs())
	setOptionHelp(cmd, "sort-order", "排序方向，省略时不提交此字段", listSortOrders.labeledInputs())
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
