package command

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/edgelogin"
	"github.com/mossexplore/platform-cli/cli-go/internal/keepalive"
	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var consoleNames = EnumSpec{
	{"wiserec", "搜推广工程平台", ""},
	{"mlops", "WiseMLOps平台", ""},
}

func newEnv(options Options, load loadConfig) *cobra.Command {
	env := &cobra.Command{Use: "env", Short: "查看与切换运行环境"}
	list := &cobra.Command{Use: "list", Short: "列出默认可见和已授权的运行环境", Args: positional(0)}
	format := list.Flags().StringP("output", "o", "table", "输出格式为 table 或 json")
	list.RunE = func(cmd *cobra.Command, _ []string) error {
		selected := strings.ToLower(*format)
		if selected != "table" && selected != "json" {
			return usageError{errors.New("output 仅支持 table 或 json")}
		}
		paths, cfg, err := load()
		if err != nil {
			return err
		}
		session := platform.Session{Paths: paths, Config: cfg, CLIVersion: options.Version, Stderr: cmd.ErrOrStderr()}
		statuses, accessErr := session.EnvironmentStatuses(cmd.Context(), accessAuditCommand(options.Args))
		if accessErr != nil {
			_ = output.WriteErrorLine(cmd.ErrOrStderr(), accessErr.Error())
		}
		headers := []string{"当前在用环境", "环境标识", "环境名", "管理台类型", "管理台地址", "状态"}
		rows := []output.Fields{}
		currentRow := -1
		for _, profile := range cfg.Profiles {
			state := statuses[profile.Name]
			if (state == "" || state == "未授权") && !slices.Contains(cfg.DefaultVisibleEnvironments, profile.Name) {
				continue
			}
			switch {
			case errors.Is(accessErr, platform.ErrNoAccess):
				state = "未授权"
			case accessErr != nil:
				state = "授权状态未知"
			case state == "":
				state = "默认可见"
			}
			marker := ""
			if cfg.Current == profile.Name {
				marker = "*"
				currentRow = len(rows)
			}
			platformName := consoleNames.Label(profile.PlatformType)
			row := make(output.Fields, len(headers))
			for i, value := range []string{marker, profile.Name, labelOrID(profile.Alias, profile.Name), platformName, profile.PublicEndpoint(), state} {
				row[i] = output.Field{Key: headers[i], Value: value}
			}
			rows = append(rows, row)
		}
		if len(rows) == 0 && selected == "table" {
			_, err := fmt.Fprintln(cmd.ErrOrStderr(), "[提示] 暂无可展示环境")
			return err
		}
		if agentMode(cmd) {
			v := output.AgentList(rows, map[string]string{
				"当前在用环境": "星号表示当前环境", "环境标识": "环境标识",
				"环境名": "环境名称", "管理台类型": "管理台类型",
				"管理台地址": "管理台地址", "状态": "环境授权状态",
			}, "unpaged", 0, 0, nil)
			columns := make([]agentColumn, len(headers))
			for i, key := range headers {
				columns[i] = agentColumn{Key: key, Title: key}
			}
			v["columns"] = columns
			return agentResult(cmd, v)
		}
		return renderEnvironmentList(cmd, selected, rows, currentRow)
	}
	show := &cobra.Command{Use: "show", Short: "查看当前运行环境", Args: positional(0)}
	show.RunE = func(cmd *cobra.Command, _ []string) error {
		_, cfg, err := load()
		if err != nil {
			return err
		}
		profile, err := cfg.RequireProfile()
		if err != nil {
			return err
		}
		verify := profile.VerifyTLS
		if verify == nil {
			verify = cfg.API.VerifyTLS
		}
		tls := "True"
		if verify != nil && !*verify {
			tls = "False"
		}
		fields := output.Fields{{Key: "name", Value: profile.Name}, {Key: "platform_type", Value: profile.PlatformType},
			{Key: "api_endpoint", Value: profile.PublicEndpoint()}, {Key: "base_url", Value: profile.Origin()},
			{Key: "output_format", Value: profile.Output}, {Key: "verify_ssl", Value: tls}}
		if agentMode(cmd) {
			return agentResult(cmd, map[string]any{"name": profile.Name, "platform_type": profile.PlatformType, "api_endpoint": profile.PublicEndpoint(), "base_url": profile.Origin(), "output_format": profile.Output, "verify_ssl": tls == "True"})
		}
		return fields.Table(cmd.OutOrStdout())
	}
	use := &cobra.Command{
		Use:     "use NAME",
		Short:   "切换当前运行环境",
		Example: "# 切换到指定运行环境（可用 ml env list 查看可用环境标识）\nml env use ENV_NAME",
		Args:    positional(1),
	}
	use.RunE = func(cmd *cobra.Command, args []string) error {
		paths, err := options.Paths()
		if err != nil {
			return err
		}
		if err := paths.ValidateSession(); err != nil {
			return err
		}
		prevCurrent := ""
		if prevCfg, err := paths.LoadOrInitializeConfig(); err == nil {
			prevCurrent = prevCfg.Current
		}
		profile, err := paths.UseEnvironment(args[0])
		if err != nil {
			return err
		}
		cfg, err := paths.LoadOrInitializeConfig()
		if err != nil {
			return err
		}
		cfg.Current = profile.Name
		fmt.Fprintln(cmd.ErrOrStderr(), "[成功] 当前环境已切换为: "+profile.Name)
		finish := func() error {
			if agentMode(cmd) {
				info := contextBusiness(paths, cfg)
				return agentResult(cmd, map[string]string{
					"environment": profile.Name,
					"loginStatus": info.login,
					"businessId":  info.business,
					"tenant":      info.tenant,
				})
			}
			return nil
		}
		syncEnvironment(cmd, paths, cfg, prevCurrent, options)
		return finish()
	}
	env.AddCommand(list, show, use, newConnect(options, load, edgelogin.Run))
	return env
}

func renderEnvironmentList(cmd *cobra.Command, format string, rows []output.Fields, currentRow int) error {
	if format == "json" {
		return output.JSON(cmd.OutOrStdout(), rows)
	}
	headers := make([]string, 0, len(rows[0]))
	for _, field := range rows[0] {
		headers = append(headers, field.Key)
	}
	values := make([][]string, 0, len(rows))
	for _, row := range rows {
		cells := make([]string, 0, len(row))
		for _, field := range row {
			cells = append(cells, field.Value)
		}
		values = append(values, cells)
	}
	return output.HighlightedTable(cmd.OutOrStdout(), headers, values, currentRow)
}

func labelOrID(label, id string) string {
	if label != "" {
		return label
	}
	return id
}

func newUser(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "user", Short: "查看当前登录用户信息"}
	info := &cobra.Command{Use: "info", Short: "查询当前登录用户信息", Args: positional(0)}
	outputFlag(info)
	info.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
		payload, err := api.JSON(cmd.Context(), http.MethodGet, "/ai/user/info", nil, nil)
		if err != nil {
			return err
		}
		if format == "json" {
			return output.JSON(cmd.OutOrStdout(), payload)
		}
		return output.ResultTable(cmd.OutOrStdout(), payload)
	})
	group.AddCommand(info)
	return group
}

func newAccess(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "access", Short: "检查 CLI 在线访问授权"}
	status := &cobra.Command{Use: "status", Short: "实时检查当前平台账号及环境的访问授权", Args: positional(0)}
	diagnose := status.Flags().Bool("diagnose", false, "输出证书来源、请求耗时和 HTTP 状态等诊断信息（隐藏服务地址和凭据）")
	status.RunE = func(cmd *cobra.Command, args []string) error {
		paths, cfg, err := load()
		if err != nil {
			return err
		}
		if _, err := cfg.RequireProfile(); err != nil {
			return err
		}
		if *diagnose {
			fmt.Fprintf(cmd.ErrOrStderr(), "CLI 版本：%s\n配置文件：%s\n证书来源：%s\n", options.Version, paths.Config(), cfg.Access.CASource)
		}
		if !cfg.Access.Active() {
			if agentMode(cmd) {
				return agentResult(cmd, map[string]bool{"enabled": false})
			}
			_, err = fmt.Fprintln(cmd.ErrOrStderr(), "已关闭在线权限检查。")
			return err
		}
		return authorized(options, func() (localstate.Paths, localstate.Config, error) { return paths, cfg, nil },
			func(cmd *cobra.Command, _ []string, _ *platform.API, _ string) error {
				if agentMode(cmd) {
					return agentResult(cmd, map[string]bool{"authorized": true})
				}
				_, err := fmt.Fprintln(cmd.OutOrStdout(), "当前账号已获当前环境访问授权。")
				return err
			})(cmd, args)
	}
	group.AddCommand(status)
	return group
}

func syncEnvironment(cmd *cobra.Command, paths localstate.Paths, cfg localstate.Config, prevCurrent string, options Options) {
	profile := cfg.Profile()
	if paths.IsSessionIsolated() {
		if creds, err := paths.CredentialsFor(profile); err == nil {
			if _, err := paths.SelectedBusiness(creds); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "[提示] 当前会话在环境 %s 下尚未选择业务，请运行 ml business <租户ID>\n", profile.Name)
			}
		}
		if paths.Session.Mode == localstate.SessionModeDSH {
			return
		}
		if prevCurrent == profile.Name {
			prevCurrent = ""
		}
		message, err := keepalive.SyncEnvironment(paths, cfg, prevCurrent, options.Version, cfg.PingEnabled() && canStartPing(cmd, paths))
		switch {
		case errors.Is(err, localstate.ErrLockBusy), errors.Is(err, keepalive.ErrRegistrationPending):
			fmt.Fprintln(cmd.ErrOrStderr(), "[提示] 环境已切换，保活登记待重试：", err)
		case err != nil:
			_ = output.WriteWarningLine(cmd.ErrOrStderr(), "环境已切换，自动保活登记失败： "+err.Error())
		case message != "":
			fmt.Fprintln(cmd.ErrOrStderr(), message)
		}
		return
	}
	if prevCurrent != "" && prevCurrent != profile.Name && fromTerminal(cmd) {
		_ = keepalive.DetachTerminal(paths, prevCurrent)
	}
	startAutoPing(cmd, paths, cfg, options.Version, true)
}
