package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const trainDependencyPageSize = 1000

var trainDependencyColumns = []recordColumn{
	{"任务ID", "depTaskId"}, {"任务类型", "depTaskClass"}, {"任务", "depTaskName"},
	{"依赖类型", "depPeriodType"}, {"依赖周期步长", "depPeriodStepLen"}, {"是否忽略错误", "depIgnoreFailures"},
	{"DataOps子数据域名称", "service"}, {"子数据域ID", "subDataZoneId"},
}

var trainDependencyEnums = map[string]EnumSpec{
	"depTaskClass": {
		{Code: "0", Label: "任务"},
		{Code: "1", Label: "任务组"},
		{Code: "2", Label: "DataOps任务"},
		{Code: "3", Label: "数据类型"},
	},
	"depPeriodType": {
		{Code: "0", Label: "普通依赖"},
		{Code: "1", Label: "全周期依赖"},
		{Code: "2", Label: "T-N依赖"},
		{Code: "3", Label: "T+N依赖"},
	},
	"depIgnoreFailures": {
		{Code: "false", Label: "不忽略错误"},
		{Code: "true", Label: "忽略错误"},
	},
}

func newTrainDependency(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "dependency", Short: "训练任务依赖查询"}
	for _, direction := range []struct {
		name, label string
		upper       bool
	}{
		{"up", "上游依赖", true},
		{"down", "下游任务", false},
	} {
		summary := "查询训练任务的" + direction.label
		cmd := &cobra.Command{Use: direction.name + " TASK_ID", Short: summary, Args: positional(1),
			Long: summary + "。传入训练任务 ID，固定查询第 1 页，每页 1000 条。"}
		outputFlag(cmd)
		cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
			payload, err := api.JSON(cmd.Context(), http.MethodPost, "/ai/backend/mtp/dependence/list", nil, map[string]any{
				"taskId": args[0], "taskClass": 0, "businessId": api.BusinessID(), "upper": direction.upper,
				"pageIndex": 1, "pageSize": trainDependencyPageSize,
			})
			if err != nil {
				return err
			}
			result, err := platform.Result(payload, summary, false)
			if err != nil {
				return err
			}
			items, err := responseRecords(result, "dependencies")
			if err != nil {
				return err
			}
			var total *int
			if json.Unmarshal(result["totalCount"], &total) != nil || total == nil || *total < 0 {
				return errors.New("响应缺少有效的 totalCount")
			}
			out := cmd.OutOrStdout()
			if output.IsAgent(out) {
				fields := agentFields(trainDependencyColumns, nil)
				rows := agentRows(items, trainDependencyColumns)
				for key, spec := range trainDependencyEnums {
					spec.describeField(fields, rows, key)
				}
				return output.JSON(out, output.AgentList(rows, fields, "fixedFirstPage", 1, trainDependencyPageSize, total))
			}
			if format == "json" {
				return output.JSON(out, payload)
			}
			if len(items) == 0 && *total == 0 {
				_, err := fmt.Fprintln(out, "暂无"+direction.label)
				return err
			}
			headers, rows := recordTableRows(trainDependencyColumns, items, trainDependencyValue)
			if err := output.Table(out, headers, rows, len(headers)-1); err != nil {
				return err
			}
			_, err = fmt.Fprintf(out, "已返回 %d 条，共 %d 条\n", len(items), *total)
			return err
		})
		group.AddCommand(cmd)
	}
	return group
}

func trainDependencyValue(item platform.Record, key string) string {
	value := fieldText(item[key])
	if spec, ok := trainDependencyEnums[key]; ok {
		return spec.Label(value)
	}
	return value
}
