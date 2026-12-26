package command

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/spf13/cobra"
)

const defaultTreeLevel = 2

type treeOptions struct {
	Args       []string
	All        bool
	Level      int
	LevelSet   bool
	Search     string
	IsAgentOut bool
}

type branch struct {
	Name         string   `json:"name"`
	Summary      string   `json:"summary"`
	Availability string   `json:"availability,omitempty"`
	AllBusiness  bool     `json:"allBusiness,omitempty"`
	Collapsed    int      `json:"collapsed,omitempty"`
	Children     []branch `json:"children,omitempty"`
}

func effectiveTreeLevel(opts treeOptions) int {
	if opts.LevelSet {
		return opts.Level
	}
	if opts.IsAgentOut || len(opts.Args) > 0 || opts.Search != "" {
		return 0
	}
	return defaultTreeLevel
}

func resolveTreeTarget(root *cobra.Command, args []string) (*cobra.Command, string, error) {
	current := root
	var parts []string
	for _, segment := range args {
		var matched *cobra.Command
		for _, child := range current.Commands() {
			if child.Name() == "help" || child.Hidden || !child.IsAvailableCommand() {
				continue
			}
			if child.Name() == segment {
				matched = child
				break
			}
		}
		if matched == nil {
			return nil, "", usageError{fmt.Errorf("未找到命令 %q", strings.Join(args, " "))}
		}
		current = matched
		parts = append(parts, matched.Name())
	}
	return current, strings.Join(parts, " "), nil
}

func targetAvailability(root *cobra.Command, targetPath, platformType string, rules []string) string {
	if targetPath == "" {
		return ""
	}
	current := root
	var prefix []string
	for _, segment := range strings.Fields(targetPath) {
		var matched *cobra.Command
		for _, child := range current.Commands() {
			if child.Name() == segment {
				matched = child
				break
			}
		}
		if matched == nil {
			break
		}
		current = matched
		prefix = append(prefix, segment)
		full := strings.Join(prefix, " ")
		if platformType == "mlops" && wiseRecOnly(current) {
			return "unsupported"
		}
		if localstate.Denied(full, rules) {
			return "disabled"
		}
	}
	return ""
}

func writeTree(out io.Writer, root *cobra.Command, paths localstate.Paths, cfg localstate.Config, opts treeOptions) error {
	if child, _, err := root.Find([]string{"yaml"}); err == nil {
		child.Hidden = cfg.Profile().PlatformType == "wiserec"
	}
	target, targetPath, err := resolveTreeTarget(root, opts.Args)
	if err != nil {
		return err
	}
	textOut := out
	if opts.IsAgentOut {
		textOut = io.Discard
	}
	style, restore := output.BeginTreeColor(textOut)
	if restore != nil {
		defer restore()
	}

	var envValue any
	var platformType string
	var rules []string
	var showAllBusiness bool

	profile, err := cfg.RequireProfile()
	if err != nil {
		if !opts.All {
			return errors.New("当前会话尚未绑定环境，请先执行 ml env use <环境名>，或运行 ml tree --all 查看全部命令")
		}
		fmt.Fprintln(textOut, "当前环境：未绑定（会话模式）")
	} else {
		envValue = profile.Name
		platformType = profile.PlatformType
		fmt.Fprintf(textOut, "当前环境：%s · 管理台类型：%s\n", profile.Name, profile.PlatformType)
		creds, err := paths.LoadCredentials(profile, time.Now())
		showAllBusiness = err == nil && creds.HasAdminFlags() && creds.CanQueryAllBusiness()
		if showAllBusiness {
			fmt.Fprintf(textOut, "当前账号权限：%s · 标记“支持 -A”的命令可使用 --all-business / -A 查全租户\n", creds.AdminRoleLabel())
		}
		if !opts.All {
			fmt.Fprintln(textOut, "仅展示当前环境支持的命令；查看全部命令：ml tree --all")
		}
		rules = append([]string(nil), profile.Policy.Deny...)
		if !cfg.Access.Active() || cfg.Access.URL == "" {
			fmt.Fprintln(textOut, "Go 业务命令要求在线权限校验")
		} else if policy := paths.Policy(cfg.Access, profile); policy != nil {
			rules = append(rules, policy.Deny...)
		} else {
			fmt.Fprintln(textOut, "服务端环境策略尚未同步，执行时将实时检查")
		}
	}

	avail := targetAvailability(root, targetPath, platformType, rules)
	var nodes []branch
	if avail != "" && !opts.All {
		nodes = nil
	} else {
		nodes = treeBranches(target, targetPath, platformType, rules, opts.All, showAllBusiness)
	}
	if opts.Search != "" {
		nodes = filterBranchesBySearch(nodes, targetPath, opts.Search)
	}
	maxLevel := effectiveTreeLevel(opts)
	var collapsed int
	if maxLevel > 0 {
		nodes, collapsed = collapseBranches(nodes, 1, maxLevel)
	}

	if opts.IsAgentOut {
		payload := map[string]any{"environment": envValue, "commands": nodes}
		if platformType != "" {
			payload["platform"] = platformType
		}
		if targetPath != "" {
			payload["root"] = targetPath
		}
		return output.JSON(out, payload)
	}

	rootHeader := output.Paint(target.CommandPath(), style.Bold) + "  " + treeSummary(target.Short)
	switch avail {
	case "unsupported":
		rootHeader += "  " + output.Paint("[不支持]", style.Blocked)
	case "disabled":
		rootHeader += "  " + output.Paint("[当前环境禁用]", style.Blocked)
	default:
		if showAllBusiness && target.Flags().Lookup(allBusinessFlag) != nil {
			rootHeader += "  " + output.Paint("支持 -A", style.Supported)
		}
	}
	if _, err := fmt.Fprintln(textOut, rootHeader); err != nil {
		return err
	}

	if avail != "" && !opts.All {
		_, err := fmt.Fprintln(textOut, output.Paint(fmt.Sprintf("当前环境不支持或已禁用命令 %s，可加 --all 查看", target.CommandPath()), style.Dim))
		return err
	}
	if len(nodes) == 0 && opts.Search != "" {
		_, err := fmt.Fprintln(textOut, output.Paint(fmt.Sprintf("未找到匹配 %q 的命令，可尝试更短关键词或加 --all 查看全部命令", opts.Search), style.Dim))
		return err
	}
	if err := printBranches(textOut, "", nodes, style); err != nil {
		return err
	}
	return writeTreeFooter(textOut, target, targetPath, nodes, maxLevel, collapsed, opts.Search, style)
}

func writeTreeFooter(out io.Writer, target *cobra.Command, targetPath string, nodes []branch, maxLevel, collapsed int, search string, style output.TreeStyle) error {
	switch {
	case collapsed > 0:
		_, err := fmt.Fprintf(out, "\n%s\n%s\n",
			output.Paint(fmt.Sprintf("已展示前 %d 层（已折叠 %d 个深层子命令）", maxLevel, collapsed), style.Dim),
			output.Paint("提示：ml tree <命令> 展开子树 · ml tree -s <关键词> 搜索 · ml tree -l 0 展开全部", style.Dim),
		)
		return err
	case search != "":
		_, err := fmt.Fprintf(out, "\n%s\n",
			output.Paint(fmt.Sprintf("共匹配 %d 个命令节点（关键词：%s）", countBranches(nodes), search), style.Dim),
		)
		return err
	case targetPath == "":
		_, err := fmt.Fprintf(out, "\n%s\n",
			output.Paint(fmt.Sprintf("共 %d 个命令节点 · 提示：ml tree <命令> 查看子树 · ml tree -s <关键词> 搜索 · ml tree -l 2 限制层数", countBranches(nodes)), style.Dim),
		)
		return err
	case len(nodes) > 0:
		_, err := fmt.Fprintf(out, "\n%s\n",
			output.Paint(fmt.Sprintf(`提示：运行 "%s <command> --help" 查看子命令的详细用法`, target.CommandPath()), style.Dim),
		)
		return err
	default:
		_, err := fmt.Fprintf(out, "\n%s\n",
			output.Paint(fmt.Sprintf(`提示：运行 "%s --help" 查看详细用法`, target.CommandPath()), style.Dim),
		)
		return err
	}
}

func treeBranches(cmd *cobra.Command, path, platformType string, rules []string, all, showAllBusiness bool) []branch {
	var branches []branch
	commands := cmd.Commands()
	if path == "" {
		order := map[string]int{
			"kb": -4, "message": -3, "wiki": -2, "context": -1, "upgrade": 0, "login": 1, "logout": 2, "tree": 3, "history": 4,
			"auth": 5, "access": 6, "business": 7, "env": 8, "user": 9, "component-pkg": 10,
			"mtp": 11, "model-build": 12, "train": 13, "sample-task": 14, "data-task": 15,
			"model-publish": 16, "model": 17, "resource": 18, "deployment": 19, "algorithm": 20, "dataset": 21,
			"service": 22, "lm-service": 23, "mep-cluster": 24, "featureset": 25, "feature-task": 26, "quality": 27,
			"jupyter": 28, "webstudio": 29,
		}
		commands = slices.Clone(commands)
		slices.SortStableFunc(commands, func(left, right *cobra.Command) int {
			return order[left.Name()] - order[right.Name()]
		})
	}
	for _, child := range commands {
		if child.Name() == "help" || child.Hidden || !child.IsAvailableCommand() {
			continue
		}
		childPath := strings.TrimSpace(path + " " + child.Name())
		blocked := localstate.Denied(childPath, rules)
		unsupported := platformType == "mlops" && wiseRecOnly(child)
		if (blocked || unsupported) && !all {
			continue
		}
		children := treeBranches(child, childPath, platformType, rules, all, showAllBusiness)
		if !child.Runnable() && len(children) == 0 {
			continue
		}
		node := branch{Name: child.Name(), Summary: treeSummary(child.Short), Children: children}
		if unsupported {
			node.Availability = "unsupported"
		} else if blocked {
			node.Availability = "disabled"
		} else if showAllBusiness && child.Flags().Lookup(allBusinessFlag) != nil {
			node.AllBusiness = true
		}
		branches = append(branches, node)
	}
	return branches
}

func filterBranchesBySearch(branches []branch, parentPath, query string) []branch {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return branches
	}
	var filtered []branch
	for _, node := range branches {
		fullPath := strings.TrimSpace(parentPath + " " + node.Name)
		if strings.Contains(strings.ToLower(fullPath), q) || strings.Contains(strings.ToLower(node.Summary), q) {
			filtered = append(filtered, node)
			continue
		}
		children := filterBranchesBySearch(node.Children, fullPath, query)
		if len(children) > 0 {
			node.Children = children
			filtered = append(filtered, node)
		}
	}
	return filtered
}

func collapseBranches(branches []branch, depth, maxLevel int) ([]branch, int) {
	if maxLevel <= 0 {
		return branches, 0
	}
	result := make([]branch, 0, len(branches))
	collapsed := 0
	for _, node := range branches {
		if depth >= maxLevel && len(node.Children) > 0 {
			hidden := countBranches(node.Children)
			node.Children = nil
			node.Collapsed = hidden
			collapsed += hidden
		} else if len(node.Children) > 0 {
			children, subCollapsed := collapseBranches(node.Children, depth+1, maxLevel)
			node.Children = children
			collapsed += subCollapsed
		}
		result = append(result, node)
	}
	return result, collapsed
}

func countBranches(branches []branch) int {
	total := 0
	for _, node := range branches {
		total += 1 + countBranches(node.Children)
	}
	return total
}

func printBranches(out io.Writer, indent string, branches []branch, style output.TreeStyle) error {
	for index, node := range branches {
		stem, next := "├── ", "│   "
		if index == len(branches)-1 {
			stem, next = "└── ", "    "
		}
		label := output.Paint(node.Name, style.Command) + "  " + node.Summary
		switch node.Availability {
		case "unsupported":
			label += "  " + output.Paint("[不支持]", style.Blocked)
		case "disabled":
			label += "  " + output.Paint("[当前环境禁用]", style.Blocked)
		default:
			if node.AllBusiness {
				label += "  " + output.Paint("支持 -A", style.Supported)
			}
		}
		if node.Collapsed > 0 {
			label += "  " + output.Paint(fmt.Sprintf("[+%d 个子命令]", node.Collapsed), style.Dim)
		}
		if _, err := fmt.Fprintln(out, output.Paint(indent+stem, style.Dim)+label); err != nil {
			return err
		}
		if err := printBranches(out, indent+next, node.Children, style); err != nil {
			return err
		}
	}
	return nil
}

func treeSummary(summary string) string {
	summary, _, _ = strings.Cut(summary, "；")
	summary = strings.TrimSpace(summary)
	for summary != "" {
		last := []rune(summary)
		closing := last[len(last)-1]
		if !unicode.IsPunct(closing) {
			break
		}
		end := string(last[:len(last)-1])
		opening := map[rune]string{'）': "（", ')': "("}[closing]
		if opening != "" {
			if index := strings.LastIndex(end, opening); index >= 0 {
				summary = strings.TrimSpace(strings.TrimRight(end[:index], " ") + "，" + end[index+len(opening):])
				continue
			}
		}
		summary = strings.TrimSpace(end)
	}
	return summary
}
