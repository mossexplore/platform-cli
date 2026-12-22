package command

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const clusterPrefix = "/ai/backend/mep/systemManager/cluster/"

var clusterColumns = []recordColumn{
	{"集群名称", "clusterName"}, {"环境", "env"}, {"集群类型", "cceType"},
	{"CPU占比", "cpu"}, {"GPU占比", "gpu"}, {"NPU占比", "npu"}, {"内存占比", "memory"},
	{"区域", "region"}, {"站点", "domainName"}, {"启用", "used"}, {"算力类型", "providerType"},
	{"描述", "description"}, {"创建时间", "createTime"}, {"更新时间", "updateTime"},
}

func clusterEnum(mapping map[string]string) EnumSpec {
	var spec EnumSpec
	for _, label := range slices.Sorted(maps.Keys(mapping)) {
		spec = append(spec, EnumOption{Code: mapping[label], Label: label})
	}
	return spec
}

func clusterEnums(cfg localstate.MEPResourceCluster) map[string]EnumSpec {
	return map[string]EnumSpec{
		"region": clusterEnum(cfg.Region), "env": clusterEnum(cfg.Env),
		"providerType": {{Code: "0", Label: "自有算力"}, {Code: "1", Label: "三方算力"}},
		"cceType":      {{Code: "2", Label: "CCE-Turbo"}, {Code: "1", Label: "CCE-标准"}},
		"used":         {{Code: "1", Label: "是"}, {Code: "非 1", Label: "否"}},
	}
}

func clusterFilters(spec EnumSpec) filterOptions {
	opts := spec.allFilters()
	for i := range opts {
		opts[i].Aliases = []string{opts[i].Label}
	}
	return opts
}

func newMEPCluster(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "mep-cluster", Short: "查询推理资源集群"}
	list := &cobra.Command{Use: "list", Short: "分页查询推理资源集群列表",
		Example: "# 查询当前环境的推理资源集群\nml mep-cluster list\n\n# 按区域和环境查询自有算力\nml mep-cluster list --region REGION --env ENV --provider-type 自有算力\n\n# 查询多台主机所在的集群\nml mep-cluster list --host HOST_A --host HOST_B --agent"}
	group.AddCommand(list, newClusterNodes(options, load), newClusterAssignments(options, load), newClusterPVs(options, load))
	flags := list.Flags()
	name := flags.String("name", "", "集群名称")
	flags.String("region", "", "区域")
	flags.String("env", "", "集群环境")
	hosts := clusterHostFlag(list)
	flags.String("provider-type", "", "算力类型")
	page, size := pagination(list, 10, 200)
	outputFlag(list)
	filters := []struct{ flag, key, title string }{{"region", "region", "区域"}, {"env", "env", "集群环境"}, {"provider-type", "providerType", "算力类型"}}
	list.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		var cfg localstate.Config
		if options.Paths != nil {
			if paths, err := options.Paths(); err == nil {
				cfg, _ = localstate.LoadConfig(paths)
			}
		}
		enums := clusterEnums(cfg.Profile().MEPResourceCluster)
		for _, f := range filters {
			opts := clusterFilters(enums[f.key])
			title := f.title + "（支持名称或编码）"
			if len(opts) == 0 {
				title = f.title + "（当前环境未配置可选值）"
			}
			setOptionHelp(cmd, f.flag, title, opts.labeledInputs()...)
		}
		showHelp(cmd, args)
	})
	list.Args = func(cmd *cobra.Command, args []string) error {
		if err := positional(0)(cmd, args); err != nil {
			return err
		}
		if err := validatePagination(*page, *size, 200); err != nil {
			return err
		}
		return normalizeClusterHosts(hosts)
	}
	list.RunE = func(cmd *cobra.Command, args []string) error {
		paths, cfg, err := load()
		if err != nil {
			return err
		}
		profile, err := cfg.RequireProfile()
		if err != nil {
			return err
		}
		enums := clusterEnums(profile.MEPResourceCluster)
		body := map[string]any{"pageIndex": *page, "pageSize": *size, "clusterName": strings.TrimSpace(*name), "region": nil, "env": nil, "providerType": nil, "nodeHost": ""}
		if len(*hosts) > 0 {
			body["hostIps"] = strings.Join(*hosts, "@")
		}
		for _, f := range filters {
			if !flags.Changed(f.flag) {
				continue
			}
			raw, _ := flags.GetString(f.flag)
			choices := clusterFilters(enums[f.key])
			if len(choices) == 0 {
				return usageError{fmt.Errorf("当前登录环境未配置%s，无法使用 --%s", f.title, f.flag)}
			}
			choice, ok := choices.find(strings.TrimSpace(raw))
			if !ok {
				return usageError{fmt.Errorf("--%s 不支持 %q，请运行 ml mep-cluster list --help 查看可选值", f.flag, raw)}
			}
			body[f.key] = choice.APICode
			if f.key == "providerType" {
				body[f.key], err = strconv.Atoi(choice.APICode)
				if err != nil {
					return err
				}
			}
		}
		// Use the same profile snapshot for filter codes and authorization.
		snapshot := func() (localstate.Paths, localstate.Config, error) { return paths, cfg, nil }
		return authorized(options, snapshot, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
			return queryClusterPage(cmd, api, format, clusterPrefix+"queryClusterList", "clusters", body, *page, *size, func(items []platform.Record, total *int) error {
				return renderClusters(cmd, items, enums, *page, *size, total)
			})
		})(cmd, args)
	}
	return group
}

func clusterHostFlag(cmd *cobra.Command) *[]string {
	return cmd.Flags().StringArray("host", nil, "主机地址，可重复指定")
}

func normalizeClusterHosts(hosts *[]string) error {
	seen := map[string]bool{}
	var addresses []string
	for _, entry := range *hosts {
		host := strings.TrimSpace(entry)
		if host == "" || strings.ContainsAny(entry, ",，@\r\n") || strings.ContainsAny(host, " \t") {
			return usageError{fmt.Errorf("每个 --host 只能指定一个主机地址，查询多个地址请重复指定 --host")}
		}
		if !seen[host] {
			addresses = append(addresses, host)
			seen[host] = true
		}
	}
	*hosts = addresses
	return nil
}

func queryClusterPage(cmd *cobra.Command, api *platform.API, format, route, key string, body map[string]any, page, size int, render func([]platform.Record, *int) error) error {
	raw, err := api.JSON(cmd.Context(), http.MethodPost, route, nil, body)
	if err != nil {
		return err
	}
	var envelope platform.Record
	if json.Unmarshal(raw, &envelope) != nil {
		return fmt.Errorf("%s响应无效", cmd.Short)
	}
	result := envelope.Object("result")
	if fieldText(result["code"]) != "0" {
		return fmt.Errorf("%s失败，服务端未确认成功", cmd.Short)
	}
	items, err := responseRecords(result, key)
	if err != nil {
		return err
	}
	if format == "json" && !agentMode(cmd) {
		return output.JSON(cmd.OutOrStdout(), raw)
	}
	return render(items, validPageTotal(result["count"], page, size, len(items)))
}

type clusterResource struct {
	ratio   string
	percent *float64
	empty   bool
}

func clusterUsage(row platform.Record, key string) clusterResource {
	used, limit := fieldText(row[key+"UseTotal"]), fieldText(row[key+"LimitTotal"])
	return resourceUsage(used, limit)
}

func resourceUsage(used, limit string) clusterResource {
	r := clusterResource{ratio: used + "/" + limit}
	if used == "-" && limit == "-" {
		r.ratio = "-"
		return r
	}
	u, e1 := strconv.ParseFloat(used, 64)
	l, e2 := strconv.ParseFloat(limit, 64)
	if e1 != nil || e2 != nil || u < 0 || l < 0 || math.IsInf(l, 0) || math.IsNaN(l) || math.IsNaN(u) || math.IsInf(u, 0) {
		return r
	}
	if l == 0 {
		r.empty = u == 0
		return r
	}
	pct := u / l * 100
	if !math.IsInf(pct, 0) {
		r.percent = &pct
	}
	return r
}

func (r clusterResource) roundedPercent() *float64 {
	if r.percent == nil {
		return nil
	}
	rounded := math.Round(*r.percent*100) / 100
	if math.IsInf(rounded, 0) {
		return r.percent
	}
	return &rounded
}

func (r clusterResource) progress() (string, string) {
	pct := 0.0
	if r.percent != nil {
		pct = *r.percent
	} else if !r.empty {
		if r.ratio == "-" {
			return "", ""
		}
		return "N/A", "gray"
	}
	color := usageColor(pct)
	units := int(math.Round(min(pct, 100) * 0.8))
	whole := units / 8
	bar := strings.Repeat("█", whole)
	if part := units % 8; part > 0 {
		bar += string([]rune(" ▏▎▍▌▋▊▉")[part])
		whole++
	}
	return fmt.Sprintf("%s%s %.2f%%", bar, strings.Repeat("░", 10-whole), pct), color
}

func usageColor(pct float64) string {
	color := "gray"
	switch {
	case pct > 90:
		color = "red"
	case pct > 80:
		color = "orange"
	case pct > 0:
		color = "green"
	}
	return color
}

var clusterResources = []string{"cpu", "gpu", "npu", "memory"}

func renderClusters(cmd *cobra.Command, items []platform.Record, enums map[string]EnumSpec, page, size int, total *int) error {
	out := cmd.OutOrStdout()
	value := func(row platform.Record, key string) string {
		if slices.Contains(clusterResources, key) {
			return clusterUsage(row, key).ratio
		}
		switch key {
		case "createTime", "updateTime":
			return dateText(row[key])
		}
		code := fieldText(row[key])
		if key == "used" && code != "1" {
			code = "非 1"
		}
		if spec, ok := enums[key]; ok {
			return spec.Label(code)
		}
		return code
	}
	if agentMode(cmd) {
		fields := agentFields(clusterColumns, map[string]string{"clusterId": "集群 ID"})
		keys := []string{"clusterId"}
		for _, col := range clusterColumns {
			if !slices.Contains(clusterResources, col.key) {
				keys = append(keys, col.key)
				continue
			}
			label := strings.TrimSpace(strings.TrimSuffix(col.title, "占比"))
			fields[col.key+"UseTotal"] = label + " 已占用量"
			fields[col.key+"LimitTotal"] = label + " 总量"
			if col.key == "cpu" {
				fields["cpuUseTotal"] += "（C）"
				fields["cpuLimitTotal"] += "（C）"
			}
			fields[col.key+"UsagePercent"] = label + " 占用率（%，无有效容量时为 null）"
			keys = append(keys, col.key+"UseTotal", col.key+"LimitTotal")
		}
		rows := agentRows(items, nil, keys...)
		for _, row := range rows {
			for _, key := range clusterResources {
				pct := clusterUsage(row, key).roundedPercent()
				if err := row.Put(key+"UsagePercent", pct); err != nil {
					return err
				}
			}
		}
		for key, spec := range enums {
			spec.describeField(fields, rows, key)
		}
		return output.JSON(out, agentTableList(clusterColumns, items, rows, value, fields, "paged", page, size, total))
	}
	if len(items) == 0 {
		fmt.Fprintln(out, "暂无推理资源集群")
	} else if err := writeClusterTable(out, items, value); err != nil {
		return err
	}
	return writePageFooter(out, page, size, len(items), total)
}

type clusterValueFunc func(platform.Record, string) string

func clusterLabels(item platform.Record, value clusterValueFunc) map[string]string {
	labels := make(map[string]string, len(clusterColumns))
	for _, col := range clusterColumns {
		labels[col.key] = col.title + "：" + value(item, col.key)
	}
	return labels
}

func writeClusterTable(out io.Writer, items []platform.Record, value clusterValueFunc) error {
	width := output.TerminalWidth(out)
	if width < 140 {
		for _, item := range items {
			if err := writeClusterCard(out, width, item, value); err != nil {
				return err
			}
		}
		return nil
	}
	columns := clusterColumns
	// Reserve space for non-resource headers, borders and padding. At the
	// breakpoints this leaves at least 18 cells per bar, including 100.00%.
	resourceWidth := (width - 104) / 4
	if width < 200 {
		columns = []recordColumn{{"集群名称与详情", "details"}, {"集群属性", "attributes"}}
		for _, col := range clusterColumns {
			if slices.Contains(clusterResources, col.key) {
				columns = append(columns, col)
			}
		}
		resourceWidth = (width - 68) / 4
	}
	var fixed []int
	for j, col := range columns {
		if slices.Contains(clusterResources, col.key) {
			fixed = append(fixed, j)
		}
	}
	rows := make([][]clusterCell, len(items))
	for i, item := range items {
		rows[i] = make([]clusterCell, len(columns))
		var labels map[string]string
		if width < 200 {
			labels = clusterLabels(item, value)
		}
		for j, col := range columns {
			switch col.key {
			case "details":
				rows[i][j].text = value(item, "clusterName") + "\n" + strings.Join([]string{labels["domainName"], labels["description"], labels["createTime"], labels["updateTime"]}, "\n")
			case "attributes":
				rows[i][j].text = strings.Join([]string{labels["env"], labels["cceType"], labels["region"], labels["used"], labels["providerType"]}, "\n")
			case "cpu", "gpu", "npu", "memory":
				rows[i][j] = progressCell(clusterUsage(item, col.key), resourceWidth)
			default:
				rows[i][j].text = value(item, col.key)
			}
		}
	}
	return renderClusterCells(out, columnTitles(columns), rows, fixed...)
}

func writeClusterCard(out io.Writer, width int, item platform.Record, value clusterValueFunc) error {
	labels := clusterLabels(item, value)
	lines := []output.CardLine{
		{Text: labels["clusterName"]},
		{Text: labels["env"] + "    " + labels["cceType"]},
		{Text: labels["region"] + "    " + labels["providerType"] + "    " + labels["used"]},
		{Text: labels["domainName"]}, {},
	}
	for _, key := range clusterResources {
		bar, color := clusterUsage(item, key).progress()
		lines = append(lines, output.CardLine{Text: labels[key], Progress: bar, Color: color})
	}
	lines = append(lines, output.CardLine{}, output.CardLine{Text: labels["description"]}, output.CardLine{Text: labels["createTime"]}, output.CardLine{Text: labels["updateTime"]})
	return output.Card(out, width, lines)
}
