package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/edgelogin"
	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

type loginFunc func(context.Context, localstate.Paths, localstate.Config, bool, io.Writer) (edgelogin.Summary, error)

type candidate struct {
	Name     string `json:"environment"`
	Alias    string `json:"environmentName"`
	Platform string `json:"platform"`
	Status   string `json:"status"`
}

type matchError struct{ candidates []candidate }

func (e *matchError) Error() string {
	if len(e.candidates) == 0 {
		return "未找到匹配的登录环境，请用 ml env list 核对环境标识"
	}
	var names []string
	for _, c := range e.candidates {
		names = append(names, fmt.Sprintf("%s（%s，%s，%s）", c.Alias, c.Name, c.Platform, c.Status))
	}
	return "匹配多个登录环境，请指定环境标识：" + strings.Join(names, "、")
}

func resolveEnvironment(cmd *cobra.Command, session platform.Session, name, audit string) (string, error) {
	cfg := session.Config
	for _, p := range cfg.Profiles {
		if p.Name == name {
			return p.Name, nil
		}
	}
	core := strings.TrimSpace(strings.TrimSuffix(strings.ToLower(name), "环境"))
	if core == "" {
		return "", &matchError{}
	}
	statuses, err := session.EnvironmentStatuses(cmd.Context(), audit)
	if err != nil && !errors.Is(err, platform.ErrNoAccess) {
		return "", err
	}
	var matches []candidate
	for _, p := range cfg.Profiles {
		alias := labelOrID(p.Alias, p.Name)
		if !strings.Contains(strings.ToLower(alias), core) && !strings.EqualFold(p.Name, core) {
			continue
		}
		status := statuses[p.Name]
		if (status == "" || status == "未授权") && !slices.Contains(cfg.DefaultVisibleEnvironments, p.Name) {
			continue
		}
		if errors.Is(err, platform.ErrNoAccess) {
			status = "未授权"
		} else if status == "" {
			status = "默认可见"
		}
		matches = append(matches, candidate{p.Name, alias, p.PlatformType, status})
	}
	if len(matches) != 1 {
		return "", &matchError{matches}
	}
	return matches[0].Name, nil
}

const edgeLoginHelp = "\n\n打开 Edge 前仅检查目标 TCP 端口能否连接，最多等待 5 秒。首次导航最多等待 15 秒。若 Edge 提示证书异常，请在浏览器中核实处理，人工登录沿用原超时设置。若直连失败但 Edge 可访问同一地址，可加 --skip-preflight。"

func addSkipPreflight(cmd *cobra.Command) *bool {
	return cmd.Flags().Bool("skip-preflight", false, "仅本次跳过 TCP 直连检查，保留 Edge 证书校验和页面超时")
}

func newConnect(options Options, load loadConfig, login loginFunc) *cobra.Command {
	cmd := &cobra.Command{
		Use: "connect [NAME]", Short: "连接登录环境并复用有效登录态",
		Long:    "连接登录环境并复用有效登录态。\n\n省略名称时仅连接当前已绑定环境。指定其他环境时先切换，匹配多个环境时列出候选并保持原环境。未登录或登录已过期时打开 Edge，登录失败后保留已切换的环境。" + edgeLoginHelp,
		Example: "# 连接当前登录环境\nml env connect\n\n# 连接指定环境并查看业务绑定状态\nml env connect ENV_NAME --agent",
		Args:    maximumArgs(1)}
	skipPreflight := addSkipPreflight(cmd)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		paths, cfg, err := load()
		if err != nil {
			return err
		}
		prev := cfg.Current
		if agent, ok := cmd.OutOrStdout().(*output.AgentWriter); ok {
			agent.Environment = prev
		}
		if len(args) > 0 {
			name := strings.TrimSpace(args[0])
			if name == "" {
				return usageError{errors.New("登录环境名称不能为空")}
			}
			target, err := resolveEnvironment(cmd, platform.Session{Paths: paths, Config: cfg, CLIVersion: options.Version, Stderr: cmd.ErrOrStderr()}, name, accessAuditCommand(options.Args))
			if err != nil {
				return err
			}
			if target != prev {
				if _, err = paths.UseEnvironment(target); err != nil {
					return err
				}
				cfg, err = paths.LoadOrInitializeConfig()
				if err != nil {
					return err
				}
				if cfg.Current != target {
					return platform.ErrTargetChanged
				}
				fmt.Fprintln(cmd.ErrOrStderr(), "[成功] 当前环境已切换为: "+target)
				syncEnvironment(cmd, paths, cfg, prev, options)
			}
		}
		profile, err := cfg.RequireProfile()
		if err != nil {
			return err
		}
		if agent, ok := cmd.OutOrStdout().(*output.AgentWriter); ok {
			agent.Environment = profile.Name
		}
		creds, err := paths.LoadCredentials(profile, time.Now())
		reused := err == nil
		if !reused {
			if !errors.Is(err, localstate.ErrAuthRequired) && !errors.Is(err, localstate.ErrAuthExpired) {
				return err
			}
			if _, err = login(cmd.Context(), paths, cfg, *skipPreflight, cmd.ErrOrStderr()); err != nil {
				return err
			}
			creds, err = paths.LoadCredentials(profile, time.Now())
			if err != nil {
				return err
			}
			startAutoPing(cmd, paths, cfg, options.Version, false)
		}
		entry, err := paths.SelectedBusinessEntry(creds)
		if err != nil && !businessMissing(err) {
			return err
		}
		id, tenant := entry.Selected.BusinessID, entry.TenantName()
		current, err := paths.LoadOrInitializeConfig()
		if err != nil {
			return err
		}
		if current.Current != profile.Name {
			return platform.ErrTargetChanged
		}
		alias := labelOrID(profile.Alias, profile.Name)
		if agentMode(cmd) {
			return agentResult(cmd, map[string]any{
				"environment": profile.Name, "environmentName": alias, "environmentChanged": prev != profile.Name,
				"loginStatus": "有效", "loginReused": reused, "username": creds.Username,
				"businessId": id, "tenant": tenant, "ready": id != "",
			})
		}
		return output.Fields{
			{Key: "登录环境", Value: profile.Name}, {Key: "环境名", Value: alias},
			{Key: "账号", Value: creds.Username}, {Key: "登录状态", Value: "有效"},
			{Key: "复用登录", Value: fmt.Sprint(reused)}, {Key: "业务 ID", Value: labelOrID(id, "未绑定")}, {Key: "租户", Value: tenant},
		}.Table(cmd.OutOrStdout())
	}
	return cmd
}
