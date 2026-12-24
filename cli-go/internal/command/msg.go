package command

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var gatewayStatus = EnumSpec{{"0", "正常", "green"}, {"1", "异常", "red"}}

var gatewayColumns = []recordColumn{
	{"网关 ID", "gatewayId"}, {"网关名称", "gatewayName"}, {"环境", "env"}, {"状态", "status"},
	{"服务实例", "count"}, {"业务编码", "businessId"}, {"runtime 集群名称", "runtimeClusterName"}, {"部署方式", "infraType"},
	{"CPU 使用率", "currentCpuUsage"}, {"内存", "currentMemUsage"}, {"部署时间", "createTime"}, {"更新时间", "updateTime"},
}

func newMSG(options Options, load loadConfig) *cobra.Command {
	const access = "仅限超级管理员或超级管理员（只读）。网关列表默认查询当前租户。用 -A 查询全部租户，或用 --business-id 指定租户。"
	group := &cobra.Command{Use: "msg", Short: "查询模型网关", Long: "查询模型网关。\n\n" + access}
	list := &cobra.Command{Use: "list", Short: "分页查询模型网关列表", Long: "分页查询模型网关列表。\n\n" + access,
		Annotations: map[string]string{"admin_required": "true"},
		Example:     "# 查询全部租户的异常网关\nml msg list -A --status 异常\n\n# 按租户和网关名称查询\nml msg list --business-id BUSINESS_ID --name GATEWAY_NAME\n\n# 查询当前租户的第二页并输出结构化结果\nml msg list --page 2 --page-size 50 --agent"}
	group.AddCommand(list, newMSGHost(options, load), newMSGDeployment(options, load))
	flags := list.Flags()
	name := flags.String("name", "", "网关名称")
	status := flags.String("status", "", "网关状态")
	choices := clusterFilters(gatewayStatus)
	setOptionHelp(list, "status", "网关状态（支持名称或编码）", choices.labeledInputs()...)
	business := flags.String("business-id", "", "目标租户的业务编码")
	page, size := pagination(list, 10, 200)
	outputFlag(list)
	addAllBusinessFlag(list)
	list.MarkFlagsMutuallyExclusive("business-id", allBusinessFlag)
	list.Args = func(cmd *cobra.Command, args []string) error {
		if err := positional(0)(cmd, args); err != nil {
			return err
		}
		if flags.Changed("business-id") && flags.Changed(allBusinessFlag) {
			return usageError{fmt.Errorf("--business-id 与 --all-business 不能同时使用")}
		}
		if flags.Changed("business-id") && strings.TrimSpace(*business) == "" {
			return usageError{fmt.Errorf("--business-id 不能为空")}
		}
		if flags.Changed("status") {
			choice, ok := choices.find(strings.TrimSpace(*status))
			if !ok {
				return usageError{fmt.Errorf("--status 不支持 %q，请运行 ml msg list --help 查看可选值", *status)}
			}
			*status = choice.APICode
		}
		return validatePagination(*page, *size, 200)
	}
	list.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
		body := map[string]any{"pageIndex": *page, "pageSize": *size, "gatewayName": strings.TrimSpace(*name), "teamId": "", "upstreamName": "", "status": nil}
		setListBusiness(body, cmd, api.BusinessID())
		if flags.Changed("business-id") {
			body["businessId"] = strings.TrimSpace(*business)
		}
		if flags.Changed("status") {
			body["status"] = *status
		}
		return queryClusterPage(cmd, api, format, "/ai/backend/mep/services/gateway/queryGatewayList", "gateways", body, *page, *size, func(items []platform.Record, total *int) error {
			return renderGateways(cmd, items, clusterEnum(api.ClusterEnvironments()), *page, *size, total)
		})
	})
	return group
}

func gatewayUsage(raw string) (string, string) {
	ratio, err := strconv.ParseFloat(raw, 64)
	if err != nil || ratio < 0 || math.IsNaN(ratio) || math.IsInf(ratio*100, 0) {
		return "-", ""
	}
	color := "green"
	if ratio > 0.9 {
		color = "red"
	} else if ratio >= 0.6 {
		color = "orange"
	}
	return fmt.Sprintf("%.2f%%", ratio*100), color
}

func renderGateways(cmd *cobra.Command, items []platform.Record, env EnumSpec, page, size int, total *int) error {
	out := cmd.OutOrStdout()
	value := func(r platform.Record, key string) string {
		v := fieldText(r[key])
		switch key {
		case "infraType":
			return serviceInfraTypes.Label(v)
		case "env":
			return env.Label(v)
		case "status":
			return gatewayStatus.Label(v)
		case "currentCpuUsage", "currentMemUsage":
			text, _ := gatewayUsage(v)
			return text
		case "createTime", "updateTime":
			return dateText(r[key])
		}
		return v
	}
	if agentMode(cmd) {
		rows := agentRows(items, gatewayColumns)
		fields := agentFields(gatewayColumns, map[string]string{
			"count":           "当前网关的服务实例数",
			"currentCpuUsage": "CPU 使用率（比例，1 表示 100%）",
			"currentMemUsage": "内存使用率（比例，1 表示 100%）",
		})
		gatewayStatus.describeField(fields, rows, "status")
		env.describeField(fields, rows, "env")
		serviceInfraTypes.describeField(fields, rows, "infraType")
		return output.JSON(out, agentTableList(gatewayColumns, items, rows, value, fields, "paged", page, size, total))
	}
	headers, rows := recordTableRows(gatewayColumns, items, value)
	if len(items) == 0 {
		fmt.Fprintln(out, "暂无模型网关")
	} else if err := output.ColoredTable(out, headers, rows, func(i, j int) string {
		key := gatewayColumns[j].key
		switch key {
		case "status":
			return gatewayStatus.Color(fieldText(items[i][key]))
		case "currentCpuUsage", "currentMemUsage":
			_, color := gatewayUsage(fieldText(items[i][key]))
			return color
		}
		return ""
	}); err != nil {
		return err
	}
	return writePageFooter(out, page, size, len(items), total)
}
