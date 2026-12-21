package command

import (
	"bufio"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var lmLogCategories = filterOptions{
	{Input: "run", APICode: "run", Label: "运行日志"},
	{Input: "interface", APICode: "interface", Label: "接口日志"},
	{Input: "metrics", APICode: "metrics", Label: "指标日志"},
	{Input: "engine", APICode: "engine", Label: "引擎日志"},
	{Input: "ascend", APICode: "ascend", Label: "Ascend 日志"},
	{Input: "mslite", APICode: "mslite", Label: "MSLite 日志"},
	{Input: "alarm", APICode: "alarm", Label: "告警日志"},
}

func newLMPodSearch(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use: "log-search LMS_ID", Short: "检索大模型服务 Pod 的业务日志文件", Args: positional(1),
		Long: "检索大模型服务 Pod 的业务日志文件列表或日志正文。\n\n省略 Pod 和集群名称时从当前服务中选择 Pod。省略文件名称时从候选文件中选择。Agent 模式不等待输入。",
		Example: "# 交互选择 Pod 和文件，查询最新日志\nml lm-service pod log-search LMS_ID\n\n" +
			"# 列出指定 Pod 的引擎日志文件\nml lm-service pod log-search LMS_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type engine --list --no-input\n\n" +
			"# 检索关键词并附带前后 5 行上下文\nml lm-service pod log-search LMS_ID --pod POD_NAME --cluster-name CLUSTER_NAME --file LOG_FILE -k ERROR --grep-line 5",
	}
	var q podLogQuery
	flags := cmd.Flags()
	pod := flags.String("pod", "", "Pod 名称，须与 --cluster-name 一起使用，省略时从当前服务中选择")
	cluster := flags.String("cluster-name", "", "集群名称，须与 --pod 一起使用")
	flags.StringVar(&q.kind, "type", "run", "业务日志类别")
	flags.StringVar(&q.file, "file", "", "远端日志文件名称，省略时从候选中选择")
	flags.StringArrayVarP(&q.keywords, "keyword", "k", nil, "日志检索关键词，可重复指定")
	flags.IntVarP(&q.lines, "lines", "n", 200, "返回日志行数")
	flags.StringVar(&q.order, "search-order", "tail", "日志检索顺序")
	flags.StringVar(&q.scope, "grep-scope", "C", "关键词上下文方向")
	flags.IntVar(&q.contextLines, "grep-line", 0, "关键词上下文行数")
	flags.BoolVar(&q.list, "list", false, "仅列出日志文件清单，不检索正文")
	noInput := flags.Bool("no-input", false, "禁止交互选择，目标不唯一时直接报错")
	setOptionRange(cmd, "lines", "[x>=1]")
	setOptionRange(cmd, "grep-line", "[x>=0]")
	bodyFlags := []string{"file", "keyword", "lines", "search-order", "grep-scope", "grep-line"}
	setOptionHelp(cmd, "list", "仅列出日志文件清单（与 --"+strings.Join(bodyFlags, "、--")+" 互斥）")
	for _, name := range bodyFlags {
		cmd.MarkFlagsMutuallyExclusive("list", name)
	}
	enums := []struct {
		name    string
		value   *string
		options filterOptions
	}{
		{"type", &q.kind, lmLogCategories}, {"search-order", &q.order, logSearchOrders}, {"grep-scope", &q.scope, logGrepScopes},
	}
	for _, e := range enums {
		setOptionHelp(cmd, e.name, flags.Lookup(e.name).Usage, e.options.labeledInputs()...)
	}
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		if flags.Changed("pod") != flags.Changed("cluster-name") {
			return usageError{errors.New("--pod 和 --cluster-name 须一起使用")}
		}
		for _, key := range []string{"pod", "cluster-name", "file"} {
			v, _ := flags.GetString(key)
			if flags.Changed(key) && strings.TrimSpace(v) == "" {
				return usageError{fmt.Errorf("--%s 不能为空白", key)}
			}
		}
		for _, word := range q.keywords {
			if strings.TrimSpace(word) == "" {
				return usageError{errors.New("关键词不能为空白")}
			}
		}
		if q.lines < 1 {
			return usageError{errors.New("--lines 必须大于等于 1")}
		}
		if q.contextLines < 0 {
			return usageError{errors.New("--grep-line 必须大于等于 0")}
		}
		for _, e := range enums {
			opt, ok := e.options.find(strings.TrimSpace(*e.value))
			if !ok {
				return usageError{fmt.Errorf("--%s 可选值：%s", e.name, strings.Join(e.options.inputs(), "、"))}
			}
			*e.value = opt.APICode
		}
		input := bufio.NewReader(cmd.InOrStdin())
		interactive := !*noInput && !agentMode(cmd) && componentInteractive(cmd)
		clusterName := strings.TrimSpace(*cluster)
		row, err := selectLMPod(cmd, input, interactive, lmPodPages(cmd, api, args[0], clusterName), strings.TrimSpace(*pod), clusterName, true)
		if err != nil {
			return err
		}
		target := podLogTarget{lmsID: args[0], pod: strings.TrimSpace(row.Text("lmsPodName")), cluster: strings.TrimSpace(row.Text("cceClusterName")), requestType: "rtc_python"}
		if target.cluster == "" {
			return errors.New("目标 Pod 缺少有效的集群名称")
		}
		return searchPodLogs(cmd, api, target, q, interactive, input)
	})
	return cmd
}

func renderLMPodSearchChoices(cmd *cobra.Command, items []platform.Record) error {
	cols := []recordColumn{{"Pod 名称", "lmsPodName"}, {"角色类型", "lmsPodRole"}, {"Pod IP", "lmsPodIp"}, {"集群", "cceClusterName"}, {"状态", "status"}}
	headers, rows := recordTableRows(cols, items, lmServiceValue)
	for i, row := range rows {
		rows[i] = append([]string{strconv.Itoa(i + 1)}, row...)
	}
	return output.ColoredTable(cmd.ErrOrStderr(), append([]string{"编号"}, headers...), rows, func(i, j int) string {
		if j == len(cols) {
			return lmStatuses.Color(fieldText(items[i]["status"]))
		}
		return ""
	}, 3)
}
