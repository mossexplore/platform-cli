package command

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const (
	gatewayWorkloadPath     = servicePrefix + "gateway/queryDeployByBlockId"
	gatewayNodePath         = servicePrefix + "gateway/queryInfraInfoByDeployId"
	gatewayDeploymentAccess = "仅限超级管理员或超级管理员（只读）。默认可跨租户按 ID 查询。"
)

var gatewaySLB = EnumSpec{{Code: "true", Label: "是"}, {Code: "false", Label: "否"}}
var gatewayWorkloadColumns = []recordColumn{
	{"deployId", "deployId"}, {"工作负载名称", "workLoadName"}, {"实例数", "replicas"}, {"部署 YAML", "hasYaml"},
	{"是否关联过 SLB", "associateUpstream"}, {"创建时间", "createTime"}, {"更新时间", "updateTime"},
}

func newMSGBlock(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "block", Short: "查询模型网关 Block 工作负载"}
	list := &cobra.Command{Use: "list BLOCK_ID", Short: "分页查询指定 Block 的工作负载",
		Long:        "分页查询指定 Block 的工作负载。\n\n" + gatewayDeploymentAccess + "表格和 Agent 只显示 YAML 是否可查看，完整 JSON 可能包含敏感配置。",
		Annotations: map[string]string{"admin_required": "true"},
		Example: `# 查看工作负载并获取部署 ID
ml msg deployment block list BLOCK_ID

# 查询第二页工作负载
ml msg deployment block list BLOCK_ID --page 2 --page-size 20

# 获取不含 YAML 正文的摘要
ml msg deployment block list BLOCK_ID --agent`}
	page, size := pagination(list, 10, deploymentPageLimit)
	list.Args = func(cmd *cobra.Command, args []string) error {
		if err := positional(1)(cmd, args); err != nil {
			return err
		}
		return validatePagination(*page, *size, deploymentPageLimit)
	}
	list.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		p, err := gatewayWorkloadPage(cmd, api, args[0], *page, *size)
		if err != nil {
			return err
		}
		if format == "json" && !agentMode(cmd) {
			return output.JSON(cmd.OutOrStdout(), p.raw)
		}
		return renderGatewayWorkloads(cmd, args[0], p, *page, *size)
	})
	yaml := &cobra.Command{Use: "yaml BLOCK_ID", Short: "查看指定工作负载的部署 YAML",
		Long:        "查看指定工作负载的部署 YAML。\n\n" + gatewayDeploymentAccess + "在指定 Block 中按部署 ID 逐页查找。配置可能包含敏感信息，请妥善保管。",
		Annotations: map[string]string{"admin_required": "true", "text_output": "true"},
		Example: `# 查看工作负载的部署 YAML
ml msg deployment block yaml BLOCK_ID --deploy-id DEPLOY_ID

# 将部署 YAML 保存到本地
ml msg deployment block yaml BLOCK_ID --deploy-id DEPLOY_ID --file FILE_PATH`}
	deploy := yaml.Flags().String("deploy-id", "", "部署 ID，可通过 ml msg deployment block list 查询")
	_ = yaml.MarkFlagRequired("deploy-id")
	file := yaml.Flags().String("file", "", "本地 YAML 保存路径，父目录须已存在，已有文件不覆盖")
	setOptionType(yaml, "file", "PATH")
	yaml.Args = func(cmd *cobra.Command, args []string) error {
		if err := positional(1)(cmd, args); err != nil {
			return err
		}
		if strings.TrimSpace(*deploy) == "" {
			return usageError{fmt.Errorf("请使用 --deploy-id 指定部署 ID")}
		}
		if cmd.Flags().Changed("file") && strings.TrimSpace(*file) == "" {
			return usageError{fmt.Errorf("--file 不能为空")}
		}
		return nil
	}
	yaml.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		row, err := findGatewayWorkload(cmd, api, args[0], strings.TrimSpace(*deploy))
		if err != nil {
			return err
		}
		info := agentRecord(row, "deployId", "workLoadName")
		_ = info.Put("blockId", args[0])
		return renderYAMLContent(cmd, info, format, *file, "deployYaml", row.Text("deployYaml"), safeText(row.Text("workLoadName")), "工作负载部署")
	})
	for _, cmd := range []*cobra.Command{list, yaml} {
		group.AddCommand(cmd)
		outputFlag(cmd)
		addAllBusinessFlag(cmd)
		setOptionHelp(cmd, allBusinessFlag, "显式跨租户查询指定 Block，与默认范围相同")
	}
	return group
}

func newMSGNode(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "node", Short: "查询模型网关部署节点"}
	list := &cobra.Command{Use: "list DEPLOY_ID", Short: "分页查询指定部署的节点",
		Long:        "分页查询指定部署的节点。\n\n" + gatewayDeploymentAccess + "使用工作负载列表中的部署 ID。",
		Annotations: map[string]string{"admin_required": "true"},
		Example: `# 查看部署节点
ml msg deployment node list DEPLOY_ID

# 查询指定地址的异常节点
ml msg deployment node list DEPLOY_ID --status 异常 --host HOST_A --host HOST_B

# 分页查询未发布的节点
ml msg deployment node list DEPLOY_ID --status 2 --page 2 --page-size 20 --agent`}
	group.AddCommand(list, newMSGNodeLogs(options, load))
	q := gatewayHostFlags(list, false)
	list.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		body := map[string]any{
			"status": q.status, "clusterName": "",
			"hostIp": strings.Join(q.hosts, "\n"), "nodeHost": strings.Join(q.hosts, ","),
		}
		p, err := queryGatewayPage(cmd, api, gatewayNodePath, "deployId", args[0], q.page, q.size, body)
		if err != nil {
			return err
		}
		if format == "json" && !agentMode(cmd) {
			return output.JSON(cmd.OutOrStdout(), p.raw)
		}
		if err := renderGatewayHosts(cmd, p.rows, q.page, q.size, p.listTotal(q.page, q.size), args[0]); err != nil {
			return err
		}
		if !agentMode(cmd) {
			return nodeLogHint(cmd, args[0], p.rows)
		}
		return nil
	})
	return group
}

type gatewayPage struct {
	raw   json.RawMessage
	rows  []platform.Record
	total *int
}

func (p gatewayPage) listTotal(page, size int) *int {
	return checkedPageTotal(p.total, page, size, len(p.rows))
}

func gatewayWorkloadPage(cmd *cobra.Command, api *platform.API, block string, page, size int) (gatewayPage, error) {
	return queryGatewayPage(cmd, api, gatewayWorkloadPath, "blockId", block, page, size, map[string]any{})
}

func queryGatewayPage(cmd *cobra.Command, api *platform.API, route, key, id string, page, size int, body map[string]any) (gatewayPage, error) {
	body[key], body["pageIndex"], body["pageSize"] = id, page, size
	raw, err := api.JSON(cmd.Context(), http.MethodPost, route, nil, body)
	if err != nil {
		return gatewayPage{}, err
	}
	result, err := platform.Result(raw, cmd.Short, false)
	if err != nil {
		return gatewayPage{}, err
	}
	rows, err := responseRecords(result, "data")
	if err != nil {
		return gatewayPage{}, err
	}
	if len(rows) > size {
		return gatewayPage{}, fmt.Errorf("返回记录超过每页 %d 条的限制", size)
	}
	for _, row := range rows {
		if _, ok := row[key]; ok && row.Text(key) != id {
			return gatewayPage{}, fmt.Errorf("返回记录与指定的 %s 不一致", key)
		}
	}
	var total *int
	if json.Unmarshal(result["count"], &total) != nil || total != nil && *total < 0 {
		total = nil
	}
	return gatewayPage{raw, rows, total}, nil
}

func findGatewayWorkload(cmd *cobra.Command, api *platform.API, block, deploy string) (platform.Record, error) {
	seen := map[string]bool{}
	var total *int
	for page := 1; ; page++ {
		p, err := gatewayWorkloadPage(cmd, api, block, page, deploymentPageLimit)
		if err != nil {
			return nil, err
		}
		if p.total != nil {
			if total != nil && *p.total != *total {
				return nil, fmt.Errorf("工作负载总数发生变化，请重新查询")
			}
			total = p.total
		}
		var match platform.Record
		for _, row := range p.rows {
			id := strings.TrimSpace(row.Text("deployId"))
			if id == "" || seen[id] {
				return nil, fmt.Errorf("工作负载缺少部署 ID 或部署 ID 重复，无法可靠定位")
			}
			seen[id] = true
			if id == deploy {
				match = row
			}
		}
		if total != nil && (len(seen) > *total || len(p.rows) == 0 && len(seen) < *total) {
			return nil, fmt.Errorf("工作负载分页与总数不一致，无法可靠定位")
		}
		if match != nil {
			return match, nil
		}
		if total != nil && len(seen) == *total || total == nil && len(p.rows) < deploymentPageLimit {
			break
		}
	}
	return nil, fmt.Errorf("该 Block 下未找到指定部署")
}

func renderGatewayWorkloads(cmd *cobra.Command, block string, p gatewayPage, page, size int) error {
	out := cmd.OutOrStdout()
	total := p.listTotal(page, size)
	var nodes, yamls []string
	for _, row := range p.rows {
		has := strings.TrimSpace(row.Text("deployYaml")) != ""
		_ = row.Put("hasYaml", has)
		_ = row.Put("blockId", block)
		_ = row.Put("associateUpstream", string(row["associateUpstream"]) == "true")
		if id := strings.TrimSpace(row.Text("deployId")); id != "" {
			nodes = append(nodes, id)
			if has {
				yamls = append(yamls, id)
			}
		}
	}
	value := func(r platform.Record, key string) string {
		if key == "associateUpstream" {
			return gatewaySLB.Label(fieldText(r[key]))
		}
		return blockValue(r, key)
	}
	if agentMode(cmd) {
		items := agentRows(p.rows, gatewayWorkloadColumns, "blockId")
		fields := agentFields(gatewayWorkloadColumns, map[string]string{"blockId": "Block ID", "hasYaml": "是否有部署 YAML"})
		gatewaySLB.describeField(fields, items, "associateUpstream")
		deploymentYAMLAvailability.describeField(fields, items, "hasYaml")
		return output.JSON(out, agentTableList(gatewayWorkloadColumns, p.rows, items, value, fields, "paged", page, size, total))
	}
	if len(p.rows) == 0 {
		fmt.Fprintln(out, "暂无模型网关工作负载")
	} else if err := renderRecordTable(out, gatewayWorkloadColumns, p.rows, value, deploymentYAMLColors); err != nil {
		return err
	}
	if err := writePageFooter(out, page, size, len(p.rows), total); err != nil {
		return err
	}
	target := func(ids []string) string {
		if len(ids) == 1 {
			return quoteCommandArg(safeText(ids[0]))
		}
		return "DEPLOY_ID"
	}
	if len(nodes) > 0 {
		if err := output.WriteCommandHint(out, "查看部署节点", "ml msg deployment node list "+target(nodes)); err != nil {
			return err
		}
	}
	if len(yamls) > 0 {
		return output.WriteCommandHint(out, "查看工作负载的部署 YAML", "ml msg deployment block yaml "+quoteCommandArg(safeText(block))+" --deploy-id "+target(yamls))
	}
	return nil
}
