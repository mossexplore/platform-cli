package command

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func (scope executionScope) logShow(options Options, load loadConfig) *cobra.Command {
	title := scope.describe("查看", "执行链路节点日志")
	cmd := &cobra.Command{
		Use: "show JOB_ID NODE_JOB_ID", Short: title,
		Long:        title + "。\n\n从执行详情中复制节点的作业 ID。默认查看最后一页，每页最多 5000 行。多个 Pod 时使用第一个 Pod 的日志统计。",
		Annotations: map[string]string{"platform": "wiserec", "text_output": "true"},
		Example: fmt.Sprintf(`# 查看节点最后一页日志
ml %[1]s logs show JOB_ID NODE_JOB_ID

# 每页 1000 行，查看第 2 页日志
ml %[1]s logs show JOB_ID NODE_JOB_ID --page 2 --page-size 1000

# 获取节点日志的紧凑 JSON
ml %[1]s logs show JOB_ID NODE_JOB_ID --agent`, scope),
	}
	page, size := addHistoryLogFlags(cmd)
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) != 2 {
			return usageError{errors.New("请提供执行记录 ID 和节点作业 ID")}
		}
		if err := validateContinuousJobID(cmd, args[:1]); err != nil {
			return err
		}
		args[1] = strings.TrimSpace(args[1])
		return validatePagination(*page, *size, trainLogMaxLines)
	}
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		execID, jobID := args[0], args[1]
		if jobID == "" || jobID == "null" {
			return continuousLogWarning(cmd, format, execID, jobID, "无日志")
		}
		ctx := cmd.Context()
		if err := api.RequireRelatedCommand(ctx, string(scope)+" detail"); err != nil {
			return err
		}
		result, err := scope.graph(ctx, api, execID)
		if err != nil {
			return err
		}
		nodes, err := responseRecords(result.Object("data"), "nodes")
		if err != nil {
			return err
		}
		var target platform.Record
		for _, node := range nodes {
			if strings.TrimSpace(node.Text("jobId")) != jobID {
				continue
			}
			if target != nil {
				return fmt.Errorf("多个节点使用相同的作业 ID，无法确定目标节点：%s", jobID)
			}
			target = node
		}
		if target == nil {
			return fmt.Errorf("当前执行记录中未找到作业 ID 为 %s 的节点", jobID)
		}
		if warning := continuousLogUnsupported(target); warning != "" {
			return continuousLogWarning(cmd, format, execID, jobID, warning)
		}
		if err := api.RequireRelatedCommand(ctx, "train history logs show"); err != nil {
			return err
		}
		return showHistoryLog(cmd, api, jobID, historyLogRequestedPage(cmd, *page), int64(*size), format)
	})
	return cmd
}

func continuousLogUnsupported(node platform.Record) string {
	// 日落任务优先于节点类型。两组字段各自独立匹配。
	for _, key := range []string{"category", "nodeCategory"} {
		switch node.Text(key) {
		case "train_fi", "train_fi_sync_hdfs", "train_fi_data_monitor", "train_spark",
			"streaming_feature", "feature_generate", "feature_evaluation", "feature_improve",
			"work_flow", "feature-push", "data-preproc", "generate_samples", "sample-monitor", "online_storage":
			return ""
		}
	}
	types := []string{node.Text("nodeType"), node.Text("taskType")}
	if slices.Contains(types, "experiment_task") {
		return ""
	}
	for _, kind := range types {
		switch kind {
		case "feature_replenish", "feature_assembly", "label_assembly", "sample_offline", "sample_realtime":
			return "暂未支持查询DPP日志"
		}
	}
	if slices.Contains(types, "data_sync") {
		return "暂未支持查询数据同步任务日志"
	}
	if slices.Contains(types, "feature_data") {
		return "暂未支持查询DataOps任务日志"
	}
	return "不支持查询任务日志"
}

func continuousLogWarning(cmd *cobra.Command, format, execID, jobID, message string) error {
	result := map[string]any{"experimentJobId": execID, "jobId": jobID, "supported": false, "message": message}
	if agentMode(cmd) {
		return agentResult(cmd, result)
	}
	if format == "json" {
		return output.JSON(cmd.OutOrStdout(), result)
	}
	_, err := fmt.Fprintln(cmd.ErrOrStderr(), "[警告]", message)
	return err
}
