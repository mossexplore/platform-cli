package command

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const (
	componentNameHint    = "--name 必须以字母开头，后续仅允许字母、数字、下划线、连字符和点"
	componentVersionHint = "--version 仅允许字母、数字、点和连字符"
)

func (settings *componentImport) prepare(cmd *cobra.Command, api *platform.API, input *bufio.Reader) (platform.Record, error) {
	ctx := cmd.Context()
	flags := cmd.Flags()
	if _, err := componentFilter(cloudEyeSources, "source", settings.query.source); err != nil {
		return nil, err
	}
	if (input == nil || flags.Changed("sha256")) && !componentSHA256Pattern.MatchString(settings.sha) {
		return nil, usageError{errors.New("--sha256 必须为 64 位十六进制")}
	}
	if input == nil {
		if !componentNamePattern.MatchString(settings.name) {
			return nil, usageError{errors.New(componentNameHint)}
		}
		if !componentVersionPattern.MatchString(settings.version) {
			return nil, usageError{errors.New(componentVersionHint)}
		}
		if strings.TrimSpace(settings.query.service) == "" || strings.TrimSpace(settings.query.module) == "" ||
			strings.TrimSpace(settings.query.domain) == "" || strings.TrimSpace(settings.query.version) == "" {
			return nil, usageError{errors.New("--service-id、--module-name、--domain 和 --file-version 不能为空白")}
		}
	} else if err := settings.promptIdentity(cmd, api, input); err != nil {
		return nil, err
	}
	if err := settings.resolveType(cmd, input); err != nil {
		return nil, err
	}
	if input == nil {
		if err := checkComponentPackageRepeat(ctx, api, settings.name, settings.version); err != nil {
			return nil, err
		}
	}
	if input == nil || settings.hasCloudEyeSelection() && flags.Changed("source") {
		if _, err := resolveCloudEyeQuery(cmd, api, &settings.query, nil, "service-id", false); err != nil {
			return nil, err
		}
		return findCloudEyePackage(ctx, api, settings.query, settings.sha)
	}
	return settings.promptCloudEyePackage(cmd, api, input)
}

func (settings *componentImport) promptIdentity(cmd *cobra.Command, api *platform.API, input *bufio.Reader) error {
	fields := []struct {
		label, hint string
		value       *string
		valid       func(string) bool
	}{
		{"组件包名称", componentNameHint, &settings.name, componentNamePattern.MatchString},
		{"组件包版本", componentVersionHint, &settings.version, componentVersionPattern.MatchString},
	}
	retry := false
	for {
		for _, field := range fields {
			if *field.value != "" && !retry {
				if !field.valid(*field.value) {
					return usageError{errors.New(field.hint)}
				}
				continue
			}
			prompt := field.label
			if *field.value != "" {
				prompt += "（回车保留 " + *field.value + "）"
			}
			for {
				value, err := readComponentImport(cmd, input, prompt)
				if err != nil {
					return err
				}
				if value == "" {
					value = *field.value
				}
				if field.valid(value) {
					*field.value = value
					break
				}
				if err := output.WriteErrorLine(cmd.ErrOrStderr(), field.hint); err != nil {
					return err
				}
			}
		}
		err := checkComponentPackageRepeat(cmd.Context(), api, settings.name, settings.version)
		if !errors.Is(err, errComponentPackageDuplicate) {
			return err
		}
		if err := output.WriteErrorLine(cmd.ErrOrStderr(), err.Error()+"请重新输入组件包名称和版本。"); err != nil {
			return err
		}
		retry = true
	}
}

func (settings *componentImport) resolveType(cmd *cobra.Command, input *bufio.Reader) error {
	flags := cmd.Flags()
	types := componentTypes.allFilters()
	if input != nil && !flags.Changed("type") && settings.kind == "" {
		field := cloudEyeField{flag: "type", label: "组件包类型", value: &settings.kind, candidates: types.inputs()}
		for {
			action, err := field.resolve(cmd, input, true)
			if err != nil {
				return err
			}
			if action != "back" {
				break
			}
			if err := output.WriteErrorLine(cmd.ErrOrStderr(), "已完成名称和版本校验，请选择类型，或按 q 取消"); err != nil {
				return err
			}
		}
	}
	kind, err := componentFilter(types, "type", settings.kind)
	if err != nil {
		return err
	}
	settings.kind = kind
	if kind != "java" && flags.Changed("enabled") {
		return usageError{errors.New("--enabled 仅适用于 Java 组件包")}
	}
	if input == nil {
		return nil
	}
	if kind == "java" && !flags.Changed("enabled") {
		for {
			value, err := readComponentImport(cmd, input, "是否启用 Java 组件包 [y/N]")
			if err != nil {
				return err
			}
			switch strings.ToLower(value) {
			case "", "n", "no", "y", "yes":
				settings.enabled = strings.EqualFold(value, "y") || strings.EqualFold(value, "yes")
			default:
				if err := output.WriteErrorLine(cmd.ErrOrStderr(), "请输入 y 或 n"); err != nil {
					return err
				}
				continue
			}
			break
		}
	}
	if !flags.Changed("description") {
		settings.description, err = readComponentImport(cmd, input, "描述（回车跳过）")
	}
	return err
}

func (settings *componentImport) promptCloudEyePackage(cmd *cobra.Command, api *platform.API, input *bufio.Reader) (platform.Record, error) {
	preset := settings.query
	for {
		query := preset
		if _, err := resolveCloudEyeQuery(cmd, api, &query, input, "service-id", true); err != nil {
			return nil, err
		}
		if !cmd.Flags().Changed("file-version") {
			version, err := readComponentImport(cmd, input, "云眼软件包版本筛选（回车查询所有版本）")
			if err != nil {
				return nil, err
			}
			query.version = version
		}
		pkg, err := pickCloudEyePackage(cmd, api, query, settings.sha, input)
		if err != nil {
			return nil, err
		}
		if pkg != nil {
			settings.query = query
			return pkg, nil
		}
	}
}

func pickCloudEyePackage(cmd *cobra.Command, api *platform.API, query cloudEyeQuery, sha string, input *bufio.Reader) (platform.Record, error) {
	const pageSize = 10
	out := cmd.ErrOrStderr()
	for page := 1; ; {
		_, items, _, err := query.cloudEyePackages(cmd.Context(), api, page, pageSize)
		if err != nil {
			return nil, err
		}
		var choices []platform.Record
		rows := make([]platform.Record, 0, len(items))
		for _, item := range items {
			if (sha != "" && !strings.EqualFold(sha, item.Text("sha256"))) ||
				!componentSHA256Pattern.MatchString(item.Text("sha256")) || item.Text("versionNum") == "" ||
				item.Text("moduleName") == "" || item.Text("orgName") == "" {
				continue
			}
			choices = append(choices, item)
			row := maps.Clone(item)
			_ = row.Put("selection", len(choices))
			rows = append(rows, row)
		}
		columns := append([]recordColumn{{"序号", "selection"}}, cloudEyeColumns...)
		fmt.Fprintf(out, "云眼软件包 · 第 %d 页\n", page)
		if err := renderRecordTable(out, columns, rows, catalogValue); err != nil {
			return nil, err
		}
		if len(choices) == 0 {
			fmt.Fprintln(out, "本页没有可选的软件包")
		}
		for {
			value, err := readComponentImport(cmd, input, "请选择软件包（序号，n 下一页，p 上一页，b 修改筛选）")
			if err != nil {
				return nil, err
			}
			switch {
			case value == "b":
				return nil, nil
			case value == "n" && len(items) >= pageSize:
				page++
			case value == "p" && page > 1:
				page--
			default:
				index, err := strconv.Atoi(value)
				if err == nil && index > 0 && index <= len(choices) {
					return choices[index-1], nil
				}
				if err := output.WriteErrorLine(out, "请选择有效的序号或翻页选项"); err != nil {
					return nil, err
				}
				continue
			}
			break
		}
	}
}

func readComponentImport(cmd *cobra.Command, input *bufio.Reader, prompt string) (string, error) {
	fmt.Fprintf(cmd.ErrOrStderr(), "%s（输入 :q 取消）：", prompt)
	line, err := input.ReadString('\n')
	value := strings.TrimSpace(line)
	if errors.Is(err, io.EOF) && value == "" || value == ":q" {
		return "", errComponentSelectionCancelled
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return value, nil
}
