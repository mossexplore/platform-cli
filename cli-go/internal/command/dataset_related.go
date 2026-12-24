package command

import (
	"fmt"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

// Only these feature categories share their labels with dataset-related tasks.
var datasetTaskCategories = EnumSpec{
	featureTaskTypes.option("train_fi"),
	featureTaskTypes.option("train_fi_sync_hdfs"),
	featureTaskTypes.option("train_fi_data_monitor"),
	featureTaskTypes.option("train_spark"),
	featureTaskTypes.option("streaming_feature"),
	featureTaskTypes.option("feature_generate"),
	featureTaskTypes.option("feature_evaluation"),
	featureTaskTypes.option("feature_improve"),
	featureTaskTypes.option("work_flow"),
	featureTaskTypes.option("feature-push"),
	featureTaskTypes.option("data-preproc"),
	featureTaskTypes.option("generate_samples"),
	featureTaskTypes.option("sample-monitor"),
	featureTaskTypes.option("online_storage"),
	{"data_export", "数据导出", ""},
	{"train", "普通训练", ""},
	{"data_import", "数据导入", ""},
}

var datasetDataTaskCategories = EnumSpec{
	{"data_export", "数据导出", ""},
	{"data_import", "数据导入", ""},
	dataTaskCategories.option("spark_jar"),
	dataTaskCategories.option("py_spark"),
	dataTaskCategories.option("spark_sql"),
}

func newDatasetRelated(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "related", Short: "查询数据集关联的任务"}
	for _, kind := range []struct {
		name, title, route string
		categories         EnumSpec
	}{
		{"task", "关联任务", "/ai/backend/mtp/traintask/queryDataSetRelatedTask", datasetTaskCategories},
		{"data-task", "关联数据任务", "/ai/backend/mtp/train/data/task/dataset/related", datasetDataTaskCategories},
	} {
		columns := []recordColumn{{"任务 ID", "taskId"}, {"任务名称", "taskName"}, {"任务类型", "category"}}
		enums := map[string]EnumSpec{"category": kind.categories}
		if kind.name == "task" {
			columns = append(columns, recordColumn{"状态", "jobStatus"})
			enums["jobStatus"] = continuousNodeStatuses
		}
		columns = append(columns, recordColumn{"创建者", "createUser"}, recordColumn{"修改者", "updateUser"}, recordColumn{"任务责任人", "taskOwner"}, recordColumn{"描述", "description"})
		q := catalogQuery{
			route: kind.route, command: kind.name + " DATASET_ID", summary: "分页查询数据集的" + kind.title, args: 1,
			paged: true, maxPage: 200, items: "data", total: "totalSize", preserve: true,
			columns: columns, enums: enums, empty: "暂无" + kind.title, emptyPage: "当前页无记录",
			value: func(r platform.Record, key string) string {
				text := fieldText(r[key])
				if spec := enums[key]; spec != nil {
					return spec.Label(text)
				}
				return text
			},
			body: func(body map[string]any, _ *cobra.Command, args []string, api *platform.API) (any, error) {
				body["dataSetId"], body["businessId"] = args[0], api.BusinessID()
				if kind.name == "task" {
					body["algorithmId"], body["excludeSpecFlag"] = "", false
					return body, nil
				}
				return map[string]any{"version": "1.0", "meta": map[string]string{"uuid": localstate.NewID()}, "data": body}, nil
			},
		}
		cmd := q.build(options, load)
		cmd.Example = fmt.Sprintf(`# 查询数据集的%[1]s
ml dataset related %[2]s DATASET_ID

# 查询第 2 页，每页 20 条
ml dataset related %[2]s DATASET_ID --page 2 --page-size 20

# 获取%[1]s的紧凑 JSON
ml dataset related %[2]s DATASET_ID --agent`, kind.title, kind.name)
		group.AddCommand(cmd)
	}
	return group
}
