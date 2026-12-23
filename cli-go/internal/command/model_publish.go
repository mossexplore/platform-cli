package command

import (
	"errors"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const publishPrefix = "/ai/backend/mtp/offlinemodel/"
const publishVersionRoute = publishPrefix + "version/queryList"

var publishEnums = map[string]EnumSpec{
	"exportType": {{"stream", "流式", ""}, {enumOther, "批式", ""}},
	"uploadStatus": {
		{"0", "完成", "green"}, {"1", "上传中", "blue"}, {"2", "上传失败", "red"},
		{"3", "待处理", "orange"}, {"4", "取消", "gray"}, {enumOther, "未知", "gray"},
	},
	"status": {
		{"0", "未发布", "yellow"}, {"1", "已发布", "green"}, {"2", "训练失败", "red"}, {enumOther, "未知", "gray"},
	},
	"dependVersion": {{"null", "全量", ""}, {"非 null", "增量", ""}},
}

func newModelPublish(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "model-publish", Short: "管理模型发布"}
	fixed := defaultFields("teamId scene subScene owner bucketName updateStatus lessUpdateTime", "tags", "tagsList noticeTime updateNoticeTime")
	fixed["private"], fixed["sharing"], fixed["thresholdFlag"] = false, false, "ALL"
	list := catalogQuery{
		route: publishPrefix + "queryList", command: "list", summary: "分页查询模型发布列表",
		paged: true, maxPage: 200, allowAllBusiness: true, appendBusinessColumn: true,
		fixed: fixed, body: publishListBody, items: "models", total: "count", preserve: true, empty: "暂无模型发布记录",
		columns: []recordColumn{{"输出ID", "modelId"}, {"输出名称", "modelName"}, {"业务场景", "scene"}, {"创建者", "owner"}, {"修改者", "updater"}, {"更新时间", "updateTime"}, {"大小", "fileSize"}, {"描述", "description"}},
		fields:  []recordColumn{{"业务编码", "businessId"}},
	}.build(options, load)
	list.Flags().StringArray("name", nil, "输出名称")
	addExactFlag(list, "输出")
	setOptionHelp(list, "name", "输出名称（默认模糊匹配，加 --exact 精确查询），可重复指定，多个名称自动精确查询")
	list.Flags().String("updater", "", "修改者")
	list.Example = `# 按完整输出名称精确查询
ml model-publish list --name OUTPUT_NAME --exact

# 精确查询多个输出
ml model-publish list --name OUTPUT_NAME_1 --name OUTPUT_NAME_2

# 跨租户查询指定修改者的输出
ml model-publish list --updater USER -A`
	version := &cobra.Command{Use: "version", Short: "管理输出版本"}
	versions := catalogQuery{
		route: publishVersionRoute, command: "list OUTPUT_ID", args: 1, summary: "分页查询指定输出的版本列表",
		paged: true, maxPage: 200, items: "models", total: "count", preserve: true, empty: "暂无输出版本",
		body: func(body map[string]any, cmd *cobra.Command, args []string, api *platform.API) (any, error) {
			body["modelId"], body["allStatus"] = args[0], true
			return withBusiness(body, cmd, args, api)
		},
		columns: []recordColumn{{"输出名称", "modelName"}, {"模型版本", "modelVersion"}, {"创建时间", "createTime"}, {"导出方式", "exportType"}, {"上传状态", "uploadStatus"}, {"状态", "status"}, {"训练模式", "dependVersion"}, {"大小", "fileSize"}, {"来源", "source"}, {"存储桶", "bucketName"}},
		fields:  []recordColumn{{"输出版本 ID", "versionId"}, {"输出 ID", "modelId"}, {"业务编码", "businessId"}},
		enums:   publishEnums, value: publishVersionValue,
	}.build(options, load)
	versions.Example = `# 查询指定输出的全部状态版本
ml model-publish version list OUTPUT_ID

# 查询前 50 个版本并输出 JSON
ml model-publish version list OUTPUT_ID --page-size 50 -o json`
	version.AddCommand(versions)
	group.AddCommand(list, version)
	return group
}

func publishListBody(body map[string]any, cmd *cobra.Command, args []string, api *platform.API) (any, error) {
	names, _ := cmd.Flags().GetStringArray("name")
	exact, _ := cmd.Flags().GetBool("exact")
	for i, name := range names {
		if strings.TrimSpace(name) == "" || strings.ContainsAny(name, ",\r\n") {
			return nil, usageError{errors.New("输出名称不能为空或包含英文逗号、换行符")}
		}
		names[i] = strings.TrimSpace(name)
	}
	if exact && len(names) == 0 {
		return nil, usageError{errors.New("--exact 须与 --name 一起使用")}
	}
	if exact && len(names) == 1 {
		names = append(names, names[0])
	}
	body["inputName"], body["modelName"] = strings.Join(names, "\n"), strings.Join(names, ",")
	body["updater"], _ = cmd.Flags().GetString("updater")
	return withBusiness(body, cmd, args, api)
}

func publishVersionValue(record platform.Record, key string) string {
	spec, ok := publishEnums[key]
	if !ok {
		return catalogValue(record, key)
	}
	raw := record[key]
	code := fieldText(raw)
	if key == "dependVersion" {
		if len(raw) == 0 {
			return "-"
		}
		code = "非 null"
		if string(raw) == "null" {
			code = "null"
		}
	}
	return spec.Label(code)
}
