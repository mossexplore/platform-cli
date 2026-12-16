package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const offlinePrefix = "/ai/backend/experiment"

var offlineContinuousTraining = EnumSpec{
	{Code: "true", Label: "是", Color: "green"},
	{Code: "false", Label: "否"},
}

func newOffline() *cobra.Command {
	root := &cobra.Command{Use: "offline", Short: "（已迁移）离线实验命令已迁移至 ml model-build exp", Hidden: true}
	experiment := &cobra.Command{Use: "experiment", Short: "（已迁移）请改用 ml model-build exp", Hidden: true, Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() }}
	experiment.AddCommand(
		retiredOfflineCommand("list", localstate.ModelBuildExperimentList),
		retiredOfflineCommand("clone", localstate.ModelBuildExperimentClone))
	root.AddCommand(experiment)
	return root
}

func retiredOfflineCommand(name, target string) *cobra.Command {
	return &cobra.Command{Use: name, Short: "（已迁移）请改用 ml " + target, Hidden: true, DisableFlagParsing: true,
		RunE: func(_ *cobra.Command, _ []string) error {
			return fmt.Errorf("离线实验命令已迁移，请使用 ml %s", target)
		}}
}

func newModelBuild(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{
		Use: "model-build", Short: "管理持续训练与离线实验",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			if args[0] == "experiment" {
				return usageError{errors.New("离线实验命令已更名，请使用 ml model-build exp")}
			}
			return usageError{fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath())}
		},
	}
	experiment := &cobra.Command{Use: "exp", Short: "查询与克隆离线实验"}
	trial := &cobra.Command{Use: "trial", Short: "查询离线实验的 Trial 及执行记录"}
	trial.AddCommand(newOfflineTrialList(options, load), trialExec.command(options, load))
	experiment.AddCommand(newOfflineList(options, load), newOfflineClone(options, load), trial)
	continuous := &cobra.Command{Use: "ct", Short: "查询持续训练及执行记录"}
	continuous.AddCommand(newContinuousTrainingList(options, load), trainingExec.command(options, load))
	group.AddCommand(continuous, experiment)
	return group
}

func checkExperimentPolicies(ctx context.Context, api *platform.API, path string) error {
	for _, old := range localstate.LegacyExperimentPaths(path) {
		if err := api.RequireRelatedCommand(ctx, old); err != nil {
			return err
		}
	}
	return nil
}

// The offline project list returns these fields in result.data[].
//
//	projectId             离线实验唯一 ID
//	projectName           离线实验名称
//	configId              运行配置模板 ID
//	configName            运行配置模板名称
//	serviceChannel        关联服务名
//	clusterName           集群信息
//	description           实验描述
//	modelIdentityId       模型身份 ID
//	modelIdentityName     模型身份名称
//	businessId            所属租户 ID
//	teamId                AIModule（团队）ID
//	region                区域
//	subDomain             子数据域
//	createUser            创建者
//	updateUser            修改者
//	createTime            创建时间
//	updateTime            更新时间
//	experimentCount       trial 数量
//	hasContinuousTraining 是否已转持续训练（true 为是，false 为否）
func newOfflineList(options Options, load loadConfig) *cobra.Command {
	type filter struct{ field, description string }
	params := map[string]filter{
		"name":        {"projectName", "离线实验名称（模糊匹配）"},
		"description": {"description", "离线实验描述"},
		"create-user": {"createUser", "创建者账号"},
		"update-user": {"updateUser", "修改者账号"},
		"team-id":     {"teamId", "团队 ID"},
	}
	cols := []recordColumn{{"projectId", "projectId"}, {"实验名称", "projectName"}, {"是否已转持续训练", "hasContinuousTraining"},
		{"trial数量", "experimentCount"}, {"模型身份", "modelIdentityName"}, {"描述", "description"}, {"创建者", "createUser"},
		{"修改者", "updateUser"}, {"创建时间", "createTime"}, {"更新时间", "updateTime"}, {"运行配置模板", "configName"}}
	cmd := &cobra.Command{Use: "list", Short: "分页查询离线实验列表", Args: positional(0), Annotations: map[string]string{"platform": "wiserec"}}
	cmd.Example = `# 按名称查询离线实验
ml model-build exp list --name NAME

# 跨业务查询并输出 JSON
ml model-build exp list -A --name NAME -o json`
	const maxPageSize = 100
	page, pageSize := pagination(cmd, 10, maxPageSize)
	outputFlag(cmd)
	addAllBusinessFlag(cmd)
	for _, flag := range slices.Sorted(maps.Keys(params)) {
		cmd.Flags().String(flag, "", params[flag].description)
	}
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
		if err := validatePagination(*page, *pageSize, maxPageSize); err != nil {
			return err
		}
		// Existing server policies may still deny the former path or its group.
		if err := checkExperimentPolicies(cmd.Context(), api, localstate.ModelBuildExperimentList); err != nil {
			return err
		}
		query := url.Values{"businessId": {api.BusinessID()}, "pageIndex": {strconv.Itoa(*page)}, "pageSize": {strconv.Itoa(*pageSize)}}
		allBusiness := allBusinessRequested(cmd)
		if allBusiness {
			query.Set("businessId", "ALL")
		}
		columns := allBusinessColumns(cols, allBusiness)
		for flag, filter := range params {
			if cmd.Flags().Changed(flag) {
				value, _ := cmd.Flags().GetString(flag)
				query.Set(filter.field, value)
			}
		}
		raw, err := api.JSON(cmd.Context(), http.MethodGet, offlinePrefix+"/project/list", query, nil)
		if err != nil {
			return err
		}
		result, err := platform.Result(raw, cmd.Short, false)
		if err != nil {
			return err
		}
		items, err := swanItems(result["data"])
		if err != nil {
			return err
		}
		return renderOfflineList(cmd, format, result, items, *page, *pageSize, columns, map[string]EnumSpec{"hasContinuousTraining": offlineContinuousTraining})
	})
	return cmd
}

func newOfflineClone(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "clone PROJECT_ID",
		Short: "克隆指定离线实验",
		Long:  "基于源离线实验配置创建副本，仅修改新实验名称。\n\n默认需要确认，非交互提交请加 --yes。使用 --dry-run 仅预览配置。",
		Example: `# 预览克隆配置
ml model-build exp clone PROJECT_ID --name NAME --dry-run

# 克隆离线实验并在提交前确认
ml model-build exp clone PROJECT_ID --name NAME`,
		Args:        positional(1),
		Annotations: map[string]string{"platform": "wiserec"},
	}
	name := cmd.Flags().String("name", "", "克隆后的新实验名称")
	_ = cmd.MarkFlagRequired("name")
	dry := cmd.Flags().Bool("dry-run", false, "仅预览克隆配置，不实际提交")
	cmd.Flags().BoolP("yes", "y", false, "跳过克隆确认（非交互运行时须指定）")
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		selected := strings.TrimSpace(*name)
		if selected == "" {
			return usageError{errors.New("克隆后的实验名称不能为空")}
		}
		ctx := cmd.Context()
		if err := checkExperimentPolicies(ctx, api, localstate.ModelBuildExperimentClone); err != nil {
			return err
		}
		raw, err := api.JSON(ctx, http.MethodGet, offlinePrefix+"/project/"+url.PathEscape(args[0]), url.Values{"businessId": {api.BusinessID()}}, nil)
		if err != nil {
			return err
		}
		result, err := platform.Result(raw, "查询离线实验详情", false)
		if err != nil {
			return err
		}
		detail := result.Object("data")
		if detail.Text("projectId") != args[0] || detail.Text("businessId") != api.BusinessID() {
			return errors.New("源实验 ID 或当前业务与详情不一致")
		}
		data := map[string]any{"projectId": "", "projectName": selected, "businessId": api.BusinessID(), "createUser": api.Username(), "updateUser": api.Username()}
		for _, name := range strings.Fields("description region subDomain serviceChannel teamId clusterName configId configName") {
			value := detail[name]
			if len(value) == 0 || string(value) == "null" {
				value = json.RawMessage(`""`)
			}
			data[name] = value
		}
		id := localstate.NewID()
		body := map[string]any{"version": "1.0", "meta": map[string]string{"uuid": id}, "data": data}
		if *dry {
			return showOfflineResult(cmd, format, map[string]any{"dryRun": true, "request": body})
		}
		if yes, _ := cmd.Flags().GetBool("yes"); !yes {
			fmt.Fprintf(cmd.ErrOrStderr(), "源实验名称：%s\n新实验名称：%s\n运行配置模板：%s\nbusinessId：%s\n团队 ID：%s\n",
				labelOrID(detail.Text("projectName"), "-"), selected, labelOrID(detail.Text("configName"), "-"),
				api.BusinessID(), labelOrID(detail.Text("teamId"), "-"))
		}
		approved, err := approve(cmd, "确认克隆？")
		if !approved || err != nil {
			if err == nil && agentMode(cmd) {
				return agentResult(cmd, map[string]string{"status": "cancelled"})
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "已取消克隆")
			return err
		}
		if err := checkExperimentPolicies(ctx, api, localstate.ModelBuildExperimentClone); err != nil {
			return err
		}
		raw, err = api.Mutation(ctx, http.MethodPost, offlinePrefix+"/project", nil, body)
		if err != nil {
			return err
		}
		result, err = platform.Result(raw, "克隆离线实验", false)
		if err != nil {
			return err
		}
		return showOfflineResult(cmd, format, map[string]any{"sourceProjectId": args[0], "projectName": selected,
			"projectId": labelOrID(result.Object("data").Text("projectId"), "-"), "uuid": id, "message": labelOrID(result.Text("des"), "ok")})
	})
	return cmd
}

func showOfflineResult(cmd *cobra.Command, format string, value any) error {
	if format == "json" {
		return output.JSON(cmd.OutOrStdout(), value)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return output.ResultTable(cmd.OutOrStdout(), raw)
}

func renderOfflineList(cmd *cobra.Command, format string, result platform.Record, items []platform.Record, page, pageSize int, columns []recordColumn, enums map[string]EnumSpec) error {
	value := func(row platform.Record, key string) string {
		if spec, ok := enums[key]; ok {
			return spec.Label(fieldText(row[key]))
		}
		return catalogValue(row, key)
	}
	if agentMode(cmd) {
		rows := agentRows(items, columns)
		fields := agentFields(columns, nil)
		for key, spec := range enums {
			fields[key] = spec.FieldDesc(fields[key])
		}
		v := agentTableList(columns, items, rows, value, fields, "paged", page, pageSize, nil)
		if raw := result["total"]; len(raw) > 0 && string(raw) != "null" {
			v["total"] = raw
		}
		return agentResult(cmd, v)
	}
	if format == "json" {
		filtered := make([]platform.Record, 0, len(items))
		for _, item := range items {
			record := platform.Record{}
			for _, column := range columns {
				value, ok := item[column.key]
				if !ok {
					value = json.RawMessage(`""`)
				}
				record[column.key] = value
			}
			filtered = append(filtered, record)
		}
		count, total := any(len(items)), any(len(items))
		if len(result["count"]) > 0 {
			count = result["count"]
		}
		if len(result["total"]) > 0 {
			total = result["total"]
		}
		return output.JSON(cmd.OutOrStdout(), map[string]any{"pageIndex": page, "pageSize": pageSize, "count": count, "total": total, "items": filtered})
	}
	out := cmd.OutOrStdout()
	if err := renderRecordTable(out, columns, items, value, enums); err != nil {
		return err
	}
	total := validPageTotal(result["total"], page, pageSize, len(items))
	return writePageFooter(out, page, pageSize, len(items), total)
}

func newOfflineTrialList(options Options, load loadConfig) *cobra.Command {
	columns := []recordColumn{
		{"Trial ID（experimentId）", "experimentId"}, {"Trial 名称", "experimentName"},
		{"是否已转持续训练", "hasContinuousTraining"}, {"持续训练名称", "associateContinuousTrainName"},
		{"类型", "experimentType"}, {"创建者", "creator"}, {"修改者", "updater"},
		{"创建时间", "createTime"}, {"更新时间", "updateTime"}, {"当前周期", "latestJobPeriod"},
		{"状态", "latestJobStatus"}, {"描述", "description"},
	}
	enums := map[string]EnumSpec{
		"hasContinuousTraining": offlineContinuousTraining,
		"experimentType":        {{Code: "batch", Label: "批式"}, {Code: "stream", Label: "流式"}},
		"latestJobStatus":       continuousNodeStatuses,
	}
	cmd := &cobra.Command{Use: "list PROJECT_ID", Short: "分页查询指定离线实验的 Trial 列表", Args: positional(1),
		Annotations: map[string]string{"platform": "wiserec"},
		Example: `# 查询指定离线实验的 Trial 列表
ml model-build exp trial list PROJECT_ID

# 查询第 2 页，每页 20 条
ml model-build exp trial list PROJECT_ID --page 2 --page-size 20

# 查询 Trial 列表并输出 JSON
ml model-build exp trial list PROJECT_ID -o json`}
	const maxPageSize = 100
	page, pageSize := pagination(cmd, 10, maxPageSize)
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		if err := validatePagination(*page, *pageSize, maxPageSize); err != nil {
			return err
		}
		if err := checkExperimentPolicies(cmd.Context(), api, localstate.ModelBuildTrialList); err != nil {
			return err
		}
		query := url.Values{
			"businessId": {api.BusinessID()}, "projectId": {args[0]},
			"pageIndex": {strconv.Itoa(*page)}, "pageSize": {strconv.Itoa(*pageSize)},
			"experimentNameRef": {""}, "experimentType": {""}, "creator": {""}, "updater": {""},
			"latestJobStatus": {""}, "trafficType": {""}, "aimodule": {""},
		}
		raw, err := api.JSON(cmd.Context(), http.MethodGet, offlinePrefix, query, nil)
		if err != nil {
			return err
		}
		result, err := platform.Result(raw, cmd.Short, false)
		if err != nil {
			return err
		}
		items, err := swanItems(result["data"])
		if err != nil {
			return err
		}
		for _, item := range items {
			if err := item.Put("hasContinuousTraining", hasAgentValue(item["associateContinuousTrainName"])); err != nil {
				return err
			}
		}
		return renderOfflineList(cmd, format, result, items, *page, *pageSize, columns, enums)
	})
	return cmd
}
