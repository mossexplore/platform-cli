package command

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var (
	componentNamePattern    = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_.-]*$")
	componentVersionPattern = regexp.MustCompile("^[A-Za-z0-9.-]+$")
	componentSHA256Pattern  = regexp.MustCompile("^[A-Fa-f0-9]{64}$")
)

func newComponentPackageImport(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: "import", Short: "导入组件包", Args: positional(0)}
	query := cloudEyeQuery{}
	bindCloudEyeQuery(cmd, &query, "service-id", "file-version")
	flags := cmd.Flags()
	flags.Lookup("service-id").Usage += "（查询命令使用 --wise-eye-service-id）"
	name := flags.String("name", "", "新组件包名称，字母开头，后续可包含字母、数字、下划线、连字符和点")
	version := flags.String("version", "", "新组件包版本，可包含字母、数字、点和连字符")
	types := componentTypes.allFilters()
	runType := flags.String("type", "", "组件包类型："+strings.Join(types.inputs(), " | "))
	sha := flags.String("sha256", "", "所选云眼软件包的 SHA256")
	enabled := flags.Bool("enabled", false, "仅 Java 可用，默认不启用")
	description := flags.String("description", "", "组件包描述")
	dry := flags.Bool("dry-run", false, "查重并核对软件包，只预览导入")
	yes := flags.Bool("yes", false, "跳过提交确认，非交互提交时必填")
	for _, key := range []string{"name", "version", "type", "service-id", "module-name", "domain", "file-version", "sha256"} {
		_ = cmd.MarkFlagRequired(key)
	}
	cmd.Long = "从云眼软件包列表获取软件包版本和 SHA256。提交前按新组件包名称和版本查重。--agent 与 -o 互斥。"
	cmd.Example = "ml component-pkg import --name NAME --version COMPONENT_VERSION --type java --service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN --file-version FILE_VERSION --sha256 SHA256 --dry-run --agent"
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
		kind, err := componentFilter(types, "type", *runType)
		if err != nil {
			return err
		}
		source, err := componentFilter(cloudEyeSources, "source", query.source)
		if err != nil {
			return err
		}
		switch {
		case !componentNamePattern.MatchString(*name):
			return usageError{errors.New("--name 必须以字母开头，后续仅允许字母、数字、下划线、连字符和点")}
		case !componentVersionPattern.MatchString(*version):
			return usageError{errors.New("--version 仅允许字母、数字、点和连字符")}
		case !componentSHA256Pattern.MatchString(*sha):
			return usageError{errors.New("--sha256 必须为 64 位十六进制")}
		case strings.TrimSpace(query.service) == "" || strings.TrimSpace(query.module) == "" || strings.TrimSpace(query.domain) == "" || strings.TrimSpace(query.version) == "":
			return usageError{errors.New("--service-id、--module-name、--domain 和 --file-version 不能为空白")}
		case kind != "java" && flags.Changed("enabled"):
			return usageError{errors.New("--enabled 仅适用于 Java 组件包")}
		case !*dry && !*yes && (agentMode(cmd) || !componentInteractive(cmd)):
			return usageError{errors.New("非交互提交必须指定 --yes，可先使用 --dry-run 预览")}
		}
		ctx := cmd.Context()
		if err := checkComponentPackageRepeat(ctx, api, *name, *version); err != nil {
			return err
		}
		if _, err := resolveCloudEyeQuery(cmd, api, &query, false, "service-id"); err != nil {
			return err
		}
		pkg, err := findCloudEyePackage(ctx, api, query, *sha)
		if err != nil {
			return err
		}

		inUse := 0
		if kind == "python" {
			inUse = 2
		} else if kind == "java" && *enabled {
			inUse = 1
		}
		var descriptionValue any
		if flags.Changed("description") {
			descriptionValue = *description
		}
		body := map[string]any{
			"version": "1.0.0", "meta": map[string]string{"uuid": localstate.NewID()},
			"data": map[string]any{
				"name": *name, "version": *version, "businessId": api.BusinessID(), "inUse": inUse,
				"description": descriptionValue, "url": nil, "runType": kind,
				"wiseEyeModuleName": pkg.Text("moduleName"), "wiseEyeVersionNum": pkg.Text("versionNum"),
				"wiseEyeScopeName": pkg.Text("orgName"), "wiseEyeServiceId": query.service,
				"sha256": pkg.Text("sha256"), "teamId": "", "wiseEyeEnvType": source,
			},
		}
		if *dry && format == "json" {
			return agentResult(cmd, map[string]any{"dryRun": true, "request": body})
		}
		if *dry || !*yes {
			out := cmd.ErrOrStderr()
			fmt.Fprintf(out, "环境：%s\n业务编码：%s\n组件包：%s\n组件包版本：%s\n类型：%s\n描述：%s\n云眼软件包：%s\n云眼软件包版本：%s\n来源：%s\nSHA256：%s\n",
				api.Environment(), api.BusinessID(), *name, *version, kind, labelOrID(*description, "-"), pkg.Text("fileName"), pkg.Text("versionNum"), query.source, pkg.Text("sha256"))
			if kind == "java" {
				state := "否（默认）"
				if flags.Changed("enabled") {
					state = "否"
				}
				if *enabled {
					state = "是"
				}
				fmt.Fprintln(out, "是否启用："+state)
			}
		}
		if *dry {
			return nil
		}
		approved, err := approve(cmd, "确认导入组件包？")
		if err != nil || !approved {
			if err == nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "已取消导入")
				if format == "json" {
					return agentResult(cmd, map[string]string{"status": "cancelled"})
				}
			}
			return err
		}
		raw, err := api.Mutation(ctx, http.MethodPost, componentPackagePrefix+"uploadFromCloudEye", nil, body)
		if err != nil {
			return err
		}
		var envelope platform.Record
		var code *int
		if json.Unmarshal(raw, &envelope) != nil || json.Unmarshal(envelope.Object("result")["code"], &code) != nil || code == nil {
			return errors.New("导入结果未确认，请先查询组件包列表")
		}
		result, err := platform.Result(raw, "导入组件包", false)
		if err != nil {
			return err
		}
		var id string
		if json.Unmarshal(result["comptPkgId"], &id) != nil || strings.TrimSpace(id) == "" {
			return errors.New("导入结果未确认，响应缺少组件包 ID，请先查询组件包列表")
		}
		if agentMode(cmd) {
			return agentResult(cmd, map[string]string{"comptPkgId": id, "name": *name, "version": *version, "runType": kind})
		}
		if format == "json" {
			return output.JSON(cmd.OutOrStdout(), raw)
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "组件包导入成功\n组件包 ID：%s\n组件包名称：%s\n组件包版本：%s\n", id, *name, *version)
		return err
	})
	return cmd
}

func checkComponentPackageRepeat(ctx context.Context, api *platform.API, name, version string) error {
	_, result, err := cloudEyeResult(ctx, api, http.MethodPost, componentPackagePrefix+"queryCheckRepeat", nil,
		map[string]string{"name": name, "version": version}, "检查组件包是否重复")
	if err != nil {
		return err
	}
	var allowed string
	if json.Unmarshal(result.Object("data")["isRepeat"], &allowed) != nil {
		return errors.New("组件包查重失败，响应缺少有效的 isRepeat")
	}
	switch allowed {
	case "true":
		return nil
	case "false":
		return errors.New("存在同名同版本组件包！")
	default:
		return errors.New("组件包查重失败，响应缺少有效的 isRepeat")
	}
}

func findCloudEyePackage(ctx context.Context, api *platform.API, query cloudEyeQuery, sha string) (platform.Record, error) {
	const pageSize = 200
	var matched platform.Record
	seenPages := map[[sha256.Size]byte]bool{}
	for page := 1; ; page++ {
		_, items, err := query.cloudEyePackages(ctx, api, page, pageSize)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.Text("versionNum") != query.version || !strings.EqualFold(item.Text("sha256"), sha) {
				continue
			}
			if matched != nil {
				return nil, errors.New("匹配到多条云眼软件包记录，请核对查询条件")
			}
			matched = item
		}
		if len(items) < pageSize {
			break
		}
		pageItems, err := json.Marshal(items)
		if err != nil {
			return nil, err
		}
		signature := sha256.Sum256(pageItems)
		if seenPages[signature] {
			return nil, errors.New("云眼软件包分页返回了重复页面，无法确认唯一记录")
		}
		seenPages[signature] = true
	}
	if matched == nil {
		return nil, errors.New("未找到匹配的云眼软件包，请核对查询条件")
	}
	if strings.TrimSpace(matched.Text("moduleName")) == "" || strings.TrimSpace(matched.Text("orgName")) == "" {
		return nil, errors.New("所选云眼软件包缺少模块名称或所属领域")
	}
	return matched, nil
}
