package command

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

type lmLogTargetError struct {
	code, message string
	candidates    any
}

func (e *lmLogTargetError) Error() string { return e.message }

func newLMPodLog(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use: "log-stdout LMS_ID", Short: "查询大模型服务 Pod 的标准输出日志", Args: positional(1),
		Long:        "查询大模型服务 Pod 的标准输出日志。\n\n省略 --pod 时从当前服务的 Pod 列表中选择。默认容器 appcontainer 不存在时，自动使用唯一容器或交互选择。Agent 模式不等待输入。",
		Annotations: map[string]string{"text_output": "true"},
		Example: "# 查询指定 Pod 默认容器的标准输出日志\nml lm-service pod log-stdout LMS_ID --pod POD_NAME\n\n" +
			"# 查看指定 Pod 的可用容器\nml lm-service pod log-stdout LMS_ID --pod POD_NAME --list-containers\n\n" +
			"# 查询指定容器的标准输出日志\nml lm-service pod log-stdout LMS_ID --pod POD_NAME -c CONTAINER_NAME",
	}
	pod := cmd.Flags().String("pod", "", "Pod 名称，省略时从指定大模型服务的 Pod 中选择")
	container := cmd.Flags().StringP("container", "c", defaultPodLogContainer, "容器名称，按完整名称区分大小写匹配")
	list := cmd.Flags().Bool("list-containers", false, "列出当前 Pod 的可用容器名称")
	cmd.MarkFlagsMutuallyExclusive("container", "list-containers")
	noInput := cmd.Flags().Bool("no-input", false, "禁止交互选择，无法唯一确定 Pod 或容器时直接报错")
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		name, target := strings.TrimSpace(*pod), strings.TrimSpace(*container)
		if name == "" && cmd.Flags().Changed("pod") {
			return usageError{errors.New("--pod 不能为空白")}
		}
		if target == "" {
			return usageError{errors.New("--container 不能为空白")}
		}
		interactive := !*noInput && !agentMode(cmd) && componentInteractive(cmd)
		input := bufio.NewReader(cmd.InOrStdin())
		if name == "" {
			var err error
			name, err = pickLMPod(cmd, input, interactive, lmPodPages(cmd, api, args[0], ""))
			if err != nil {
				return err
			}
		}
		result, err := servicePost(cmd, api, "/ai/backend/mep/services/lmsmgr/queryLMSPodContainers", map[string]string{
			"businessId": api.BusinessID(), "lmsId": args[0], "lmsPodName": name,
		})
		if err != nil {
			return err
		}
		var names []string
		if json.Unmarshal(result["containers"], &names) != nil || names == nil {
			return errors.New("响应缺少有效的 containers 列表")
		}
		for i, v := range names {
			names[i] = strings.TrimSpace(v)
			if names[i] == "" {
				return errors.New("容器列表包含空白名称")
			}
		}
		if *list {
			return renderLMContainers(cmd, result, names, format)
		}
		target, err = chooseLMContainer(cmd, input, interactive, names, target, cmd.Flags().Changed("container"))
		if err != nil {
			return err
		}
		log, err := queryPodStdout(cmd, api, name, target)
		if err != nil {
			return err
		}
		if format == "json" && !agentMode(cmd) {
			return output.JSON(cmd.OutOrStdout(), log)
		}
		var states []platform.Record
		if hasAgentValue(log["containerStates"]) {
			states, err = responseRecords(log, "containerStates")
			if err != nil {
				return err
			}
		}
		if agentMode(cmd) {
			return agentResult(cmd, map[string]any{"lmsId": args[0], "podName": name, "containerName": target, "containers": names, "containerStates": states, "data": log["data"]})
		}
		if len(states) == 0 {
			states = nil
		}
		return renderPodStdout(cmd.OutOrStdout(), states, log)
	})
	return cmd
}

func lmPodPages(cmd *cobra.Command, api *platform.API, id, cluster string) func(int) (platform.Record, error) {
	return func(page int) (platform.Record, error) {
		body := lmPodDefaults()
		body["pageIndex"], body["pageSize"] = page, 10
		body["lmsId"], body["businessId"], body["cceClusterName"] = id, api.BusinessID(), cluster
		return servicePost(cmd, api, lmPodListRoute, body)
	}
}

func pickLMPod(cmd *cobra.Command, input *bufio.Reader, interactive bool, fetch func(int) (platform.Record, error)) (string, error) {
	row, err := selectLMPod(cmd, input, interactive, fetch, "", "", false)
	return strings.TrimSpace(row.Text("lmsPodName")), err
}

func selectLMPod(cmd *cobra.Command, input *bufio.Reader, interactive bool, fetch func(int) (platform.Record, error), pod, cluster string, withCluster bool) (platform.Record, error) {
	for page := 1; ; {
		result, err := fetch(page)
		if err != nil {
			return nil, err
		}
		items, err := responseRecords(result, "lmsPodList")
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			return nil, errors.New("当前大模型服务没有可用的 Pod")
		}
		var total int
		if json.Unmarshal(result["count"], &total) != nil || checkedPageTotal(&total, page, 10, len(items)) == nil {
			return nil, errors.New("Pod 列表缺少有效的 count")
		}
		names := make([]string, len(items))
		for i, row := range items {
			names[i] = strings.TrimSpace(row.Text("lmsPodName"))
			if names[i] == "" {
				return nil, errors.New("Pod 列表缺少有效的 lmsPodName")
			}
		}
		if pod != "" {
			for i, row := range items {
				if names[i] == pod && strings.TrimSpace(row.Text("cceClusterName")) == cluster {
					return row, nil
				}
			}
			if page*10 >= total {
				return nil, fmt.Errorf("当前大模型服务中未找到集群 %s 的 Pod %s", cluster, pod)
			}
			page++
			continue
		}
		if total == 1 {
			return items[0], nil
		}
		if !interactive {
			if withCluster {
				candidates := make([]map[string]string, len(items))
				for i, row := range items {
					candidates[i] = map[string]string{"podName": names[i], "clusterName": row.Text("cceClusterName")}
				}
				return nil, &lmLogTargetError{"POD_AMBIGUOUS", "无法唯一确定 Pod，请同时指定 --pod 和 --cluster-name", candidates}
			}
			return nil, &lmLogTargetError{"POD_AMBIGUOUS", "无法唯一确定 Pod，请使用 --pod 指定，或先运行 ml lm-service pod list 查询", names}
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "Pod 列表 · 第 %d 页 · 共 %d 条\n", page, total)
		if withCluster {
			if err := renderLMPodSearchChoices(cmd, items); err != nil {
				return nil, err
			}
		} else {
			for i, row := range items {
				fmt.Fprintf(cmd.ErrOrStderr(), "%d. %s · %s · %s · %s\n", i+1, names[i], fieldText(row["lmsPodRole"]), fieldText(row["lmsPodIp"]), lmServiceValue(row, "status"))
			}
		}
		next, index, err := readPodPageChoice(cmd, input, page, total, len(items))
		if err != nil {
			return nil, err
		}
		if index >= 0 {
			return items[index], nil
		}
		page = next
	}
}

func chooseLMContainer(cmd *cobra.Command, input *bufio.Reader, interactive bool, names []string, target string, explicit bool) (string, error) {
	if len(names) == 0 {
		return "", errors.New("当前 Pod 暂无可用容器")
	}
	if slices.Contains(names, target) {
		return target, nil
	}
	available := "可用容器：" + strings.Join(names, "、")
	if explicit {
		return "", &lmLogTargetError{"CONTAINER_NOT_FOUND", fmt.Sprintf("当前 Pod 中不存在容器 %s，%s", target, available), names}
	}
	if len(names) == 1 {
		return names[0], nil
	}
	if !interactive {
		return "", &lmLogTargetError{"CONTAINER_AMBIGUOUS", "无法唯一确定容器，请使用 --container 指定，" + available, names}
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "当前 Pod 不包含默认容器 %s，请选择要查询的容器。\n", target)
	rows := make([][]string, len(names))
	for i, name := range names {
		rows[i] = []string{strconv.Itoa(i + 1), name}
	}
	i, err := chooseServiceLog(cmd, input, []string{"序号", "容器名称"}, rows, "容器序号", "--container", true)
	if err != nil {
		return "", err
	}
	return names[i], nil
}

func renderLMContainers(cmd *cobra.Command, result platform.Record, names []string, format string) error {
	out := cmd.OutOrStdout()
	if format == "json" && !agentMode(cmd) {
		return output.JSON(out, result)
	}
	total := len(names)
	if raw, ok := result["count"]; ok && (json.Unmarshal(raw, &total) != nil || total < 0) {
		return errors.New("容器列表的 count 无效")
	}
	cols := []recordColumn{{"容器名称", "name"}, {"默认容器", "isDefault"}}
	rows := make([]platform.Record, len(names))
	for i, name := range names {
		row := platform.Record{}
		_ = row.Put("index", i+1)
		_ = row.Put("name", name)
		_ = row.Put("isDefault", name == defaultPodLogContainer)
		rows[i] = row
	}
	value := func(row platform.Record, key string) string {
		if key == "isDefault" {
			return yesNo(row[key])
		}
		return fieldText(row[key])
	}
	if agentMode(cmd) {
		return agentResult(cmd, agentTableList(cols, rows, agentRows(rows, cols), value, agentFields(cols, nil), "unpaged", 0, 0, &total))
	}
	if len(rows) == 0 {
		_, err := fmt.Fprintln(out, "当前 Pod 暂无可用容器")
		return err
	}
	if err := renderRecordTable(out, append([]recordColumn{{"序号", "index"}}, cols...), rows, value); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "共 %d 个容器\n", total)
	return err
}
