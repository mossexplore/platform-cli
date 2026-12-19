package command

import (
	"bufio"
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

var errComponentPackageDuplicate = errors.New("存在同名同版本组件包！")

type componentImport struct {
	name, version, kind, sha, description string
	query                                 cloudEyeQuery
	enabled, dryRun, yes                  bool
}

func newComponentPackageImport(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: "import", Short: "从云眼软件包导入组件包", Args: positional(0)}
	settings := componentImport{}
	bindCloudEyeQuery(cmd, &settings.query, "service-id", "file-version")
	flags := cmd.Flags()
	flags.Lookup("service-id").Usage = "云眼服务 ID（查询命令对应 --wise-eye-service-id），非交互或 JSON 模式时必填"
	flags.Lookup("module-name").Usage = "云眼模块名称，非交互或 JSON 模式时必填"
	flags.Lookup("domain").Usage = "云眼领域名称，非交互或 JSON 模式时必填"
	flags.Lookup("file-version").Usage = "云眼软件包版本，非交互或 JSON 模式时必填"
	flags.StringVar(&settings.name, "name", "", "新组件包名称（字母开头，允许字母、数字、下划线、连字符和点），非交互或 JSON 模式时必填")
	flags.StringVar(&settings.version, "version", "", "新组件包版本（允许字母、数字、点和连字符），非交互或 JSON 模式时必填")
	flags.StringVar(&settings.kind, "type", "", "")
	flags.StringVar(&settings.sha, "sha256", "", "所选云眼软件包的 SHA256 校验值（64 位十六进制），非交互或 JSON 模式时必填")
	flags.BoolVar(&settings.enabled, "enabled", false, "导入后立即启用组件包（仅 java 类型支持，默认不启用）")
	flags.StringVar(&settings.description, "description", "", "组件包描述，省略时留空")
	setOptionHelp(cmd, "type", "组件包类型，非交互或 JSON 模式时必填", componentTypes.allFilters().inputs()...)
	flags.BoolVar(&settings.dryRun, "dry-run", false, "仅查重并核对云眼软件包信息，预览结果而不实际提交")
	flags.BoolVar(&settings.yes, "yes", false, "跳过普通确认，不能跳过环境要求的人工确认")
	cmd.Long = "从云眼软件包列表选择并导入新组件包，提交前自动查重并核对包信息。\n\n交互终端不带参数运行将进入向导流程；非交互终端或 JSON / --agent 模式下须通过选项提供完整信息，可用 --dry-run 预览，--yes 仅跳过普通提示。"
	cmd.Example = "# 在交互终端中引导选择软件包并导入\nml component-pkg import\n\n" +
		"# 先预览导入参数，不实际提交\nml component-pkg import --name NAME --version COMPONENT_VERSION --type java --service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN --file-version FILE_VERSION --sha256 SHA256 --dry-run"
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
		terminal := componentInteractive(cmd)
		var input *bufio.Reader
		complete := settings.name != "" && settings.version != "" && settings.kind != "" && settings.hasCloudEyeSelection()
		if format != "json" && terminal && !complete {
			input = bufio.NewReader(cmd.InOrStdin())
		}
		return settings.run(cmd, api, format, input, terminal)
	})
	return cmd
}

func (settings componentImport) run(cmd *cobra.Command, api *platform.API, format string, input *bufio.Reader, terminal bool) error {
	if !api.Controlled() && !settings.dryRun && !settings.yes && (agentMode(cmd) || !terminal) {
		return usageError{errors.New("非交互提交必须指定 --yes，可先使用 --dry-run 预览")}
	}
	pkg, err := settings.prepare(cmd, api, input)
	if errors.Is(err, errComponentSelectionCancelled) {
		api.NoTarget()
		fmt.Fprintln(cmd.ErrOrStderr(), "已取消导入")
		return nil
	}
	if err != nil {
		return err
	}
	if input != nil {
		cmd.SetIn(input)
	}

	flags := cmd.Flags()
	ctx := cmd.Context()
	query := settings.query
	kind := settings.kind
	source, err := componentFilter(cloudEyeSources, "source", query.source)
	if err != nil {
		return err
	}

	inUse := 0
	if kind == "python" {
		inUse = 2
	} else if kind == "java" && settings.enabled {
		inUse = 1
	}
	var descriptionValue any
	if flags.Changed("description") || settings.description != "" {
		descriptionValue = settings.description
	}
	body := map[string]any{
		"version": "1.0.0", "meta": map[string]string{"uuid": localstate.NewID()},
		"data": map[string]any{
			"name": settings.name, "version": settings.version, "businessId": api.BusinessID(), "inUse": inUse,
			"description": descriptionValue, "url": nil, "runType": kind,
			"wiseEyeModuleName": pkg.Text("moduleName"), "wiseEyeVersionNum": pkg.Text("versionNum"),
			"wiseEyeScopeName": pkg.Text("orgName"), "wiseEyeServiceId": query.service,
			"sha256": pkg.Text("sha256"), "teamId": "", "wiseEyeEnvType": source,
		},
	}
	if settings.dryRun {
		api.Preview()
	}
	if settings.dryRun && format == "json" {
		return agentResult(cmd, map[string]any{"dryRun": true, "request": body})
	}
	if settings.dryRun || !settings.yes {
		out := cmd.ErrOrStderr()
		sourceOption, _ := cloudEyeSources.find(query.source)
		fmt.Fprintf(out, "环境：%s\n业务编码：%s\n组件包：%s\n组件包版本：%s\n类型：%s\n描述：%s\n云眼软件包：%s\n云眼软件包版本：%s\n来源：%s\nSHA256：%s\n",
			api.Environment(), api.BusinessID(), settings.name, settings.version, kind, labelOrID(settings.description, "-"), pkg.Text("fileName"), pkg.Text("versionNum"), sourceOption.Label, pkg.Text("sha256"))
		if kind == "java" {
			state := "否（默认）"
			if flags.Changed("enabled") {
				state = "否"
			}
			if settings.enabled {
				state = "是"
			}
			fmt.Fprintln(out, "是否启用："+state)
		}
	}
	if settings.dryRun {
		return nil
	}
	approved, err := approvePlan(cmd, api, "确认导入组件包？", platform.Plan{Title: "导入组件包", Target: settings.name + " " + settings.version, Impact: fmt.Sprintf("来源 %s，%s %s，SHA256 %s，遇到同名同版本停止", source, pkg.Text("fileName"), pkg.Text("versionNum"), pkg.Text("sha256"))})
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
		return agentResult(cmd, map[string]string{"comptPkgId": id, "name": settings.name, "version": settings.version, "runType": kind})
	}
	if format == "json" {
		return output.JSON(cmd.OutOrStdout(), raw)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "组件包导入成功\n组件包 ID：%s\n组件包名称：%s\n组件包版本：%s\n", id, settings.name, settings.version)
	return err
}

func (settings componentImport) hasCloudEyeSelection() bool {
	query := settings.query
	return query.service != "" && query.module != "" && query.domain != "" && query.version != "" && settings.sha != ""
}

func checkComponentPackageRepeat(ctx context.Context, api *platform.API, name, version string) error {
	_, result, err := cloudEyeResult(ctx, api, http.MethodPost, componentPackagePrefix+"queryCheckRepeat", nil,
		map[string]string{"name": name, "version": version}, "检查组件包是否重复")
	if err != nil {
		return err
	}
	var isRepeat string
	if json.Unmarshal(result.Object("data")["isRepeat"], &isRepeat) != nil {
		return errors.New("组件包查重失败，响应缺少有效的 isRepeat")
	}
	switch isRepeat {
	case "true":
		return errComponentPackageDuplicate
	case "false":
		return nil
	default:
		return errors.New("组件包查重失败，响应缺少有效的 isRepeat")
	}
}

func findCloudEyePackage(ctx context.Context, api *platform.API, query cloudEyeQuery, sha string) (platform.Record, error) {
	const pageSize = 200
	var matched platform.Record
	seenPages := map[[sha256.Size]byte]bool{}
	for page := 1; ; page++ {
		_, items, _, err := query.cloudEyePackages(ctx, api, page, pageSize)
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
