package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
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
	cmd := &cobra.Command{Use: "list", Short: "分页查询持续训练列表", Args: positional(0),
		Annotations: map[string]string{"platform": "wiserec"}}
	cmd.Example = `# 按名称查询持续训练
ml model-build ct list --name EXPERIMENT_NAME

# 查询指定创建者的流式持续训练
ml model-build ct list --creator USER --type streaming`
	page, pageSize := pagination(cmd, 10, continuousTrainingMaxPageSize)
	name := cmd.Flags().String("name", "", "持续训练名称")
	creator := cmd.Flags().String("creator", "", "创建者账号")
	updater := cmd.Flags().String("updater", "", "修改者账号")
	types := continuousTrainingTypes.allFilters()
	typeHelp := types.labeledInputs()
	trainingType := cmd.Flags().String("type", "", "")
	setOptionHelp(cmd, "type", "持续训练类型", typeHelp...)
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
		if err := api.RequireRelatedCommand(cmd.Context(), localstate.LegacyContinuousList); err != nil {
			return err
		}
		query := continuousTrainingQuery(api.BusinessID(), *name, *page, *pageSize)
		query.Set("experimentType", apiType)
		query.Set("creator", *creator)
		query.Set("updater", *updater)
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
			return agentResult(cmd, continuousTrainingAgentList(items, "paged", *page, *pageSize, total))
		}
		if format == "json" {
			return output.JSON(out, raw)
		}
		if len(items) == 0 {
			_, err := fmt.Fprintln(out, "暂无持续训练记录")
			return err
		}
		if err := renderContinuousTrainingTable(out, items); err != nil {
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

func continuousTrainingQuery(businessID, name string, page, size int) url.Values {
	return url.Values{
		"businessId": {businessID}, "pageIndex": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(size)},
		"experimentNameRef": {name}, "experimentType": {""}, "creator": {""}, "updater": {""},
		"projectId": {""}, "aimodule": {""},
	}
}

func findContinuousTrainingByName(ctx context.Context, api *platform.API, name string) ([]platform.Record, error) {
	if err := api.RequireRelatedCommand(ctx, "model-build ct list"); err != nil {
		return nil, err
	}
	if err := api.RequireRelatedCommand(ctx, localstate.LegacyContinuousList); err != nil {
		return nil, err
	}
	const size = continuousTrainingMaxPageSize
	query := continuousTrainingQuery(api.BusinessID(), name, 1, size)
	var matches []platform.Record
	seenIDs := make(map[string]bool)
	seenPages := make(map[string]bool)
	var returned int
	for page := 1; ; page++ {
		query.Set("pageIndex", strconv.Itoa(page))
		raw, err := api.JSON(ctx, http.MethodGet, continuousTrainingListPath, query, nil)
		if err != nil {
			return nil, err
		}
		result, err := platform.Result(raw, "查询持续训练列表", false)
		if err != nil {
			return nil, err
		}
		rows, err := responseRecords(result, "data")
		if err != nil {
			return nil, err
		}
		total := continuousTrainingTotal(result["total"], page, size, len(rows))
		pageData := string(result["data"])
		if seenPages[pageData] || (len(rows) == 0 && total != nil && returned < *total) {
			return nil, errors.New("持续训练列表分页结果不完整或重复，无法确认唯一的持续训练")
		}
		seenPages[pageData] = true
		for _, row := range rows {
			id := strings.TrimSpace(row.Text("experimentId"))
			if row.Text("experimentName") == name && id != "" && !seenIDs[id] {
				seenIDs[id] = true
				matches = append(matches, row)
			}
		}
		returned += len(rows)
		if (total != nil && returned >= *total) || (total == nil && len(rows) < size) {
			return matches, nil
		}
	}
}

func continuousTrainingAgentList(items []platform.Record, mode string, page, size int, total *int) map[string]any {
	rows := agentRows(items, continuousTrainingColumns)
	fields := agentFields(continuousTrainingColumns, nil)
	continuousTrainingTypes.describeField(fields, rows, "experimentType")
	continuousTrainingTrafficTypes.describeField(fields, rows, "trafficType")
	continuousTrainingSchedule.describeField(fields, rows, "cronIntervalStartFlag")
	return output.AgentList(rows, fields, mode, page, size, total)
}

func renderContinuousTrainingTable(out io.Writer, items []platform.Record) error {
	headers, rows := recordTableRows(continuousTrainingColumns, items, continuousTrainingValue)
	return output.ColoredTable(out, headers, rows, func(row, column int) string {
		if continuousTrainingColumns[column].key == "cronIntervalStartFlag" {
			return continuousTrainingSchedule.Color(continuousScheduleCode(items[row]))
		}
		return ""
	})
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
