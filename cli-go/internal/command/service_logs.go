package command

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var podLogBodyFlags = []string{"file", "keyword", "lines", "search-order", "grep-scope", "grep-line"}

var logSearchOrders = filterOptions{
	{Input: "tail", APICode: "tail", Label: "从末尾向前"},
	{Input: "head", APICode: "head", Label: "从开头向后"},
}
var logGrepScopes = filterOptions{
	{Input: "A", APICode: "A", Label: "关键词后"},
	{Input: "B", APICode: "B", Label: "关键词前"},
	{Input: "C", APICode: "C", Label: "关键词前后"},
}

var serviceLogTypes = map[string]struct {
	requestType string
	categories  []string
}{
	"algo":         {requestType: "predictlite", categories: []string{"run", "interface", "interface_manager", "gc", "metrics"}},
	"infer-python": {requestType: "rtc_python", categories: []string{"run", "interface", "metrics", "engine", "ascend", "mslite", "alarm"}},
	"rtc":          {categories: []string{"rtc", "run", "interface", "dcs", "metrics", "gc", "interface_manager", "interface_extend", "engine", "monitor", "catalina", "dmq"}},
}

var serviceLogFileColumns = []recordColumn{{"编号", "number"}, {"文件名称", "fileName"}, {"大小", "fileSize"}, {"修改时间", "updateTime"}}
var serviceLogFileHeaders = columnTitles(serviceLogFileColumns)

func newServiceLogs(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "log-search SERVICE_ID",
		Short: "检索指定服务主机的业务日志文件",
		Long:  "检索指定服务主机的业务日志文件列表或日志正文。可用日志类别（--type）取决于主机类型，省略时可在交互终端中选择。",
		Example: "# 交互选择主机、日志类别与文件后检索最新日志\nml service host log-search SERVICE_ID\n\n" +
			"# 非交互列出指定主机的业务日志文件\nml service host log-search SERVICE_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type run --list --no-input\n\n" +
			"# 按关键词检索指定日志并附带前后 5 行上下文\nml service host log-search SERVICE_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type run --file app.log -k ERROR --grep-line 5",
		Args: positional(1),
	}
	typeGroups := make([]string, 0, len(serviceLogTypes))
	for _, infra := range slices.Sorted(maps.Keys(serviceLogTypes)) {
		typeGroups = append(typeGroups, infra+"（"+strings.Join(serviceLogTypes[infra].categories, "/")+"）")
	}
	pod := cmd.Flags().String("pod", "", "Pod 名称，须与 --cluster-name 一起传入，省略时从服务主机中交互选择")
	cluster := cmd.Flags().String("cluster-name", "", "集群名称，须与 --pod 一起传入")
	logType := cmd.Flags().String("type", "", "")
	file := cmd.Flags().String("file", "", "日志文件名，省略时从候选中交互选择（与 --list 互斥）")
	keywords := cmd.Flags().StringArrayP("keyword", "k", nil, "日志检索关键词，可重复指定（与 --list 互斥）")
	lines := cmd.Flags().IntP("lines", "n", 200, "返回日志行数（与 --list 互斥）")
	list := cmd.Flags().Bool("list", false, "仅列出日志文件清单，不检索正文（与 --file/--keyword/--lines/--search-order/--grep-scope/--grep-line 互斥）")
	noInput := cmd.Flags().Bool("no-input", false, "禁止交互选择，缺少必要条件时直接报错")
	order := cmd.Flags().String("search-order", "tail", "")
	scope := cmd.Flags().String("grep-scope", "C", "")
	contextLines := cmd.Flags().Int("grep-line", 0, "关键词上下文行数（与 --list 互斥）")
	setOptionRange(cmd, "lines", "[x>=1]")
	setOptionRange(cmd, "grep-line", "[x>=0]")
	setOptionHelp(cmd, "type", "业务日志类别（取决于主机类型），省略时从候选中交互选择", typeGroups...)
	setOptionHelp(cmd, "search-order", "日志正文检索顺序（与 --list 互斥）", logSearchOrders.labeledInputs()...)
	setOptionHelp(cmd, "grep-scope", "关键词上下文方向（与 --list 互斥）", logGrepScopes.labeledInputs()...)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		if cmd.Flags().Changed("pod") != cmd.Flags().Changed("cluster-name") || *lines < 1 || *contextLines < 0 ||
			strings.TrimSpace(*order) == "" || strings.TrimSpace(*scope) == "" {
			return usageError{errors.New("主机、集群或日志检索参数无效")}
		}
		for _, key := range []string{"pod", "cluster-name", "type", "file"} {
			value, _ := cmd.Flags().GetString(key)
			if cmd.Flags().Changed(key) && strings.TrimSpace(value) == "" {
				return usageError{fmt.Errorf("%s 不能为空白", key)}
			}
		}
		for _, word := range *keywords {
			if strings.TrimSpace(word) == "" {
				return usageError{errors.New("关键词不能为空白")}
			}
		}
		for _, flag := range podLogBodyFlags {
			if *list && cmd.Flags().Changed(flag) {
				return usageError{errors.New("--list 不能与正文检索选项同时使用")}
			}
		}
		input := bufio.NewReader(cmd.InOrStdin())
		inFile, isFile := cmd.InOrStdin().(*os.File)
		interactive := !*noInput && isFile && term.IsTerminal(int(inFile.Fd()))
		host, err := serviceLogHost(cmd, api, args[0], *pod, *cluster, interactive, input)
		if err != nil {
			return err
		}
		infra := host.Text("infraType")
		types, supported := serviceLogTypes[infra]
		if !supported {
			return fmt.Errorf("不支持的主机 infraType：%s", infra)
		}
		kind := strings.TrimSpace(*logType)
		if kind == "" {
			rows := make([][]string, 0, len(types.categories))
			for index, category := range types.categories {
				rows = append(rows, []string{strconv.Itoa(index + 1), category})
			}
			index, err := chooseServiceLog(cmd, input, []string{"编号", "日志类别"}, rows, "日志类别", "--type", interactive)
			if err != nil {
				return err
			}
			kind = types.categories[index]
		} else if !slices.Contains(types.categories, kind) {
			return fmt.Errorf("该主机不支持日志类别 %s", kind)
		}
		target := podLogTarget{pod: host.Text("nodeName"), cluster: host.Text("clusterName"), requestType: types.requestType}
		query := podLogQuery{
			kind: kind, file: *file, list: *list, keywords: *keywords,
			lines: *lines, order: *order, scope: *scope, contextLines: *contextLines,
		}
		return searchPodLogs(cmd, api, target, query, interactive, input)
	})
	return cmd
}

type podLogTargetError struct {
	code, message string
	candidates    any
}

func (e *podLogTargetError) Error() string { return e.message }

type podLogTarget struct {
	pod, cluster, requestType   string
	gatewayID, deployID, nodeID string
	gatewayBusinessID           string
	lmsID                       string // Only set for a verified large-model service Pod.
}

type podLogQuery struct {
	kind, file, order, scope string
	keywords                 []string
	list, noInput            bool
	lines, contextLines      int
}

func (t podLogTarget) gatewayLogIDs() map[string]string {
	ids := map[string]string{}
	if t.gatewayID != "" {
		ids["gatewayId"] = t.gatewayID
	}
	if t.deployID != "" {
		ids["deployId"] = t.deployID
	}
	if t.nodeID != "" {
		ids["nodeId"] = t.nodeID
	}
	return ids
}

func (t podLogTarget) agentLog(kind, file, content string) map[string]string {
	result := map[string]string{"content": content}
	if file != "" {
		result["fileName"] = file
	}
	if t.requestType == "gateway" {
		for k, v := range t.gatewayLogIDs() {
			result[k] = v
		}
		result["podName"], result["clusterName"], result["type"] = t.pod, t.cluster, kind
	}
	if t.lmsID != "" {
		result["lmsId"] = t.lmsID
		result["podName"] = t.pod
		result["clusterName"] = t.cluster
		result["type"] = kind
	}
	return result
}

func searchPodLogs(cmd *cobra.Command, api *platform.API, target podLogTarget, q podLogQuery, interactive bool, input *bufio.Reader) error {
	strict := target.lmsID != "" || target.requestType == "gateway"
	result, err := podLogRequest(cmd, api, target, "queryPodAdvanceLogFileList", map[string]string{"type": q.kind})
	if err != nil {
		return err
	}
	files, err := responseRecords(result, "podLogFiles")
	if err != nil {
		return err
	}
	var rows [][]string
	candidates := make([]string, 0, len(files))
	for _, item := range files {
		name := item.Text("fileName")
		if strict {
			if strings.TrimSpace(name) == "" {
				if target.requestType == "gateway" {
					return &podLogTargetError{"LOG_FILE_INVALID", "日志文件缺少有效的 fileName", []string{}}
				}
				return errors.New("日志文件缺少有效的 fileName")
			}
			candidates = append(candidates, name)
		}
		if q.file == "" || q.file == name {
			rows = append(rows, []string{strconv.Itoa(len(rows) + 1), name, fieldText(item["fileSize"]), dateText(item["updateTime"])})
		}
	}
	if q.list {
		if agentMode(cmd) {
			items := agentRows(files, nil, "fileName", "fileSize", "updateTime")
			for i, item := range items {
				_ = item.Put("display", map[string]string{"number": rows[i][0]})
			}
			var total *int
			if strict {
				var count int
				if hasAgentValue(result["count"]) && json.Unmarshal(result["count"], &count) == nil && count >= len(files) {
					total = &count
				}
			}
			v := output.AgentList(items, map[string]string{
				"display":  "文件列表展示编号",
				"fileName": "日志文件名", "fileSize": "日志文件大小",
				"updateTime": "更新时间",
			}, "unpaged", 0, 0, total)
			v["columns"] = agentColumns(serviceLogFileColumns)
			if target.requestType == "gateway" {
				for k, id := range target.gatewayLogIDs() {
					v[k] = id
				}
				v["podName"], v["clusterName"], v["type"] = target.pod, target.cluster, q.kind
			}
			return agentResult(cmd, v)
		}
		if len(rows) == 0 && strict {
			_, err := fmt.Fprintln(cmd.ErrOrStderr(), "暂无日志文件")
			return err
		}
		return output.Table(cmd.OutOrStdout(), serviceLogFileHeaders, rows)
	}
	if len(files) == 0 && q.file == "" {
		if agentMode(cmd) {
			return agentResult(cmd, target.agentLog(q.kind, "", ""))
		}
		_, err := fmt.Fprintln(cmd.ErrOrStderr(), "暂无日志文件")
		return err
	}
	if strict {
		if len(rows) == 0 {
			return &podLogTargetError{"LOG_FILE_NOT_FOUND", fmt.Sprintf("未找到日志文件 %s，可用文件：%s", q.file, strings.Join(candidates, "、")), candidates}
		}
		if len(rows) > 1 && target.requestType == "gateway" && q.file != "" {
			return &podLogTargetError{"LOG_FILE_AMBIGUOUS", "存在重名日志文件，无法唯一定位", candidates}
		}
		if len(rows) > 1 && !interactive {
			message := "存在多个日志文件，请使用 --file 指定"
			if target.requestType == "gateway" && !agentMode(cmd) {
				message += "，可用文件：" + safeText(strings.Join(candidates, "、"))
			}
			return &podLogTargetError{"LOG_FILE_AMBIGUOUS", message, candidates}
		}
	}
	index, err := chooseServiceLog(cmd, input, serviceLogFileHeaders, rows, "日志文件", "--file", interactive)
	if err != nil {
		return err
	}
	name := rows[index][1]
	if target.requestType == "gateway" && len(rows) > 1 && slices.ContainsFunc(rows, func(row []string) bool { return row[1] == name && row[0] != rows[index][0] }) {
		return fmt.Errorf("存在重名日志文件，无法唯一定位")
	}
	if strings.TrimSpace(name) == "" {
		return errors.New("日志文件缺少有效的 fileName")
	}
	words := append([]string{}, q.keywords...)
	data, err := podLogRequest(cmd, api, target, "queryPodAdvanceLog", map[string]any{
		"type": q.kind, "keywords": words, "line": q.lines, "searchOrder": strings.TrimSpace(q.order),
		"logFileName": name, "grepScope": strings.TrimSpace(q.scope), "grepLine": q.contextLines,
	})
	if err != nil {
		if target.requestType == "gateway" {
			return fmt.Errorf("读取网关日志失败，请用 --list 重新核对文件：%w", err)
		}
		return err
	}
	var content *string
	if json.Unmarshal(data.Object("data")["content"], &content) != nil || content == nil {
		return errors.New("日志响应缺少有效的 content")
	}
	if agentMode(cmd) {
		return agentResult(cmd, target.agentLog(q.kind, name, *content))
	}
	_, err = io.WriteString(cmd.OutOrStdout(), *content)
	return err
}

func podLogRequest(cmd *cobra.Command, api *platform.API, target podLogTarget, action string, search any) (platform.Record, error) {
	if strings.TrimSpace(target.pod) == "" || strings.TrimSpace(target.cluster) == "" {
		return nil, errors.New("主机缺少 Pod 名称或集群名称")
	}
	data := map[string]any{"podStatus": 0, "podName": target.pod,
		"clusterName": target.cluster, "serviceLogSearch": search, "belongingService": ""}
	// The gateway owner can differ from the business in the HTTP header.
	if target.requestType == "gateway" {
		data["businessId"] = target.gatewayBusinessID
	} else {
		data["businessId"] = api.BusinessID()
	}
	if target.lmsID != "" {
		data["belongingService"] = "lms"
	}
	if target.requestType != "" {
		data["type"] = target.requestType
	}
	return servicePost(cmd, api, containerPrefix+action, map[string]any{"version": "1.0",
		"meta": map[string]string{"uuid": localstate.NewID()}, "data": data})
}

func serviceLogHost(cmd *cobra.Command, api *platform.API, id, pod, cluster string, interactive bool, input *bufio.Reader) (platform.Record, error) {
	pod, cluster = strings.TrimSpace(pod), strings.TrimSpace(cluster)
	for page := 1; ; {
		items, count, err := serviceHosts(cmd, api, id, "", page)
		if err != nil {
			return nil, err
		}
		if pod != "" {
			for _, item := range items {
				if item.Text("nodeName") == pod && item.Text("clusterName") == cluster {
					return item, nil
				}
			}
			if len(items) == 0 || page*10 >= count {
				return nil, fmt.Errorf("服务 %s 中未找到集群 %s 的 Pod %s", id, cluster, pod)
			}
			page++
			continue
		}
		if len(items) == 0 {
			return nil, errors.New("主机列表为空")
		}
		if count == 1 && len(items) == 1 {
			return items[0], nil
		}
		if !interactive {
			return nil, errors.New("主机无法唯一确定，请同时指定 --pod 和 --cluster-name")
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "主机列表 · 第 %d 页 · 共 %d 条\n", page, count)
		if err := renderServiceLogHosts(cmd.ErrOrStderr(), items); err != nil {
			return nil, err
		}
		fmt.Fprint(cmd.ErrOrStderr(), "输入编号选择，n 下一页，p 上一页，q 退出：")
		answer, err := input.ReadString('\n')
		if err != nil {
			return nil, silentExit(130)
		}
		switch answer = strings.TrimSpace(strings.ToLower(answer)); answer {
		case "q":
			return nil, silentExit(130)
		case "n":
			if page*10 < count {
				page++
			}
		case "p":
			page = max(1, page-1)
		default:
			if index, err := strconv.Atoi(answer); err == nil && index >= 1 && index <= len(items) {
				return items[index-1], nil
			}
		}
	}
}

func renderServiceLogHosts(out io.Writer, hosts []platform.Record) error {
	columns := []recordColumn{
		{"集群", "clusterName"}, {"Pod 名称", "nodeName"}, {"Pod IP", "nodeHost"}, {"主机 IP", "hostIp"},
		{"状态", "health_status"}, {"创建时间", "create_time"}, {"更新时间", "update_time"},
	}
	headers, rows := recordTableRows(columns, hosts, serviceValue)
	headers = append([]string{"编号"}, headers...)
	const podIPColumn, statusColumn = 3, 5
	for index, row := range rows {
		rows[index] = append([]string{strconv.Itoa(index + 1)}, row...)
	}
	return output.ColoredTable(out, headers, rows, func(row, column int) string {
		if column == statusColumn {
			return serviceHostStatuses.Color(fieldText(hosts[row]["health_status"]))
		}
		return ""
	}, podIPColumn)
}

func chooseServiceLog(cmd *cobra.Command, input *bufio.Reader, headers []string, rows [][]string, label, flag string, interactive bool) (int, error) {
	if len(rows) == 0 {
		return 0, fmt.Errorf("没有可用的%s", label)
	}
	if len(rows) == 1 {
		return 0, nil
	}
	if !interactive {
		return 0, fmt.Errorf("%s无法唯一确定，请指定 %s", label, flag)
	}
	if err := output.Table(cmd.ErrOrStderr(), headers, rows); err != nil {
		return 0, err
	}
	for {
		fmt.Fprint(cmd.ErrOrStderr(), "请选择"+label+"：")
		answer, err := input.ReadString('\n')
		if err != nil {
			return 0, silentExit(130)
		}
		if value, err := strconv.Atoi(strings.TrimSpace(answer)); err == nil && value >= 1 && value <= len(rows) {
			return value - 1, nil
		}
	}
}

// podLogFlags shares search options while keeping each target's categories and default.
func podLogFlags(cmd *cobra.Command, q *podLogQuery, categories filterOptions, defaultKind string, pairPodCluster bool) func() error {
	flags := cmd.Flags()
	kindHelp := "业务日志类别"
	if defaultKind == "" {
		kindHelp += "，省略时从候选中交互选择"
	}
	flags.StringVar(&q.kind, "type", defaultKind, kindHelp)
	flags.StringVar(&q.file, "file", "", "远端日志文件名称，省略时从候选中选择")
	flags.StringArrayVarP(&q.keywords, "keyword", "k", nil, "日志检索关键词，可重复指定")
	flags.IntVarP(&q.lines, "lines", "n", 200, "返回日志行数")
	flags.StringVar(&q.order, "search-order", "tail", "日志检索顺序")
	flags.StringVar(&q.scope, "grep-scope", "C", "关键词上下文方向")
	flags.IntVar(&q.contextLines, "grep-line", 0, "关键词上下文行数")
	flags.BoolVar(&q.list, "list", false, "仅列出日志文件清单，不检索正文")
	flags.BoolVar(&q.noInput, "no-input", false, "禁止交互选择，目标不唯一时直接报错")
	setOptionRange(cmd, "lines", "[x>=1]")
	setOptionRange(cmd, "grep-line", "[x>=0]")

	setOptionHelp(cmd, "list", "仅列出日志文件清单（与 --"+strings.Join(podLogBodyFlags, "、--")+" 互斥）")
	for _, name := range podLogBodyFlags {
		cmd.MarkFlagsMutuallyExclusive("list", name)
	}
	enums := []struct {
		name    string
		value   *string
		options filterOptions
	}{
		{"type", &q.kind, categories}, {"search-order", &q.order, logSearchOrders}, {"grep-scope", &q.scope, logGrepScopes},
	}
	for _, e := range enums {
		setOptionHelp(cmd, e.name, flags.Lookup(e.name).Usage, e.options.labeledInputs()...)
	}
	return func() error {
		if pairPodCluster && flags.Changed("pod") != flags.Changed("cluster-name") {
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
			if e.name == "type" && defaultKind == "" && !flags.Changed("type") {
				continue
			}
			opt, ok := e.options.find(strings.TrimSpace(*e.value))
			if !ok {
				return usageError{fmt.Errorf("--%s 可选值：%s", e.name, strings.Join(e.options.inputs(), "、"))}
			}
			*e.value = opt.APICode
		}
		return nil
	}
}
