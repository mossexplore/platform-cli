package command

import (
	"fmt"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const dataTaskListPath = "/ai/backend/mtp/train/data/task/list"

var dataTaskCategories = EnumSpec{
	{Code: "data_export", Label: "数据导出（DataOps->MLOps）"},
	{Code: "data_import", Label: "数据导入（MLOps->DataOps）"},
	{Code: "spark_jar", Label: "SparkJar"},
	{Code: "py_spark", Label: "PySpark"},
	{Code: "spark_sql", Label: "SparkSQL"},
}

var dataTaskEnums = map[string]EnumSpec{
	"category": dataTaskCategories,
	"taskStatus": {
		{Code: "START", Label: "调度启动", Color: "green"},
		{Code: "STOP", Label: "调度停止", Color: "yellow"},
	},
}

var dataTaskSortFields = filterOptions{
	{Input: "taskName", APICode: "taskName", Label: "任务名称"},
	{Input: "updateUser", APICode: "updateUser", Label: "修改者"},
	{Input: "updateTime", APICode: "updateTime", Label: "更新时间"},
	{Input: "latestRunTime", APICode: "latestRunTime", Label: "最新执行时间"},
	{Input: "createUser", APICode: "createUser", Label: "创建者"},
	{Input: "createTime", APICode: "createTime", Label: "创建时间"},
}

func newDataTask(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "data-task", Short: "查询数据任务详情与上下游依赖"}
	categories := dataTaskCategories.allFilters()
	allCategories := strings.Join(categories.inputs(), ",")
	list := catalogQuery{
		route: dataTaskListPath, command: "list", summary: "分页查询当前业务下的数据任务",
		paged: true, checkWiseRecTotal: true, maxPage: 200, allowAllBusiness: true, exactName: "数据任务",
		strings: []string{"category"}, nullable: []string{"name", "create-user", "update-user", "sort-field", "sort-order"},
		assign: map[string]string{
			"name": "taskName", "category": "category", "create-user": "createUser",
			"update-user": "updateUser", "sort-field": "sortField", "sort-order": "sortOrder",
		},
		items: "taskInfos", total: "count", preserve: true, empty: "暂无数据任务",
		enums: dataTaskEnums,
		value: func(record platform.Record, field string) string {
			if spec := dataTaskEnums[field]; spec != nil {
				return spec.Label(fieldText(record[field]))
			}
			return catalogValue(record, field)
		},
		columns: []recordColumn{
			{"任务ID", "taskId"}, {"任务名称", "taskName"}, {"任务类型", "category"},
			{"调度状态", "taskStatus"}, {"修改者", "updateUser"}, {"更新时间", "updateTime"},
			{"最新执行时间", "latestRunTime"}, {"描述", "description"}, {"创建者", "createUser"},
			{"创建时间", "createTime"}, {"租户", "businessId"},
		},
		body: func(body map[string]any, cmd *cobra.Command, _ []string, api *platform.API) (any, error) {
			for _, filter := range []struct {
				flag, field string
				options     filterOptions
			}{
				{"category", "category", categories},
				{"sort-field", "sortField", dataTaskSortFields},
				{"sort-order", "sortOrder", listSortOrders},
			} {
				if !cmd.Flags().Changed(filter.flag) {
					continue
				}
				option, ok := filter.options.find(body[filter.field].(string))
				if !ok {
					return nil, usageError{fmt.Errorf("--%s 仅支持 %s", filter.flag, strings.Join(filter.options.inputs(), "、"))}
				}
				body[filter.field] = option.APICode
			}
			if !cmd.Flags().Changed("category") {
				body["category"] = allCategories
			}
			setListBusiness(body, cmd, api.BusinessID())
			return map[string]any{
				"version": "1.0", "meta": map[string]string{"uuid": localstate.NewID()}, "data": body,
			}, nil
		},
	}.build(options, load)
	setOptionHelp(list, "category", "数据任务类型", categories.labeledInputs()...)
	setOptionHelp(list, "sort-field", "排序字段", dataTaskSortFields.labeledInputs()...)
	setOptionHelp(list, "sort-order", "排序方向", listSortOrders.labeledInputs()...)
	list.Example = "# 按完整任务名称精确查询\nml data-task list --name TASK_NAME --exact\n\n" +
		"# 查询 PySpark 类型任务并按更新时间降序排列\nml data-task list --category py_spark --sort-field updateTime --sort-order descend"
	group.AddCommand(list, newDataTaskDetail(options, load), newDataTaskDependency(options, load))
	return group
}
