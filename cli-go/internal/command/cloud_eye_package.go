package command

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const cloudEyePrefix = "/ai/backend/mep/"

var cloudEyeSources = filterOptions{
	{Input: "", APICode: "", Label: "生产"},
	{Input: "aiexplore", APICode: "aiexplore", Label: "探索-门户 Portal"},
	{Input: "aiexploreForPipeline", APICode: "aiexploreForPipeline", Label: "探索-云龙流水线"},
}

var cloudEyeColumns = []recordColumn{
	{"软件包名称", "fileName"}, {"PBI 版本", "pbiVersionNum"}, {"所属领域", "orgName"},
	{"模块名称", "moduleName"}, {"SHA256", "sha256"}, {"版本", "versionNum"}, {"创建时间", "createTime"},
}

type cloudEyeQuery struct {
	service, module, domain, source, version string
}

func bindCloudEyeQuery(cmd *cobra.Command, query *cloudEyeQuery, service, version string) {
	flags := cmd.Flags()
	flags.StringVar(&query.service, service, "", "云眼服务 ID，省略时交互选择（非交互时返回服务候选）")
	flags.StringVar(&query.module, "module-name", "", "云眼模块名称，省略时交互选择（非交互时返回模块候选）")
	flags.StringVar(&query.domain, "domain", "", "云眼领域名称，省略时交互选择（非交互时返回领域候选）")
	flags.StringVar(&query.version, version, "", "云眼软件包版本，省略时查询所有版本")
	sources := make([]string, 0, len(cloudEyeSources))
	for _, source := range cloudEyeSources {
		if source.Input == "" {
			sources = append(sources, `"" `+source.Label)
		} else {
			sources = append(sources, source.Input+" "+source.Label)
		}
	}
	flags.StringVar(&query.source, "source", "", "")
	setOptionHelp(cmd, "source", "软件包来源，交互选包时可选择，直接传参省略时默认生产", sources...)
}

func newCloudEyePackageList(options Options, load loadConfig) *cobra.Command {
	query := cloudEyeQuery{}
	cmd := &cobra.Command{Use: "list", Short: "查询可导入的云眼软件包", Args: positional(0)}
	bindCloudEyeQuery(cmd, &query, "wise-eye-service-id", "version")
	const maxPageSize = 200
	page, size := pagination(cmd, 10, maxPageSize)
	noInput := cmd.Flags().Bool("no-input", false, "禁止交互选择，缺少必要筛选条件时直接返回候选项")
	cmd.Long = "查询云眼软件包列表。在交互终端中无参数运行可按序号选择服务、模块、领域和来源；非交互或使用 --agent / --no-input 时，缺少必填条件将返回候选项。"
	cmd.Example = "# 在交互终端中逐步选择服务、模块、领域与来源\nml component-pkg clodeye-pkg list\n\n" +
		"# 非交互指定完整筛选条件查询\nml component-pkg clodeye-pkg list --wise-eye-service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN --source aiexplore --no-input"
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
		if *page < 1 || *size < 1 || *size > maxPageSize {
			return usageError{fmt.Errorf("--page 必须为正整数，--page-size 必须在 1 至 %d 之间", maxPageSize)}
		}
		interactive := !*noInput && format != "json" && componentInteractive(cmd)
		if !interactive && query.service == "" && (query.module != "" || query.domain != "") {
			return usageError{errors.New("请先指定 --wise-eye-service-id")}
		}
		var input *bufio.Reader
		if interactive {
			input = bufio.NewReader(cmd.InOrStdin())
		}
		selectSource := cmd.Flags().NFlag() == 0
		candidates, err := resolveCloudEyeQuery(cmd, api, &query, input, "wise-eye-service-id", selectSource)
		if errors.Is(err, errComponentSelectionCancelled) {
			fmt.Fprintln(cmd.ErrOrStderr(), err)
			return nil
		}
		if err != nil {
			return err
		}
		if len(candidates) != 0 {
			if format == "json" {
				return output.JSON(cmd.OutOrStdout(), candidates)
			}
			out := cmd.OutOrStdout()
			section := 0
			for _, field := range []struct{ key, title string }{
				{"serviceIds", "云眼服务 ID"}, {"moduleNames", "模块名称"}, {"domains", "云眼领域"},
			} {
				if values, ok := candidates[field.key]; ok {
					if len(candidates) > 1 {
						section++
						if err := output.WriteSectionHeading(out, field.title, section); err != nil {
							return err
						}
					}
					rows := make([][]string, 0, len(values))
					for _, value := range values {
						rows = append(rows, []string{value})
					}
					if err := output.Table(out, []string{field.title}, rows, 0); err != nil {
						return err
					}
				}
			}
			return nil
		}
		raw, items, total, err := query.cloudEyePackages(cmd.Context(), api, *page, *size)
		if err != nil {
			return err
		}
		if agentMode(cmd) {
			data := agentTableList(cloudEyeColumns, items, agentRows(items, cloudEyeColumns), catalogValue, agentFields(cloudEyeColumns, nil), "paged", *page, *size, total)
			data["query"] = map[string]string{"wiseEyeServiceId": query.service, "moduleName": query.module, "domain": query.domain, "source": query.source}
			return agentResult(cmd, data)
		}
		if format == "json" {
			return output.JSON(cmd.OutOrStdout(), raw)
		}
		if err := renderRecordTable(cmd.OutOrStdout(), cloudEyeColumns, items, catalogValue); err != nil {
			return err
		}
		if api.PlatformType() != "wiserec" {
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "第 %d 页 · 每页 %d 条 · 本页 %d 条\n", *page, *size, len(items))
			return err
		}
		return writePageFooter(cmd.OutOrStdout(), *page, *size, len(items), total)
	})
	return cmd
}

func cloudEyeResult(ctx context.Context, api *platform.API, method, route string, query url.Values, body any, action string) (json.RawMessage, platform.Record, error) {
	raw, err := api.JSON(ctx, method, route, query, body)
	if err != nil {
		return nil, nil, err
	}
	result, err := platform.Result(raw, action, false)
	return raw, result, err
}

func cloudEyeRecords(result platform.Record, field string) ([]platform.Record, error) {
	var records []platform.Record
	if json.Unmarshal(result[field], &records) != nil || records == nil {
		return nil, fmt.Errorf("响应缺少有效的 %s 数组", field)
	}
	for _, record := range records {
		if record == nil {
			return nil, fmt.Errorf("%s 包含无效记录", field)
		}
	}
	return records, nil
}

func cloudEyeValues(result platform.Record, field, key string) ([]string, error) {
	records, err := cloudEyeRecords(result, field)
	if err != nil {
		return nil, err
	}
	values, seen := []string{}, map[string]bool{}
	for _, record := range records {
		var value string
		if json.Unmarshal(record[key], &value) != nil {
			return nil, fmt.Errorf("%s 包含无效的 %s", field, key)
		}
		if strings.TrimSpace(value) != "" && !seen[value] {
			values, seen[value] = append(values, value), true
		}
	}
	return values, nil
}

func (query cloudEyeQuery) cloudEyePackages(ctx context.Context, api *platform.API, page, size int) (json.RawMessage, []platform.Record, *int, error) {
	code, err := componentFilter(cloudEyeSources, "source", query.source)
	if err != nil {
		return nil, nil, nil, err
	}
	body := map[string]any{
		"serviceId": query.service, "moduleName": query.module, "scopeName": query.domain, "envType": code,
		"versionNum": query.version, "businessId": api.BusinessID(), "pageIndex": page, "pageSize": size,
	}
	raw, result, err := cloudEyeResult(ctx, api, http.MethodPost, cloudEyePrefix+"queryCloudEyePackages", nil, body, "查询云眼软件包")
	if err != nil {
		return nil, nil, nil, err
	}
	items, err := cloudEyeRecords(result, "wiseEyeSoftwarePackageInfoList")
	var total *int
	if api.PlatformType() == "wiserec" {
		total = validPageTotal(result["count"], page, size, len(items))
	}
	return raw, items, total, err
}

type cloudEyeField struct {
	flag, label, key string
	value            *string
	candidates       []string
}

func resolveCloudEyeQuery(cmd *cobra.Command, api *platform.API, query *cloudEyeQuery, input *bufio.Reader, serviceFlag string, selectSource bool) (map[string][]string, error) {
	if _, err := componentFilter(cloudEyeSources, "source", query.source); err != nil {
		return nil, err
	}
	ctx := cmd.Context()
	_, result, err := cloudEyeResult(ctx, api, http.MethodGet, "/ai/user/queryTenantDetail", url.Values{"businessId": {api.BusinessID()}}, nil, "查询云眼服务")
	if err != nil {
		return nil, err
	}
	services, err := cloudEyeValues(result.Object("data"), "tenantServiceEntityList", "serviceGroup")
	if err != nil {
		return nil, err
	}
	interactive := input != nil
	service := cloudEyeField{serviceFlag, "云眼服务 ID", "serviceIds", &query.service, services}
	for {
		next, err := service.resolve(cmd, input, interactive)
		if err != nil {
			return nil, err
		}
		if next == "back" {
			return nil, errComponentSelectionCancelled
		}
		if query.service == "" {
			return map[string][]string{service.key: services}, nil
		}
		fields, err := query.serviceFields(ctx, api)
		if err != nil {
			return nil, err
		}
		missing := map[string][]string{}
		for index := 0; index < len(fields); {
			field := fields[index]
			next, err := field.resolve(cmd, input, interactive && (field.flag != "source" || selectSource))
			if err != nil {
				return nil, err
			}
			if next == "back" {
				previous := index - 1
				for previous >= 0 && (cmd.Flags().Changed(fields[previous].flag) || len(fields[previous].candidates) == 1) {
					previous--
				}
				if previous >= 0 {
					index = previous
					*fields[index].value = ""
					continue
				}
				if !cmd.Flags().Changed(serviceFlag) && len(services) > 1 {
					break
				}
				if err := output.WriteErrorLine(cmd.ErrOrStderr(), "没有更早的选择项"); err != nil {
					return nil, err
				}
				continue
			}
			if *field.value == "" && field.key != "" {
				missing[field.key] = field.candidates
			}
			index++
			if index == len(fields) {
				return missing, nil
			}
		}
		query.service = ""
		for _, field := range fields[:2] {
			if !cmd.Flags().Changed(field.flag) {
				*field.value = ""
			}
		}
	}
}

func (query *cloudEyeQuery) serviceFields(ctx context.Context, api *platform.API) ([]cloudEyeField, error) {
	body := map[string]string{"serviceId": query.service}
	_, moduleResult, err := cloudEyeResult(ctx, api, http.MethodPost, cloudEyePrefix+"queryModuleNameList", nil, body, "查询模块名称")
	if err != nil {
		return nil, err
	}
	modules, err := cloudEyeValues(moduleResult, "moduleNameInfos", "moduleName")
	if err != nil {
		return nil, err
	}
	_, scopeResult, err := cloudEyeResult(ctx, api, http.MethodPost, cloudEyePrefix+"queryScopeList", nil, body, "查询云眼领域")
	if err != nil {
		return nil, err
	}
	domains, err := cloudEyeValues(scopeResult, "orgNameInfos", "orgName")
	if err != nil {
		return nil, err
	}
	return []cloudEyeField{
		{"module-name", "模块名称", "moduleNames", &query.module, modules},
		{"domain", "云眼领域", "domains", &query.domain, domains},
		{"source", "来源", "", &query.source, cloudEyeSources.inputs()},
	}, nil
}

func (field cloudEyeField) resolve(cmd *cobra.Command, input *bufio.Reader, interactive bool) (string, error) {
	promptSource := field.flag == "source" && interactive && !cmd.Flags().Changed("source")
	if !promptSource && (field.flag == "source" || *field.value != "" || cmd.Flags().Changed(field.flag)) {
		if !slices.Contains(field.candidates, *field.value) {
			return "", usageError{fmt.Errorf("--%s 的值 %q 不在候选中：%s", field.flag, *field.value, strings.Join(field.candidates, "、"))}
		}
		return "", nil
	}
	if !interactive {
		return "", nil
	}
	out := cmd.ErrOrStderr()
	if len(field.candidates) == 0 {
		return "", fmt.Errorf("没有可选择的%s", field.label)
	}
	if len(field.candidates) == 1 {
		*field.value = field.candidates[0]
		fmt.Fprintf(out, "%s：%s\n", field.label, *field.value)
		return "", nil
	}
	values := field.candidates
	for {
		fmt.Fprintf(out, "请选择%s\n", field.label)
		for index, value := range values {
			label := value
			if promptSource {
				option, _ := cloudEyeSources.find(value)
				label = option.Label
				if value == "" {
					label += "（默认）"
				}
			}
			fmt.Fprintf(out, "  %d. %s\n", index+1, label)
		}
		if promptSource {
			fmt.Fprint(out, "请输入序号（回车选择生产，b 返回，q 取消）：")
		} else {
			fmt.Fprint(out, "请输入序号或筛选关键字（b 返回，q 取消）：")
		}
		line, err := input.ReadString('\n')
		value := strings.TrimSpace(line)
		if errors.Is(err, io.EOF) && value == "" || value == "q" {
			return "", errComponentSelectionCancelled
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		if value == "b" {
			return "back", nil
		}
		if promptSource && value == "" {
			*field.value = ""
			return "", nil
		}
		if index, err := strconv.Atoi(value); err == nil {
			if index >= 1 && index <= len(values) {
				*field.value = values[index-1]
				return "", nil
			}
			if err := output.WriteErrorLine(out, "序号超出范围"); err != nil {
				return "", err
			}
		} else if promptSource {
			if err := output.WriteErrorLine(out, "请输入有效的来源编号"); err != nil {
				return "", err
			}
		} else {
			values = nil
			for _, candidate := range field.candidates {
				if strings.Contains(strings.ToLower(candidate), strings.ToLower(value)) {
					values = append(values, candidate)
				}
			}
			if len(values) == 0 {
				if err := output.WriteErrorLine(out, "没有匹配该关键字的候选"); err != nil {
					return "", err
				}
			}
		}
	}
}
