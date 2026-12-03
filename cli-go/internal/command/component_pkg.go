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
	group := &cobra.Command{Use: componentPackageGroup, Short: "组件包管理"}
	cloud := &cobra.Command{Use: "clodeye-pkg", Short: "云眼软件包"}
	cloud.AddCommand(newCloudEyePackageList(options, load))
	columns := []recordColumn{
		{"组件包名称", "name"}, {"组件包版本", "version"}, {"组件包文件名称", "comptPkgFileName"},
		{"业务编码", "businessId"}, {"类型", "runType"}, {"创建时间", "createTime"}, {"更新时间", "updateTime"},
		{"状态", "status"}, {"大小", "pkgSizeStr"}, {"归属者", "owner"}, {"团队", "teamId"},
	}
	types := componentTypes.allFilters()
	list := catalogQuery{
		route: componentPackagePrefix + "queryList", command: "list", summary: "分页查询组件包",
		paged: true, maxPage: 200, allowAllBusiness: true, preserve: true,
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
			return withBusiness(body, cmd, args, api)
		},
	}.build(options, load)
	list.Flags().Lookup("type").Usage = "组件包类型：" + strings.Join(types.inputs(), " | ")
	list.Flags().Lookup("version").Usage = "按组件包版本筛选"
	list.Long = "分页查询组件包。默认查询当前租户的 Java 组件包。只有超级管理员或超级管理员只读账号可使用 -A 查询全部租户。--agent 与 -o 互斥。"
	list.Example = "ml component-pkg list\nml component-pkg list -A --type mix --page-size 50 --agent"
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
