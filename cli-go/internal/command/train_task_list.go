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
	addExactFlag(cmd)
	flags := cmd.Flags()
	flags.Lookup(allBusinessFlag).Usage = "查询当前环境全部租户\n需超管或超管只读权限"
	name := flags.String("name", "", "按任务名称模糊查询\n配合 --exact 可精确查询\n兼容传入 '名称,名称' 可精确查询")
	statuses := flags.StringArray("status", nil, "按状态筛选，可重复指定\n默认查询全部状态\n"+trainTaskStatusFilters.labeledInputs())
	taskID := flags.String("task-id", "", "按训练任务 ID 筛选，默认不筛选")
	jobID := flags.String("job-id", "", "按工作实例 ID（作业 ID）筛选，默认不筛选")
	sortField := flags.String("sort-field", "", "排序字段，默认由平台决定\n"+trainTaskSortFields.labeledInputs())
	sortOrder := flags.String("sort-order", "", "排序方式，默认由平台决定\n"+listSortOrders.labeledInputs())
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
