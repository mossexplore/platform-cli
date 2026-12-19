package command

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

const componentPackagePrefix = "/ai/backend/mep/componentPkg/"
const componentPackageGroup = "component-pkg"

var componentTypes = EnumSpec{
	{Code: "java", Label: "java"}, {Code: "python", Label: "python"}, {Code: "mix", Label: "mix"},
}

var componentStatuses = EnumSpec{
	{Code: "0", Label: "废弃", Color: "red"},
	{Code: "1", Label: "启用", Color: "green"},
	{Code: "2", Label: "未启用", Color: "yellow"},
	{Code: "3", Label: "已导入", Color: "green"},
}

func newComponentPackage(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: componentPackageGroup, Short: "查询与导入组件包"}
	cloud := &cobra.Command{Use: "clodeye-pkg", Short: "查询可导入的云眼软件包"}
	cloud.AddCommand(newCloudEyePackageList(options, load))
	columns := []recordColumn{
		{"组件包名称", "name"}, {"组件包版本", "version"}, {"组件包文件名称", "comptPkgFileName"},
		{"业务编码", "businessId"}, {"类型", "runType"}, {"创建时间", "createTime"}, {"更新时间", "updateTime"},
		{"状态", "status"}, {"大小", "pkgSizeStr"}, {"归属者", "owner"}, {"团队", "teamId"},
	}
	types := componentTypes.allFilters()
	list := catalogQuery{
		route: componentPackagePrefix + "queryList", command: "list", summary: "分页查询组件包",
		paged: true, checkPageTotal: true, maxPage: 200, allowAllBusiness: true, preserve: true,
		nameHelp: "组件包名称",
		nullable: []string{"name", "version"}, strings: []string{"type"},
		defaults: map[string]string{"type": "java"}, assign: map[string]string{"name": "name", "version": "version", "type": "runType"},
		fixed: defaultFields("teamId riskItem", "status comPkgName shared", ""),
		items: "componentPkgs", total: "count", empty: "暂无组件包记录", columns: columns,
		fields: []recordColumn{{"组件包 ID", "comptPkgId"}},
		enums:  map[string]EnumSpec{"status": componentStatuses, "runType": componentTypes},
		value: func(record platform.Record, key string) string {
			switch key {
			case "status":
				return componentStatuses.Label(fieldText(record[key]))
			case "runType":
				return componentTypes.Label(fieldText(record[key]))
			}
			return catalogValue(record, key)
		},
		body: func(body map[string]any, cmd *cobra.Command, args []string, api *platform.API) (any, error) {
			for _, key := range []string{"name", "version"} {
				if value, ok := body[key].(string); ok && strings.TrimSpace(value) == "" {
					return nil, usageError{fmt.Errorf("--%s 不能为空白", key)}
				}
			}
			code, err := componentFilter(types, "type", body["runType"].(string))
			if err != nil {
				return nil, err
			}
			body["runType"] = code
			setListBusiness(body, cmd, api.BusinessID())
			if err := confirmComponentList(cmd.Context(), api, body, allBusinessRequested(cmd), options.confirmComponents); err != nil {
				return nil, err
			}
			return body, nil
		},
	}.build(options, load)
	list.Long = "分页查询当前租户的组件包（默认类型为 java）。\n\n在 DSH 中，所有环境每次查询均需在 Windows 的 WiseRec 插件中确认，60 秒内未确认则取消。普通终端和外部脚本无需确认。"
	list.Example = "# 查询当前业务下的组件包列表\nml component-pkg list\n\n" +
		"# 跨租户查询 mix 类型组件包\nml component-pkg list -A --type mix --page-size 50"
	setOptionHelp(list, "version", "组件包版本")
	setOptionHelp(list, "type", "组件包类型", types.inputs()...)
	group.AddCommand(cloud, list, newComponentPackageImport(options, load))
	return group
}

func isComponentPackageCommand(cmd *cobra.Command) bool {
	for ; cmd != nil; cmd = cmd.Parent() {
		if cmd.Name() == componentPackageGroup {
			return true
		}
	}
	return false
}

func componentFilter(spec filterOptions, flag, value string) (string, error) {
	option, ok := spec.find(value)
	if !ok {
		values := spec.inputs()
		for i, value := range values {
			if value == "" {
				values[i] = `""`
			}
		}
		return "", usageError{fmt.Errorf("--%s 仅支持 %s", flag, strings.Join(values, "、"))}
	}
	return option.APICode, nil
}

func componentInteractive(cmd *cobra.Command) bool {
	in, ok := cmd.InOrStdin().(*os.File)
	return ok && term.IsTerminal(int(in.Fd()))
}

var errComponentSelectionCancelled = errors.New("已取消云眼软件包查询")
