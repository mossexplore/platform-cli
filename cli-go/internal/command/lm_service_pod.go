package command

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const lmPodListRoute = "/ai/backend/mep/services/lmsmgr/queryLMSPodList"

func lmPodDefaults() map[string]any {
	return defaultFields("lmsGroupName cceClusterName lmsInstanceName lmsPodIp status", "quotaType", "")
}

func newLMPod(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "pod", Short: "查询大模型服务的 Pod 信息"}
	statuses := lmStatuses.filters("0", "1", "2", "3", "4")
	for i, s := range statuses {
		statuses[i].Aliases = []string{s.Label}
	}
	statuses = append(statuses, FilterParamOption{Input: "全部", Label: "查询全部状态"})
	filters := []struct{ flag, key, label string }{
		{"status", "status", "Pod 状态（支持状态码或中文）"}, {"cluster-name", "cceClusterName", "集群名称"},
		{"instance-name", "lmsInstanceName", "实例名称"}, {"pod-ip", "lmsPodIp", "Pod IP（可带端口）"},
	}
	list := &cobra.Command{Use: "list LMS_ID", Short: "分页查询大模型服务的 Pod 视图",
		Long: "分页查询大模型服务的 Pod 视图。\n\n默认查询整个服务。指定部署或分组时默认每页 200 条。加 --all-pages 合并全部分页，查询期间总数变化或分页不完整时请重试。",
		Example: "# 查询大模型服务的 Pod 列表\nml lm-service pod list LMS_ID\n\n" +
			"# 查询指定部署下的异常 Pod\nml lm-service pod list LMS_ID --lms-cluster-id LMS_CLUSTER_ID --status 异常\n\n" +
			"# 查询指定分组下的全部 Pod\nml lm-service pod list LMS_ID --lms-group-id LMS_GROUP_ID --all-pages",
	}
	scopes := []struct{ flag, key, label string }{
		{"lms-cluster-id", "lmsClusterId", "大模型集群 ID，限定部署范围"},
		{"lms-group-id", "lmsGroupId", "分组 ID，限定 Group 范围"},
	}
	for _, scope := range scopes {
		list.Flags().String(scope.flag, "", scope.label)
	}
	for _, f := range filters {
		list.Flags().String(f.flag, "", f.label)
		setOptionHelp(list, f.flag, f.label)
	}
	setOptionHelp(list, "status", filters[0].label, statuses.labeledInputs()...)

	all := list.Flags().Bool("all-pages", false, "按每页 200 条查询并合并全部 Pod")
	page, size := pagination(list, 10, 200)
	setOptionHelp(list, "page-size", "每页条数，指定部署或分组时默认 200")
	exclusive := [][2]string{{"lms-cluster-id", "lms-group-id"}, {"all-pages", "page"}, {"all-pages", "page-size"}}
	for _, pair := range exclusive {
		list.MarkFlagsMutuallyExclusive(pair[0], pair[1])
	}
	list.Args = func(cmd *cobra.Command, args []string) error {
		if err := positional(1)(cmd, args); err != nil {
			return err
		}
		for _, pair := range exclusive {
			if cmd.Flags().Changed(pair[0]) && cmd.Flags().Changed(pair[1]) {
				return usageError{fmt.Errorf("--%s 与 --%s 不能同时使用", pair[0], pair[1])}
			}
		}
		return nil
	}
	outputFlag(list)
	list.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		body := lmPodDefaults()
		body["lmsId"], body["businessId"] = args[0], api.BusinessID()
		limit := *size
		for _, f := range append(scopes, filters...) {
			if !cmd.Flags().Changed(f.flag) {
				continue
			}
			raw, _ := cmd.Flags().GetString(f.flag)
			v := strings.TrimSpace(raw)
			if v == "" {
				return usageError{fmt.Errorf("--%s 不能为空白", f.flag)}
			}
			switch f.key {
			case "lmsClusterId", "lmsGroupId":
				if !cmd.Flags().Changed("page-size") {
					limit = 200
				}
			case "status":
				status, ok := statuses.find(v)
				if !ok {
					return usageError{fmt.Errorf("--status 不支持 %q，请运行 ml lm-service pod list --help 查看可选值", v)}
				}
				v = status.APICode
			}
			body[f.key] = v
		}
		if *all {
			limit = 200
		}
		if err := validatePagination(*page, limit, 200); err != nil {
			return err
		}
		body["pageSize"] = limit
		fetch := func(index int) (platform.Record, error) {
			body["pageIndex"] = index
			return servicePost(cmd, api, lmPodListRoute, body)
		}
		if *all {
			items, count, err := allLMPods(fetch, limit)
			if err != nil {
				return err
			}
			return lmPodQuery.renderItems(cmd.OutOrStdout(), items, nil, format, 0, 0, &count, false, true)
		}
		result, err := fetch(*page)
		if err != nil {
			return err
		}
		return lmPodQuery.render(cmd.OutOrStdout(), result, nil, format, *page, limit, false)
	})
	group.AddCommand(list, newLMPodLog(options, load), newLMPodSearch(options, load))
	return group
}

var lmPodQuery = catalogQuery{
	route: lmPodListRoute, paged: true, checkPageTotal: true, items: "lmsPodList", total: "count", totalJSON: "total", empty: "暂无大模型服务 Pod 记录",
	enums: map[string]EnumSpec{"status": lmStatuses}, value: lmServiceValue,
	columns: []recordColumn{
		{"Pod IP", "lmsPodIp"}, {"主机 IP", "lmsHostIp"}, {"Pod 名称", "lmsPodName"}, {"实例名称", "lmsInstanceName"},
		{"Group 名称", "lmsGroupName"}, {"角色类型", "lmsPodRole"}, {"规格", "scope"}, {"状态", "status"},
		{"集群", "cceClusterName"}, {"创建时间", "createTime"}, {"修改时间", "updateTime"},
	},
	fields: []recordColumn{{"Pod ID", "lmsPodId"}, {"大模型服务 ID", "lmsId"}, {"Group ID", "lmsGroupId"}, {"大模型集群 ID", "lmsClusterId"}, {"业务编码", "businessId"}},
}

// Buffer all pages until counts and identities agree. Never print partial results.
func allLMPods(fetch func(int) (platform.Record, error), size int) ([]platform.Record, int, error) {
	items := []platform.Record{}
	seen := map[string]bool{}
	total := 0
	for page := 1; ; page++ {
		result, err := fetch(page)
		if err != nil {
			return nil, 0, err
		}
		var count *int
		if json.Unmarshal(result["count"], &count) != nil || count == nil || *count < 0 {
			return nil, 0, fmt.Errorf("第 %d 页缺少有效的 Pod 总数", page)
		}
		if page == 1 {
			total = *count
		} else if *count != total {
			return nil, 0, fmt.Errorf("第 %d 页 Pod 总数发生变化，请重新查询", page)
		}
		rows, err := responseRecords(result, "lmsPodList")
		if err != nil {
			return nil, 0, err
		}
		if len(rows) != min(size, total-len(items)) {
			return nil, 0, fmt.Errorf("第 %d 页 Pod 条数与总数不符，请重新查询", page)
		}
		for _, row := range rows {
			key := strings.TrimSpace(row.Text("lmsPodId"))
			if key == "" && row.Text("lmsPodName") != "" {
				key = row.Text("cceClusterName") + "\x00" + row.Text("lmsPodName")
			}
			if key == "" && total > size {
				return nil, 0, fmt.Errorf("第 %d 页缺少 Pod 标识，无法核对分页", page)
			}
			if key != "" && seen[key] {
				return nil, 0, fmt.Errorf("第 %d 页出现重复 Pod，请重新查询", page)
			}
			seen[key] = true
		}
		items = append(items, rows...)
		if len(items) == total {
			return items, total, nil
		}
	}
}

func lmPodHint(cmd *cobra.Command, id string, showID bool, description, label, scope string) error {
	out := cmd.OutOrStdout()
	command := fmt.Sprintf("ml lm-service pod list %s %s --all-pages", quoteCommandArg(safeText(id)), scope)
	if err := output.WriteCommandHint(out, description, command); err != nil {
		return err
	}
	if !showID {
		return output.WriteHint(out, "添加 --show-id 参数可显示"+label+" ID")
	}
	return nil
}
