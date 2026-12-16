package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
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
	group := &cobra.Command{Use: "dependency", Short: "查询训练任务的上下游依赖"}
	for _, direction := range []struct {
		name, label, long string
		upper             bool
	}{
		{"up", "上游依赖", "查询指定训练任务的上游依赖任务，最多返回 1000 条。", true},
		{"down", "下游任务", "查询指定训练任务的下游依赖任务，最多返回 1000 条。", false},
	} {
		summary := "查询训练任务的" + direction.label
		cmd := &cobra.Command{Use: direction.name + " TASK_ID", Short: summary, Args: positional(1),
			Long: direction.long}
		outputFlag(cmd)
		cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
			page, payload, err := queryTrainDependencies(cmd.Context(), api, args[0], direction.upper, summary)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if output.IsAgent(out) {
				return output.JSON(out, page.agent())
			}
			if format == "json" {
				return output.JSON(out, payload)
			}
			return page.table(out, direction.label)
		})
		group.AddCommand(cmd)
	}
	return group
}

type trainDependencyPage struct {
	Items         []platform.Record `json:"items"`
	ReturnedCount int               `json:"returnedCount"`
	Total         int               `json:"total"`
	upper         bool
	responseCount int
}

func dependencyMatchesTask(edge platform.Record, taskID string, upper bool) bool {
	if upper {
		return edge.Text("taskId") == taskID
	}
	return edge.Text("depTaskId") == taskID
}

func queryTrainDependencies(ctx context.Context, api *platform.API, taskID string, upper bool, action string) (trainDependencyPage, json.RawMessage, error) {
	page := trainDependencyPage{Items: []platform.Record{}, upper: upper}
	payload, err := api.JSON(ctx, http.MethodPost, "/ai/backend/mtp/dependence/list", nil, map[string]any{
		"taskId": taskID, "taskClass": 0, "businessId": api.BusinessID(), "upper": upper,
		"pageIndex": 1, "pageSize": trainDependencyPageSize,
	})
	if err != nil {
		return page, nil, err
	}
	result, err := platform.Result(payload, action, false)
	if err != nil {
		return page, nil, err
	}
	var total *int
	if json.Unmarshal(result["totalCount"], &total) != nil || total == nil || *total < 0 {
		return page, nil, errors.New("响应缺少有效的 totalCount")
	}
	page.Total = *total
	list := result["dependencies"]
	if page.Total == 0 && (len(list) == 0 || string(list) == "null") {
		return page, payload, nil
	}
	edges, err := responseRecords(result, "dependencies")
	if err != nil {
		return page, nil, err
	}
	page.responseCount = len(edges)
	for _, edge := range edges {
		if dependencyMatchesTask(edge, taskID, upper) {
			page.Items = append(page.Items, edge)
		}
	}
	page.ReturnedCount = len(page.Items)
	return page, payload, nil
}

// relatedItems uses the existing display keys for the task at the other end of each edge.
func (page trainDependencyPage) relatedItems() []platform.Record {
	if page.upper {
		return page.Items
	}
	items := make([]platform.Record, 0, len(page.Items))
	for _, edge := range page.Items {
		item := maps.Clone(edge)
		item["depTaskId"], item["depTaskName"], item["depTaskClass"] = edge["taskId"], edge["taskName"], edge["taskClass"]
		items = append(items, item)
	}
	return items
}

func (page trainDependencyPage) agent() map[string]any {
	fields := agentFields(trainDependencyColumns, nil)
	items := page.relatedItems()
	rows := agentRows(items, trainDependencyColumns)
	for key, spec := range trainDependencyEnums {
		spec.describeField(fields, rows, key)
	}
	return agentTableList(trainDependencyColumns, items, rows, trainDependencyValue, fields, "fixedFirstPage", 1, trainDependencyPageSize, &page.Total)
}

func (page trainDependencyPage) table(out io.Writer, label string) error {
	if page.ReturnedCount == 0 {
		_, err := fmt.Fprintln(out, "暂无"+label)
		return err
	}
	headers, rows := recordTableRows(trainDependencyColumns, page.relatedItems(), trainDependencyValue)
	if err := output.Table(out, headers, rows, len(headers)-1); err != nil {
		return err
	}
	if page.ReturnedCount != page.responseCount {
		_, err := fmt.Fprintf(out, "匹配 %d 条，接口总数 %d 条\n", page.ReturnedCount, page.Total)
		return err
	}
	_, err := fmt.Fprintf(out, "已返回 %d 条，共 %d 条\n", page.ReturnedCount, page.Total)
	return err
}

func trainDependencyValue(item platform.Record, key string) string {
	value := fieldText(item[key])
	if spec, ok := trainDependencyEnums[key]; ok {
		return spec.Label(value)
	}
	return value
}
