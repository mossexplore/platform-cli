package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

// Missing ordinary hosts are red. LM services and their Pods use gray.
var lmStatuses = func() EnumSpec {
	statuses := slices.Clone(serviceHostStatuses)
	for i, status := range statuses {
		if status.Code == "4" {
			statuses[i].Color = "gray"
		}
	}
	return statuses
}()

var lmServiceEnums = map[string]EnumSpec{
	"status": lmStatuses,
	"lmsType": {
		{"separate", "PD 分离部署", ""}, {"fusion", "融合部署", ""}, {"individual", "多角色部署", ""},
		{"custom", "自定义部署", ""}, {"predict", "推荐大模型部署", ""}, {"predict_separate", "推荐大模型分离部署", ""},
	},
	"infraType":     {{"nuwa", "云原生", ""}, {"container", "云化", ""}},
	"inferenceType": {{"online", "在线推理", ""}, {"offline", "离线推理", ""}},
}

func lmServiceFilters(field string, codes ...string) filterOptions {
	opts := lmServiceEnums[field].filters(codes...)
	for i, o := range opts {
		opts[i].Aliases = []string{o.Label}
		if o.APICode == "separate" {
			opts[i].Aliases = append(opts[i].Aliases, "PD分离部署")
		}
	}
	return opts
}

var lmServiceParams = []struct {
	flag, field, title string
	options            filterOptions
}{
	{"name", "lmsName", "服务名称", nil},
	{"model-name", "modelName", "模型名称", nil},
	{"service-type", "lmsType", "服务类型", lmServiceFilters("lmsType", "separate", "fusion", "individual", "custom", "predict", "predict_separate")},
	{"service-version", "lmsVersion", "服务版本", nil},
	{"infra-type", "infraType", "部署方式", lmServiceFilters("infraType", "nuwa", "container")},
	{"inference-type", "inferenceType", "推理类型", lmServiceFilters("inferenceType", "online", "offline")},
	{"owner", "owner", "归属者", nil},
}

func newLMService(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "lm-service", Short: "查询大模型服务"}
	list := catalogQuery{
		route: "/ai/backend/mep/services/lmsmgr/queryLMSList", command: "list", summary: "分页查询当前业务下的大模型服务列表",
		paged: true, checkPageTotal: true, maxPage: 200, allowAllBusiness: true,
		fixed: defaultFields("teamId queryParam scaleFlag", "", ""),
		body:  lmServiceBody, items: "lms", total: "count", totalJSON: "total", empty: "暂无大模型服务记录",
		value: lmServiceValue, enums: lmServiceEnums,
		columns: []recordColumn{
			{"服务 ID", "lmsId"}, {"服务名称", "lmsName"}, {"服务版本", "lmsVersion"}, {"状态", "status"},
			{"角色实例数", "roleInstanceNumInfo"}, {"角色 Pod 数", "rolePodNumInfo"}, {"业务编码", "businessId"}, {"团队", "teamId"},
			{"服务类型", "lmsType"}, {"部署类型", "infraType"}, {"总实例数", "totalInstanceNum"}, {"总 Pod 数", "totalPodNum"},
			{"创建时间", "createTime"}, {"创建人", "creator"}, {"归属者", "owner"}, {"推理类型", "inferenceType"},
			{"修改时间", "updateTime"}, {"修改人", "updater"},
		},
	}.build(options, load)
	for _, p := range lmServiceParams {
		list.Flags().String(p.flag, "", p.title)
		if len(p.options) > 0 {
			setOptionHelp(list, p.flag, p.title+"（支持中文名称）", p.options.labeledInputs()...)
		}
	}
	list.Example = "# 按服务名称查询大模型服务\nml lm-service list --name SERVICE_NAME\n\n" +
		"# 查询指定模型的云原生在线推理服务\nml lm-service list --model-name MODEL_NAME --infra-type nuwa --inference-type online\n\n" +
		"# 跨租户查询指定归属者的自定义部署服务\nml lm-service list -A --owner OWNER --service-type custom --agent"
	group.AddCommand(list, newLMDetail(options, load), newLMGroup(options, load), newLMServiceMetrics(options, load), newLMPod(options, load), newLMDeployment(options, load))
	return group
}

func lmServiceBody(body map[string]any, cmd *cobra.Command, args []string, api *platform.API) (any, error) {
	for _, p := range lmServiceParams {
		v, _ := cmd.Flags().GetString(p.flag)
		v = strings.TrimSpace(v)
		if cmd.Flags().Changed(p.flag) {
			if v == "" {
				return nil, usageError{fmt.Errorf("--%s 不能为空白", p.flag)}
			}
			if len(p.options) > 0 {
				opt, ok := p.options.find(v)
				if !ok {
					return nil, usageError{fmt.Errorf("--%s 不支持 %q，请运行 ml lm-service list --help 查看可选值", p.flag, v)}
				}
				v = opt.APICode
			}
		}
		body[p.field] = v
	}
	return withBusiness(body, cmd, args, api)
}

func lmServiceValue(row platform.Record, key string) string {
	if spec, ok := lmServiceEnums[key]; ok {
		return spec.Label(fieldText(row[key]))
	}
	switch key {
	case "roleInstanceNumInfo", "rolePodNumInfo":
		return lmRoleCounts(row[key])
	case "createTime", "updateTime":
		return catalogValue(row, key)
	}
	return fieldText(row[key])
}

// Read members in wire order. A Go map would lose the role ordering.
func lmRoleCounts(raw json.RawMessage) string {
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return "-"
	}
	var values []string
	for d.More() {
		if _, err := d.Token(); err != nil {
			return "-"
		}
		var count json.RawMessage
		if err := d.Decode(&count); err != nil {
			return "-"
		}
		values = append(values, fieldText(count))
	}
	return labelOrID(strings.Join(values, "/"), "-")
}
