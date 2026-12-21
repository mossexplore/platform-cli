package command

import (
	"fmt"
	"strings"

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
	list := catalogQuery{
		route: lmPodListRoute, command: "list LMS_ID", summary: "分页查询大模型服务的 Pod 视图",
		args: 1, paged: true, checkPageTotal: true, maxPage: 200, items: "lmsPodList", total: "count", totalJSON: "total", empty: "暂无大模型服务 Pod 记录",
		fixed: lmPodDefaults(),
		body: func(body map[string]any, cmd *cobra.Command, args []string, api *platform.API) (any, error) {
			body["lmsId"] = args[0]
			for _, f := range filters {
				v, _ := cmd.Flags().GetString(f.flag)
				v = strings.TrimSpace(v)
				if cmd.Flags().Changed(f.flag) {
					if v == "" {
						return nil, usageError{fmt.Errorf("--%s 不能为空白", f.flag)}
					}
					if f.key == "status" {
						s, ok := statuses.find(v)
						if !ok {
							return nil, usageError{fmt.Errorf("--status 不支持 %q，请运行 ml lm-service pod list --help 查看可选值", v)}
						}
						v = s.APICode
					}
				}
				body[f.key] = v
			}
			return withBusiness(body, cmd, args, api)
		},
		enums: map[string]EnumSpec{"status": lmStatuses}, value: lmServiceValue,
		columns: []recordColumn{
			{"Pod IP", "lmsPodIp"}, {"主机 IP", "lmsHostIp"}, {"Pod 名称", "lmsPodName"}, {"实例名称", "lmsInstanceName"},
			{"Group 名称", "lmsGroupName"}, {"角色类型", "lmsPodRole"}, {"规格", "scope"}, {"状态", "status"},
			{"集群", "cceClusterName"}, {"创建时间", "createTime"}, {"修改时间", "updateTime"},
		},
		fields: []recordColumn{{"Pod ID", "lmsPodId"}, {"大模型服务 ID", "lmsId"}, {"Group ID", "lmsGroupId"}, {"大模型集群 ID", "lmsClusterId"}, {"业务编码", "businessId"}},
	}.build(options, load)
	for _, f := range filters {
		list.Flags().String(f.flag, "", f.label)
		setOptionHelp(list, f.flag, f.label)
	}
	setOptionHelp(list, "status", filters[0].label, statuses.labeledInputs()...)
	list.Example = "# 查询大模型服务的 Pod 列表\nml lm-service pod list LMS_ID\n\n" +
		"# 查询指定集群中的异常 Pod\nml lm-service pod list LMS_ID --cluster-name CLUSTER_NAME --status 1\n\n" +
		"# 按实例名称和 Pod IP 查询\nml lm-service pod list LMS_ID --instance-name INSTANCE_NAME --pod-ip POD_IP"
	group.AddCommand(list, newLMPodLog(options, load), newLMPodSearch(options, load))
	return group
}
