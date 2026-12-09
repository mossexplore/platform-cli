package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const continuousTrainingListPath = "/ai/backend/continuous/train"
const continuousTrainingMaxPageSize = 100

var continuousTrainingTypes = EnumSpec{
	{Code: "batch", Label: "批式"},
	{Code: "streaming", Label: "流式"},
}

var continuousTrainingTrafficTypes = EnumSpec{
	{Code: "EXPERIMENT", Label: "实验流量"},
	{Code: "MAIN", Label: "主流量"},
}

var continuousTrainingSchedule = EnumSpec{
	{Code: "true", Label: "调度启动", Color: "green"},
	{Code: "false", Label: "调度停止", Color: "yellow"},
}

var continuousTrainingColumns = []recordColumn{
	{"持续训练ID", "experimentId"}, {"持续训练名称", "experimentName"}, {"类型", "experimentType"},
	{"流量类型", "trafficType"}, {"创建者", "creator"}, {"修改者", "updater"},
	{"创建时间", "createTime"}, {"更新时间", "updateTime"}, {"调度状态", "cronIntervalStartFlag"},
	{"描述", "description"}, {"链路关系", "experimentRelation"},
}

func newContinuousTrainingList(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: "list", Short: "分页查询持续训练", Args: positional(0),
		Annotations: map[string]string{"platform": "wiserec"}}
	page, pageSize := pagination(cmd)
	cmd.Flags().Lookup("page-size").Usage += fmt.Sprintf("，最多 %d 条", continuousTrainingMaxPageSize)
	name := cmd.Flags().String("name", "", "按持续训练名称查询")
	creator := cmd.Flags().String("creator", "", "按创建者查询")
	updater := cmd.Flags().String("updater", "", "按修改者查询")
	types := continuousTrainingTypes.allFilters()
	typeLabels := make([]string, 0, len(types))
	for _, option := range types {
		typeLabels = append(typeLabels, option.Input+"（"+option.Label+"）")
	}
	typeHelp := strings.Join(typeLabels, "、")
	trainingType := cmd.Flags().String("type", "", "按类型查询，支持 "+typeHelp)
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
		if *page < 1 {
			return usageError{errors.New("--page 必须为正整数")}
		}
		if *pageSize < 1 || *pageSize > continuousTrainingMaxPageSize {
			return usageError{fmt.Errorf("--page-size 必须在 1 到 %d 之间", continuousTrainingMaxPageSize)}
		}
		apiType := ""
		if cmd.Flags().Changed("type") {
			filter, ok := types.find(strings.TrimSpace(*trainingType))
			if !ok {
				return usageError{fmt.Errorf("--type 仅支持 %s", typeHelp)}
			}
			apiType = filter.APICode
		}
		query := url.Values{
			"businessId": {api.BusinessID()}, "pageIndex": {strconv.Itoa(*page)}, "pageSize": {strconv.Itoa(*pageSize)},
			"experimentNameRef": {*name}, "experimentType": {apiType}, "creator": {*creator}, "updater": {*updater},
			"projectId": {""}, "aimodule": {""},
		}
		raw, err := api.JSON(cmd.Context(), http.MethodGet, continuousTrainingListPath, query, nil)
		if err != nil {
			return err
		}
		result, err := platform.Result(raw, cmd.Short, false)
		if err != nil {
			return err
		}
		items, err := responseRecords(result, "data")
		if err != nil {
			return err
		}
		total := continuousTrainingTotal(result["total"], *page, *pageSize, len(items))
		out := cmd.OutOrStdout()
		if agentMode(cmd) {
			rows := agentRows(items, continuousTrainingColumns)
			fields := agentFields(continuousTrainingColumns, nil)
			continuousTrainingTypes.describeField(fields, rows, "experimentType")
			continuousTrainingTrafficTypes.describeField(fields, rows, "trafficType")
			continuousTrainingSchedule.describeField(fields, rows, "cronIntervalStartFlag")
			return agentResult(cmd, output.AgentList(rows, fields, "paged", *page, *pageSize, total))
		}
		if format == "json" {
			return output.JSON(out, raw)
		}
		if len(items) == 0 {
			_, err := fmt.Fprintln(out, "暂无持续训练记录")
			return err
		}
		headers, rows := recordTableRows(continuousTrainingColumns, items, continuousTrainingValue)
		if err := output.ColoredTable(out, headers, rows, func(row, column int) string {
			if continuousTrainingColumns[column].key == "cronIntervalStartFlag" {
				return continuousTrainingSchedule.Color(continuousScheduleCode(items[row]))
			}
			return ""
		}); err != nil {
			return err
		}
		if total != nil {
			_, err := fmt.Fprintf(out, "第 %d 页 · 每页 %d 条 · 共 %d 条\n", *page, *pageSize, *total)
			return err
		}
		_, err = fmt.Fprintf(out, "第 %d 页 · 本页 %d 条\n", *page, len(items))
		return err
	})
	return cmd
}

func continuousTrainingTotal(raw json.RawMessage, page, pageSize, returned int) *int {
	var total *int
	if json.Unmarshal(raw, &total) != nil || total == nil || *total < 0 {
		return nil
	}
	// The total must cover both this page's offset and the returned rows.
	if returned > 0 && (*total < returned || page-1 > (*total-returned)/pageSize) {
		return nil
	}
	return total
}

func continuousScheduleCode(row platform.Record) string {
	return strconv.FormatBool(string(row["cronIntervalStartFlag"]) == "true")
}

func continuousTrainingValue(row platform.Record, key string) string {
	switch key {
	case "experimentType":
		return continuousTrainingTypes.Label(fieldText(row[key]))
	case "trafficType":
		return continuousTrainingTrafficTypes.Label(fieldText(row[key]))
	case "cronIntervalStartFlag":
		return continuousTrainingSchedule.Label(continuousScheduleCode(row))
	default:
		return catalogValue(row, key)
	}
}
