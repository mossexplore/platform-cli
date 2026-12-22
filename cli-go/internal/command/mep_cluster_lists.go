package command

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var nodeSchedule = EnumSpec{
	{Code: "0", Label: "启用", Color: "green"},
	{Code: "1", Label: "禁止", Color: "red"},
}

var scheduleOptions = filterOptions{
	{Input: "可以调度", APICode: "0", Label: "0、启用", Aliases: []string{"0", "启用"}},
	{Input: "禁止调度", APICode: "1", Label: "1、禁止", Aliases: []string{"1", "禁止"}},
}

var pvStatuses = EnumSpec{
	{Code: "Available", Label: "Available", Color: "green"},
	{Code: "Bound", Label: "Bound", Color: "green"},
	{Code: "Pending", Label: "Pending", Color: "orange"},
	{Code: "Released", Label: "Released", Color: "orange"},
	{Code: "Failed", Label: "Failed", Color: "red"},
}

type clusterList struct {
	name, title, route, key string
	columns                 []recordColumn
	resources               []resourceSpec
	statusKey               string
	statuses                EnumSpec
	extras                  map[string]string
}

type resourceSpec struct {
	key, title, used, occupied, limit string
}

func (q clusterList) build(options Options, load loadConfig, list *cobra.Command, filters func(map[string]any) error) *cobra.Command {
	group := &cobra.Command{Use: q.name, Short: "查询集群" + q.title}
	list.Use = "list CLUSTER_NAME"
	list.Short = "分页查询集群" + q.title + "列表"
	page, size := pagination(list, 10, 200)
	outputFlag(list)
	var body map[string]any
	list.Args = func(cmd *cobra.Command, args []string) error {
		if err := positional(1)(cmd, args); err != nil {
			return err
		}
		if err := validatePagination(*page, *size, 200); err != nil {
			return err
		}
		body = map[string]any{"clusterName": args[0], "pageIndex": *page, "pageSize": *size}
		if filters != nil {
			return filters(body)
		}
		return nil
	}
	list.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
		return queryClusterPage(cmd, api, format, clusterPrefix+q.route, q.key, body, *page, *size, func(items []platform.Record, total *int) error {
			return q.render(cmd, items, *page, *size, total)
		})
	})
	group.AddCommand(list)
	return group
}

func newClusterNodes(options Options, load loadConfig) *cobra.Command {
	q := clusterList{name: "node", title: "主机节点", route: "queryNodeList", key: "clusterNodes",
		statusKey: "forbiddenSchedule", statuses: nodeSchedule,
		extras: map[string]string{"nodeId": "节点 ID", "nodeName": "节点名称", "clusterId": "集群 ID", "clusterName": "集群名称", "region": "区域", "domain": "站点", "os": "操作系统"},
		resources: []resourceSpec{
			{"cpu", "CPU占比", "cpuUse", "", "cpu"}, {"gpu", "GPU占比", "gpuUse", "", "gpu"}, {"npu", "NPU占比", "npuUse", "", "npu"},
			{"memory", "内存占比", "memUse", "", "memory"}, {"pod", "Pod占比", "podUse", "", "pods"},
		},
		columns: []recordColumn{{"主机地址", "host"}},
	}
	for _, r := range q.resources {
		q.columns = append(q.columns, recordColumn{r.title, r.key + "UsagePercent"})
	}
	q.columns = append(q.columns, recordColumn{"调度状态", q.statusKey}, recordColumn{"创建时间", "createTime"}, recordColumn{"更新时间", "updateTime"})
	list := &cobra.Command{Example: `# 查询可以调度的节点
ml mep-cluster node list CLUSTER_NAME --schedule 可以调度

# 查询指定服务版本所在的节点
ml mep-cluster node list CLUSTER_NAME --service-name SERVICE_NAME --service-version SERVICE_VERSION

# 查询多台主机的资源使用情况
ml mep-cluster node list CLUSTER_NAME --host HOST_A --host HOST_B --agent`}
	flags := list.Flags()
	schedule := flags.String("schedule", "", "调度状态")
	setOptionHelp(list, "schedule", "调度状态", scheduleOptions.labeledInputs()...)
	services := []struct{ flag, key, label, requires string }{
		{"service-name", "serviceName", "服务名称", ""}, {"service-version", "serviceVersion", "服务版本", "service-name"},
		{"lm-service-name", "lmsServiceName", "大模型服务名称", ""}, {"lm-service-version", "lmsServiceVersion", "大模型服务版本", "lm-service-name"},
	}
	for _, f := range services {
		desc := f.label
		if f.requires != "" {
			desc += "，须与 --" + f.requires + " 一起使用"
		}
		flags.String(f.flag, "", desc)
		setOptionHelp(list, f.flag, desc)
	}
	list.MarkFlagsMutuallyExclusive("service-name", "lm-service-name")
	hosts := clusterHostFlag(list)
	return q.build(options, load, list, func(body map[string]any) error {
		if flags.Changed("service-name") && flags.Changed("lm-service-name") {
			return usageError{fmt.Errorf("--service-name 与 --lm-service-name 不能同时使用")}
		}
		if err := normalizeClusterHosts(hosts); err != nil {
			return err
		}
		body["hostIp"] = strings.Join(*hosts, "@")
		body["nodeHost"] = strings.Join(*hosts, "\n")
		body["labelSelector"] = ""
		body[q.statusKey] = nil
		if flags.Changed("schedule") {
			option, ok := scheduleOptions.find(strings.TrimSpace(*schedule))
			if !ok {
				return usageError{fmt.Errorf("--schedule 不支持 %q，请运行 ml mep-cluster node list --help 查看可选值", *schedule)}
			}
			code, err := strconv.Atoi(option.APICode)
			if err != nil {
				return err
			}
			body[q.statusKey] = code
		}
		for _, f := range services {
			raw, _ := flags.GetString(f.flag)
			body[f.key] = strings.TrimSpace(raw)
			if flags.Changed(f.flag) {
				if body[f.key] == "" {
					return usageError{fmt.Errorf("--%s 不能为空", f.flag)}
				}
				if f.requires != "" && !flags.Changed(f.requires) {
					return usageError{fmt.Errorf("--%s 须与 --%s 一起使用", f.flag, f.requires)}
				}
			}
		}
		return nil
	})
}

func (q *clusterList) addQuotas() {
	for _, elastic := range []bool{false, true} {
		if elastic && q.name == "team" {
			q.columns = append(q.columns, recordColumn{"是否使用公共资源", "isAllowPublic"})
		}
		for _, f := range []struct{ key, prefix, title string }{{"cpu", "cpu", "CPU"}, {"gpu", "gpu", "GPU"}, {"npu", "npu", "NPU"}, {"memory", "mem", "内存"}} {
			key, prefix, title := f.key, f.prefix, f.title+"配额"
			if elastic {
				key = "elastic" + strings.ToUpper(key[:1]) + key[1:]
				prefix = "elastic" + strings.ToUpper(prefix[:1]) + prefix[1:]
				title += "（弹性）"
			}
			occupied := ""
			if q.name == "assign" {
				occupied = prefix + "Occupy"
			}
			q.resources = append(q.resources, resourceSpec{key, title, prefix + "UsageNum", occupied, prefix + "Quota"})
			q.columns = append(q.columns, recordColumn{title, key + "UsagePercent"})
		}
	}
}

func newClusterAssignments(options Options, load loadConfig) *cobra.Command {
	q := clusterList{name: "assign", title: "资源分配", route: "queryAssignList", key: "assignInfo",
		extras:  map[string]string{"assignId": "分配 ID", "clusterId": "集群 ID", "updateTime": "更新时间"},
		columns: []recordColumn{{"业务编码", "businessId"}}}
	q.addQuotas()
	q.columns = append(q.columns, []recordColumn{
		{"msg 服务注册地址", "registryAddress"}, {"msg 服务注册 group", "registryGroup"}, {"msg 服务注册用户", "registryUsername"},
		{"role 服务注册地址", "roleRegistryAddress"}, {"role 服务注册 group", "roleRegistryGroup"}, {"role 服务注册用户", "roleRegistryUsername"},
		{"创建时间", "createTime"},
	}...)
	list := &cobra.Command{Long: "分页查询集群资源分配列表。\n\n--business-id 仅筛选目标租户的分配记录，不切换当前业务。",
		Example: `# 查询可见的资源分配记录
ml mep-cluster assign list CLUSTER_NAME

# 查询指定租户的资源配额
ml mep-cluster assign list CLUSTER_NAME --business-id BUSINESS_ID --agent`}
	business := list.Flags().String("business-id", "", "租户编码")
	setOptionHelp(list, "business-id", "租户编码")
	group := q.build(options, load, list, func(body map[string]any) error {
		body["businessId"] = nil
		if list.Flags().Changed("business-id") {
			id := strings.TrimSpace(*business)
			if id == "" {
				return usageError{fmt.Errorf("--business-id 不能为空")}
			}
			body["businessId"] = id
		}
		return nil
	})
	group.AddCommand(newTenantQuery(options, load, "team"), newTenantQuery(options, load, "service"), newTenantQuery(options, load, "lm-service"))
	return group
}

func newClusterPVs(options Options, load loadConfig) *cobra.Command {
	q := clusterList{name: "pv", title: "持久卷", route: "queryPvList", key: "pvList", statusKey: "status", statuses: pvStatuses,
		columns: []recordColumn{{"名称", "name"}, {"容量", "capacity"}, {"访问模式", "accessModels"}, {"回收策略", "reclaimPolicy"}, {"状态", "status"}, {"PVC", "pvc"}, {"存储类", "storageClass"}, {"SFS 标识", "sfsId"}}}
	return q.build(options, load, &cobra.Command{Example: `# 查询集群持久卷
ml mep-cluster pv list CLUSTER_NAME

# 查询指定分页的持久卷
ml mep-cluster pv list CLUSTER_NAME --page 2 --page-size 50`}, nil)
}
