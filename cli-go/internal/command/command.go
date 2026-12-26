package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/edgelogin"
	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/mossexplore/platform-cli/cli-go/internal/updater"
	"github.com/spf13/cobra"
)

type Options struct {
	Args       []string
	Version    string
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	Paths      func() (localstate.Paths, error)
	KBSettings func() (localstate.KnowledgeBase, error)

	checkShell        func() bool
	confirmControlled func(context.Context, platform.Challenge) (string, error)
}

type usageError struct{ error }

func Run(ctx context.Context, options Options) (code int) {
	if options.Paths == nil {
		options.Paths = localstate.DefaultPaths
		options.KBSettings = func() (localstate.KnowledgeBase, error) {
			paths, err := localstate.DefaultPaths()
			if err != nil {
				return localstate.KnowledgeBase{}, err
			}
			return paths.KBSettings()
		}
	}
	// Older DSH plugins send exactly this argument pair. Keep it out of
	// Cobra's public flags and execute against the same verified session.
	if len(options.Args) == 2 && options.Args[0] == "context" && options.Args[1] == "--json" {
		paths, err := options.Paths()
		if err == nil && paths.Session.Mode == localstate.SessionModeDSH && paths.Session.ID != "" && paths.ValidateSession() == nil {
			options.Args = []string{"context", "-o", "json"}
			options.Paths = func() (localstate.Paths, error) { return paths, nil }
		}
	}
	root := newRoot(options)
	var invocation *historyInvocation
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if err := setupAgent(cmd, args); err != nil {
			return err
		}
		invocation = startHistory(cmd, options)
		return nil
	}
	defer func() { invocation.finish(code, options) }()
	executed, err := root.ExecuteContextC(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			fmt.Fprintln(options.Stderr, "[提示] 已取消操作")
			return 130
		}
		var silent silentExit
		if errors.As(err, &silent) {
			return int(silent)
		}
		_ = output.WriteErrorLine(options.Stderr, err.Error())
		if executed != nil {
			writeAgentError(executed, err)
		}
		var denial *platform.VersionDenial
		if errors.As(err, &denial) && (denial.Code == "CLI_VERSION_TOO_OLD" || denial.Code == "CLI_VERSION_BLOCKED") {
			cmd := executed
			if cmd != nil {
				format := ""
				if cmd.Flags().Changed("output") {
					format, _ = cmd.Flags().GetString("output")
				}
				jsonOutput, _ := cmd.Flags().GetBool("json")
				noInput, _ := cmd.Flags().GetBool("no-input")
				if !agentRequested(cmd) && !jsonOutput && !noInput && !strings.EqualFold(format, "json") {
					updater.Offer(ctx, cmd.InOrStdin(), options.Stdout, options.Stderr, options.Paths, format, options.Version)
				}
			}
		}
		var usage usageError
		if errors.As(err, &usage) {
			writeUsageHint(options.Stderr, executed, err)
			return 2
		}
		if strings.Contains(err.Error(), `unknown command "`) {
			writeUsageHint(options.Stderr, executed, err)
		}
		return 1
	}
	return 0
}

func newRoot(options Options) *cobra.Command {
	root := &cobra.Command{
		Use: "ml", Short: "WiseRec 平台命令行工具",
		Version: options.Version, SilenceErrors: true, SilenceUsage: true,
		DisableSuggestions: true,
	}
	root.PersistentFlags().Bool("agent", false, "输出适合 Agent 的紧凑 JSON")
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetHelpCommand(&cobra.Command{
		Use:   "help [COMMAND]...",
		Short: "查看任意命令的帮助信息",
		Long:  "查看任意命令的详细帮助信息。用法：ml help [COMMAND]...。此命令忽略 --agent。",
		RunE: func(c *cobra.Command, args []string) error {
			target, _, err := c.Root().Find(args)
			if target == nil || err != nil {
				return usageError{fmt.Errorf("未知命令 %q", strings.Join(args, " "))}
			}
			target.InitDefaultHelpFlag()
			return target.Help()
		},
	})
	addCompletionOptions(root)
	root.SetVersionTemplate("ml {{.Version}}\n")
	root.SetArgs(append([]string{}, options.Args...))
	root.SetIn(options.Stdin)
	root.SetOut(options.Stdout)
	root.SetErr(options.Stderr)
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return usageError{err}
	})

	config := func() (localstate.Paths, localstate.Config, error) {
		paths, err := options.Paths()
		if err != nil {
			return localstate.Paths{}, localstate.Config{}, err
		}
		value, err := paths.LoadOrInitializeConfig()
		return paths, value, err
	}

	var contextOutput string
	contextCommand := &cobra.Command{
		Use: "context", Short: "查看当前运行模式及生效配置路径", Args: maximumArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			selected := strings.ToLower(contextOutput)
			if selected != "table" && selected != "json" {
				return usageError{errors.New("output 仅支持 table 或 json")}
			}
			paths, cfg, err := config()
			if err != nil {
				return err
			}
			executable, err := os.Executable()
			if err != nil {
				return errors.New("无法定位 CLI 路径")
			}
			if resolved, err := filepath.EvalSymlinks(executable); err == nil {
				executable = resolved
			}
			session, _, err := paths.LoadSessionState()
			if err != nil {
				return err
			}
			currentEnv := cfg.Current
			if currentEnv == "" {
				currentEnv = "未绑定"
			}
			sessionID, sessionFile := "-", "-"
			if paths.IsSessionIsolated() {
				sessionID = paths.Session.ID
				sessionFile = paths.SessionFile()
			}
			info := contextBusiness(paths, cfg)
			profile := cfg.Profile()
			if paths.IsSessionIsolated() {
				latest, _, err := paths.LoadSessionState()
				if err != nil {
					return err
				}
				if (cfg.Current != "" && session.Current != cfg.Current) ||
					latest.Current != session.Current || !latest.UpdatedAt.Equal(session.UpdatedAt) {
					return errors.New("读取期间当前会话上下文已变化，请重试")
				}
			}
			result := output.Fields{
				{Key: "运行模式", Value: "Go CLI"},
				{Key: "上下文模式", Value: paths.Session.Label()},
				{Key: "会话 ID", Value: sessionID},
				{Key: "当前环境", Value: currentEnv},
				{Key: "环境名称", Value: profile.Alias},
				{Key: "管理台", Value: consoleNames.Label(profile.PlatformType)},
				{Key: "当前业务", Value: info.business},
				{Key: "登录状态", Value: info.login},
				{Key: "登录到期时间", Value: pingTime(info.expiry)},
				{Key: "当前租户", Value: info.tenant},
				{Key: "当前团队", Value: info.team},
				{Key: "CLI 版本", Value: options.Version},
				{Key: "CLI 路径", Value: executable},
				{Key: "配置路径", Value: paths.Config()},
				{Key: "会话文件", Value: sessionFile},
				{Key: "状态目录", Value: paths.Dir},
			}
			if selected == "json" {
				return output.JSON(cmd.OutOrStdout(), result)
			}
			return result.Table(cmd.OutOrStdout())
		},
	}
	contextCommand.Flags().StringVarP(&contextOutput, "output", "o", "table", "结果输出格式")

	var treeAll bool
	var treeLevel int
	var treeSearch string
	tree := &cobra.Command{
		Use:   "tree [COMMAND]...",
		Short: "显示当前环境下可用的命令树",
		Long:  "按层级显示当前环境下可用的命令树。未指定命令路径或 --search 时默认展示前 2 层，传 -l 0 展开全部。",
		Example: "# 默认展示前 2 层命令树\nml tree\n\n" +
			"# 展开 train 模块下的全部子命令\nml tree train\n\n" +
			"# 按关键词搜索与日志相关的命令\nml tree -s 日志\n\n" +
			"# 展开全部层级的完整命令树\nml tree -l 0",
		Args: func(cmd *cobra.Command, args []string) error {
			if treeLevel < 0 {
				return usageError{errors.New("--level 不能小于 0")}
			}
			for _, arg := range args {
				if strings.TrimSpace(arg) == "" {
					return usageError{errors.New("命令路径不能为空白")}
				}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, cfg, err := config()
			if err != nil {
				return err
			}
			return writeTree(cmd.OutOrStdout(), root, paths, cfg, treeOptions{
				Args:       args,
				All:        treeAll,
				Level:      treeLevel,
				LevelSet:   cmd.Flags().Changed("level"),
				Search:     strings.TrimSpace(treeSearch),
				IsAgentOut: output.IsAgent(cmd.OutOrStdout()),
			})
		},
	}
	tree.Flags().IntVarP(&treeLevel, "level", "l", defaultTreeLevel, "展开层级深度（0 表示展开全部），未指定命令路径或 --search 时默认 2")
	setOptionRange(tree, "level", "[x>=0]")
	setOptionNoDefault(tree, "level")
	tree.Flags().StringVarP(&treeSearch, "search", "s", "", "按命令路径或说明关键词筛选（不区分大小写）")
	tree.Flags().BoolVar(&treeAll, "all", false, "显示全部命令并标注当前管理台支持情况与禁用状态")

	showSecrets := false
	var skipPreflight *bool
	login := &cobra.Command{
		Use: "login", Short: "打开 Edge 登录并刷新当前环境的本地认证信息", Long: "打开 Edge 登录并刷新当前环境的本地认证信息。" + edgeLoginHelp, Args: maximumArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			paths, cfg, err := config()
			if err != nil {
				return err
			}
			if _, err := cfg.RequireProfile(); err != nil {
				return err
			}
			if agent, ok := cmd.OutOrStdout().(*output.AgentWriter); ok {
				agent.Environment = cfg.Current
			}
			result, err := edgelogin.Run(cmd.Context(), paths, cfg, *skipPreflight, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "[成功] 登录成功，用户信息如下：")
			fields := output.Fields{
				{Key: "环境", Value: result.Environment},
				{Key: "账号", Value: result.Username},
				{Key: "中文名", Value: loginValue(result.ChineseName)},
				{Key: "部门", Value: loginValue(result.Department)},
				{Key: "权限角色", Value: result.AdminRole},
				{Key: "businessId", Value: loginValue(result.BusinessID)},
			}
			if showSecrets && agentMode(cmd) {
				cookie, csrf := result.Secrets()
				fields = append(fields, output.Field{Key: "cookie", Value: cookie}, output.Field{Key: "csrftoken", Value: csrf})
			}
			if err := fields.Table(cmd.OutOrStdout()); err != nil {
				return err
			}
			if showSecrets && !agentMode(cmd) {
				if err := result.PrintSecrets(cmd.OutOrStdout()); err != nil {
					return err
				}
			}
			startAutoPing(cmd, paths, cfg, options.Version, false)
			maintainSessionFiles(paths)
			return nil
		},
	}
	skipPreflight = addSkipPreflight(login)
	login.Flags().BoolVar(&showSecrets, "show-secrets", false, "登录成功后在终端显示完整 Cookie 和 CSRF Token")

	auth, logout := newAuth(options, config)
	root.AddCommand(newWiki(options.Paths), newMessage(options.Paths))
	root.AddCommand(contextCommand, newUpgrade(options, config), tree, login, logout, auth, newTrain(options, config))
	root.AddCommand(newEnv(options, config), newBusiness(options, config), newUser(options, config), newAccess(options, config), newHistory(options))
	root.AddCommand(newDataset(options, config), newFeatureSet(options, config), newFeatureTask(options, config), newModel(options, config), newModelPublish(options, config))
	root.AddCommand(newMSG(options, config), newMEPCluster(options, config))
	yaml := newYAML(options, config)
	root.AddCommand(yaml)
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if cmd == root {
			yaml.Hidden = yamlProfile(options).PlatformType == "wiserec"
		}
		showHelp(cmd, args)
	})
	root.AddCommand(newComponentPackage(options, config), newService(options, config), newLMService(options, config), newQuality(options, config), newDataTask(options, config), newStudio(options, config), newJupyter(options, config))
	root.AddCommand(newTemplateGroup(options, config, false), newTemplateGroup(options, config, true), newSwanBoard(options, config), newAlgorithm(options, config), newModelBuild(options, config), newSample(options, config))
	if options.KBSettings != nil && needsKBCommands(options.Args) {
		// Execution reports malformed overrides; the packaged command stays discoverable.
		if kb, _ := options.KBSettings(); kb.Enable {
			root.AddCommand(newKB(options, config, kb))
		}
	}
	return root
}

// Only discovery and Wiki commands need the optional local Wiki settings.
func needsKBCommands(args []string) bool {
	args = withoutLeadingAgent(args)
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "kb", "tree", "help", "--help", "-h", "__complete", "__completeNoDesc", "completion":
		return true
	default:
		return false
	}
}

type businessContext struct {
	business, tenant, team, login string
	expiry                        time.Time
}

func contextBusiness(paths localstate.Paths, cfg localstate.Config) businessContext {
	info := businessContext{business: "未绑定", login: "未登录"}
	profile, err := cfg.RequireProfile()
	if err != nil {
		return info
	}
	creds, err := paths.CredentialsFor(profile)
	if err != nil {
		return info
	}
	if expiry, err := creds.Expiry(); err == nil {
		info.expiry = expiry
		info.login = "已过期"
		if time.Now().Before(expiry) {
			info.login = "有效"
		}
	}
	entry, err := paths.SelectedBusinessEntry(creds)
	if err != nil || entry.Selected.BusinessID == "" {
		return info
	}
	info.business = entry.Selected.BusinessID
	if info.login == "有效" {
		_, info.tenant, info.team = businessSelectionNames(entry)
		if entry.Selected.TeamID == "" {
			info.team = "未选择（租户级）"
		} else if info.team == "" {
			info.team = "名称未知"
		}
	}
	return info
}

func maximumArgs(maximum int) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) > maximum {
			return usageError{fmt.Errorf("最多接受 %d 个位置参数", maximum)}
		}
		return nil
	}
}

func loginValue(value string) string {
	if value == "" {
		return "未获取"
	}
	return value
}
