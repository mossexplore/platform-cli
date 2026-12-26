package command

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type helpPage struct {
	Usage, Intro       string
	Arguments, Options []output.HelpRow
}

const (
	currentOptionHelpAnnotation = "current-option-help"
	optionTypeAnnotation        = "ml-option-type"
	optionNoDefaultAnnotation   = "ml-option-no-default"
	cobraMutuallyExclusiveKey   = "cobra_annotation_mutually_exclusive"
	cobraOneRequiredKey         = "cobra_annotation_one_required"
	helpDescription             = "显示当前命令的帮助信息"
)

var rootCommandGroups = []struct {
	title    string
	commands []string
}{
	{title: "会话与环境", commands: []string{"login", "logout", "env", "business", "auth", "user", "context", "upgrade", "access", "history", "tree"}},
	{title: "训练与实验", commands: []string{"train", "model-build", "algorithm", "sample-task", "data-task", "mtp"}},
	{title: "数据与特征", commands: []string{"dataset", "featureset", "feature-task", "quality"}},
	{title: "模型与服务", commands: []string{"model-publish", "model", "service", "lm-service", "msg", "mep-cluster", "yaml", "deployment", "resource", "component-pkg"}},
	{title: "开发环境与工具", commands: []string{"webstudio", "jupyter", "kb", "wiki", "message"}},
}

func showHelp(cmd *cobra.Command, _ []string) {
	path := helpPath(cmd)
	commandGroups := helpCommandGroups(cmd)
	page := liveHelpPage(cmd, len(commandGroups) > 0)
	footer := ""
	if len(commandGroups) > 0 {
		footer = fmt.Sprintf(`运行 "%s <command> --help" 查看子命令的详细用法`, cmd.CommandPath())
	}
	if err := output.WriteHelpDoc(cmd.OutOrStdout(), output.HelpDoc{
		Path:      cmd.CommandPath(),
		Syntax:    page.Usage,
		Intro:     page.Intro,
		Arguments: helpArguments(path, page.Arguments),
		Options:   helpOptions(cmd),
		Commands:  commandGroups,
		Examples:  cmd.Example,
		Footer:    footer,
	}); err != nil {
		cmd.PrintErrln(err)
	}
}

func helpPath(cmd *cobra.Command) string {
	_, path, _ := strings.Cut(cmd.CommandPath(), " ")
	return path
}

func liveHelpPage(cmd *cobra.Command, group bool) helpPage {
	_, positional, _ := strings.Cut(cmd.Use, " ")
	intro := cmd.Short
	if cmd.Long != "" {
		intro = cmd.Long
	}
	if wiseRecOnly(cmd) && !strings.Contains(intro, "wiserec") {
		if intro != "" && !strings.HasSuffix(intro, "。") {
			intro += "。"
		}
		intro += "仅 wiserec 管理台可用。"
	}
	page := helpPage{Usage: "[OPTIONS]", Intro: intro}
	switch {
	case group && positional != "" && !strings.HasPrefix(positional, "["):
		page.Usage += " (" + positional + " | COMMAND [ARGS]...)"
	case group && positional != "":
		page.Usage += " [" + strings.Trim(positional, "[]") + " | COMMAND [ARGS]...]"
	case group:
		page.Usage += " COMMAND [ARGS]..."
	case positional != "":
		page.Usage += " " + positional
	}
	for _, syntax := range strings.Fields(positional) {
		if syntax == "--" || syntax == "[--]" {
			continue
		}
		name := strings.ToLower(strings.Trim(strings.TrimSuffix(syntax, "..."), "[]"))
		row := output.HelpRow{Label: name, Value: syntax, Required: !strings.HasPrefix(syntax, "[")}
		if row.Required {
			if strings.HasSuffix(syntax, "...") {
				row.Value = syntax
			} else {
				row.Value = "TEXT"
			}
			row.Description = []string{"[required]"}
		}
		page.Arguments = append(page.Arguments, row)
	}
	return page
}

func helpCommandGroups(cmd *cobra.Command) []output.HelpGroup {
	children := cmd.Commands()
	if helpPath(cmd) != "" {
		var rows []output.HelpRow
		for _, child := range children {
			if !child.IsAvailableCommand() {
				continue
			}
			rows = append(rows, output.HelpRow{Label: child.Name(), Description: []string{child.Short}})
		}
		if len(rows) == 0 {
			return nil
		}
		return []output.HelpGroup{{Title: "Commands", Rows: rows}}
	}

	available := map[string]*cobra.Command{}
	for _, child := range children {
		if child.IsAvailableCommand() {
			available[child.Name()] = child
		}
	}
	used := map[string]bool{}
	var groups []output.HelpGroup
	for _, spec := range rootCommandGroups {
		var rows []output.HelpRow
		for _, name := range spec.commands {
			if child, ok := available[name]; ok {
				rows = append(rows, output.HelpRow{Label: child.Name(), Description: []string{child.Short}})
				used[name] = true
			}
		}
		if len(rows) > 0 {
			groups = append(groups, output.HelpGroup{Title: spec.title, Rows: rows})
		}
	}
	var fallback []output.HelpRow
	for _, child := range children {
		if child.IsAvailableCommand() && !used[child.Name()] {
			fallback = append(fallback, output.HelpRow{Label: child.Name(), Description: []string{child.Short}})
		}
	}
	if len(fallback) > 0 {
		groups = append(groups, output.HelpGroup{Title: "Commands", Rows: fallback})
	}
	return groups
}

func ignoresAgentHelp(cmd *cobra.Command) bool {
	switch cmd.CommandPath() {
	case "ml help", "ml auth ping tick", "ml jupyter terminal open", "ml jupyter terminal attach", "ml __complete", "ml __completeNoDesc":
		return true
	}
	return false
}

func helpOptions(cmd *cobra.Command) []output.HelpRow {
	cmd.InitDefaultHelpFlag()
	cmd.InitDefaultVersionFlag()
	cmd.InheritedFlags()
	flags := cmd.Flags()
	flags.SortFlags = false

	var requiredBiz, optionalBiz, paged, outputRows, allBiz, globalRows []output.HelpRow
	hideAgent := ignoresAgentHelp(cmd)
	hasOutput := flags.Lookup("output") != nil

	flags.VisitAll(func(flag *pflag.Flag) {
		if flag.Hidden || flag.Name == "help" {
			return
		}
		if flag.Name == "agent" && hideAgent {
			return
		}
		row := liveHelpOption(flag)
		switch flag.Name {
		case "page", "page-size":
			paged = append(paged, row)
		case "output":
			outputRows = append(outputRows, row)
		case allBusinessFlag:
			allBiz = append(allBiz, row)
		case "agent":
			if hasOutput {
				row.Description = []string{"输出适合 Agent 的紧凑 JSON（与 -o 互斥）"}
			} else {
				row.Description = []string{"输出适合 Agent 的紧凑 JSON"}
			}
			globalRows = append(globalRows, row)
		default:
			if row.Required {
				requiredBiz = append(requiredBiz, row)
			} else {
				optionalBiz = append(optionalBiz, row)
			}
		}
	})

	exact := flags.Lookup("exact")
	if exact != nil && !exact.Hidden {
		optionalBiz = groupExactNameHelp(optionalBiz)
	}

	var rows []output.HelpRow
	rows = append(rows, requiredBiz...)
	rows = append(rows, optionalBiz...)
	rows = append(rows, paged...)
	rows = append(rows, outputRows...)
	rows = append(rows, allBiz...)
	rows = append(rows, globalRows...)

	help := liveHelpOption(flags.Lookup("help"))
	help.Description = []string{helpDescription}
	return append(rows, help)
}

func groupExactNameHelp(rows []output.HelpRow) []output.HelpRow {
	name := slices.IndexFunc(rows, func(row output.HelpRow) bool {
		label, _, _ := strings.Cut(row.Label, ",")
		return label == "--name"
	})
	exact := slices.IndexFunc(rows, func(row output.HelpRow) bool { return row.Label == "--exact" })
	if name < 0 || exact < 0 {
		return rows
	}
	rows[name].Wrap = true
	detail := rows[exact]
	detail.Wrap = true
	rows = slices.Delete(rows, exact, exact+1)
	if exact < name {
		name--
	}
	return slices.Insert(rows, name+1, detail)
}

func hasHelpDescription(lines []string) bool {
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" && line != "[required]" && !strings.HasPrefix(line, "[default: ") {
			return true
		}
	}
	return false
}

func isRequiredHelpFlag(flag *pflag.Flag) bool {
	return len(flag.Annotations[cobra.BashCompOneRequiredFlag]) > 0
}

func ensureFlagAnnotation(cmd *cobra.Command, name, key, value string) {
	flag := cmd.Flags().Lookup(name)
	if flag == nil {
		return
	}
	if flag.Annotations == nil {
		flag.Annotations = map[string][]string{}
	}
	flag.Annotations[key] = []string{value}
}

func setOptionRange(cmd *cobra.Command, name, bounds string) {
	ensureFlagAnnotation(cmd, name, paginationRangeAnnotation, bounds)
}

func setOptionType(cmd *cobra.Command, name, placeholder string) {
	ensureFlagAnnotation(cmd, name, optionTypeAnnotation, placeholder)
}

func setOptionNoDefault(cmd *cobra.Command, name string) {
	ensureFlagAnnotation(cmd, name, optionNoDefaultAnnotation, "true")
}

func formatEnumValues(header string, values []string) string {
	if len(values) == 0 {
		return ""
	}
	if len(values) <= 3 {
		formatted := make([]string, 0, len(values))
		for _, item := range values {
			if code, desc, ok := strings.Cut(item, " "); ok && desc != "" {
				formatted = append(formatted, code+"（"+desc+"）")
			} else {
				formatted = append(formatted, item)
			}
		}
		return header + "：" + strings.Join(formatted, "、")
	}
	lines := make([]string, 0, len(values)+1)
	lines = append(lines, header+"：")
	for _, item := range values {
		if code, desc, ok := strings.Cut(item, " "); ok && desc != "" {
			lines = append(lines, "- "+code+"："+desc)
		} else {
			lines = append(lines, "- "+item)
		}
	}
	return strings.Join(lines, "\n")
}

func appendEnumHelp(description, header string, values []string) string {
	if len(values) == 0 {
		return description
	}
	enumText := formatEnumValues(header, values)
	if description == "" {
		return enumText
	}
	if strings.HasSuffix(description, "，") || strings.HasSuffix(description, "。") || strings.HasSuffix(description, "：") || strings.HasSuffix(description, "\n") {
		return description + enumText
	}
	return description + "，" + enumText
}

func setOptionHelp(cmd *cobra.Command, name, description string, values ...string) {
	description = appendEnumHelp(description, "可选值", values)
	flag := cmd.Flags().Lookup(name)
	if flag == nil {
		return
	}
	flag.Usage = description
	ensureFlagAnnotation(cmd, name, currentOptionHelpAnnotation, description)
}

func currentOptionHelp(flag *pflag.Flag) (string, bool) {
	if text := flag.Annotations[currentOptionHelpAnnotation]; len(text) > 0 {
		return text[0], true
	}
	switch flag.Name {
	case "version":
		if flag.Value.Type() == "bool" {
			return "显示 CLI 版本号并退出", true
		}
	case "studio-id":
		return "目标 Web Studio 实例 ID，省略时使用当前绑定的默认实例", true
	case "output":
		switch flag.DefValue {
		case "", "table":
			return appendEnumHelp("结果输出格式", "可选值", []string{"table 表格", "json JSON"}), true
		case "text":
			return appendEnumHelp("结果输出格式", "可选值", []string{"text 纯文本", "json JSON"}), true
		case "html":
			return appendEnumHelp("结果输出格式", "可选值", []string{"html HTML 报告", "table 表格", "json JSON"}), true
		}
	}
	return "", false
}

func flagGroupHint(flag *pflag.Flag, description string) string {
	var hints []string
	for _, group := range flag.Annotations[cobraMutuallyExclusiveKey] {
		var peers []string
		for _, member := range strings.Fields(group) {
			if member != flag.Name && !strings.Contains(description, "--"+member) {
				peers = append(peers, "--"+member)
			}
		}
		if len(peers) > 0 {
			hints = append(hints, "与 "+strings.Join(peers, "、")+" 互斥")
		}
	}
	for _, group := range flag.Annotations[cobraOneRequiredKey] {
		var peers []string
		for _, member := range strings.Fields(group) {
			if member != flag.Name && !strings.Contains(description, "--"+member) {
				peers = append(peers, "--"+member)
			}
		}
		if len(peers) > 0 {
			hints = append(hints, "与 "+strings.Join(peers, "、")+" 至少指定其一")
		}
	}
	if len(hints) == 0 {
		return ""
	}
	return "（" + strings.Join(hints, "，") + "）"
}

func liveHelpOption(flag *pflag.Flag) output.HelpRow {
	placeholder, description := pflag.UnquoteUsage(flag)
	if desc, ok := currentOptionHelp(flag); ok {
		description = desc
	}
	if hint := flagGroupHint(flag, description); hint != "" {
		if head, tail, ok := strings.Cut(description, "，可选值："); ok {
			description = head + hint + "，可选值：" + tail
		} else if first, rest, hasRest := strings.Cut(description, "\n"); hasRest {
			description = first + hint + "\n" + rest
		} else {
			description += hint
		}
	}
	row := output.HelpRow{
		Label: "--" + flag.Name, Required: isRequiredHelpFlag(flag),
		Description: []string{description}, Wrap: true,
	}
	if flag.Shorthand != "" && flag.ShorthandDeprecated == "" {
		row.Short = "-" + flag.Shorthand
	}
	if custom := flag.Annotations[optionTypeAnnotation]; len(custom) > 0 {
		row.Value = custom[0]
	} else {
		switch flag.Value.Type() {
		case "bool":
		case "int", "int64", "uint", "uint64":
			row.Value = "INTEGER"
			if bounds := flag.Annotations[paginationRangeAnnotation]; len(bounds) > 0 {
				row.Value += " RANGE " + bounds[0]
			}
		case "float32", "float64":
			row.Value = "FLOAT"
			if bounds := flag.Annotations[paginationRangeAnnotation]; len(bounds) > 0 {
				row.Value += " RANGE " + bounds[0]
			}
		case "string", "stringSlice", "stringArray":
			row.Value = "TEXT"
		default:
			row.Value = strings.ToUpper(placeholder)
		}
	}
	defaultVal := flag.DefValue
	if flag.Name == "output" && defaultVal == "" {
		defaultVal = "table"
	}
	suppressDefault := len(flag.Annotations[optionNoDefaultAnnotation]) > 0
	if !suppressDefault && flag.Value.Type() != "bool" && defaultVal != "" && defaultVal != "[]" {
		row.Description = append(row.Description, "[default: "+defaultVal+"]")
	}
	if row.Required {
		row.Description = append(row.Description, "[required]")
	}
	return row
}
