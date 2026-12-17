package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func newSample(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "sample-task", Short: "查询样本任务、执行周期与执行记录"}
	period := &cobra.Command{Use: "period", Short: "查询样本任务执行周期"}
	exec := &cobra.Command{Use: "execution", Short: "查询样本任务执行记录"}
	period.AddCommand(newSampleExecution(options, load, true))
	exec.AddCommand(newSampleExecution(options, load, false))
	group.AddCommand(newSampleList(options, load), period, exec)
	return group
}

var sampleTaskStatus = EnumSpec{
	{"START", "启动", ""},
	{"STOP", "停止", ""},
}

var sampleStatusFilters = filterOptions{
	{Input: "all", Label: "全部"},
	{Input: "stopped", APICode: "STOP", Label: sampleTaskStatus.Label("STOP")},
	{Input: "started", APICode: "START", Label: sampleTaskStatus.Label("START")},
}

var (
	sampleLegacyTypeFilters = sampleLegacyTypes.allFilters()
	sampleNewTypeFilters    = sampleNewTypes.allFilters()
	sampleStateFilters      = sampleStates.allFilters()
)

func newSampleList(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "分页查询样本任务列表",
		Long:  "分页查询当前业务下的样本任务，默认查询旧版任务管理列表（传 --source new 可切换新版）。仅 wiserec 管理台可用。",
		Example: "# 查询旧版任务管理中的启动状态样本任务\nml sample-task list --status started\n\n" +
			"# 切换查询新版任务管理中的样本任务\nml sample-task list --source new --name TASK_NAME",
		Args:        positional(0),
		Annotations: map[string]string{"platform": "wiserec"},
	}
	source := cmd.Flags().String("source", "legacy", "")
	setOptionHelp(cmd, "source", "任务来源版本", "legacy 旧任务管理", "new 新任务管理")
	const maxPageSize = 50
	page, size := pagination(cmd, 10, maxPageSize)
	name := cmd.Flags().String("name", "", "样本任务名称")
	creator := cmd.Flags().String("creator", "", "创建者账号")
	updater := cmd.Flags().String("updater", "", "修改者账号")
	types := cmd.Flags().StringArray("type", nil, "")
	status := cmd.Flags().String("status", "", "")
	sort := cmd.Flags().String("sort", "", "")
	setOptionHelp(cmd, "type", "样本任务类型，可重复指定（旧版省略时默认查特征预处理、特征装配与标签装配）\n"+
		formatEnumValues("旧版可选值", sampleLegacyTypeFilters.labeledInputs())+"\n"+
		formatEnumValues("新版可选值", sampleNewTypeFilters.labeledInputs()))
	setOptionHelp(cmd, "status", "样本任务状态（仅 legacy 来源有效，默认 all）", sampleStatusFilters.labeledInputs()...)
	setOptionHelp(cmd, "sort", "排序方向（仅 new 来源有效，当前固定为 desc 降序）", "desc 降序")
	_ = cmd.Flags().MarkHidden("sort")
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
		legacy := *source == "legacy"
		if !legacy && *source != "new" {
			return usageError{errors.New("source 必须为 legacy 或 new")}
		}
		if err := validatePagination(*page, *size, maxPageSize); err != nil {
			return err
		}
		if legacy && cmd.Flags().Changed("sort") || !legacy && cmd.Flags().Changed("status") {
			return usageError{errors.New("旧版不支持 --sort，新版不支持 --status")}
		}
		statusFilter, validStatus := sampleStatusFilters.find(*status)
		if cmd.Flags().Changed("status") && !validStatus ||
			cmd.Flags().Changed("sort") && *sort != "desc" {
			return usageError{errors.New("status 或 sort 无效")}
		}
		taskTypes, typeFilters := sampleNewTypes, sampleNewTypeFilters
		if legacy {
			taskTypes, typeFilters = sampleLegacyTypes, sampleLegacyTypeFilters
		}
		unique := map[string]bool{}
		keys := []string{}
		for _, kind := range *types {
			option, ok := typeFilters.find(kind)
			if !ok {
				return usageError{fmt.Errorf("不支持的任务类型 %s", kind)}
			}
			if !unique[option.APICode] {
				keys = append(keys, option.APICode)
				unique[option.APICode] = true
			}
		}
		body := map[string]any{"businessId": api.BusinessID(), "pageSize": *size}
		route, countKey, itemsKey := "/ai/backend/dpp/proxy/featureStore/v2/task/list", "total", "list"
		if legacy {
			route, countKey, itemsKey = "/ai/backend/dpp/proxy/schedule-service/task/list", "count", "taskInfos"
			body["pageIndex"] = *page
			body["category"] = labelOrID(strings.Join(keys, ","), "feature_preprocess_realtime,feature_preprocess_offline,feature_assemble,label_assemble")
			if statusFilter.APICode != "" {
				body["taskStatusList"] = statusFilter.APICode
			}
			for flag, field := range map[string]string{"name": "taskName", "creator": "createUser", "updater": "updateUser"} {
				if cmd.Flags().Changed(flag) {
					body[field], _ = cmd.Flags().GetString(flag)
				}
			}
		} else {
			body["pageNo"], body["sortType"], body["taskName"], body["createBy"], body["updateBy"] = *page, "desc", *name, *creator, *updater
			if len(keys) > 0 {
				body["taskSubCategoryList"] = keys
			}
		}
		result, err := servicePost(cmd, api, route, sampleEnvelope(body))
		if err != nil {
			return err
		}
		if !legacy {
			result = result.Object("data")
		}
		total, err := sampleCount(result[countKey])
		if err != nil {
			return err
		}
		items, err := sampleItems(result[itemsKey], !legacy)
		if err != nil {
			return err
		}

		matched := &total
		if !legacy {
			matched = checkedPageTotal(matched, *page, *size, len(items))
		}
		sourceName := "任务管理（新）"
		cols := []recordColumn{{"任务ID", "taskId"}, {"任务名称", "taskName"}, {"任务类型", "taskSubCategoryCn"},
			{"创建者", "createBy"}, {"修改者", "updateBy"}, {"创建时间", "createTime"}, {"开始执行时间", "latestRunTime"},
			{"最近修改时间", "updateTime"}, {"描述", "description"}, {"任务状态", "taskStateCn"}}
		if legacy {
			sourceName = "任务管理（旧）"
			cols = []recordColumn{{"任务ID", "taskId"}, {"任务名称", "taskName"}, {"任务类型", "category"}, {"创建者", "createUser"},
				{"修改者", "updateUser"}, {"最近修改时间", "updateTime"}, {"描述", "description"}}
		}
		if agentMode(cmd) {
			keys := []string{"taskStatus"}
			extra := map[string]string{"taskStatus": "任务状态"}
			if !legacy {
				keys = append(keys, "taskState", "taskSubCategory")
				extra["taskState"] = "任务状态"
				extra["taskSubCategory"] = "任务子类别"
			}
			rows := agentRows(items, cols, keys...)
			fields := agentFields(cols, extra)
			sampleTaskStatus.describeField(fields, rows, "taskStatus")
			if legacy {
				taskTypes.describeField(fields, rows, "category")
			} else {
				sampleTaskStatus.describeField(fields, rows, "taskState")
				taskTypes.describeField(fields, rows, "taskSubCategory")
			}
			v := agentTableList(cols, items, rows, sampleTaskValue, fields, "paged", *page, *size, matched)
			v["source"] = *source
			return agentResult(cmd, v)
		}
		if format == "json" {
			return output.JSON(cmd.OutOrStdout(), map[string]any{"source": *source, "page": *page, "pageSize": *size, "total": total, "items": items})
		}
		fmt.Fprintln(cmd.OutOrStdout(), "来源："+sourceName)
		err = renderRecordTable(cmd.OutOrStdout(), cols, items, sampleTaskValue)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "暂无样本任务")
		}
		return writePageFooter(cmd.OutOrStdout(), *page, *size, len(items), matched)
	})
	return cmd
}

func newSampleExecution(options Options, load loadConfig, periods bool) *cobra.Command {
	help := "分页查询样本任务的执行记录"
	if periods {
		help = "分页查询样本任务的执行周期"
	}
	cmd := &cobra.Command{Use: "list TASK_ID", Short: help, Args: positional(1), Annotations: map[string]string{"platform": "wiserec"}}
	defaultSize, maxPageSize := 10, 200
	if periods {
		defaultSize, maxPageSize = 20, 100
	}
	page, size := pagination(cmd, defaultSize, maxPageSize)
	var start, end string
	var states []string
	var history bool
	if periods {
		cmd.Flags().StringVar(&start, "start-time", "", "周期起始时间（北京时间，格式 YYYY-MM-DD HH:mm:ss）")
		cmd.Flags().StringVar(&end, "end-time", "", "周期结束时间（北京时间，格式 YYYY-MM-DD HH:mm:ss）")
		cmd.Flags().StringArrayVar(&states, "state", nil, "")
		setOptionHelp(cmd, "state", "周期运行状态，可重复指定", sampleStateFilters.labeledInputs()...)
	} else {
		cmd.Flags().BoolVar(&history, "include-history", false, "同时包含历史执行记录（默认仅显示最新执行记录）")
	}
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		if err := validatePagination(*page, *size, maxPageSize); err != nil {
			return err
		}
		body := map[string]any{"pageIndex": *page, "pageSize": *size, "taskId": args[0]}
		var request any = body
		route, itemsKey := "/ai/backend/dpp/featuretask/queryScheduleTaskList", "jobs"
		if periods {
			route, itemsKey = "/ai/backend/dpp/proxy/schedule-service/task/instances/query", "instances"
			body["businessId"], body["latestFlag"], body["sortField"], body["taskClass"] = api.BusinessID(), true, "periodDate", 3
			for _, input := range []struct{ key, flag, value string }{{"periodStartTime", "start-time", start}, {"periodEndTime", "end-time", end}} {
				if !cmd.Flags().Changed(input.flag) {
					continue
				}
				instant, err := time.ParseInLocation("2006-01-02 15:04:05", input.value, beijing)
				if err != nil {
					return usageError{errors.New("时间必须为有效的北京时间，格式 YYYY-MM-DD HH:mm:ss")}
				}
				body[input.key] = instant.UnixMilli()
			}
			first, firstOK := body["periodStartTime"].(int64)
			last, lastOK := body["periodEndTime"].(int64)
			if firstOK && lastOK && first > last {
				return usageError{errors.New("start-time 不得晚于 end-time")}
			}
			seen := map[string]bool{}
			keys := []string{}
			for _, state := range states {
				option, ok := sampleStateFilters.find(state)
				if !ok {
					return usageError{fmt.Errorf("不支持的运行状态 %s", state)}
				}
				if !seen[option.APICode] {
					keys = append(keys, option.APICode)
					seen[option.APICode] = true
				}
			}
			if len(keys) > 0 {
				body["states"] = keys
			}
			request = sampleEnvelope(body)
		} else {
			body["source"], body["latestFlag"] = "history", "true"
			if history {
				body["latestFlag"] = "all"
			}
		}
		result, err := servicePost(cmd, api, route, request)
		if err != nil {
			return err
		}
		items, err := responseRecords(result, itemsKey)
		if err != nil {
			return err
		}
		total, err := sampleCount(result["count"])
		if err != nil {
			return err
		}
		matched := checkedPageTotal(&total, *page, *size, len(items))
		cols := []recordColumn{{"JOB ID", "jobId"}, {"算法名称", "algorithmName"}, {"状态", "status"}, {"文件大小", "fileSize"},
			{"周期时间", "periodDate"}, {"执行时长", "runningTime"}, {"最新实例", "latestFlag"}, {"检查时间", "checkTime"},
			{"开始时间", "createTime"}, {"结束时间", "statusTime"}}
		if agentMode(cmd) {
			value := scheduledJobValue
			fields := map[string]string{
				"jobId": "作业 ID", "algorithmName": "算法名称",
				"status": "状态", "fileSize": "文件大小（字节）",
				"periodDate": "周期", "runningTime": "执行时长（分钟）",
				"latestFlag": "是否最新", "checkTime": "检查时间",
				"createTime": "开始时间", "statusTime": "结束时间",
			}
			if periods {
				fields = map[string]string{"period": "周期", "state": "状态"}
				cols = []recordColumn{{"周期", "period"}, {"状态", "state"}}
				value = samplePeriodValue
			}
			rows := agentRows(items, cols)
			if periods {
				sampleStates.describeField(fields, rows, "state")
			} else {
				trainStatus.describeField(fields, rows, "status")
			}
			v := agentTableList(cols, items, rows, value, fields, "paged", *page, *size, matched)
			v["taskId"] = args[0]
			return agentResult(cmd, v)
		}
		if format == "json" {
			return output.JSON(cmd.OutOrStdout(), map[string]any{"taskId": args[0], "page": *page, "pageSize": *size, "total": total, "items": items})
		}
		fmt.Fprintln(cmd.OutOrStdout(), "任务 ID："+args[0])
		if periods {
			if len(items) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "暂无执行周期")
			}
			entries := make([]string, len(items))
			for index, item := range items {
				entries[index] = fmt.Sprintf("%d %s %s", index+1, samplePeriodValue(item, "period"), samplePeriodValue(item, "state"))
			}
			if err := output.Grid(cmd.OutOrStdout(), entries, 4); err != nil {
				return err
			}
		} else if len(items) > 0 {

			err := renderRecordTable(cmd.OutOrStdout(), cols, items, scheduledJobValue, map[string]EnumSpec{"status": trainStatus})
			if err != nil {
				return err
			}
		} else {
			fmt.Fprintln(cmd.OutOrStdout(), "暂无执行记录")
		}
		return writePageFooter(cmd.OutOrStdout(), *page, *size, len(items), matched)
	})
	return cmd
}

func samplePeriodValue(row platform.Record, key string) string {
	if key == "state" {
		return sampleStates.Label(fieldText(row[key]))
	}
	return fieldText(row[key])
}

// Sample and feature execution lists use the same scheduled-job API.
func scheduledJobValue(row platform.Record, key string) string {
	if key == "status" {
		return trainStatus.Label(fieldText(row[key]))
	}
	return catalogValue(row, key)
}

func sampleEnvelope(body any) map[string]any {
	return map[string]any{"version": "1.0", "meta": map[string]string{"uuid": localstate.NewID()}, "data": body}
}

func sampleCount(raw json.RawMessage) (int, error) {
	var count *int
	if json.Unmarshal(raw, &count) != nil || count == nil || *count < 0 {
		return 0, errors.New("样本任务响应缺少有效总数")
	}
	return *count, nil
}

func sampleItems(raw json.RawMessage, allowNested bool) ([]platform.Record, error) {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil || items == nil {
		return nil, errors.New("样本任务响应缺少有效任务数组")
	}
	withRows := []platform.Record{}
	for _, raw := range items {
		if allowNested && bytes.HasPrefix(raw, []byte("[")) {
			nested, err := sampleItems(raw, false)
			if err != nil {
				return nil, err
			}
			withRows = append(withRows, nested...)
			continue
		}
		var row platform.Record
		if json.Unmarshal(raw, &row) != nil || row == nil {
			return nil, errors.New("样本任务数组含无效条目")
		}
		withRows = append(withRows, row)
	}
	return withRows, nil
}

func sampleTaskValue(row platform.Record, key string) string {
	value := fieldText(row[key])
	switch key {
	case "taskSubCategoryCn":
		if value == "-" {
			code := fieldText(row["taskSubCategory"])
			return sampleNewTypes.Label(code)
		}
	case "taskStateCn":
		if value == "-" {
			code := labelOrID(row.Text("taskState"), fieldText(row["taskStatus"]))
			return sampleTaskStatus.Label(code)
		}
	case "category":
		return sampleLegacyTypes.Label(value)
	case "createTime", "updateTime", "latestRunTime":
		return dateText(row[key])
	}
	return value
}

var sampleLegacyTypes = EnumSpec{
	{"feature_preprocess_realtime", "特征预处理(实时)", ""},
	{"feature_preprocess_offline", "特征预处理(离线)", ""},
	{"feature_assemble", "特征装配", ""},
	{"label_assemble", "标签装配", ""},
	{"feature_monitor", "样本监控", ""},
	{"new_feature_assemble", "新特征装配", ""},
	{"spark_jar", "spark_jar", ""},
}

var sampleNewTypes = EnumSpec{
	{"FEATURE_ASSEMBLE", "特征装配任务", ""},
	{"LABEL_ASSEMBLE", "标签装配任务", ""},
	{"FEATURE_SYNC", "特征同步任务", ""},
	{"FEATURE_IMPORT_OFFLINE", "离线特征导入任务", ""},
	{"FEATURE_IMPORT_REALTIME", "实时特征导入任务", ""},
	{"OFFLINE_FEATURE_SYNC", "离线特征回流同步任务", ""},
	{"FEATURE_PREPROCESS_OFFLINE", "预处理任务", ""},
	{"FEATURE_QUALITY_MONITOR", "监控任务", ""},
	{"OFFLINE_FEEDBACK", "离线回流任务", ""},
	{"REAL_TIME_FEEDBACK", "实时回流任务", ""},
	{"REALTIME_LABEL_CALC", "实时标签计算任务", ""},
	{"SAMPLE_GENERATION_OFFLINE", "样本生成离线任务", ""},
	{"SAMPLE_GENERATION_REALTIME", "样本生成实时任务", ""},
}

var sampleStates = EnumSpec{
	{"INIT", "初始化", ""},
	{"CANCELED", "已取消", ""},
	{"QUEUE", "排队中", ""},
	{"APPLY_FOR_RESOURCE", "申请资源", ""},
	{"WAIT_FOR_QUOTA_QUEUE", "等待中", ""},
	{"RUNNING", "运行中", ""},
	{"COMPLETED", "运行成功", ""},
	{"FAILED", "执行失败", ""},
	{"LACK_RESOURCE", "资源不足", ""},
	{"TIMEOUT", "超时", ""},
	{"QUEUE_TIMEOUT", "排队超时", ""},
	{"QUOTA_WAIT_TIMEOUT", "配额等待失败", ""},
	{"FORCE_STOP", "强制停止", ""},
}
