package command

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func capacityValue(row platform.Record, key string) json.RawMessage {
	raw := row[key]
	if len(raw) == 0 || string(raw) == "null" {
		return json.RawMessage("0")
	}
	return raw
}

func (r resourceSpec) usage(row platform.Record) clusterResource {
	used, limit := fieldText(capacityValue(row, r.used)), fieldText(capacityValue(row, r.limit))
	v := resourceUsage(used, limit)
	if r.occupied != "" {
		v.ratio = used + "/" + fieldText(capacityValue(row, r.occupied)) + "/" + limit
	}
	return v
}

func (q clusterList) resource(key string) (resourceSpec, bool) {
	for _, r := range q.resources {
		if key == r.key+"UsagePercent" {
			return r, true
		}
	}
	return resourceSpec{}, false
}

func (q clusterList) value(row platform.Record, key string) string {
	if r, ok := q.resource(key); ok {
		return r.usage(row).ratio
	}
	if key == q.statusKey {
		return q.statuses.Label(fieldText(row[key]))
	}
	if key == "createTime" || key == "updateTime" {
		return dateText(row[key])
	}
	return fieldText(row[key])
}

func (q clusterList) agent(out io.Writer, items []platform.Record, page, size int, total *int) error {
	fields := agentFields(q.columns, q.extras)
	keys := make([]string, 0, len(fields))
	for key := range fields {
		if _, computed := q.resource(key); !computed {
			keys = append(keys, key)
		}
	}
	rows := agentRows(items, nil, keys...)
	for _, r := range q.resources {
		label := strings.TrimSuffix(r.title, "占比")
		fields[r.used] = label + "实际使用量"
		fields[r.limit] = label + "总量"
		if r.occupied != "" {
			fields[r.occupied] = r.title + "已占用量（团队分配配额与未分配团队实际用量之和）"
			fields[r.limit] = r.title + "已分配总额"
		}
		pctKey := r.key + "UsagePercent"
		fields[pctKey] = label + "使用率（实际使用量除以总量的百分比，无有效总量时为 null）"
		for i, row := range rows {
			row[r.used], row[r.limit] = capacityValue(items[i], r.used), capacityValue(items[i], r.limit)
			if r.occupied != "" {
				row[r.occupied] = capacityValue(items[i], r.occupied)
			}
			if err := row.Put(pctKey, r.usage(items[i]).roundedPercent()); err != nil {
				return err
			}
		}
	}
	if q.statusKey != "" {
		q.statuses.describeField(fields, rows, q.statusKey)
	}
	return output.JSON(out, agentTableList(q.columns, items, rows, q.value, fields, "paged", page, size, total))
}

func (q clusterList) render(cmd *cobra.Command, items []platform.Record, page, size int, total *int) error {
	out := cmd.OutOrStdout()
	if agentMode(cmd) {
		return q.agent(out, items, page, size, total)
	}
	width := output.TerminalWidth(out)
	if len(items) == 0 {
		fmt.Fprintln(out, "暂无集群"+q.title+"记录")
	} else {
		if q.name == "assign" {
			fmt.Fprintln(out, output.WrapCell("配额格式：实际使用量 / 已占用量 / 已分配总额    使用率：实际使用量 ÷ 已分配总额", width))
		}
		var err error
		switch {
		case width < 120 || (width < 140 && q.name != "pv"):
			err = q.cards(out, width, items)
		case q.name == "assign" && width < 320 || q.name == "team" && width < 280:
			err = q.assignmentSections(out, width, items)
		default:
			err = q.table(out, width, items)
		}
		if err != nil {
			return err
		}
	}
	return writePageFooter(out, page, size, len(items), total)
}

func (q clusterList) cards(out io.Writer, width int, items []platform.Record) error {
	for _, item := range items {
		var lines []output.CardLine
		if q.name == "team" {
			team := "团队：" + q.value(item, "teamId")
			if strings.Contains(output.WrapCell(team, width-4), "\n") {
				team = "团队：\n" + q.value(item, "teamId")
			}
			lines = append(lines, output.CardLine{Text: team}, output.CardLine{Text: "是否使用公共资源：" + q.value(item, q.statusKey), Color: q.statuses.Color(fieldText(item[q.statusKey]))})
		}
		for _, col := range q.columns {
			if q.name == "team" && (col.key == "teamId" || col.key == q.statusKey) {
				continue
			}
			if q.name == "assign" || q.name == "team" {
				switch col.key {
				case "cpuUsagePercent":
					lines = append(lines, output.CardLine{}, output.CardLine{Text: "普通配额"})
				case "elasticCpuUsagePercent":
					lines = append(lines, output.CardLine{}, output.CardLine{Text: "弹性配额"})
				case "registryAddress", "roleRegistryAddress", "createTime":
					lines = append(lines, output.CardLine{})
				}
			}
			line := output.CardLine{Text: col.title + "：" + q.value(item, col.key)}
			if r, ok := q.resource(col.key); ok {
				line.Progress, line.Color = r.usage(item).progress()
			} else if col.key == q.statusKey {
				line.Color = q.statuses.Color(fieldText(item[col.key]))
			}
			lines = append(lines, line)
		}
		if err := output.Card(out, width, lines); err != nil {
			return err
		}
	}
	return nil
}

type clusterCell struct {
	text, color string
	colorStart  int
	singleLine  bool
}

func progressCell(usage clusterResource, width int) clusterCell {
	ratio := output.WrapCell(usage.ratio, width)
	bar, color := usage.progress()
	if bar == "" {
		return clusterCell{text: ratio}
	}
	return clusterCell{text: ratio + "\n" + output.WrapCell(bar, width), color: color, colorStart: strings.Count(ratio, "\n") + 1}
}

func renderClusterCells(out io.Writer, headers []string, data [][]clusterCell, fixed ...int) error {
	return drawClusterCells(out, headers, data, false, fixed...)
}
func drawClusterCells(out io.Writer, headers []string, data [][]clusterCell, firstID bool, fixed ...int) error {
	rows := make([][]string, len(data))
	for i, row := range data {
		for _, cell := range row {
			rows[i] = append(rows[i], cell.text)
		}
	}
	table := output.LineColoredTable
	if firstID {
		table = output.LineColoredIDTable
	}
	return table(out, headers, rows, func(i, j, line int) string {
		cell := data[i][j]
		if line == cell.colorStart || (!cell.singleLine && line > cell.colorStart) {
			return cell.color
		}
		return ""
	}, fixed...)
}

func (q clusterList) table(out io.Writer, width int, items []platform.Record) error {
	columns := q.columns
	compact := q.name == "node" && width < 180
	// Leave enough room for non-resource headers, padding and borders.
	resourceWidth := (width - 80) / 5
	if compact {
		columns = append([]recordColumn{{"主机信息", "info"}}, q.columns[1:6]...)
		resourceWidth = (width - 50) / 5
	} else if q.name == "assign" {
		resourceWidth = (width - 176) / 8
	} else if q.name == "team" {
		resourceWidth = (width - 132) / 8
	}
	var fixed []int
	for j, col := range columns {
		if _, ok := q.resource(col.key); ok {
			fixed = append(fixed, j)
		}
	}
	data := make([][]clusterCell, len(items))
	for i, item := range items {
		for _, col := range columns {
			var cell clusterCell
			if col.key == "info" {
				host := output.WrapCell(q.value(item, "host"), 30)
				cell.text = host + "\n调度状态：" + q.value(item, q.statusKey) + "\n创建时间：" + q.value(item, "createTime") + "\n更新时间：" + q.value(item, "updateTime")
				cell.colorStart = strings.Count(host, "\n") + 1
				cell.singleLine = true
				cell.color = q.statuses.Color(fieldText(item[q.statusKey]))
			} else if r, ok := q.resource(col.key); ok {
				cell = progressCell(r.usage(item), resourceWidth)
			} else {
				cell.text = q.value(item, col.key)
				if col.key == q.statusKey {
					cell.color = q.statuses.Color(fieldText(item[col.key]))
				}
			}
			data[i] = append(data[i], cell)
		}
	}
	return drawClusterCells(out, columnTitles(columns), data, q.name == "team", fixed...)
}

func (q clusterList) assignmentSections(out io.Writer, width int, items []platform.Record) error {
	for _, item := range items {
		heading := "业务编码：" + q.value(item, "businessId") + "    创建时间：" + q.value(item, "createTime")
		if q.name == "team" {
			heading = "团队：" + q.value(item, "teamId") + "    是否使用公共资源：" + q.value(item, q.statusKey) + "\n创建时间：" + q.value(item, "createTime") + "    更新时间：" + q.value(item, "updateTime")
		}
		if _, err := fmt.Fprintln(out, output.WrapCell(heading, width)); err != nil {
			return err
		}
		data := [][]clusterCell{{{text: "普通配额"}}, {{text: "弹性配额"}}}
		for i, r := range q.resources {
			data[i/4] = append(data[i/4], progressCell(r.usage(item), (width-24)/4))
		}
		if err := renderClusterCells(out, []string{"配额类型", "CPU配额", "GPU配额", "NPU配额", "内存配额"}, data, 1, 2, 3, 4); err != nil {
			return err
		}
		if q.name == "team" {
			continue
		}
		registry := [][]string{
			{"msg", q.value(item, "registryAddress"), q.value(item, "registryGroup"), q.value(item, "registryUsername")},
			{"role", q.value(item, "roleRegistryAddress"), q.value(item, "roleRegistryGroup"), q.value(item, "roleRegistryUsername")},
		}
		if err := output.LineColoredTable(out, []string{"服务类型", "注册地址", "注册 group", "注册用户"}, registry, nil); err != nil {
			return err
		}
	}
	return nil
}
