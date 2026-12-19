package command

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/spf13/cobra"
)

const WikiInstallWorkerArg = "--internal-wiki-install-worker"
const wikiInstallNotice = "安装wiki-cli需要大概2分钟，请耐心等待"

func (r *wikiResult) addInstallInfo(cfg localstate.WikiSettings) {
	if !cfg.Install.Enabled() {
		return
	}
	r.InstallAvailable = true
	r.RecommendedVersion = cfg.Install.Version
	if cmp, ok := localstate.CompareWikiVersions(r.InstalledVersion, r.RecommendedVersion); ok {
		upgrade := cmp < 0
		r.UpgradeAvailable = &upgrade
	}
}

var installStatuses = EnumSpec{
	{Code: "install_success", Label: "wiki-cli 安装并验证成功"},
	{Code: "already_installed", Label: "已安装目标版本或更高版本，未执行安装"},
	{Code: "confirmation_required", Label: "需要用户确认后加 --yes 执行"},
	{Code: "cancelled", Label: "已取消安装"},
	{Code: "install_failed", Label: "安装失败，已停止后续步骤"},
}

// Only fixed step identifiers cross the console boundary. Never relay npm logs.
var installFailures = EnumSpec{
	{Code: "configuration", Label: "未配置自动安装所需的市场地址"},
	{Code: "platform", Label: "自动安装需要 Windows"},
	{Code: "version_check", Label: "无法确认当前版本或安装状态已变化"},
	{Code: "console", Label: "无法启动安装窗口或窗口已关闭"},
	{Code: "prerequisites", Label: "请检查 Node.js、npm、npx 和 PATH"},
	{Code: "market_install", Label: "安装市场插件失败"},
	{Code: "market_config", Label: "配置市场插件失败"},
	{Code: "uninstall_legacy", Label: "卸载旧包失败"},
	{Code: "install", Label: "安装 wiki-cli 失败"},
	{Code: "verify", Label: "未检测到目标版本，请检查安装结果和 PATH"},
	{Code: "timeout", Label: "安装超时"},
}

type installStep struct {
	id, title, program string
	args               []string
}

func wikiInstallPlan(g *localstate.WikiInstall, current string) []installStep {
	scope := "@aimarket:registry=" + g.MarketRegistry
	steps := []installStep{
		{"market_install", "安装市场插件", "npm", []string{"install", "@aimarket/agentcenter", "-g", "--" + scope}},
		{"market_config", "配置市场插件", "npm", []string{"config", "set", scope}},
	}
	before, known := localstate.CompareWikiVersions(current, g.LegacyBeforeVersion)
	target, _ := localstate.CompareWikiVersions(g.Version, g.LegacyBeforeVersion)
	if known && before < 0 && target >= 0 {
		steps = append(steps, installStep{"uninstall_legacy", "卸载旧版 wiki-cli", "npm", []string{"uninstall", "-g", "wiki-cli"}})
	}
	return append(steps, installStep{"install", "安装 wiki-cli", "npx", []string{"--yes", "@aimarket/agentcenter", "cli", "add", "wiki-cli@" + g.Version}})
}

// The installer always probes the newly resolved wiki on PATH, not a cached executable.
func executeWikiInstall(ctx context.Context, out io.Writer, g *localstate.WikiInstall, current string, run func(context.Context, installStep) error, verify func(context.Context) string) string {
	steps := wikiInstallPlan(g, current)
	fmt.Fprintln(out, wikiInstallNotice)
	for i, s := range steps {
		if ctx.Err() != nil {
			return "timeout"
		}
		fmt.Fprintf(out, "\n[%d/%d] %s\n%s %s\n", i+1, len(steps)+1, s.title, s.program, strings.Join(s.args, " "))
		err := run(ctx, s)
		if ctx.Err() != nil {
			return "timeout"
		}
		if err != nil {
			return s.id
		}
	}
	fmt.Fprintf(out, "\n[%d/%d] 验证安装结果\nwiki -v\n", len(steps)+1, len(steps)+1)
	version := verify(ctx)
	if ctx.Err() != nil {
		return "timeout"
	}
	if version != g.Version {
		return "verify"
	}
	fmt.Fprintln(out, "wiki version", version)
	return ""
}

type installResult struct {
	Status        string            `json:"status"`
	FailedStep    string            `json:"failed_step,omitempty"`
	Message       string            `json:"message"`
	Installed     *bool             `json:"installed"`
	Version       string            `json:"installed_version,omitempty"`
	Target        string            `json:"recommended_version,omitempty"`
	Authenticated *bool             `json:"authenticated"`
	Duration      int64             `json:"duration_seconds"`
	InstallURL    string            `json:"install_url,omitempty"`
	Verify        string            `json:"verify_command"`
	Fields        map[string]string `json:"fields,omitempty"`
}

func installFailureText(url string) string {
	if url == "" {
		return "请联系内部工具管理员获取手动安装指导。"
	}
	return "请查阅安装指导，手动完成安装：\n" + url
}

func newWikiInstall(paths func() (localstate.Paths, error)) *cobra.Command {
	cmd := &cobra.Command{Use: "install", Short: "安装或重新安装 wiki-cli", Args: positional(0),
		Long:    "在 Windows 独立窗口安装或重新安装 wiki-cli。\n\n需要 Node.js、npm 和 npx。确认后会全局安装市场插件、设置 npm 的 @aimarket 源，并在跨越包名变更边界时卸载旧包。安装失败时停止并提示手动安装。\n\n已安装同版时默认跳过，不自动降级。安装后请按需登录。",
		Example: "# 首次安装或升级\nml wiki install\n\n# 重新安装当前目标版本\nml wiki install --reinstall"}
	reinstall := cmd.Flags().Bool("reinstall", false, "重新执行同版本安装")
	yes := cmd.Flags().Bool("yes", false, "跳过安装确认，非交互安装时须先获得用户同意")
	outputFlag(cmd)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		format, _ := cmd.Flags().GetString("output")
		if format != "" && format != "table" && format != "json" {
			return usageError{fmt.Errorf("输出格式无效")}
		}
		p, err := paths()
		if err != nil {
			return err
		}
		cfg, err := p.WikiSettings()
		if err != nil {
			return err
		}
		start := time.Now()
		result := installWiki(cmd, cfg, *reinstall, *yes, launchWikiInstall)
		if cmd.Context().Err() != nil {
			return cmd.Context().Err()
		}
		result.Duration = int64(time.Since(start).Seconds())
		result.Verify = "ml wiki status"
		result.Message = installStatuses.Label(result.Status)
		if result.Status == "install_failed" {
			result.InstallURL = cfg.InstallURL
			result.Message += "，" + installFailures.Label(result.FailedStep)
			if cfg.InstallURL == "" {
				result.Message += "。" + installFailureText("")
			}
		}
		if format == "json" {
			if agentMode(cmd) {
				result.Fields = map[string]string{"status": installStatuses.FieldDescForValues("安装状态", []string{result.Status})}
				if result.FailedStep != "" {
					result.Fields["failed_step"] = installFailures.FieldDescForValues("失败步骤", []string{result.FailedStep})
				}
			}
			if err := output.JSON(cmd.OutOrStdout(), result); err != nil {
				return err
			}
		} else {
			fmt.Fprintln(cmd.OutOrStdout(), result.Message)
			if result.InstallURL != "" {
				fmt.Fprintln(cmd.OutOrStdout(), installFailureText(result.InstallURL))
			}
			if result.Status != "cancelled" {
				fmt.Fprintln(cmd.OutOrStdout(), "检查安装与认证状态：ml wiki status")
			}
		}
		if result.Status != "install_success" && result.Status != "already_installed" {
			return silentExit(1)
		}
		return nil
	}
	return cmd
}

type wikiLauncher func(context.Context, *localstate.WikiInstall, string) string

func installWiki(cmd *cobra.Command, cfg localstate.WikiSettings, reinstall, yes bool, launch wikiLauncher) installResult {
	r := installResult{Status: "install_failed"}
	g := cfg.Install
	if !g.Enabled() {
		r.FailedStep = "configuration"
		return r
	}
	r.Target = g.Version
	ctx := cmd.Context()
	pre := runWiki(ctx, "install", "", cfg)
	current := pre.InstalledVersion
	if pre.Status != "not_installed" {
		cmp, ok := localstate.CompareWikiVersions(current, g.Version)
		if !ok {
			r.FailedStep = "version_check"
			return r
		}
		if cmp > 0 || (cmp == 0 && !reinstall) {
			r.Status = "already_installed"
			r.Version = current
			r.Installed = pre.Installed
			return r
		}
	}
	if !yes {
		if agentMode(cmd) || cmd.Flags().Changed("output") && cmd.Flags().Lookup("output").Value.String() == "json" {
			r.Status = "confirmation_required"
			return r
		}
		prompt := "将全局安装市场插件并设置 npm 的 @aimarket 源"
		for _, s := range wikiInstallPlan(g, current) {
			if s.id == "uninstall_legacy" {
				prompt += "，并卸载旧版 wiki-cli"
			}
		}
		ok, err := approve(cmd, prompt+"。确认安装 wiki-cli "+g.Version+"？")
		if err != nil || !ok {
			r.Status = "cancelled"
			return r
		}
	}
	if ctx.Err() != nil {
		r.Status = "cancelled"
		return r
	}
	if step := launch(ctx, g, current); step != "" {
		r.FailedStep = step
		return r
	}
	post := runWiki(ctx, "status", "", cfg)
	if post.InstalledVersion != g.Version {
		r.FailedStep = "verify"
		return r
	}
	r.Status = "install_success"
	r.Version = post.InstalledVersion
	r.Installed = post.Installed
	r.Authenticated = post.Authenticated
	return r
}
