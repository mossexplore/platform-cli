package command

import (
	"bufio"
	"fmt"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func newMSGNodeLogs(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: "log-search DEPLOY_ID", Short: "检索模型网关部署节点的业务日志文件",
		Long:        "检索指定部署下一个 Pod 的日志文件列表或正文。\n\n" + gatewayDeploymentAccess + "节点缺少集群名称时，可用 --block-id 查询所属工作负载或用 --cluster-name 指定集群。\n\n非交互及 Agent 模式须指定 --type 并唯一定位目标。日志可能包含敏感信息。",
		Annotations: map[string]string{"admin_required": "true"},
		Example: `# 交互选择部署节点、日志类别和文件
ml msg deployment node log-search DEPLOY_ID

# 从所属工作负载确认集群并列出运行日志文件
ml msg deployment node log-search DEPLOY_ID --block-id BLOCK_ID --pod POD_NAME --type run --list --no-input

# 检索指定节点的路由日志
ml msg deployment node log-search DEPLOY_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type router --file FILE_NAME -k TRACE_ID --grep-line 3`}
	f := cmd.Flags()
	pod := f.String("pod", "", "Pod 名称，省略时从当前部署的节点中选择")
	cluster := f.String("cluster-name", "", "部署所属集群名称，省略时从节点或工作负载获取")
	block := f.String("block-id", "", "所属 Block ID，用于核对部署和查询集群名称")
	var q podLogQuery
	gatewayLogFlags(cmd, &q, true)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		deploy := args[0]
		name, site := strings.TrimSpace(*pod), strings.TrimSpace(*cluster)
		interactive := !q.noInput && !agentMode(cmd) && fromTerminal(cmd)
		input := bufio.NewReader(cmd.InOrStdin())
		fetch := gatewayNodeLogPages(cmd, api, deploy, strings.TrimSpace(*block), site)
		row, err := selectGatewayLogHost(cmd, input, fetch, name, site, interactive, true)
		if err != nil {
			return err
		}
		target := podLogTarget{requestType: "gateway", deployID: deploy, nodeID: row.Text("nodeId"), pod: row.Text("nodeName"), cluster: row.Text("clusterName")}
		return searchGatewayLogFiles(cmd, api, target, q, interactive, input)
	})
	return cmd
}

// A deployment belongs to one cluster. Resolve it once and check every page
// against the same deployment, without falling back to a gateway-wide search.
func gatewayNodeLogPages(cmd *cobra.Command, api *platform.API, deploy, block, cluster string) func(int) (platform.Record, error) {
	verifyBlock := block != ""
	verified := false
	check := func(value string) error {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil
		}
		if cluster != "" && value != cluster {
			return fmt.Errorf("集群名称与目标部署不一致，请核对 --cluster-name 和部署 ID")
		}
		cluster = value
		return nil
	}
	return func(page int) (platform.Record, error) {
		result, err := servicePost(cmd, api, gatewayNodePath, map[string]any{"pageIndex": page, "pageSize": 10, "deployId": deploy, "status": "", "hostIp": "", "nodeHost": "", "clusterName": ""})
		if err != nil {
			return nil, err
		}
		rows, err := responseRecords(result, "data")
		if err != nil || len(rows) == 0 {
			return result, err
		}
		for _, r := range append(rows, result) {
			if _, ok := r["deployId"]; ok && r.Text("deployId") != deploy {
				return nil, fmt.Errorf("节点与指定部署 ID 不一致")
			}
			if id := strings.TrimSpace(r.Text("blockId")); id != "" {
				if block != "" && id != block {
					return nil, fmt.Errorf("部署与指定 Block ID 不一致")
				}
				block = id
			}
			if err := check(r.Text("clusterName")); err != nil {
				return nil, err
			}
		}
		if block != "" && !verified && (verifyBlock || cluster == "") {
			workload, err := findGatewayWorkload(cmd, api, block, deploy)
			if err != nil {
				return nil, err
			}
			if err := check(workload.Text("clusterName")); err != nil {
				return nil, err
			}
			verified = true
		}
		if cluster == "" {
			return nil, &podLogTargetError{"CLUSTER_REQUIRED", "部署节点缺少集群名称，请提供 --block-id 或 --cluster-name", []string{}}
		}
		for _, row := range rows {
			_ = row.Put("clusterName", cluster)
		}
		if err := result.Put("data", rows); err != nil {
			return nil, err
		}
		return result, nil
	}
}

func nodeLogHint(cmd *cobra.Command, deploy string, rows []platform.Record) error {
	for _, row := range rows {
		name := strings.TrimSpace(row.Text("nodeName"))
		if name == "" {
			continue
		}
		pod := "POD_NAME"
		if len(rows) == 1 {
			pod = quoteCommandArg(safeText(name))
		}
		hint := "ml msg deployment node log-search " + quoteCommandArg(safeText(deploy)) + " --pod " + pod
		if strings.TrimSpace(row.Text("clusterName")) == "" && strings.TrimSpace(row.Text("blockId")) == "" {
			hint += " --block-id BLOCK_ID"
		}
		return output.WriteCommandHint(cmd.OutOrStdout(), "检索部署节点日志", hint)
	}
	return nil
}
