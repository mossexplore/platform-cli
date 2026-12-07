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
	{Code: "data_export", Label: "数据导出(DataOps->MLOps)"},
	{Code: "data_import", Label: "数据导入(MLOps->DataOps)"},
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
	{Input: "taskName", APICode: "taskName"},
	{Input: "updateUser", APICode: "updateUser"},
	{Input: "updateTime", APICode: "updateTime"},
	{Input: "latestRunTime", APICode: "latestRunTime"},
	{Input: "createUser", APICode: "createUser"},
	{Input: "createTime", APICode: "createTime"},
}

var dataTaskSortOrders = filterOptions{
	{Input: "ascend", APICode: "ascend", Label: "升序"},
	{Input: "descend", APICode: "descend", Label: "降序"},
}

func newDataTask(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "data-task", Short: "数据任务"}
	categories := dataTaskCategories.allFilters()
	allCategories := strings.Join(categories.inputs(), ",")
	list := catalogQuery{
		route: dataTaskListPath, command: "list", summary: "分页查询数据任务",
		paged: true, maxPage: 200, allowAllBusiness: true, allowExactName: true,
		strings: []string{"category"}, nullable: []string{"name", "create-user", "update-user", "sort-field", "sort-order"},
		nameHelp: "按数据任务名称筛选，配合 --exact 可精确查询",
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
				{"sort-order", "sortOrder", dataTaskSortOrders},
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
	list.Flags().Lookup(allBusinessFlag).Usage = "查询当前环境的全部租户\n需超级管理员或超级管理员只读权限"
	list.Flags().Lookup("category").Usage = "按数据任务类型筛选，默认全部\n" + strings.Join(categories.inputs(), ", ")
	list.Flags().Lookup("sort-field").Usage = "排序字段，默认不指定\n" + strings.Join(dataTaskSortFields.inputs(), ", ")
	list.Flags().Lookup("sort-order").Usage = "排序方式，默认不指定\n" + strings.Join(dataTaskSortOrders.inputs(), ", ")
	group.AddCommand(list, newDataTaskDetail(options, load), newDataTaskDependency(options, load))
	return group
}
