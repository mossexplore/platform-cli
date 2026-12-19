package command

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func newTrain(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "train", Short: "管理训练任务、执行实例与日志"}
	instance := &cobra.Command{Use: "instance", Short: "查询训练任务运行中执行实例与日志"}
	history := &cobra.Command{Use: "history", Short: "查询训练任务历史执行记录与日志"}
	config := &cobra.Command{Use: "config", Short: "导出与更新训练任务自定义参数"}

	list := newTrainTaskList(options, load)
	instanceList := trainListCommand("list TASK_ID", "分页查询训练任务运行中执行实例", 1, options, load,
		func(ctx context.Context, api *platform.API, _ *cobra.Command, args []string, page, size int) (platform.Page, string, string, error) {
			task, err := api.TrainTask(ctx, args[0])
			if err != nil {
				return platform.Page{}, "", "", err
			}
			sortField := "createTime"
			if platform.IsPeriodicTrainTask(task) {
				sortField = "periodDate"
			}
			value, err := api.TrainInstances(ctx, task, page, size, sortField)
			return value, fmt.Sprintf("任务：%s · %s", task.Text("taskName"), args[0]), task.Text("taskType"), err
		}, trainInstanceColumns, "暂无执行实例")
	var latestFlag, historySortField, historySortOrder string
	var historyStatuses []string
	historyList := trainListCommand("list TASK_ID", "分页查询训练任务执行记录", 1, options, load,
		func(ctx context.Context, api *platform.API, _ *cobra.Command, args []string, page, size int) (platform.Page, string, string, error) {
			effectiveSortField := historySortField
			if effectiveSortField == "" || effectiveSortField == "periodDate" || effectiveSortField == "createTime" {
				task, err := api.TrainTask(ctx, args[0])
				if err != nil {
					return platform.Page{}, "", "", err
				}
				periodic := platform.IsPeriodicTrainTask(task)
				switch effectiveSortField {
				case "":
					if periodic {
						effectiveSortField = "periodDate"
					} else {
						effectiveSortField = "createTime"
					}
				case "periodDate":
					if !periodic {
						return platform.Page{}, "", "", usageError{errors.New("非周期任务不支持按 periodDate 排序，请使用 createTime")}
					}
				case "createTime":
					if periodic {
						return platform.Page{}, "", "", usageError{errors.New("周期任务不支持按 createTime 排序，请使用 periodDate")}
					}
				}
			}
			value, err := api.TrainHistory(ctx, args[0], platform.TrainHistoryQuery{
				Page:       page,
				Size:       size,
				LatestFlag: latestFlag,
				SortField:  effectiveSortField,
				SortOrder:  historySortOrder,
				Statuses:   historyStatuses,
			})
			return value, "任务 ID：" + args[0], "", err
		}, trainHistoryColumns, "暂无执行记录")
	historyList.Flags().StringVar(&latestFlag, "latest-flag", "true", "")
	statusInputs := trainHistoryFilters.inputs()
	historyList.Flags().StringArrayVar(&historyStatuses, "status", nil, "")
	historyList.Flags().StringVar(&historySortField, "sort-field", "", "")
	historyList.Flags().StringVar(&historySortOrder, "sort-order", "descend", "")
	setOptionHelp(historyList, "latest-flag", "执行记录范围", "true 仅最新实例", "all 包含历史实例")
	setOptionHelp(historyList, "status", "执行记录状态，可重复指定", trainHistoryFilters.labeledInputs()...)
	setOptionHelp(historyList, "sort-field", "排序字段，省略时周期任务默认 periodDate、非周期任务默认 createTime",
		"fileSize 大小", "checkTime 检查时间", "createTime 创建时间（仅非周期任务）", "periodDate 周期日期（仅周期任务）", "statusTime 结束时间")
	setOptionHelp(historyList, "sort-order", "排序方向", listSortOrders.labeledInputs()...)
	historyList.Example = "# 查询任务最新执行记录\nml train history list TASK_ID\n\n" +
		"# 查询包含历史实例在内的失败记录\nml train history list TASK_ID --latest-flag all --status FAILED"
	historyList.Args = func(cmd *cobra.Command, args []string) error {
		if latestFlag != "true" && latestFlag != "all" {
			return usageError{errors.New("--latest-flag 仅支持 true 或 all")}
		}
		if historySortOrder != "ascend" && historySortOrder != "descend" {
			return usageError{errors.New("--sort-order 仅支持 ascend 或 descend")}
		}
		switch historySortField {
		case "", "fileSize", "checkTime", "createTime", "periodDate", "statusTime":
		default:
			return usageError{errors.New("--sort-field 仅支持 fileSize、checkTime、createTime、periodDate 或 statusTime")}
		}
		deduped := make([]string, 0, len(historyStatuses))
		seen := map[string]bool{}
		for _, item := range historyStatuses {
			option, ok := trainHistoryFilters.find(strings.TrimSpace(item))
			if !ok {
				last := len(statusInputs) - 1
				return usageError{fmt.Errorf("--status 仅支持 %s 或 %s", strings.Join(statusInputs[:last], "、"), statusInputs[last])}
			}
			status := option.APICode
			if !seen[status] {
				seen[status] = true
				deduped = append(deduped, status)
			}
		}
		historyStatuses = deduped
		return positional(1)(cmd, args)
	}

	detail := &cobra.Command{Use: "detail TASK_ID", Short: "查询训练任务详情", Args: positional(1)}
	detail.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		result, err := api.TrainDetail(cmd.Context(), args[0], "", false)
		if err != nil {
			return err
		}
		return renderTrainDetail(cmd.OutOrStdout(), result, format)
	})
	outputFlag(detail)

	historyDetail := &cobra.Command{Use: "detail TASK_ID JOB_ID", Short: "查询执行记录详情及分布式角色列表", Args: positional(2)}
	historyDetail.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		record, err := api.TrainHistoryRecord(cmd.Context(), args[0], args[1], "true")
		if err != nil {
			return err
		}
		if agentMode(cmd) {
			r := agentRecord(record, columnKeys(trainHistoryColumns, "taskId")...)
			if err := agentHistory(record, r); err != nil {
				return err
			}
			return agentResult(cmd, r)
		}
		return renderTrainHistoryDetail(cmd.OutOrStdout(), record, args[0], args[1], format)
	})
	outputFlag(historyDetail)
	history.AddCommand(historyList, historyDetail, newTrainLogs(options, load, true))
	instance.AddCommand(instanceList, newTrainLogs(options, load, false))
	config.AddCommand(newTrainUpdate(options, load), newTrainExport(options, load))
	group.AddCommand(instance, history, config, list, detail, newUnifiedTrainLogs(options, load), newTrainDependency(options, load))
	group.AddCommand(newTrainStart(options, load), newTrainDelete(options, load), newTrainCancel(options, load), newTrainClone(options, load))
	return group
}

type queryTrainPage func(context.Context, *platform.API, *cobra.Command, []string, int, int) (platform.Page, string, string, error)

func trainListCommand(use, short string, argsCount int, options Options, load loadConfig, query queryTrainPage, cols []recordColumn, empty string) *cobra.Command {
	cmd := &cobra.Command{Use: use, Short: short, Args: positional(argsCount)}
	page, size := pagination(cmd, 10, platform.TrainMaxPageSize)
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		result, heading, taskType, err := query(cmd.Context(), api, cmd, args, *page, *size)
		if err != nil {
			return err
		}
		total := checkedPageTotal(&result.Count, result.PageIndex, result.PageSize, len(result.Items))
		group := cmd.Parent().Name()
		statusKey, statusSpec := "jobStatus", continuousNodeStatuses
		switch group {
		case "instance":
			statusKey, statusSpec = "status", trainInstanceStatus
		case "history":
			statusKey, statusSpec = "status", trainStatus
		}
		if agentMode(cmd) {
			columns := allBusinessColumns(cols, allBusinessRequested(cmd))
			rows := agentRows(result.Items, columns)
			fields := agentFields(columns, nil)
			fields[statusKey] = statusSpec.FieldDesc(fields[statusKey])
			now := time.Now()
			switch group {
			case "instance":
				fields["jobType"] = "作业类型"
				hasRoles := false
				for i, r := range result.Items {
					ok, err := agentInstance(r, rows[i], taskType, now)
					if err != nil {
						return err
					}
					hasRoles = hasRoles || ok
				}
				if hasRoles {
					fields["roleJobInfo"] = "分布式角色列表"
					for _, col := range trainRoles {
						fields["roleJobInfo."+col.key] = col.title
					}
					fields["roleJobInfo.status"] = statusSpec.FieldDesc(fields["roleJobInfo.status"])
				}
			case "history":
				fields["jobType"] = "作业类型"
				fields["plogReady"] = "普通作业的 plog 是否已就绪"
				fields["roleJobInfo"] = "分布式角色列表"
				fields["roleJobInfo.plogReady"] = "该角色的 plog 是否已就绪"
				for _, col := range trainRoles {
					fields["roleJobInfo."+col.key] = col.title
				}
				fields["roleJobInfo.status"] = statusSpec.FieldDesc(fields["roleJobInfo.status"])
				for i, r := range result.Items {
					if err := agentHistory(r, rows[i]); err != nil {
						return err
					}
				}
			}
			value := trainPageFormatter(map[string]EnumSpec{statusKey: statusSpec}, group == "instance", now)
			return agentResult(cmd, agentTableList(columns, result.Items, rows, value, fields, "paged", result.PageIndex, result.PageSize, total))
		}
		if format == "json" {
			return output.JSON(cmd.OutOrStdout(), result)
		}
		return renderTrainPage(cmd.OutOrStdout(), result, total, heading, allBusinessColumns(cols, allBusinessRequested(cmd)), empty, map[string]EnumSpec{statusKey: statusSpec}, group == "instance")
	})
	return cmd
}

func newTrainStart(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: "start TASK_ID", Short: "立即启动指定训练任务并返回作业 ID", Args: positional(1)}
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		jobID, err := api.StartTrain(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		if agentMode(cmd) {
			return agentResult(cmd, map[string]string{"taskId": args[0], "jobId": jobID})
		}
		if jobID == "" {
			err = output.WriteWarningLine(cmd.ErrOrStderr(), "训练任务执行成功，但接口未返回有效 jobId，请查询执行记录确认。")
		} else {
			_, err = fmt.Fprintln(cmd.ErrOrStderr(), "[成功] 训练任务执行成功，jobId："+jobID)
		}
		return err
	})
	return cmd
}

func newTrainDelete(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete TASK_ID",
		Short: "软删除当前业务下的训练任务",
		Long:  "软删除当前业务下的指定训练任务（默认需确认，--yes 仅跳过普通提示）。",
		Args:  positional(1),
	}
	cmd.Flags().BoolP("yes", "y", false, "跳过普通确认，不能跳过环境要求的人工确认")
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		task, err := api.TrainTask(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "待删除训练任务：%s · %s（团队 %s）\n", task.Text("taskName"), args[0], loginValue(task.Text("teamId")))
		ok, err := approvePlan(cmd, api, "确认软删除此任务？", platform.Plan{Title: "软删除训练任务", Target: args[0], Impact: task.Text("taskName") + "，将软删除当前业务下的任务"})
		if !ok || err != nil {
			if err == nil && agentMode(cmd) {
				return agentResult(cmd, map[string]string{"status": "cancelled"})
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "已取消操作")
			return err
		}
		if err := api.DeleteTrain(cmd.Context(), task); err != nil {
			return err
		}
		if agentMode(cmd) {
			return agentResult(cmd, map[string]string{"taskId": args[0], "status": "deleted"})
		}
		_, err = fmt.Fprintln(cmd.ErrOrStderr(), "[成功] 删除训练任务"+args[0]+"成功")
		return err
	})
	return cmd
}

func newTrainCancel(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cancel TASK_ID",
		Short: "取消训练任务下正在执行或排队中的全部实例",
		Long:  "取消指定训练任务下所有正在执行或排队中的实例（默认需确认，--yes 仅跳过普通提示）。",
		Args:  positional(1),
	}
	cmd.Flags().BoolP("yes", "y", false, "跳过普通确认，不能跳过环境要求的人工确认")
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		ctx := cmd.Context()
		task, err := api.TrainTask(ctx, args[0])
		if err != nil {
			return err
		}
		items, err := api.AllTrainInstances(ctx, task)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			api.NoTarget()
			return errors.New("没有正在执行的任务，无法取消任务执行")
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "训练任务 %s 有 %d 个执行实例待取消。\n", args[0], len(items))
		plan := platform.Plan{Title: "取消训练任务", Target: args[0], Impact: fmt.Sprintf("将取消 %d 个执行实例", len(items))}
		for _, item := range items {
			id := item.Text("jobId")
			if api.Controlled() && strings.TrimSpace(id) == "" {
				return errors.New("执行实例缺少 ID，无法核对范围")
			}
			plan.Items = append(plan.Items, strings.TrimSpace(item.Text("status")+" "+id))
		}
		ok, err := approvePlan(cmd, api, "确认逐个取消全部执行实例？", plan)
		if !ok || err != nil {
			if err == nil && agentMode(cmd) {
				return agentResult(cmd, map[string]string{"status": "cancelled"})
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "已取消操作")
			return err
		}
		failed := 0
		var outcomes []map[string]any
		for index, item := range items {
			if err := ctx.Err(); err != nil {
				return err
			}
			description, err := api.CancelTrainInstance(ctx, args[0], item)
			if api.Controlled() && err != nil {
				return fmt.Errorf("已取消 %d 个实例，当前实例 %s 未确认，后续操作已停止：%w", index, item.Text("jobId"), err)
			}
			api.CountItem(err == nil)
			if agentMode(cmd) {
				itemResult := map[string]any{"jobId": item.Text("jobId"), "cancelled": err == nil}
				if err != nil {
					itemResult["error"] = err.Error()
				}
				outcomes = append(outcomes, itemResult)
			}
			if err != nil {
				failed++
				_ = output.WriteErrorLine(cmd.ErrOrStderr(), fmt.Sprintf("取消训练任务%s的执行实例%s失败：%s", args[0], item.Text("jobId"), err))
				if errors.Is(err, platform.ErrTargetChanged) {
					return err
				}
			} else {
				fmt.Fprintf(cmd.ErrOrStderr(), "[成功] 取消训练任务%s的执行实例%s成功，响应描述是%s\n", args[0], item.Text("jobId"), description)
			}
		}
		summary := fmt.Sprintf("取消完成：成功 %d 个，失败 %d 个。", len(items)-failed, failed)
		if agentMode(cmd) {
			if err := agentResult(cmd, map[string]any{"succeeded": len(items) - failed, "failed": failed, "items": outcomes}); err != nil {
				return err
			}
		}
		if failed > 0 {
			return errors.New(summary)
		}
		_, err = fmt.Fprintln(cmd.ErrOrStderr(), "[成功] "+summary)
		return err
	})
	return cmd
}

func newTrainClone(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "clone TASK_ID",
		Short: "基于已有训练任务创建副本",
		Long:  "基于已有训练任务配置创建副本（默认需确认，--yes 仅跳过普通提示）。",
		Example: "# 交互确认后克隆训练任务\nml train clone TASK_ID --name NEW_TASK_NAME\n\n" +
			"# 非交互克隆并覆盖自定义参数\nml train clone TASK_ID --name NEW_TASK_NAME --customize-config '{\"lr\":0.001}' --yes",
		Args: positional(1),
	}
	name := cmd.Flags().String("name", "", "克隆后的新训练任务名称")
	_ = cmd.MarkFlagRequired("name")
	custom := cmd.Flags().String("customize-config", "", "自定义参数字符串（按原样传递），省略时沿用源任务配置")
	cmd.Flags().BoolP("yes", "y", false, "跳过普通确认，不能跳过环境要求的人工确认")
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		if err := positional(1)(cmd, []string{*name}); err != nil {
			return usageError{errors.New("--name 不能为空")}
		}
		ctx := cmd.Context()
		task, err := api.TrainTask(ctx, args[0])
		if err != nil {
			return err
		}
		detail, err := api.CloneTrainDetail(ctx, task)
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "克隆为：%s（源任务：%s）\n", *name, args[0])
		ok, err := approvePlan(cmd, api, "确认克隆？", platform.Plan{Target: args[0], Impact: "克隆为 " + *name})
		if !ok || err != nil {
			if err == nil && agentMode(cmd) {
				return agentResult(cmd, map[string]string{"status": "cancelled"})
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "已取消克隆")
			return err
		}
		var config *string
		if cmd.Flags().Changed("customize-config") {
			config = custom
		}
		id, err := api.CloneTrain(ctx, detail, *name, config)
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.ErrOrStderr(), "[成功] 克隆训练任务"+args[0]+"成功")
		if agentMode(cmd) {
			return agentResult(cmd, map[string]string{"sourceTaskId": args[0], "taskId": id})
		}
		if id != "" {
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "新任务 ID："+id)
		}
		return err
	})
	return cmd
}

func newTrainUpdate(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "update TASK_ID",
		Short:   "更新训练任务的自定义参数",
		Long:    "更新指定训练任务的自定义参数，自动保留原有其他配置。立即执行，无交互确认。",
		Example: "# 更新训练任务的自定义参数\nml train config update TASK_ID --customize-config '{\"epochs\":10}'",
		Args:    positional(1),
	}
	config := cmd.Flags().String("customize-config", "", "新的自定义参数字符串（按原样传递）")
	_ = cmd.MarkFlagRequired("customize-config")
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		if err := api.UpdateTrainConfig(cmd.Context(), args[0], *config); err != nil {
			return err
		}
		if agentMode(cmd) {
			return agentResult(cmd, map[string]string{"taskId": args[0], "status": "updated"})
		}
		_, err := fmt.Fprintln(cmd.ErrOrStderr(), "[成功] 更新训练任务自定义参数成功！")
		return err
	})
	return cmd
}

func newTrainExport(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: "export TASK_ID", Short: "导出并下载训练任务的 YAML 配置", Args: positional(1)}
	file := cmd.Flags().String("file", "", "本地 YAML 保存路径，父目录须已存在，省略时保存到当前目录并自动命名")
	setOptionType(cmd, "file", "PATH")
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		if *file != "" {
			info, err := os.Stat(filepath.Dir(*file))
			if err != nil || !info.IsDir() {
				return errors.New("目标目录不存在")
			}
		}
		path, size, err := api.ExportTrain(cmd.Context(), args[0], *file)
		if err != nil {
			return err
		}
		if agentMode(cmd) {
			return agentResult(cmd, map[string]any{"file": path, "bytes": size})
		}
		_, err = fmt.Fprintf(cmd.ErrOrStderr(), "[成功] 训练任务配置已下载：%s（%d 字节）\n", path, size)
		return err
	})
	return cmd
}
