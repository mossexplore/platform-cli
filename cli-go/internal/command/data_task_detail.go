package command

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const dataTaskDetailPath = "/ai/backend/mtp/train/data/task/detail"

var dataTaskInfoColumns = []recordColumn{
	{"租户", "businessId"}, {"团队", "teamId"}, {"任务名称", "taskName"},
}

var dataTaskDependencyColumns = append([]recordColumn{
	{trainDependencyColumns[0].title, "taskId"},
	{trainDependencyColumns[1].title, "taskClass"},
	{trainDependencyColumns[2].title, "taskName"},
}, trainDependencyColumns[3:]...)

var dataTaskDependencyEnums = func() map[string]EnumSpec {
	taskClasses := slices.Clone(trainDependencyEnums["depTaskClass"])
	for index, taskClass := range taskClasses {
		if taskClass.Code == "3" {
			taskClasses[index].Label = "数据任务"
		}
	}
	return map[string]EnumSpec{
		"taskClass":         taskClasses,
		"depPeriodType":     trainDependencyEnums["depPeriodType"],
		"depIgnoreFailures": trainDependencyEnums["depIgnoreFailures"],
	}
}()

func newDataTaskDetail(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: "detail TASK_ID", Short: "查询数据任务详情和上下游依赖", Args: positional(1),
		Long: "查询当前业务下的数据任务详情和直接上下游依赖。传入数据任务 ID。"}
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		info, payload, err := queryDataTaskInfo(cmd.Context(), api, args[0], cmd.Short)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if !agentMode(cmd) && format == "json" {
			return output.JSON(out, payload)
		}
		up, down, err := dataTaskDependencies(info)
		if err != nil {
			return err
		}
		if agentMode(cmd) {
			fields := agentFields(dataTaskInfoColumns, dataTaskDependencyFields())
			return agentResult(cmd, map[string]any{
				"taskInfo": agentRecord(info, columnKeys(dataTaskInfoColumns)...),
				"up":       up, "down": down, "fields": fields,
			})
		}
		return renderDataTaskDetail(out, info, up, down)
	})
	return cmd
}

func queryDataTaskInfo(ctx context.Context, api *platform.API, taskID, action string) (platform.Record, json.RawMessage, error) {
	payload, err := api.JSON(ctx, http.MethodPost, dataTaskDetailPath, nil, map[string]any{
		"version": "1.0",
		"meta":    map[string]string{"uuid": localstate.NewID()},
		"data":    map[string]string{"businessId": api.BusinessID(), "taskId": taskID},
	})
	if err != nil {
		return nil, nil, err
	}
	result, err := platform.Result(payload, action, false)
	if err != nil {
		return nil, nil, err
	}
	info := result.Object("data").Object("taskInfo")
	if strings.TrimSpace(info.Text("taskId")) == "" {
		return nil, nil, errors.New("数据任务详情响应缺少有效的 taskInfo.taskId")
	}
	return info, payload, nil
}

func dataTaskDependencies(info platform.Record) ([]platform.Record, []platform.Record, error) {
	taskID := strings.TrimSpace(info.Text("taskId"))
	up, down := []platform.Record{}, []platform.Record{}
	config := info.Object("dependConfig")
	if config == nil && len(info["dependConfig"]) > 0 && string(info["dependConfig"]) != "null" {
		return nil, nil, errors.New("数据任务详情响应包含无效的 dependConfig")
	}
	if raw := config["dependencies"]; len(raw) == 0 || string(raw) == "null" {
		return up, down, nil
	}
	edges, err := responseRecords(config, "dependencies")
	if err != nil {
		return nil, nil, err
	}
	dependencyKeys := columnKeys(dataTaskDependencyColumns)
	for _, edge := range edges {
		if dependencyMatchesTask(edge, taskID, true) {
			row := agentRecord(edge, dependencyKeys[3:]...)
			for index, column := range trainDependencyColumns[:3] {
				if raw := edge[column.key]; hasAgentValue(raw) {
					row[dependencyKeys[index]] = raw
				}
			}
			up = append(up, row)
		}
		if dependencyMatchesTask(edge, taskID, false) {
			down = append(down, agentRecord(edge, dependencyKeys...))
		}
	}
	return up, down, nil
}

func renderDataTaskDetail(out io.Writer, info platform.Record, up, down []platform.Record) error {
	if err := output.WriteSectionHeading(out, "基本信息", 1); err != nil {
		return err
	}
	fields := make(output.Fields, 0, len(dataTaskInfoColumns))
	for _, column := range dataTaskInfoColumns {
		fields = append(fields, output.Field{Key: column.title, Value: fieldText(info[column.key])})
	}
	if err := fields.Table(out); err != nil {
		return err
	}
	if err := output.WriteSectionHeading(out, "上下游依赖", 2); err != nil {
		return err
	}
	for index, section := range []struct {
		title string
		rows  []platform.Record
	}{{"上游依赖", up}, {"下游依赖", down}} {
		if err := output.WriteSectionHeading(out, section.title, 2, index+1); err != nil {
			return err
		}
		if err := renderDataTaskDependencies(out, section.title, section.rows); err != nil {
			return err
		}
	}
	return nil
}

func dataTaskDependencyValue(row platform.Record, key string) string {
	switch key {
	case "depPeriodStepLen":
		if fieldText(row["depPeriodType"]) == "0" {
			return "-"
		}
	case "service", "subDataZoneId":
		if fieldText(row["taskClass"]) != "2" {
			return "-"
		}
	}
	value := fieldText(row[key])
	if spec := dataTaskDependencyEnums[key]; spec != nil {
		return spec.Label(value)
	}
	return value
}
