package command

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

//go:embed python_help.json
var pythonHelpJSON []byte

type helpPage struct {
	Path, Usage, Intro string
	Arguments, Options []output.HelpRow
	Children           []string
}

var pythonHelp = loadPythonHelp()

func loadPythonHelp() map[string]helpPage {
	var pages []helpPage
	if err := json.Unmarshal(pythonHelpJSON, &pages); err != nil {
		panic(err)
	}
	byPath := make(map[string]helpPage, len(pages))
	for _, page := range pages {
		byPath[page.Path] = page
	}
	return byPath
}

func showHelp(cmd *cobra.Command, _ []string) {
	path := helpPath(cmd)
	page, exists := pythonHelp[path]
	children := helpChildren(cmd, page.Children)
	if !exists || len(page.Arguments) == 0 && strings.Contains(cmd.Use, " ") {
		page = liveHelpPage(cmd, len(children) > 0)
	}
	if err := output.WriteHelp(cmd.OutOrStdout(), cmd.CommandPath(), page.Usage, page.Intro,
		helpArguments(path, page.Arguments), helpOptions(cmd, page.Options), children); err != nil {
		cmd.PrintErrln(err)
		return
	}
	if cmd.Example != "" {
		fmt.Fprintln(cmd.OutOrStdout(), "\n示例")
		fmt.Fprintln(cmd.OutOrStdout(), cmd.Example)
	}
}

func helpPath(cmd *cobra.Command) string {
	_, path, _ := strings.Cut(cmd.CommandPath(), " ")
	return path
}

func liveHelpPage(cmd *cobra.Command, group bool) helpPage {
	_, positional, _ := strings.Cut(cmd.Use, " ")
	page := helpPage{Usage: "[OPTIONS]", Intro: cmd.Short}
	if cmd.Long != "" {
		page.Intro = cmd.Long
	}
	switch {
	case group && positional != "":
		page.Usage += " [" + strings.Trim(positional, "[]") + " | COMMAND [ARGS]...]"
	case group:
		page.Usage += " COMMAND [ARGS]..."
	case positional != "":
		page.Usage += " " + positional
	}
	for _, syntax := range strings.Fields(positional) {
		name := strings.ToLower(strings.Trim(syntax, "[]"))
		row := output.HelpRow{Label: name, Value: syntax, Required: !strings.HasPrefix(syntax, "[")}
		if row.Required {
			row.Value = "TEXT"
			row.Description = []string{"[required]"}
		}
		switch name {
		case "service_id":
			row.Description = append([]string{"服务 ID"}, row.Description...)
		case "tenant_id":
			row.Description = append([]string{"租户 ID"}, row.Description...)
		}
		page.Arguments = append(page.Arguments, row)
	}
	return page
}

func helpChildren(cmd *cobra.Command, pythonOrder []string) []output.HelpRow {
	children := cmd.Commands()
	byName := make(map[string]*cobra.Command, len(children))
	for _, child := range children {
		if child.IsAvailableCommand() {
			byName[child.Name()] = child
		}
	}
	var rows []output.HelpRow
	appendChild := func(child *cobra.Command) {
		if child == nil {
			return
		}
		intro := child.Short
		if page, ok := pythonHelp[helpPath(child)]; ok {
			intro, _, _ = strings.Cut(page.Intro, "\n\n")
		}
		rows = append(rows, output.HelpRow{Label: child.Name(), Description: []string{intro}})
		delete(byName, child.Name())
	}
	for _, name := range pythonOrder {
		appendChild(byName[name])
	}
	for _, child := range children {
		appendChild(byName[child.Name()])
	}
	return rows
}

const helpDescription = "本CLI命令的帮助信息"

func helpOptions(cmd *cobra.Command, reference []output.HelpRow) []output.HelpRow {
	cmd.InitDefaultHelpFlag()
	cmd.InitDefaultVersionFlag()
	cmd.InheritedFlags()
	flags := cmd.Flags()
	flags.SortFlags = false
	exact := flags.Lookup("exact")
	hasExactName := exact != nil && !exact.Hidden

	var rows []output.HelpRow
	listed := make(map[string]bool)
	for _, source := range reference {
		row := source
		var labels []string
		for _, label := range strings.Split(row.Label, ",") {
			name := strings.TrimPrefix(label, "--")
			if name == "help" || name == "agent" {
				continue
			}
			if flag := flags.Lookup(name); flag != nil && !flag.Hidden {
				labels = append(labels, label)
				listed[name] = true
				if desc, ok := currentOptionHelp(flag); ok {
					row.Description, row.Wrap = []string{desc}, true
					if row.Required {
						row.Description = append(row.Description, "[required]")
					}
				} else if len(flag.Annotations[paginationRangeAnnotation]) > 0 || hasExactName && (name == "name" || name == "exact") {
					row = liveHelpOption(flag)
				} else if !hasHelpDescription(row.Description) {
					_, description := pflag.UnquoteUsage(flag)
					if strings.TrimSpace(description) != "" {
						row.Description = append([]string{description}, row.Description...)
					}
				}
				if isRequiredHelpFlag(flag) && !row.Required {
					row.Required = true
					row.Description = append(append([]string(nil), row.Description...), "[required]")
				}
			}
		}
		if len(labels) > 0 {
			row.Label = strings.Join(labels, ",")
			rows = append(rows, row)
		}
	}
	flags.VisitAll(func(flag *pflag.Flag) {
		if !flag.Hidden && flag.Name != "help" && !listed[flag.Name] {
			rows = append(rows, liveHelpOption(flag))
		}
	})
	if hasExactName {
		rows = groupExactNameHelp(rows)
	}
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

const currentOptionHelpAnnotation = "current-option-help"

func setOptionHelp(cmd *cobra.Command, name, description string, values ...string) {
	if len(values) > 0 {
		description += "\n可选枚举值： " + strings.Join(values, "、 ")
	}
	flag := cmd.Flags().Lookup(name)
	flag.Usage = description
	if flag.Annotations == nil {
		flag.Annotations = map[string][]string{}
	}
	flag.Annotations[currentOptionHelpAnnotation] = []string{description}
}

func currentOptionHelp(flag *pflag.Flag) (string, bool) {
	if text := flag.Annotations[currentOptionHelpAnnotation]; len(text) > 0 {
		return text[0], true
	}
	if flag.Name == "studio-id" {
		return flag.Usage, true
	}
	if flag.Name != "output" {
		return "", false
	}
	const values = "\n可选枚举值： "
	switch flag.DefValue {
	case "":
		return "输出格式，省略时使用当前环境的 output_format（未配置时为 table）" + values + "table、json", true
	case "table":
		return "输出格式，默认 table" + values + "table、json", true
	case "text":
		return "输出格式，默认 text" + values + "text、json", true
	case "html":
		return "输出格式，默认 html" + values + "html、table、json", true
	}
	return "", false
}

func liveHelpOption(flag *pflag.Flag) output.HelpRow {
	placeholder, description := pflag.UnquoteUsage(flag)
	row := output.HelpRow{
		Label: "--" + flag.Name, Required: isRequiredHelpFlag(flag),
		Description: []string{description},
	}
	if flag.Shorthand != "" && flag.ShorthandDeprecated == "" {
		row.Short = "-" + flag.Shorthand
	}
	switch flag.Value.Type() {
	case "bool":
	case "int", "int64", "uint", "uint64":
		row.Value = "INTEGER"
		if bounds := flag.Annotations[paginationRangeAnnotation]; len(bounds) > 0 {
			row.Value += " RANGE " + bounds[0]
		}
	case "float32", "float64":
		row.Value = "FLOAT"
	case "string", "stringSlice", "stringArray":
		row.Value = "TEXT"
	default:
		row.Value = strings.ToUpper(placeholder)
	}
	if desc, ok := currentOptionHelp(flag); ok {
		row.Description, row.Wrap = []string{desc}, true
	} else if flag.DefValue != "" && flag.DefValue != "[]" && flag.DefValue != "false" {
		row.Description = append(row.Description, "[default: "+flag.DefValue+"]")
	}
	if row.Required {
		row.Description = append(row.Description, "[required]")
	}
	return row
}
