package command

import (
	"encoding/json"
	"fmt"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const deploymentPageLimit = 200

var deploymentColumns = []recordColumn{
	{"区域", "region"}, {"站点", "domain"}, {"集群名称", "clusterName"}, {"镜像", "image"}, {"规格", "resourceSpec"},
	{"推理框架", "framework"}, {"YAML 模板", "yamlTemplate"}, {"Block 名称", "blockName"}, {"环境变量", "envCount"},
	{"主机映射", "hostMappingCount"}, {"描述", "description"}, {"实例数", "instanceCount"}, {"创建时间", "createTime"}, {"更新时间", "updateTime"},
}

func serviceDeploymentPage(cmd *cobra.Command, api *platform.API, id string, page, size int) ([]platform.Record, error) {
	result, err := servicePost(cmd, api, containerPrefix+"queryDetail", map[string]any{
		"serviceId": id, "businessId": api.BusinessID(), "pageIndex": page, "pageSize": size,
	})
	if err != nil {
		return nil, err
	}
	rows, err := responseRecords(result, "data")
	if err != nil {
		return nil, err
	}
	if len(rows) > size {
		return nil, fmt.Errorf("部署接口返回的记录超过每页 %d 条的限制", size)
	}
	return rows, nil
}

func deploymentValue(row platform.Record, key string) string {
	switch key {
	case "envCount", "hostMappingCount":
		if n := fieldText(row[key]); n != "-" {
			return n + " 项"
		}
		return "-"
	case "instanceCount":
		a, b := fieldText(row["replicas"]), fieldText(row["availableReplicas"])
		if a == "-" && b == "-" {
			return "-"
		}
		return a + "/" + b
	}
	return serviceValue(row, key)
}

func deploymentConfigCount(row platform.Record, key string) *int {
	var items []json.RawMessage
	if json.Unmarshal(row[key], &items) != nil || items == nil {
		return nil
	}
	n := len(items)
	return &n
}

func newServiceDeploymentList(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use: "list SERVICE_ID", Short: "分页查询指定服务的部署视图", Args: positional(1),
		Long:    "分页查询指定服务的部署视图。\n\n仅提供当页条数。表格只显示环境变量和主机映射的数量，使用 env 或 hosts 查看配置。原始 JSON 包含完整部署配置，可能含敏感信息。",
		Example: "# 查看部署和 Block ID\nml service deployment list SERVICE_ID --show-id\n\n# 查询第 2 页部署记录\nml service deployment list SERVICE_ID --page 2 --page-size 20",
	}
	show := cmd.Flags().Bool("show-id", false, "在表格首列显示 Block ID")
	page, size := pagination(cmd, 10, deploymentPageLimit)
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		if err := validatePagination(*page, *size, deploymentPageLimit); err != nil {
			return err
		}
		rows, err := serviceDeploymentPage(cmd, api, args[0], *page, *size)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if format == "json" && !agentMode(cmd) {
			return output.JSON(out, map[string]any{"items": rows, "pageIndex": *page, "pageSize": *size})
		}
		frameworks, templates, err := loadDeploymentDetails(cmd.Context(), api, rows, "inferId", true)
		if err != nil {
			return err
		}
		if frameworks+templates > 0 {
			fmt.Fprintf(cmd.ErrOrStderr(), "[警告] %d 个推理框架、%d 个 YAML 模板的详情查询失败\n", frameworks, templates)
		}
		for _, row := range rows {
			_ = row.Put("envCount", deploymentConfigCount(row, "envs"))
			_ = row.Put("hostMappingCount", deploymentConfigCount(row, "hostIpNames"))
		}
		if agentMode(cmd) {
			return renderDeploymentAgent(cmd, rows, *page, *size)
		}
		columns := deploymentColumns
		if *show {
			columns = append([]recordColumn{{"Block ID", "blockId"}}, columns...)
		}
		if err := renderRecordTable(out, columns, rows, deploymentValue); err != nil {
			return err
		}
		if len(rows) == 0 {
			fmt.Fprintln(out, "暂无服务部署记录")
		}
		fmt.Fprintf(out, "第 %d 页 · 每页 %d 条 · 本页返回 %d 条\n", *page, *size, len(rows))
		if len(rows) > 0 {
			if !*show {
				fmt.Fprintln(out, "提示：加 --show-id 查看 Block ID")
			}
			for _, cfg := range []deploymentConfig{deploymentEnv, deploymentHosts} {
				fmt.Fprintf(out, "提示：运行 \"ml service deployment %s %s\" 查看%s\n", cfg.command, args[0], cfg.label)
			}
		}
		return nil
	})
	return cmd
}

func renderDeploymentAgent(cmd *cobra.Command, rows []platform.Record, page, size int) error {
	raw := []recordColumn{
		{"Block ID", "blockId"}, {"服务 ID", "serviceId"}, {"业务编码", "businessId"}, {"推理框架 ID", "inferId"}, {"YAML 模板 ID", "yamlId"},
		{"镜像名称", "imageName"}, {"镜像版本", "imageVersion"}, {"CPU 上限", "cpuLimit"}, {"内存上限", "memoryLimit"},
		{"GPU 上限", "gpuLimit"}, {"NPU 上限", "npuLimit"}, {"实例数", "replicas"}, {"可用实例数", "availableReplicas"},
		{"组件名称", "wiseEyeName"}, {"组件版本", "wiseEyeVersion"},
	}
	for _, col := range deploymentColumns {
		switch col.key {
		case "image", "resourceSpec", "framework", "yamlTemplate", "instanceCount":
			continue
		}
		raw = append(raw, col)
	}
	items := agentRows(rows, raw)
	return output.JSON(cmd.OutOrStdout(), agentTableList(deploymentColumns, rows, items, deploymentValue, agentFields(raw, nil), "paged", page, size, nil))
}
