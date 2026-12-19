package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"time"
	"unicode"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/spf13/cobra"
)

var wikiStatuses = EnumSpec{
	{Code: "ready", Label: "已安装且已认证"},
	{Code: "success", Label: "读取成功"},
	{Code: "logged_out", Label: "已清除本机 wiki-cli 登录凭据"},
	{Code: "logout_unconfirmed", Label: "无法确认退出结果，请执行 ml wiki status 检查登录状态"},
	{Code: "unsupported_url", Label: "不支持此文档地址"},
	{Code: "not_installed", Label: "未找到 wiki-cli，请安装或检查 PATH"},
	{Code: "not_authenticated", Label: "未认证，请执行 ml wiki login"},
	{Code: "login_unavailable", Label: "无法打开独立登录窗口，请在本机执行 wiki auth login"},
	{Code: "login_incomplete", Label: "登录窗口已退出，尚未完成认证"},
	{Code: "login_timeout", Label: "等待登录超时，请执行 ml wiki status 确认状态"},
	{Code: "invalid_cli", Label: "无法识别 wiki-cli，请检查同名程序"},
	{Code: "auth_unknown", Label: "无法确认登录状态，请检查 wiki auth status"},
	{Code: "execution_error", Label: "wiki-cli 执行失败或超时"},
	{Code: "read_failed", Label: "读取文档失败，请检查访问权限、登录状态、地址和网络"},
	{Code: "invalid_content", Label: "未获取到有效的 Wiki 文档正文"},
}

func newWiki(paths func() (localstate.Paths, error)) *cobra.Command {
	group := &cobra.Command{Use: "wiki", Short: "查阅内网 Wiki 文档"}
	status := &cobra.Command{Use: "status", Short: "检查 wiki-cli 安装和登录状态", Args: positional(0)}
	get := &cobra.Command{Use: "get URL", Short: "读取内网 Wiki 文档正文", Args: positional(1),
		Long:        "读取内网 Wiki 文档正文。\n\n需要本机安装并登录 wiki-cli，当前 Wiki 账号须有文档访问权限。命令会自动检查安装和登录状态。",
		Example:     "# 阅读文档正文\nml wiki get URL\n\n# 获取文档的结构化结果\nml wiki get URL -o json",
		Annotations: map[string]string{"text_output": "true"}}
	login := &cobra.Command{Use: "login", Short: "打开独立窗口登录 wiki-cli", Args: positional(0),
		Long: "打开独立窗口登录 wiki-cli。\n\n已认证时直接返回。未认证时请在 Windows 登录窗口中输入工号和密码。每 3 秒检查一次认证状态，默认最多等待 300 秒。无法弹窗时请在本机执行 wiki auth login。"}
	logout := &cobra.Command{Use: "logout", Short: "清除本机 wiki-cli 登录凭据", Args: positional(0),
		Long: "清除本机 wiki-cli 登录凭据。\n\n退出后再次读取内网 Wiki 需要重新认证。此操作不影响 WiseRec 平台登录状态。"}
	guide := wikiGuideCommand()
	reinstall := guide.Flags().Bool("reinstall", false, "展示重新安装步骤，不执行安装或卸载")
	for _, leaf := range []*cobra.Command{status, get, guide, login, logout} {
		outputFlag(leaf)
		leaf.RunE = func(cmd *cobra.Command, args []string) error {
			format, _ := cmd.Flags().GetString("output")
			if format == "" && !cmd.Flags().Changed("output") {
				format = "table"
			}
			expected := "table"
			if cmd == guide || cmd == get {
				expected = "text"
			}
			if format != "json" && format != expected {
				return usageError{errors.New("输出格式无效")}
			}
			p, err := paths()
			if err != nil {
				return err
			}
			cfg, err := p.WikiSettings()
			if err != nil {
				return err
			}
			target := ""
			if cmd == get {
				target = args[0]
				ok, err := cfg.Supports(target)
				if err != nil {
					return usageError{err}
				}
				if !ok {
					return writeWiki(cmd, format, wikiResult{Status: "unsupported_url"})
				}
			}
			result := runWiki(cmd.Context(), cmd.Name(), target, cfg)
			if cmd.Context().Err() != nil {
				return cmd.Context().Err()
			}
			result.addInstallInfo(cfg)
			if cmd == guide {
				return writeWikiGuide(cmd, format, buildWikiGuide(result, cfg, *reinstall))
			}
			return writeWiki(cmd, format, result)
		}
		group.AddCommand(leaf)
	}
	return group
}

type wikiResult struct {
	LoginPerformed     *bool             `json:"login_performed,omitempty"`
	InstalledVersion   string            `json:"installed_version,omitempty"`
	RecommendedVersion string            `json:"recommended_version,omitempty"`
	UpgradeAvailable   *bool             `json:"upgrade_available"`
	GuideAvailable     bool              `json:"install_guide_available"`
	Status             string            `json:"status"`
	Installed          *bool             `json:"installed"`
	Authenticated      *bool             `json:"authenticated"`
	InstallURL         string            `json:"install_url,omitempty"`
	URL                string            `json:"url,omitempty"`
	Title              string            `json:"title,omitempty"`
	Type               string            `json:"document_type,omitempty"`
	Updated            string            `json:"last_update_time,omitempty"`
	Content            string            `json:"content,omitempty"`
	Fields             map[string]string `json:"fields,omitempty"`
}

// Preserve line breaks without letting document text emit terminal controls.
func wikiText(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, value)
}

func writeWiki(cmd *cobra.Command, format string, r wikiResult) error {
	out := cmd.OutOrStdout()
	label := wikiStatuses.Label(r.Status)
	failed := r.Status != "ready" && r.Status != "success" && r.Status != "logged_out"
	if format == "json" {
		if agentMode(cmd) {
			r.Fields = map[string]string{"status": wikiStatuses.FieldDescForValues("Wiki 状态", []string{r.Status})}
		}
		if err := output.JSON(out, r); err != nil {
			return err
		}
	} else if r.Status == "success" {
		if r.Title != "" {
			fmt.Fprintln(out, wikiText(r.Title))
		}
		fmt.Fprintln(out, r.URL)
		_, err := fmt.Fprintln(out, wikiText(r.Content))
		return err
	} else {
		fields := output.Fields{{Key: "wiki-cli", Value: label}}
		if r.InstalledVersion != "" {
			fields = append(fields, output.Field{Key: "已安装版本", Value: r.InstalledVersion})
		}
		if r.RecommendedVersion != "" {
			fields = append(fields, output.Field{Key: "推荐版本", Value: r.RecommendedVersion})
		}
		if r.GuideAvailable && (r.Status == "not_installed" || r.Status == "invalid_cli" || (r.UpgradeAvailable != nil && *r.UpgradeAvailable)) {
			fields = append(fields, output.Field{Key: "查看安装步骤", Value: "ml wiki install-guide"})
		}
		if r.InstallURL != "" {
			fields = append(fields, output.Field{Key: "安装指南", Value: r.InstallURL})
		}
		if err := fields.Table(out); err != nil {
			return err
		}
	}
	if failed {
		return silentExit(1)
	}
	return nil
}

// Only non-document commands inspect stderr. Never relay subprocess diagnostics or credentials.
func wikiRun(ctx context.Context, path string, timeout time.Duration, args ...string) (string, error) {
	child, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c := exec.CommandContext(child, path, args...)
	hideWikiProbe(c)
	c.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	c.Stdout = &stdout
	if args[0] != "doc" {
		c.Stderr = &stderr
	}
	err := c.Run()
	if child.Err() != nil {
		return "", child.Err()
	}
	if args[0] != "doc" {
		return stdout.String() + "\n" + stderr.String(), err
	}
	return stdout.String(), err
}

func wikiAuth(ctx context.Context, path string, r *wikiResult) {
	raw, err := wikiRun(ctx, path, 10*time.Second, "auth", "status")
	yes, no := strings.Contains(raw, "已认证"), strings.Contains(raw, "未认证")
	r.Authenticated = nil
	switch {
	case yes == no:
		r.Status = "auth_unknown"
		if err != nil && !yes {
			r.Status = "execution_error"
		}
	case no:
		r.Authenticated = &yes
		r.Status = "not_authenticated"
	case err != nil:
		r.Status = "execution_error"
	default:
		r.Authenticated = &yes
		r.Status = "ready"
	}
}

func runWiki(ctx context.Context, action, target string, cfg localstate.WikiSettings) wikiResult {
	r := wikiResult{Status: "execution_error"}
	if action == "login" {
		r.LoginPerformed = new(bool)
	}
	path, err := exec.LookPath("wiki")
	installed := err == nil
	if errors.Is(err, exec.ErrNotFound) {
		r.Status = "not_installed"
		r.InstallURL = cfg.InstallURL
		r.Installed = &installed
		return r
	}
	if err != nil {
		return r
	}
	raw, err := wikiRun(ctx, path, 10*time.Second, "-v")
	if err != nil {
		return r
	}
	_, suffix, found := strings.Cut(raw, "wiki version")
	if !found {
		r.Status = "invalid_cli"
		return r
	}
	if parts := strings.Fields(suffix); len(parts) > 0 && localstate.ValidWikiVersion(parts[0]) {
		r.InstalledVersion = parts[0]
	}
	r.Installed = &installed
	// Logout must also remove stored credentials after authentication has expired.
	if action == "logout" {
		raw, err := wikiRun(ctx, path, 10*time.Second, "auth", "logout")
		if err != nil {
			return r
		}
		if !strings.Contains(raw, "已清除") {
			r.Status = "logout_unconfirmed"
			return r
		}
		r.Status = "logged_out"
		r.Authenticated = new(bool)
		return r
	}
	wikiAuth(ctx, path, &r)
	if action == "login" && r.Status == "not_authenticated" && ctx.Err() == nil {
		runWikiLogin(ctx, path, time.Duration(cfg.LoginTimeoutSeconds)*time.Second, &r, startWikiConsole)
	}
	if target == "" || r.Status != "ready" {
		return r
	}
	raw, err = wikiRun(ctx, path, 60*time.Second, "doc", "get", target)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
			r.Status = "execution_error"
			return r
		}
		wikiAuth(ctx, path, &r)
		if r.Status == "ready" {
			r.Status = "read_failed"
		}
		return r
	}
	var doc struct {
		Title   string          `json:"title"`
		Type    string          `json:"document_type"`
		Updated json.RawMessage `json:"last_update_time"`
		Content string          `json:"content"`
	}
	if json.Unmarshal([]byte(raw), &doc) != nil || strings.TrimSpace(doc.Content) == "" {
		r.Status = "invalid_content"
		return r
	}
	r.Status = "success"
	r.Title, r.Type, r.Content = doc.Title, doc.Type, doc.Content
	u, _ := url.Parse(target)
	u.ForceQuery = false
	u.RawQuery = ""
	u.Fragment = ""
	r.URL = u.String()
	if updated, ok := recordTime(doc.Updated); ok {
		r.Updated = updated.In(beijing).Format(time.DateTime)
	}
	return r
}
