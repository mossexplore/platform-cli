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

type branch struct {
	Name         string   `json:"name"`
	Summary      string   `json:"summary"`
	Availability string   `json:"availability,omitempty"`
	AllBusiness  bool     `json:"allBusiness,omitempty"`
	Children     []branch `json:"children,omitempty"`
}

func writeTree(out io.Writer, root *cobra.Command, paths localstate.Paths, cfg localstate.Config, all bool) error {
	textOut := out
	if output.IsAgent(out) {
		textOut = io.Discard
	}
	profile, err := cfg.RequireProfile()
	if err != nil {
		if !all {
			return errors.New("当前会话尚未绑定环境，请先执行 ml env use <环境名>，或运行 ml tree --all 查看全部命令")
		}
		fmt.Fprintln(textOut, "当前环境：未绑定（会话模式）")
		if _, err := fmt.Fprintln(textOut, root.Name()+"  "+treeSummary(root.Short)); err != nil {
			return err
		}
		nodes := treeBranches(root, "", "", nil, true, false)
		if output.IsAgent(out) {
			return output.JSON(out, map[string]any{"environment": nil, "commands": nodes})
		}
		return printBranches(out, "", nodes)
	}
	fmt.Fprintf(textOut, "当前环境：%s · 管理台类型：%s\n", profile.Name, profile.PlatformType)
	creds, err := paths.LoadCredentials(profile, time.Now())
	showAllBusiness := err == nil && creds.HasAdminFlags() && creds.CanQueryAllBusiness()
	if showAllBusiness {
		fmt.Fprintf(textOut, "当前账号权限：%s · 标记“支持 -A”的列表命令可使用 --all-business / -A 查全租户\n", creds.AdminRoleLabel())
	}
	if !all {
		fmt.Fprintln(textOut, "仅展示当前环境支持的命令；查看全部命令：ml tree --all")
	}
	rules := append([]string(nil), profile.Policy.Deny...)
	if !cfg.Access.Active() || cfg.Access.URL == "" {
		fmt.Fprintln(textOut, "Go 业务命令要求在线权限校验")
	} else if policy := paths.Policy(cfg.Access, profile); policy != nil {
		rules = append(rules, policy.Deny...)
	} else {
		fmt.Fprintln(textOut, "服务端环境策略尚未同步，执行时将实时检查")
	}
	if _, err := fmt.Fprintln(textOut, root.Name()+"  "+treeSummary(root.Short)); err != nil {
		return err
	}
	nodes := treeBranches(root, "", profile.PlatformType, rules, all, showAllBusiness)
	if output.IsAgent(out) {
		return output.JSON(out, map[string]any{"environment": profile.Name, "platform": profile.PlatformType, "commands": nodes})
	}
	return printBranches(out, "", nodes)
}

func treeBranches(cmd *cobra.Command, path, platformType string, rules []string, all, showAllBusiness bool) []branch {
	var branches []branch
	commands := cmd.Commands()
	if path == "" {
		order := map[string]int{"kb": -1, "context": 0, "login": 1, "logout": 2, "tree": 3, "history": 4, "auth": 5, "access": 6, "business": 7, "env": 8, "user": 9, "mtp": 11, "model-build": 12, "train": 13, "sample-task": 14, "data-task": 15, "model": 16, "resource": 17, "deployment": 18, "algorithm": 19, "dataset": 20, "service": 21, "featureset": 22, "feature-task": 23, "quality": 24, "jupyter": 25, "webstudio": 26}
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

func printBranches(out io.Writer, indent string, branches []branch) error {
	for index, node := range branches {
		stem, next := "├── ", "│   "
		if index == len(branches)-1 {
			stem, next = "└── ", "    "
		}
		label := node.Name + "  " + node.Summary
		switch node.Availability {
		case "unsupported":
			label += "  [不支持]"
		case "disabled":
			label += "  [当前环境禁用]"
		default:
			if node.AllBusiness {
				label += "  支持 -A"
			}
		}
		if _, err := fmt.Fprintln(out, indent+stem+label); err != nil {
			return err
		}
		if err := printBranches(out, indent+next, node.Children); err != nil {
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
