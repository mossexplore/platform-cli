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
	setOptionHelp(cmd, "search-order", "日志正文检索顺序（与 --list 互斥）", "tail 从末尾向前", "head 从开头向后")
	setOptionHelp(cmd, "grep-scope", "关键词上下文方向（与 --list 互斥）", "A 关键词后", "B 关键词前", "C 关键词前后")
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
		for _, flag := range []string{"file", "keyword", "lines", "search-order", "grep-scope", "grep-line"} {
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
		result, err := podLogRequest(cmd, api, host, types.requestType, "queryPodAdvanceLogFileList", map[string]string{"type": kind})
		if err != nil {
			return err
		}
		files, err := responseRecords(result, "podLogFiles")
		if err != nil {
			return err
		}
		var rows [][]string
		for _, item := range files {
			name := item.Text("fileName")
			if *file == "" || *file == name {
				rows = append(rows, []string{strconv.Itoa(len(rows) + 1), name, fieldText(item["fileSize"]), dateText(item["updateTime"])})
			}
		}
		if *list {
			if agentMode(cmd) {
				items := agentRows(files, nil, "fileName", "fileSize", "updateTime")
				for i, item := range items {
					_ = item.Put("display", map[string]string{"number": rows[i][0]})
				}
				v := output.AgentList(items, map[string]string{
					"display":  "文件列表展示编号",
					"fileName": "日志文件名", "fileSize": "日志文件大小",
					"updateTime": "更新时间",
				}, "unpaged", 0, 0, nil)
				v["columns"] = agentColumns(serviceLogFileColumns)
				return agentResult(cmd, v)
			}
			return output.Table(cmd.OutOrStdout(), serviceLogFileHeaders, rows)
		}
		if len(files) == 0 && *file == "" {
			if agentMode(cmd) {
				return agentResult(cmd, map[string]string{"content": ""})
			}
			_, err := fmt.Fprintln(cmd.ErrOrStderr(), "暂无日志文件")
			return err
		}
		index, err := chooseServiceLog(cmd, input, serviceLogFileHeaders, rows, "日志文件", "--file", interactive)
		if err != nil {
			return err
		}
		name := rows[index][1]
		if strings.TrimSpace(name) == "" {
			return errors.New("日志文件缺少有效的 fileName")
		}
		words := append([]string{}, (*keywords)...)
		data, err := podLogRequest(cmd, api, host, types.requestType, "queryPodAdvanceLog", map[string]any{
			"type": kind, "keywords": words, "line": *lines, "searchOrder": strings.TrimSpace(*order),
			"logFileName": name, "grepScope": strings.TrimSpace(*scope), "grepLine": *contextLines,
		})
		if err != nil {
			return err
		}
		var content *string
		if json.Unmarshal(data.Object("data")["content"], &content) != nil || content == nil {
			return errors.New("日志响应缺少有效的 content")
		}
		if agentMode(cmd) {
			return agentResult(cmd, map[string]string{"fileName": name, "content": *content})
		}
		_, err = io.WriteString(cmd.OutOrStdout(), *content)
		return err
	})
	return cmd
}

func podLogRequest(cmd *cobra.Command, api *platform.API, host platform.Record, requestType, action string, search any) (platform.Record, error) {
	if strings.TrimSpace(host.Text("nodeName")) == "" || strings.TrimSpace(host.Text("clusterName")) == "" {
		return nil, errors.New("主机缺少 Pod 名称或集群名称")
	}
	data := map[string]any{"podStatus": 0, "businessId": api.BusinessID(), "podName": host.Text("nodeName"),
		"clusterName": host.Text("clusterName"), "serviceLogSearch": search, "belongingService": ""}
	if requestType != "" {
		data["type"] = requestType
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
