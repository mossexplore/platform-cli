package command

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var serviceStatuses = EnumSpec{{Code: "0", Label: "正常"}, {Code: "1", Label: "异常"}}

var serviceInfraTypes = EnumSpec{
	{"container", "云化", ""},
	{"algo-container", "算子云化", ""},
	{"composite-container", "组合服务云化", ""},
	{"nuwa", "云原生", ""},
}

var serviceInfraFilters = infraFilters("container", "algo-container", "composite-container", "nuwa")

func infraFilters(codes ...string) filterOptions {
	options := serviceInfraTypes.filters(codes...)
	for i, option := range options {
		options[i].Aliases = []string{option.Label}
	}
	return options
}

var serviceHostStatuses = EnumSpec{
	{"0", "正常", "green"},
	{"1", "异常", "red"},
	{"2", "未发布", "yellow"},
	{"3", "已卸载", "blue"},
	{"4", "不存在", "red"},
}

var serviceHostStatusFilters = func() filterOptions {
	options := filterOptions{{Input: "", APICode: "", Label: "全部", Aliases: []string{"全部"}}}
	for _, option := range serviceHostStatuses.filters("0", "1", "2", "3", "4") {
		option.Aliases = []string{option.Label}
		options = append(options, option)
	}
	return options
}()

func serviceListDefaults() map[string]any {
	return defaultFields("teamId", "inferenceType env selectService selectModelName infraType owner status isAccess noAccessDays isLowLoad lowLoadDays clusterId isCluster dailTestTaskStatus scaleFlag", "tags noticeTime")
}

func newService(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{
		Use: "service", Short: "查询服务、监控指标、模拟调用与主机诊断",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageError{fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath())}
			}
			return cmd.Help()
		},
	}
	host := &cobra.Command{Use: "host", Short: "查询、测试与诊断服务主机"}
	deploy := &cobra.Command{Use: "deployment", Short: "查询服务部署视图"}
	const prefix = "/ai/backend/mep/services/"
	list := catalogQuery{route: prefix + "queryList", command: "list", summary: "分页查询当前业务下的服务列表", paged: true, checkPageTotal: true, maxPage: 200, allowAllBusiness: true, exactName: "服务", appendBusinessColumn: true,
		nullable: []string{"name", "model-name", "model-version"}, fixed: serviceListDefaults(),
		assign: map[string]string{"name": "serviceName", "model-name": "modelName", "model-version": "modelVersion"},
		body: func(body map[string]any, cmd *cobra.Command, _ []string, api *platform.API) (any, error) {
			for _, key := range []string{"serviceName", "modelName", "modelVersion"} {
				if value, ok := body[key].(string); ok {
					value = strings.TrimSpace(value)
					if value == "" {
						return nil, usageError{errors.New("筛选条件不能为空白")}
					}
					body[key] = value
				}
			}
			if cmd.Flags().Changed("infra-type") {
				value, _ := cmd.Flags().GetString("infra-type")
				filter, ok := serviceInfraFilters.find(strings.TrimSpace(value))
				if !ok {
					return nil, usageError{fmt.Errorf("--infra-type 不支持 %q，请运行 ml service list --help 查看可选值", value)}
				}
				body["infraType"] = filter.APICode
			}
			body["clusterBusinessId"] = api.BusinessID()
			return withBusiness(body, cmd, nil, api)
		}, items: "services", total: "count", totalJSON: "total", empty: "暂无服务记录", value: serviceValue,
		enums: map[string]EnumSpec{"status": serviceStatuses, "infraType": serviceInfraTypes},
		columns: []recordColumn{{"服务 ID", "serviceId"}, {"服务名称", "serviceName"}, {"服务版本", "serviceVersion"},
			{"服务环境", "env"}, {"部署方式", "infraType"}, {"状态", "status"}, {"服务实例", "instance"}, {"模型名称", "modelName"}, {"归属者", "owner"}},
	}.build(options, load)
	list.Flags().String("infra-type", "", "")
	setOptionHelp(list, "infra-type", "部署方式（支持编码或中文名称）", serviceInfraFilters.labeledInputs()...)
	list.Example = "# 按完整服务名称精确查询\nml service list --name SERVICE_NAME --exact\n\n" +
		"# 按模型名称和版本筛选服务\nml service list --model-name MODEL_NAME --model-version MODEL_VERSION\n\n" +
		"# 查询云原生服务\nml service list --infra-type nuwa"
	hostList := catalogQuery{route: prefix + "rtcContainer/queryServiceHostList", command: "list SERVICE_ID", summary: "分页查询指定服务的主机视图", args: 1, paged: true, checkPageTotal: true, maxPage: 200,
		fullListFallback: true,
		strings:          []string{"pod-ip"}, assign: map[string]string{"pod-ip": "hostIp"},
		fixed: map[string]any{"preheatStatus": "ALL", "quotaType": nil},
		body: func(body map[string]any, cmd *cobra.Command, args []string, api *platform.API) (any, error) {
			ip := strings.TrimSpace(body["hostIp"].(string))
			if ip == "" && cmd.Flags().Changed("pod-ip") {
				return nil, usageError{errors.New("Pod IP 不能为空")}
			}
			status, _ := cmd.Flags().GetString("status")
			filter, ok := serviceHostStatusFilters.find(strings.TrimSpace(status))
			if !ok {
				return nil, usageError{fmt.Errorf("--status 不支持 %q，请运行 ml service host list --help 查看可选值", status)}
			}
			cluster, _ := cmd.Flags().GetString("cluster-name")
			if err := checkServiceView(cmd, api, args[0]); err != nil {
				return nil, err
			}
			body["status"], body["clusterName"] = filter.APICode, strings.TrimSpace(cluster)
			body["serviceId"], body["businessId"], body["hostIp"] = args[0], api.BusinessID(), ip
			return body, nil
		}, items: "data", total: "count", totalJSON: "total", empty: "暂无服务主机记录", value: serviceValue,
		firstPageEmptyHint: func(body map[string]any, result platform.Record) string {
			if body["status"] != "" || body["hostIp"] != "" || body["clusterName"] != "" || fieldText(result["count"]) != "0" {
				return ""
			}
			return serviceViewEmptyHint("主机")
		},
		enums: map[string]EnumSpec{"health_status": serviceHostStatuses},
		columns: []recordColumn{{"集群", "clusterName"}, {"pod名称", "nodeName"}, {"podIP", "nodeHost"},
			{"主机IP", "hostIp"}, {"规格", "spec"}, {"状态", "health_status"}, {"最大并发数", "execute_limit"}, {"超时时间(ms)", "service_timeout"},
			{"CPU", "cpuUsage"}, {"GPU", "gpuUsage"}, {"内存", "memUsage"}, {"NPU", "npuUsage"}, {"创建时间", "create_time"}, {"更新时间", "update_time"}},
	}
	hostListCommand := hostList.build(options, load)
	statusValues := make([]string, 0, len(serviceHostStatuses))
	for _, status := range serviceHostStatuses {
		statusValues = append(statusValues, status.Code+" "+status.Label)
	}
	hostListCommand.Flags().String("status", "", "")
	hostListCommand.Flags().String("cluster-name", "", "集群名称")
	setOptionHelp(hostListCommand, "status", "主机状态（支持状态码或中文，传“全部”不过滤）", statusValues...)
	host.AddCommand(hostListCommand, newServiceMock(options, load, true), newServiceLogs(options, load), newServiceHostPodEvent(options, load), newServiceHostLogStdout(options, load))
	deploy.AddCommand(newServiceDeploymentList(options, load), newServiceBlock(options, load, false), newServiceBlock(options, load, true), newDeploymentConfig(options, load, deploymentEnv), newDeploymentConfig(options, load, deploymentHosts))
	if checkNuwaViews {
		for _, view := range append(deploy.Commands(), host.Commands()...) {
			if view.Long == "" {
				view.Long = view.Short + "。"
			}
			view.Long += "\n\n" + nuwaViewMessage + "。查询视图需要服务列表权限。"
		}
	}
	group.AddCommand(list, host, deploy, newServiceMock(options, load, false), newServiceMetrics(options, load))
	return group
}

func serviceValue(record platform.Record, key string) string {
	switch key {
	case "image":
		return combinedFields(record, " ", "imageName", "imageVersion")
	case "resourceSpec":
		spec := ""
		for _, part := range []struct{ key, unit string }{{"cpuLimit", "C"}, {"memoryLimit", "G"}, {"gpuLimit", "GPU"}, {"npuLimit", "NPU"}} {
			value := fieldText(record[part.key])
			if number, err := strconv.ParseFloat(value, 64); err == nil && number == 0 {
				continue
			}
			if value != "-" {
				spec += value + part.unit
			}
		}
		return labelOrID(spec, "-")
	case "create_time", "update_time", "createTime", "updateTime":
		return dateText(record[key])
	}
	value := fieldText(record[key])
	if value == "-" {
		return value
	}
	switch key {
	case "cpuUsage", "gpuUsage", "memUsage", "npuUsage":
		if num, err := strconv.ParseFloat(value, 64); err == nil && !math.IsInf(num, 0) {
			if num == -1 {
				return "-"
			}
			if num >= 0 {
				return fmt.Sprintf("%.2f%%", num*100)
			}
		}
	case "infraType":
		return serviceInfraTypes.Label(value)
	case "status":
		return serviceStatuses.Label(value)
	case "health_status":
		return serviceHostStatuses.Label(value)
	}
	return value
}

func combinedFields(record platform.Record, separator string, keys ...string) string {
	var values []string
	for _, key := range keys {
		if value := fieldText(record[key]); value != "-" {
			values = append(values, value)
		}
	}
	return labelOrID(strings.Join(values, separator), "-")
}
