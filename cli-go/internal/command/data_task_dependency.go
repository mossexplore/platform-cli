package command

import (
	"fmt"
	"io"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func newDataTaskDependency(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "dependency", Short: "数据任务依赖查询"}
	for _, direction := range []struct {
		name, label string
	}{
		{"up", "上游依赖"},
		{"down", "下游依赖"},
	} {
		summary := "查询数据任务的" + direction.label
		cmd := &cobra.Command{Use: direction.name + " TASK_ID", Short: summary, Args: positional(1),
			Long: summary + "。传入数据任务 ID，返回当前业务中的直接依赖。"}
		outputFlag(cmd)
		cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
			info, _, err := queryDataTaskInfo(cmd.Context(), api, args[0], summary)
			if err != nil {
				return err
			}
			up, down, err := dataTaskDependencies(info)
			if err != nil {
				return err
			}
			items := up
			if direction.name == "down" {
				items = down
			}
			if agentMode(cmd) {
				return agentResult(cmd, output.AgentList(items, dataTaskDependencyFields(), "unpaged", 0, 0, nil))
			}
			out := cmd.OutOrStdout()
			if format == "json" {
				return output.JSON(out, map[string]any{"items": items})
			}
			return renderDataTaskDependencies(out, direction.label, items)
		})
		group.AddCommand(cmd)
	}
	return group
}

func dataTaskDependencyFields() map[string]string {
	fields := agentFields(dataTaskDependencyColumns, nil)
	for key, spec := range dataTaskDependencyEnums {
		fields[key] = spec.FieldDesc(fields[key])
	}
	return fields
}

func renderDataTaskDependencies(out io.Writer, label string, items []platform.Record) error {
	if len(items) == 0 {
		_, err := fmt.Fprintln(out, "暂无"+label)
		return err
	}
	headers, rows := recordTableRows(dataTaskDependencyColumns, items, dataTaskDependencyValue)
	return output.Table(out, headers, rows, len(headers)-1)
}
