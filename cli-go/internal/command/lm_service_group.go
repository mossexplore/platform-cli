package command

import (
	"fmt"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var lmGroupColumns = []recordColumn{
	{"分组名称", "lmsGroupName"}, {"大模型集群名称", "lmsClusterName"}, {"集群名称", "cceClusterName"},
	{"状态", "status"}, {"创建时间", "createTime"}, {"更新时间", "updateTime"},
}

var lmGroupStatuses = EnumSpec{
	{"Updating", "更新中", "orange"},
	{"Ready", "正常", "green"},
	{"Terminating", "停止中", "blue"},
	{"Unknown", "未知", "gray"},
}

func lmGroupStatus(row platform.Record) EnumOption {
	if status := lmGroupStatuses.option(row.Text("status")); status.Code != "" {
		return status
	}
	return lmGroupStatuses.option("Unknown")
}

func lmGroupValue(row platform.Record, key string) string {
	if key == "status" {
		return lmGroupStatus(row).Label
	}
	return catalogValue(row, key)
}

func newLMGroup(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "group", Short: "查询大模型服务的分组信息"}
	list := &cobra.Command{
		Use: "list LMS_ID", Args: positional(1), Short: "分页查询大模型服务的 Group 视图",
		Long:    "分页查询大模型服务的 Group 视图。\n\n仅非融合部署的大模型服务支持 Group 视图。融合部署可通过 Pod 视图或部署视图查看部署信息。",
		Example: "# 查询大模型服务的分组信息\nml lm-service group list LMS_ID\n\n# 显示分组 ID 以查询关联 Pod\nml lm-service group list LMS_ID --show-id",
	}
	list.Flags().Bool("show-id", false, "在表格首列显示分组 ID")
	page, size := pagination(list, 10, 200)
	outputFlag(list)
	list.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		if err := validatePagination(*page, *size, 200); err != nil {
			return err
		}
		p, err := api.LMGroups(cmd.Context(), args[0], *page, *size)
		if err != nil {
			return err
		}
		return renderLMGroups(cmd, args[0], p, format)
	})
	group.AddCommand(list)
	return group
}

func renderLMGroups(cmd *cobra.Command, id string, p platform.Page, format string) error {
	out := cmd.OutOrStdout()
	total := checkedPageTotal(&p.Count, p.PageIndex, p.PageSize, len(p.Items))
	if agentMode(cmd) {
		extra := []recordColumn{{"分组 ID", "lmsGroupId"}, {"大模型服务 ID", "lmsId"}, {"大模型集群 ID", "lmsClusterId"}}
		fields := agentFields(lmGroupColumns, agentFields(extra, nil))
		fields["status"] = lmGroupStatuses.FieldDesc("状态")
		rows := agentRows(p.Items, lmGroupColumns, columnKeys(extra)...)
		return output.JSON(out, agentTableList(lmGroupColumns, p.Items, rows, lmGroupValue, fields, "paged", p.PageIndex, p.PageSize, total))
	}
	if format == "json" {
		return output.JSON(out, map[string]any{"items": p.Items, "pageIndex": p.PageIndex, "pageSize": p.PageSize, "total": p.Count})
	}
	showID, _ := cmd.Flags().GetBool("show-id")
	columns := lmGroupColumns
	if showID {
		columns = append([]recordColumn{{"分组 ID", "lmsGroupId"}}, columns...)
	}
	headers, rows := recordTableRows(columns, p.Items, lmGroupValue)
	if err := output.ColoredTable(out, headers, rows, func(i, j int) string {
		if columns[j].key == "status" {
			return lmGroupStatus(p.Items[i]).Color
		}
		return ""
	}); err != nil {
		return err
	}
	if len(p.Items) == 0 {
		fmt.Fprintln(out, "暂无大模型服务分组记录")
	}
	if err := writePageFooter(out, p.PageIndex, p.PageSize, len(p.Items), total); err != nil {
		return err
	}
	if len(p.Items) > 0 {
		return lmPodHint(cmd, id, showID, "查看指定 Group 下的全部 Pod", "分组", "--lms-group-id LMS_GROUP_ID")
	}
	return nil
}
