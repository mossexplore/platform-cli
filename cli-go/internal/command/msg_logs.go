package command

import (
	"bufio"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var gatewayLogCategories = filterOptions{
	{Input: "run", APICode: "run", Label: "运行日志"},
	{Input: "interface", APICode: "interface", Label: "接口日志"},
	{Input: "gc", APICode: "gc", Label: "JVM 垃圾回收日志"},
	{Input: "router", APICode: "router", Label: "路由日志"},
	{Input: "service", APICode: "service", Label: "服务日志"},
	{Input: "switch", APICode: "switch", Label: "切换日志"},
	{Input: "stat", APICode: "stat", Label: "统计日志"},
	{Input: "access", APICode: "access", Label: "访问日志"},
}

func newMSGLogSearch(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: "log-search GATEWAY_ID", Short: "检索模型网关主机的业务日志文件",
		Long:        "检索模型网关主机的日志文件列表或正文。\n\n仅限超级管理员或超级管理员（只读）。交互终端可依次选择主机、类别和文件。非交互及 Agent 模式须指定 --type 并唯一定位目标。日志可能包含敏感信息。",
		Annotations: map[string]string{"admin_required": "true"},
		Example: `# 交互选择主机、类别和文件
ml msg host log-search GATEWAY_ID

# 仅列出运行日志文件
ml msg host log-search GATEWAY_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type run --list --no-input

# 检索指定日志中的关键词和前后各 5 行
ml msg host log-search GATEWAY_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type run --file FILE_NAME -k ERROR --grep-line 5`}
	flags := cmd.Flags()
	pod := flags.String("pod", "", "Pod 名称，须与 --cluster-name 一起使用，省略时从当前网关中选择")
	cluster := flags.String("cluster-name", "", "集群名称，须与 --pod 一起使用")
	var q podLogQuery
	validate := podLogFlags(cmd, &q, gatewayLogCategories, "")
	addAllBusinessFlag(cmd)
	setOptionHelp(cmd, allBusinessFlag, "显式跨租户查询指定网关，与默认范围相同")
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if err := positional(1)(cmd, args); err != nil {
			return err
		}
		if q.list {
			for _, name := range podLogBodyFlags {
				if flags.Changed(name) {
					return usageError{fmt.Errorf("--list 与 --%s 不能同时使用", name)}
				}
			}
		}
		if err := validate(); err != nil {
			return err
		}
		if q.kind == "" && (q.noInput || agentRequested(cmd) || !fromTerminal(cmd)) {
			return usageError{fmt.Errorf("非交互检索须通过 --type 指定日志类别")}
		}
		return nil
	}
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		return gatewayLogSearch(cmd, api, args[0], strings.TrimSpace(*pod), strings.TrimSpace(*cluster), q, !q.noInput && !agentMode(cmd) && fromTerminal(cmd))
	})
	return cmd
}

func gatewayLogSearch(cmd *cobra.Command, api *platform.API, gateway, pod, cluster string, q podLogQuery, interactive bool) error {
	input := bufio.NewReader(cmd.InOrStdin())
	body := map[string]any{"pageIndex": 1, "pageSize": 10, "status": "", "clusterName": cluster, "hostIp": ""}
	ids, err := gatewayBlockIDs(cmd, api, body, gateway, 10)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return &podLogTargetError{"POD_NOT_FOUND", "当前网关没有可用的主机", []string{}}
	}
	body["blockIds"] = ids
	fetch := func(page int) (platform.Record, error) {
		body["pageIndex"] = page
		return servicePost(cmd, api, servicePrefix+"queryGatewayHostList", body)
	}
	host, err := selectGatewayLogHost(cmd, input, fetch, pod, cluster, interactive)
	if err != nil {
		return err
	}
	if q.kind == "" {
		var rows [][]string
		for i, c := range gatewayLogCategories {
			rows = append(rows, []string{strconv.Itoa(i + 1), c.Input, c.Label})
		}
		index, err := chooseServiceLog(cmd, input, []string{"编号", "日志类别", "说明"}, rows, "日志类别", "--type", interactive)
		if err != nil {
			return err
		}
		q.kind = gatewayLogCategories[index].APICode
	}
	target := podLogTarget{gatewayID: gateway, pod: host.Text("nodeName"), cluster: host.Text("clusterName"), requestType: "gateway"}
	return searchPodLogs(cmd, api, target, q, interactive, input)
}

// Keep already visited pages for previous/next navigation. An explicit Pod must
// belong to the requested gateway and cluster before any log request is sent.
func selectGatewayLogHost(cmd *cobra.Command, input *bufio.Reader, fetch func(int) (platform.Record, error), pod, cluster string, interactive bool) (platform.Record, error) {
	var pages [][]platform.Record
	var match platform.Record
	seen := map[[2]string]bool{}
	total := -1
	done := false
	for page := 1; ; {
		if page > len(pages) {
			result, err := fetch(page)
			if err != nil {
				return nil, err
			}
			rows, err := responseRecords(result, "data")
			if err != nil {
				return nil, err
			}
			if raw := result["count"]; hasAgentValue(raw) {
				var n int
				if json.Unmarshal(raw, &n) != nil || n < 0 || total >= 0 && total != n {
					return nil, fmt.Errorf("网关主机总数无效或已变化，请重新查询")
				}
				total = n
			}
			for _, row := range rows {
				name, site := row.Text("nodeName"), row.Text("clusterName")
				if strings.TrimSpace(name) == "" || strings.TrimSpace(site) == "" {
					return nil, fmt.Errorf("网关主机缺少 Pod 名称或集群名称")
				}
				key := [2]string{site, name}
				if seen[key] {
					return nil, fmt.Errorf("网关主机分页重复或存在同集群重名 Pod，无法唯一定位")
				}
				seen[key] = true
				if pod != "" && name == pod && site == cluster {
					match = row
				}
			}
			if len(rows) > 10 || total >= 0 && (len(seen) > total || len(rows) == 0 && len(seen) < total) {
				return nil, fmt.Errorf("网关主机分页与总数不一致")
			}
			done = total >= 0 && len(seen) == total || total < 0 && len(rows) < 10
			if len(rows) == 0 {
				if page == 1 {
					return nil, &podLogTargetError{"POD_NOT_FOUND", "当前网关没有可用的主机", []string{}}
				}
				page--
			} else {
				pages = append(pages, rows)
			}
		}
		if pod != "" {
			if !done {
				page++
				continue
			}
			if match == nil {
				return nil, &podLogTargetError{"POD_NOT_FOUND", "指定网关中未找到该集群的 Pod，请核对 --pod 和 --cluster-name", []string{}}
			}
			return match, nil
		}
		rows := pages[page-1]
		if done && len(seen) == 1 {
			return rows[0], nil
		}
		if !interactive {
			var candidates []map[string]string
			for _, row := range rows {
				candidates = append(candidates, map[string]string{"podName": row.Text("nodeName"), "clusterName": row.Text("clusterName")})
			}
			if !agentMode(cmd) {
				if err := renderGatewayLogHosts(cmd, rows); err != nil {
					return nil, err
				}
			}
			return nil, &podLogTargetError{"POD_AMBIGUOUS", "无法唯一确定网关主机，请同时指定 --pod 和 --cluster-name，或用 ml msg host list 查看主机", candidates}
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "网关主机 · 第 %d 页\n", page)
		if err := renderGatewayLogHosts(cmd, rows); err != nil {
			return nil, err
		}
		next, index, err := readPodPageNavigation(cmd, input, page, len(rows), page < len(pages) || !done)
		if err != nil {
			return nil, err
		}
		if index >= 0 {
			return rows[index], nil
		}
		page = next
	}
}

func renderGatewayLogHosts(cmd *cobra.Command, items []platform.Record) error {
	cols := []recordColumn{{"集群", "clusterName"}, {"Pod 名称", "nodeName"}, {"IP 地址", "nodeHost"}, {"状态", "health_status"}, {"创建时间", "create_time"}, {"更新时间", "update_time"}}
	headers, rows := recordTableRows(cols, items, serviceValue)
	for i := range rows {
		rows[i] = append([]string{strconv.Itoa(i + 1)}, rows[i]...)
	}
	return output.ColoredTable(cmd.ErrOrStderr(), append([]string{"编号"}, headers...), rows, func(i, j int) string {
		if j == 4 {
			return serviceHostStatuses.Color(fieldText(items[i]["health_status"]))
		}
		return ""
	})
}
