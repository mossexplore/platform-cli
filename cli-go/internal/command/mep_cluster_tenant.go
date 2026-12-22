package command

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const monitorServiceRoute = "/ai/backend/mep/services/rtcContainer/queryResourceMonitorService"

func newTenantQuery(options Options, load loadConfig, name string) *cobra.Command {
	title, route, key := "租户服务资源占用", monitorServiceRoute, "serviceUsages"
	switch name {
	case "team":
		title, route, key = "团队资源配额", clusterPrefix+"queryClusterResourceQuotaList", "resourceQuotas"
	case "lm-service":
		title, key = "租户大模型服务资源占用", "lmsUsages"
	}
	group := &cobra.Command{Use: name, Short: "查询" + title}
	list := &cobra.Command{Use: "list CLUSTER_NAME BUSINESS_ID", Short: "分页查询" + title + "列表"}
	path := "ml mep-cluster assign " + name + " list CLUSTER_NAME BUSINESS_ID"
	list.Example = "# 查询" + title + "\n" + path
	var team *string
	if name != "team" {
		team = list.Flags().String("team-id", "", "团队 ID，从团队资源配额列表获取")
		setOptionHelp(list, "team-id", "团队 ID，从团队资源配额列表获取")
		list.Example += "\n\n# 查询指定团队的服务资源占用\n" + path + " --team-id TEAM_ID --agent"
	} else {
		list.Example += "\n\n# 查询团队配额及使用率并输出 Agent 数据\n" + path + " --page-size 200 --agent"
	}
	page, size := pagination(list, 10, 200)
	outputFlag(list)
	list.Args = func(cmd *cobra.Command, args []string) error {
		if err := positional(2)(cmd, args); err != nil {
			return err
		}
		if team != nil && cmd.Flags().Changed("team-id") && strings.TrimSpace(*team) == "" {
			return usageError{fmt.Errorf("--team-id 不能为空")}
		}
		return validatePagination(*page, *size, 200)
	}
	list.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		body := map[string]any{"clusterName": args[0], "businessId": args[1], "pageIndex": *page, "pageSize": *size}
		if team != nil {
			body["teamId"] = nil
			if cmd.Flags().Changed("team-id") {
				body["teamId"] = strings.TrimSpace(*team)
			}
		}
		if name == "lm-service" {
			body["deployFrom"] = "lms"
		}
		return queryClusterPage(cmd, api, format, route, key, body, *page, *size, func(items []platform.Record, total *int) error {
			if name == "team" {
				q := clusterList{name: name, title: title, key: key, route: route, statusKey: "isAllowPublic",
					statuses: EnumSpec{{Code: "true", Label: "是", Color: "green"}, {Code: "false", Label: "否", Color: "gray"}},
					columns:  []recordColumn{{"团队", "teamId"}},
					extras:   map[string]string{"quotaId": "配额 ID", "clusterId": "集群 ID", "clusterName": "集群名称", "businessId": "租户编码"}}
				q.addQuotas()
				q.columns = append(q.columns, recordColumn{"创建时间", "createTime"}, recordColumn{"更新时间", "updateTime"})
				return q.render(cmd, items, *page, *size, total)
			}
			view := newServiceUsage(name == "lm-service", api.ClusterEnvironments())
			return view.render(cmd, items, *page, *size, total)
		})
	})
	group.AddCommand(list)
	return group
}

var monitoredResources = []struct{ label, prefix, percent string }{
	{"CPU", "cpu", "cpuMaxUsagePercent24h"}, {"GPU", "gpu", "gpuMaxUsagePercent24h"},
	{"NPU", "npu", "npuMaxUsagePercent24h"}, {"内存", "mem", "memoryMaxUsagePercent24h"},
}

type serviceUsage struct {
	lm      bool
	id      string
	columns []recordColumn
	enums   map[string]EnumSpec
}

func newServiceUsage(lm bool, env map[string]string) serviceUsage {
	v := serviceUsage{lm: lm, id: "serviceId", columns: []recordColumn{{"服务名称", "serviceName"}, {"服务版本", "serviceVersion"}, {"环境", "env"}, {"实例数", "count"}, {"部署方式", "infraType"}},
		enums: map[string]EnumSpec{"infraType": serviceInfraTypes, "env": clusterEnum(env)}}
	if lm {
		v.id = "lmsId"
		v.columns = []recordColumn{{"服务名称", "lmsName"}, {"服务版本", "lmsVersion"}, {"实例数", "totalInstanceNum"}, {"部署方式", "infraType"}}
		v.enums = map[string]EnumSpec{"infraType": lmServiceEnums["infraType"]}
	}
	for _, r := range monitoredResources {
		v.columns = append(v.columns, recordColumn{r.label, r.prefix + "Occupy"})
	}
	if !lm {
		for _, r := range monitoredResources {
			v.columns = append(v.columns, recordColumn{r.label + "使用率（24 小时最大）", r.prefix + "Usage"})
		}
	}
	return v
}

// The monitor returns ratios, not percentages. Negative values indicate missing data.
func peakUsage(row platform.Record, key string) *float64 {
	ratio, err := strconv.ParseFloat(fieldText(row[key]), 64)
	pct := ratio * 100
	if err != nil || pct < 0 || math.IsNaN(pct) || math.IsInf(pct, 0) {
		return nil
	}
	return &pct
}

func (v serviceUsage) cell(row platform.Record, key string) clusterCell {
	if strings.HasSuffix(key, "Usage") {
		pct := peakUsage(row, key)
		if pct == nil {
			return clusterCell{text: "-", color: "gray"}
		}
		return clusterCell{text: fmt.Sprintf("%.2f%%", *pct), color: usageColor(*pct)}
	}
	text := fieldText(row[key])
	if spec, ok := v.enums[key]; ok {
		text = spec.Label(text)
	}
	return clusterCell{text: text}
}

func (v serviceUsage) render(cmd *cobra.Command, items []platform.Record, page, size int, total *int) error {
	out := cmd.OutOrStdout()
	if agentMode(cmd) {
		rows := agentRows(items, v.columns, v.id)
		fields := agentFields(v.columns, map[string]string{v.id: "服务 ID"})
		for key, spec := range v.enums {
			spec.describeField(fields, rows, key)
		}
		if !v.lm {
			for _, r := range monitoredResources {
				key := r.prefix + "Usage"
				fields[key] += "（原始比例，-1 表示无数据）"
				fields[r.percent] = r.label + " 最近 24 小时最大使用率（%，无数据时为 null）"
				for _, row := range rows {
					pct := clusterResource{percent: peakUsage(row, key)}
					if err := row.Put(r.percent, pct.roundedPercent()); err != nil {
						return err
					}
				}
			}
		}
		value := func(row platform.Record, key string) string { return v.cell(row, key).text }
		return output.JSON(out, agentTableList(v.columns, items, rows, value, fields, "paged", page, size, total))
	}
	if len(items) == 0 {
		fmt.Fprintln(out, "暂无服务资源占用记录")
	} else if err := v.table(out, items); err != nil {
		return err
	}
	return writePageFooter(out, page, size, len(items), total)
}

func (v serviceUsage) cards(out io.Writer, width int, items []platform.Record) error {
	for _, item := range items {
		var lines []output.CardLine
		for _, col := range v.columns {
			if strings.HasSuffix(col.key, "Usage") {
				continue
			}
			line := output.CardLine{Text: col.title + "：" + v.cell(item, col.key).text}
			if !v.lm && strings.HasSuffix(col.key, "Occupy") {
				peak := v.cell(item, strings.TrimSuffix(col.key, "Occupy")+"Usage")
				line.Progress = "24 小时最大使用率：" + peak.text
				line.Color = peak.color
			}
			lines = append(lines, line)
		}
		if err := output.Card(out, width, lines); err != nil {
			return err
		}
	}
	return nil
}

func (v serviceUsage) table(out io.Writer, items []platform.Record) error {
	width := output.TerminalWidth(out)
	if width < 120 {
		return v.cards(out, width, items)
	}
	compact := !v.lm && width < 200
	headers := columnTitles(v.columns)
	if compact {
		headers = []string{"服务信息", "CPU", "GPU", "NPU", "内存"}
		fmt.Fprintln(out, "资源列第一行为占用量，第二行为最近 24 小时最大使用率")
	}
	var data [][]clusterCell
	for _, item := range items {
		var row []clusterCell
		if compact {
			var info []string
			for _, col := range v.columns[:5] {
				info = append(info, col.title+"："+v.cell(item, col.key).text)
			}
			row = append(row, clusterCell{text: strings.Join(info, "\n")})
			for _, r := range monitoredResources {
				amount := output.WrapCell(fieldText(item[r.prefix+"Occupy"]), (width-48)/4)
				peak := v.cell(item, r.prefix+"Usage")
				row = append(row, clusterCell{text: amount + "\n" + peak.text, color: peak.color, colorStart: strings.Count(amount, "\n") + 1})
			}
		} else {
			for _, col := range v.columns {
				row = append(row, v.cell(item, col.key))
			}
		}
		data = append(data, row)
	}
	if compact {
		return renderClusterCells(out, headers, data, 1, 2, 3, 4)
	}
	return renderClusterCells(out, headers, data)
}
