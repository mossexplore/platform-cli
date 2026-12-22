package command

import (
	"fmt"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var lmDeploymentColumns = []recordColumn{
	{"大模型集群名称", "lmsClusterName"}, {"集群名称", "cceClusterName"}, {"站点", "domainName"}, {"区域", "region"},
	{"镜像", "imageMessage"}, {"推理框架", "framework"}, {"Group 数（正常/现有/预期）", "groupCount"},
	{"实例数配比", "roleInstanceRatio"}, {"部署 YAML", "hasYaml"}, {"创建时间", "createTime"},
}

func lmDeploymentValue(row platform.Record, key string) string {
	switch key {
	case "groupCount":
		counts := []string{fieldText(row["readyGroupCount"]), fieldText(row["currentGroupReplicas"]), fieldText(row["expectedGroupReplicas"])}
		if counts[0] == "-" && counts[1] == "-" && counts[2] == "-" {
			return "-"
		}
		return strings.Join(counts, "/")
	case "roleInstanceRatio":
		return lmRoleCounts(row[key])
	case "hasYaml":
		return deploymentYAMLAvailability.Label(fieldText(row[key]))
	case "createTime":
		return catalogValue(row, key)
	}
	return fieldText(row[key])
}

func newLMDeployment(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "deployment", Short: "查询大模型服务的部署信息"}
	list := &cobra.Command{Use: "list LMS_ID", Args: positional(1), Short: "分页查询大模型服务的部署视图",
		Long:    "分页查询大模型服务的部署视图。\n\n“部署 YAML”列显示“可查看”时，使用 ml lm-service deployment yaml 查看完整配置。",
		Example: "# 查询大模型服务的部署信息\nml lm-service deployment list LMS_ID\n\n# 显示大模型集群 ID 以查询关联 Pod\nml lm-service deployment list LMS_ID --show-id"}
	list.Flags().Bool("show-id", false, "在表格首列显示大模型集群 ID")
	page, size := pagination(list, 10, 200)
	outputFlag(list)
	list.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		if err := validatePagination(*page, *size, 200); err != nil {
			return err
		}
		p, err := api.LMDeployments(cmd.Context(), args[0], *page, *size)
		if err != nil {
			return err
		}
		failed, err := loadDeploymentFrameworks(cmd.Context(), api, p.Items)
		if err != nil {
			return err
		}
		if failed > 0 {
			fmt.Fprintf(cmd.ErrOrStderr(), "[警告] %d 个推理框架的详情查询失败\n", failed)
		}
		return renderLMDeployments(cmd, args[0], p, format)
	})
	group.AddCommand(list, newLMDeploymentYAML(options, load))
	return group
}

func renderLMDeployments(cmd *cobra.Command, id string, p platform.Page, format string) error {
	out := cmd.OutOrStdout()
	total := checkedPageTotal(&p.Count, p.PageIndex, p.PageSize, len(p.Items))
	if format == "json" && !agentMode(cmd) {
		return output.JSON(out, map[string]any{"items": p.Items, "pageIndex": p.PageIndex, "pageSize": p.PageSize, "total": p.Count})
	}
	anyYaml := false
	for _, row := range p.Items {
		hasYaml := hasLMYaml(row)
		_ = row.Put("hasYaml", hasYaml)
		anyYaml = anyYaml || hasYaml
	}
	if agentMode(cmd) {
		extra := []recordColumn{{"大模型服务 ID", "lmsId"}, {"大模型集群 ID", "lmsClusterId"}, {"集群 ID", "cceClusterId"}, {"推理框架 ID", "inferFrameworkId"},
			{"正常 Group 数", "readyGroupCount"}, {"现有 Group 数", "currentGroupReplicas"}, {"预期 Group 数", "expectedGroupReplicas"}}
		rows := agentRows(p.Items, lmDeploymentColumns, columnKeys(extra)...)
		fields := agentFields(lmDeploymentColumns, agentFields(extra, nil))
		fields["hasYaml"] = "是否有部署 YAML"
		return output.JSON(out, agentTableList(lmDeploymentColumns, p.Items, rows, lmDeploymentValue, fields, "paged", p.PageIndex, p.PageSize, total))
	}
	showID, _ := cmd.Flags().GetBool("show-id")
	columns := lmDeploymentColumns
	if showID {
		columns = append([]recordColumn{{"大模型集群 ID", "lmsClusterId"}}, columns...)
	}
	if err := renderRecordTable(out, columns, p.Items, lmDeploymentValue, deploymentYAMLColors); err != nil {
		return err
	}
	if len(p.Items) == 0 {
		fmt.Fprintln(out, "暂无大模型服务部署记录")
	}
	if err := writePageFooter(out, p.PageIndex, p.PageSize, len(p.Items), total); err != nil {
		return err
	}
	if anyYaml {
		if err := output.WriteCommandHint(out, "查看部署 YAML", "ml lm-service deployment yaml "+quoteCommandArg(safeText(id))); err != nil {
			return err
		}
	}
	if len(p.Items) > 0 {
		return lmPodHint(cmd, id, showID, "查看指定部署下的全部 Pod", "大模型集群", "--lms-cluster-id LMS_CLUSTER_ID")
	}
	return nil
}
