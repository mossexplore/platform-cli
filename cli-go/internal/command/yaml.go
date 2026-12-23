package command

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const yamlAccess = "仅限 WiseMLOps 超级管理员和超级管理员（只读）。默认查询全部租户，可用 --business-id 指定租户。"
const yamlRoute = "/ai/backend/mep/deployyaml/queryDeployYamlList"

var yamlStatus = EnumSpec{{"1", "可选", "blue"}, {"2", "优选", "green"}, {"0", "禁选", "red"}}
var yamlRiskFilter = clusterFilters(EnumSpec{{Code: "1", Label: "是"}, {Code: "0", Label: "否"}})
var yamlRuntime = filterOptions{{Input: "java", APICode: "java"}, {Input: "python", APICode: "python"}}

func yamlProfile(options Options) localstate.Profile {
	if options.Paths != nil {
		if paths, err := options.Paths(); err == nil {
			cfg, _ := localstate.LoadConfig(paths)
			return cfg.Profile()
		}
	}
	return localstate.Profile{}
}

func newYAML(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "yaml", Short: "管理部署 YAML 模板", Long: "管理部署 YAML 模板。\n\n" + yamlAccess}
	list := &cobra.Command{Use: "list", Short: "分页查询 YAML 模板列表", Args: positional(0),
		Example: "# 查询全部租户的模板\nml yaml list -A\n\n# 查询指定租户的 Python 优选模板\nml yaml list --business-id BUSINESS_ID --run-type python --status 优选\n\n# 查询指定区域有风险项的模板\nml yaml list --region REGION --risk-item 是"}
	detail := &cobra.Command{Use: "detail YAML_NAME", Short: "查看 YAML 模板内容", Args: positional(1),
		Example: "# 查看模板正文\nml yaml detail YAML_NAME --version VERSION\n\n# 保存指定租户的模板到本地\nml yaml detail YAML_NAME --version VERSION --business-id BUSINESS_ID --file FILE_PATH"}
	risk := &cobra.Command{Use: "risk YAML_NAME", Short: "查看 YAML 模板风险项", Args: positional(1),
		Example: "# 查看模板风险项\nml yaml risk YAML_NAME --version VERSION\n\n# 查询指定租户的风险项\nml yaml risk YAML_NAME --business-id BUSINESS_ID --agent"}
	for _, cmd := range []*cobra.Command{list, detail, risk} {
		group.AddCommand(cmd)
		cmd.Annotations = map[string]string{"admin_required": "true"}
		cmd.Long = cmd.Short + "。\n\n" + yamlAccess
		flags := cmd.Flags()
		flags.String("run-type", "", "运行环境")
		setOptionHelp(cmd, "run-type", "运行环境", yamlRuntime.inputs()...)
		flags.String("region", "", "区域")
		if cmd == list {
			flags.String("name", "", "YAML 模板名称")
		}
		flags.String("version", "", "YAML 模板版本")
		if cmd == list {
			flags.String("status", "", "模板状态")
			setOptionHelp(cmd, "status", "模板状态", clusterFilters(yamlStatus).labeledInputs()...)
			flags.String("risk-item", "", "是否存在风险项")
			setOptionHelp(cmd, "risk-item", "是否存在风险项", yamlRiskFilter.labeledInputs()...)
		}
		flags.String("business-id", "", "租户编码")
		if cmd == list {
			pagination(cmd, 10, 200)
		} else {
			cmd.Annotations["text_output"] = "true"
			cmd.Long += "\n\n按完整名称和指定的版本定位。匹配多条时交互选择，非交互模式须唯一定位模板。"
			if cmd == detail {
				flags.String("file", "", "本地 YAML 保存路径，父目录须已存在，已有文件不覆盖")
				setOptionType(cmd, "file", "PATH")
			}
			flags.Bool("no-input", false, "禁止交互选择模板")
		}
		outputFlag(cmd)
		addAllBusinessFlag(cmd)
		cmd.MarkFlagsMutuallyExclusive("business-id", allBusinessFlag)
		checkArgs := cmd.Args
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("business-id") && cmd.Flags().Changed(allBusinessFlag) {
				return usageError{fmt.Errorf("--business-id 与 --all-business 不能同时使用")}
			}
			return checkArgs(cmd, args)
		}
		cmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
			regions := clusterFilters(clusterEnum(yamlProfile(options).MEPResourceCluster.Region))
			title := "区域（支持名称或编码）"
			if len(regions) == 0 {
				title = "区域（当前环境未配置可选值）"
			}
			setOptionHelp(cmd, "region", title, regions.labeledInputs()...)
			showHelp(cmd, args)
		})
		cmd.RunE = yamlQuery(options, load)
	}
	return group
}

func yamlQuery(options Options, load loadConfig) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		paths, cfg, err := load()
		if err != nil {
			return err
		}
		profile, err := cfg.RequireProfile()
		if err != nil {
			return err
		}
		if profile.PlatformType != "mlops" {
			return fmt.Errorf("YAML 模板仅支持 WiseMLOps 超级管理台：%w", platform.ErrPermissionDenied)
		}
		regions := clusterEnum(profile.MEPResourceCluster.Region)
		flags := cmd.Flags()
		page, size := 1, 10
		body := map[string]any{"status": nil, "businessId": nil, "name": nil, "version": nil, "region": nil, "domain": nil, "runType": nil, "riskItem": ""}
		if cmd.Name() == "list" {
			page, _ = flags.GetInt("page")
			size, _ = flags.GetInt("page-size")
			if err := validatePagination(page, size, 200); err != nil {
				return err
			}
		} else {
			body["name"] = args[0]
		}
		for _, f := range []struct {
			flag, key string
			choices   filterOptions
		}{
			{"name", "name", nil}, {"version", "version", nil}, {"business-id", "businessId", nil}, {"file", "", nil},
			{"region", "region", clusterFilters(regions)}, {"run-type", "runType", yamlRuntime}, {"status", "status", clusterFilters(yamlStatus)}, {"risk-item", "riskItem", yamlRiskFilter},
		} {
			if !flags.Changed(f.flag) {
				continue
			}
			raw, _ := flags.GetString(f.flag)
			v := strings.TrimSpace(raw)
			if v == "" {
				return usageError{fmt.Errorf("--%s 不能为空白", f.flag)}
			}
			if f.key == "" {
				continue
			}
			if f.flag == "region" && len(regions) == 0 {
				return usageError{fmt.Errorf("当前登录环境未配置区域，无法使用 --region")}
			}
			if f.choices != nil {
				choice, ok := f.choices.find(v)
				if !ok {
					return usageError{fmt.Errorf("--%s 不支持 %q，请运行 %s --help 查看可选值", f.flag, v, cmd.CommandPath())}
				}
				v = choice.APICode
			}
			body[f.key] = v
			if f.key == "status" {
				body[f.key], err = strconv.Atoi(v)
				if err != nil {
					return err
				}
			}
		}
		snapshot := func() (localstate.Paths, localstate.Config, error) { return paths, cfg, nil }
		return authorized(options, snapshot, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
			if cmd.Name() == "list" {
				body["pageIndex"], body["pageSize"] = page, size
				return queryClusterPage(cmd, api, format, yamlRoute, "deployYamlInfos", body, page, size, func(items []platform.Record, total *int) error {
					return renderYAMLList(cmd, items, regions, page, size, total)
				})
			}
			noInput, _ := flags.GetBool("no-input")
			row, err := findTemplate(cmd, api, body, regions, !noInput && format == "text" && componentInteractive(cmd))
			if err != nil {
				return err
			}
			info := templateIdentity(row)
			if cmd.Name() == "risk" {
				return renderYAMLRisk(cmd, info, row["riskItem"], format)
			}
			file, _ := flags.GetString("file")
			return renderYAMLContent(cmd, info, format, file, "content", row.Text("content"), row.Text("name"), "模板")
		})(cmd, args)
	}
}

var yamlColumns = []recordColumn{
	{"YAML 模板名称", "name"}, {"YAML 模板版本", "version"}, {"业务编码", "businessId"}, {"运行环境", "runType"}, {"区域", "region"}, {"状态", "status"},
	{"描述", "description"}, {"被引用服务数量", "serviceCount"}, {"被引用大模型服务数量", "lmsCount"}, {"风险项", "riskCount"}, {"创建时间", "createTime"}, {"更新时间", "updateTime"},
}

func renderYAMLList(cmd *cobra.Command, items []platform.Record, regions EnumSpec, page, size int, total *int) error {
	out := cmd.OutOrStdout()
	anyRisk := false
	for _, r := range items {
		risks, bad := parseYAMLRisks(r["riskItem"])
		anyRisk = anyRisk || bad || len(risks) > 0
		var count any
		if !bad && risks != nil {
			count = len(risks)
		}
		_ = r.Put("riskCount", count)
		_ = r.Put("riskParseError", bad)
		_ = r.Put("hasContent", strings.TrimSpace(r.Text("content")) != "")
	}
	value := func(r platform.Record, key string) string {
		v := fieldText(r[key])
		switch key {
		case "status":
			return yamlStatus.Label(v)
		case "region":
			return regions.Label(v)
		case "createTime", "updateTime":
			return dateText(r[key])
		case "riskCount":
			if fieldText(r["riskParseError"]) == "true" {
				return "解析异常"
			}
			if v != "-" {
				return v + " 项"
			}
		}
		return v
	}
	if agentMode(cmd) {
		rows := agentRows(items, yamlColumns, "yamlId", "hasContent", "riskParseError")
		for i, r := range rows {
			r["riskCount"] = items[i]["riskCount"]
		}
		fields := agentFields(yamlColumns, map[string]string{"yamlId": "模板 ID", "hasContent": "是否有模板正文", "riskParseError": "风险项解析异常"})
		yamlStatus.describeField(fields, rows, "status")
		regions.describeField(fields, rows, "region")
		return output.JSON(out, agentTableList(yamlColumns, items, rows, value, fields, "paged", page, size, total))
	}
	headers, rows := recordTableRows(yamlColumns, items, value)
	if len(items) == 0 {
		fmt.Fprintln(out, "暂无 YAML 模板")
	} else if err := output.ColoredTable(out, headers, rows, func(i, j int) string {
		switch yamlColumns[j].key {
		case "status":
			return yamlStatus.Color(fieldText(items[i]["status"]))
		case "riskCount":
			switch rows[i][j] {
			case "解析异常":
				return "red"
			case "-", "0 项":
				return ""
			default:
				return "yellow"
			}
		}
		return ""
	}); err != nil {
		return err
	}
	if err := writePageFooter(out, page, size, len(items), total); err != nil || len(items) == 0 {
		return err
	}
	if err := output.WriteCommandHint(out, "查看 YAML 模板内容", "ml yaml detail YAML_NAME --version VERSION"); err != nil {
		return err
	}
	if anyRisk {
		return output.WriteCommandHint(out, "查看 YAML 模板风险项", "ml yaml risk YAML_NAME --version VERSION")
	}
	return nil
}
