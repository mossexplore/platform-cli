package command

import (
	"errors"
	"fmt"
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
		payload, err := api.JSON(cmd.Context(), http.MethodPost, dataTaskDetailPath, nil, map[string]any{
			"version": "1.0",
			"meta":    map[string]string{"uuid": localstate.NewID()},
			"data":    map[string]string{"businessId": api.BusinessID(), "taskId": args[0]},
		})
		if err != nil {
			return err
		}
		result, err := platform.Result(payload, cmd.Short, false)
		if err != nil {
			return err
		}
		info := result.Object("data").Object("taskInfo")
		taskID := strings.TrimSpace(info.Text("taskId"))
		if taskID == "" {
			return errors.New("数据任务详情响应缺少有效的 taskInfo.taskId")
		}
		out := cmd.OutOrStdout()
		if !agentMode(cmd) && format == "json" {
			return output.JSON(out, payload)
		}
		up, down, err := dataTaskDependencies(info, taskID)
		if err != nil {
			return err
		}
		if agentMode(cmd) {
			fields := agentFields(dataTaskDependencyColumns, agentFields(dataTaskInfoColumns, nil))
			for key, spec := range dataTaskDependencyEnums {
				fields[key] = spec.FieldDesc(fields[key])
			}
			return agentResult(cmd, map[string]any{
				"taskInfo": agentRecord(info, columnKeys(dataTaskInfoColumns)...),
				"up":       up, "down": down, "fields": fields,
			})
		}
		return renderDataTaskDetail(out, info, up, down)
	})
	return cmd
}

func dataTaskDependencies(info platform.Record, taskID string) ([]platform.Record, []platform.Record, error) {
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
		if edge.Text("taskId") == taskID {
			row := agentRecord(edge, dependencyKeys[3:]...)
			for index, column := range trainDependencyColumns[:3] {
				if raw := edge[column.key]; hasAgentValue(raw) {
					row[dependencyKeys[index]] = raw
				}
			}
			up = append(up, row)
		}
		if edge.Text("depTaskId") == taskID {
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
		if len(section.rows) == 0 {
			if _, err := fmt.Fprintln(out, "暂无"+section.title); err != nil {
				return err
			}
			continue
		}
		headers, rows := recordTableRows(dataTaskDependencyColumns, section.rows, dataTaskDependencyValue)
		if err := output.Table(out, headers, rows, len(headers)-1); err != nil {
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
