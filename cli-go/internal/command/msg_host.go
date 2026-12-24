package command

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var gatewayHostColumns = []recordColumn{
	{"集群", "clusterName"}, {"Pod 名称", "nodeName"}, {"IP 地址", "nodeHost"},
	{"规格", "spec"}, {"状态", "health_status"}, {"CPU", "cpuUsage"}, {"内存", "memUsage"},
	{"创建时间", "create_time"}, {"更新时间", "update_time"},
}

type gatewayHostQuery struct {
	page, size      int
	hosts           []string
	cluster, status string
}

func gatewayHostFlags(list *cobra.Command, includeCluster bool) *gatewayHostQuery {
	q := &gatewayHostQuery{}
	target, statusLabel := "部署", "节点状态"
	if includeCluster {
		target, statusLabel = "网关", "主机状态"
	}
	flags := list.Flags()
	status := flags.String("status", "", statusLabel)
	choices := clusterFilters(serviceHostStatuses)
	setOptionHelp(list, "status", statusLabel+"（支持名称或编码）", choices.labeledInputs()...)
	if includeCluster {
		flags.StringVar(&q.cluster, "cluster-name", "", "集群名称")
	}
	hosts := clusterHostFlag(list)
	page, size := pagination(list, 10, 200)
	outputFlag(list)
	addAllBusinessFlag(list)
	setOptionHelp(list, allBusinessFlag, "显式跨租户查询指定"+target+"，与默认范围相同")

	list.Args = func(cmd *cobra.Command, args []string) error {
		if err := positional(1)(cmd, args); err != nil {
			return err
		}
		if err := validatePagination(*page, *size, 200); err != nil {
			return err
		}
		if flags.Changed("status") {
			choice, ok := choices.find(strings.TrimSpace(*status))
			if !ok {
				return usageError{fmt.Errorf("--status 不支持 %q，请运行 %s --help 查看可选值", *status, cmd.CommandPath())}
			}
			q.status = choice.APICode
		}
		if flags.Changed("cluster-name") && strings.TrimSpace(q.cluster) == "" {
			return usageError{fmt.Errorf("--cluster-name 不能为空")}
		}
		if err := normalizeClusterHosts(hosts); err != nil {
			return err
		}
		q.page, q.size, q.hosts = *page, *size, *hosts
		return nil
	}
	return q
}

func newMSGHost(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "host", Short: "查询模型网关主机"}
	list := &cobra.Command{
		Use: "list GATEWAY_ID", Short: "分页查询指定模型网关的主机视图",
		Long:        "分页查询指定模型网关的主机视图。\n\n仅限超级管理员或超级管理员（只读）。默认可跨租户按网关 ID 查询，指定 -A 也只查询该网关。",
		Annotations: map[string]string{"admin_required": "true"},
		Example: `# 查询指定网关的主机
ml msg host list GATEWAY_ID

# 查询指定集群中的异常主机
ml msg host list GATEWAY_ID --cluster-name CLUSTER_NAME --status 异常

# 按多个主机地址查询第二页
ml msg host list GATEWAY_ID -A --host HOST_A --host HOST_B --page 2 --page-size 50 --agent`,
	}
	group.AddCommand(list, newMSGLogSearch(options, load))
	q := gatewayHostFlags(list, true)
	list.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		addresses := strings.Join(q.hosts, "\n")
		body := map[string]any{"status": q.status, "clusterName": strings.TrimSpace(q.cluster), "hostIp": addresses, "pageSize": q.size, "pageIndex": q.page}
		ids, err := gatewayBlockIDs(cmd, api, body, args[0], q.size)
		if err != nil {
			return err
		}
		render := func(items []platform.Record, total *int) error {
			if err := renderGatewayHosts(cmd, items, q.page, q.size, total, ""); err != nil {
				return err
			}
			if !agentMode(cmd) {
				for _, row := range items {
					if strings.TrimSpace(row.Text("nodeName")) != "" && strings.TrimSpace(row.Text("clusterName")) != "" {
						return output.WriteCommandHint(cmd.OutOrStdout(), "检索模型网关主机日志", "ml msg host log-search "+quoteCommandArg(safeText(args[0])))
					}
				}
			}
			return nil
		}
		if len(ids) == 0 {
			if format == "json" && !agentMode(cmd) {
				return output.JSON(cmd.OutOrStdout(), json.RawMessage(`{"result":{"code":0,"data":[],"count":0}}`))
			}
			zero := 0
			return render(nil, &zero)
		}
		if addresses != "" {
			body["nodeHost"] = addresses
		}
		body["blockIds"] = ids
		return queryClusterPage(cmd, api, format, servicePrefix+"queryGatewayHostList", "data", body, q.page, q.size, render)
	})
	return group
}

// Block pagination starts at one even when the requested host page is later.
func gatewayBlockIDs(cmd *cobra.Command, api *platform.API, filters map[string]any, gateway string, size int) ([]string, error) {
	body := maps.Clone(filters)
	body["gatewayId"], body["nodeHost"] = gateway, body["hostIp"]
	var ids []string
	seen := map[string]bool{}
	received, total := 0, -1
	for page := 1; ; page++ {
		body["pageIndex"] = page
		result, err := servicePost(cmd, api, servicePrefix+"gateway/queryServiceByGatewayId", body)
		if err != nil {
			return nil, fmt.Errorf("查询模型网关 Block 失败：%w", err)
		}
		rows, err := responseRecords(result, "data")
		if err != nil {
			return nil, err
		}
		if raw := result["count"]; len(raw) > 0 && string(raw) != "null" {
			var n int
			if json.Unmarshal(raw, &n) != nil || n < 0 || total >= 0 && n != total {
				return nil, fmt.Errorf("模型网关 Block 总数无效或已变化")
			}
			total = n
		}
		before := len(ids)
		for _, row := range rows {
			id := strings.TrimSpace(row.Text("blockId"))
			if id == "" {
				return nil, fmt.Errorf("模型网关记录缺少 Block ID")
			}
			if _, ok := row["gatewayId"]; ok && row.Text("gatewayId") != gateway {
				return nil, fmt.Errorf("Block 所属网关与指定网关不一致")
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		received += len(rows)
		if len(rows) > 0 && before == len(ids) {
			return nil, fmt.Errorf("模型网关 Block 分页重复")
		}
		if total >= 0 {
			if received == total {
				return ids, nil
			}
			if received > total || len(rows) == 0 {
				return nil, fmt.Errorf("模型网关 Block 分页不完整")
			}
		} else if len(rows) < size {
			return ids, nil
		}
	}
}

func renderGatewayHosts(cmd *cobra.Command, items []platform.Record, page, size int, total *int, deployID string) error {
	out := cmd.OutOrStdout()
	columns, empty := gatewayHostColumns, "暂无模型网关主机"
	if deployID != "" {
		columns, empty = gatewayHostColumns[1:], "暂无部署节点"
	}
	value := func(r platform.Record, key string) string {
		v := fieldText(r[key])
		switch key {
		case "health_status":
			return serviceHostStatuses.Label(v)
		case "cpuUsage", "memUsage":
			text, _ := gatewayUsage(v)
			return text
		case "create_time", "update_time":
			return dateText(r[key])
		}
		return v
	}
	if agentMode(cmd) {
		rows := agentRows(items, columns)
		fields := agentFields(columns, map[string]string{"cpuUsage": "CPU 使用率（比例，1 表示 100%）", "memUsage": "内存使用率（比例，1 表示 100%）"})
		if deployID != "" {
			fields["deployId"], fields["nodeId"] = "部署 ID", "节点 ID"
			for i, row := range rows {
				_ = row.Put("deployId", deployID)
				if raw := items[i]["nodeId"]; hasAgentValue(raw) {
					row["nodeId"] = raw
				}
			}
		}
		serviceHostStatuses.describeField(fields, rows, "health_status")
		return output.JSON(out, agentTableList(columns, items, rows, value, fields, "paged", page, size, total))
	}
	headers, rows := recordTableRows(columns, items, value)
	if len(items) == 0 {
		fmt.Fprintln(out, empty)
	} else if err := output.ColoredTable(out, headers, rows, func(i, j int) string {
		key := columns[j].key
		switch key {
		case "health_status":
			return serviceHostStatuses.Color(fieldText(items[i][key]))
		case "cpuUsage", "memUsage":
			_, color := gatewayUsage(fieldText(items[i][key]))
			return color
		}
		return ""
	}); err != nil {
		return err
	}
	return writePageFooter(out, page, size, len(items), total)
}
