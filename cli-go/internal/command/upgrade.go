package command

import (
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/mossexplore/platform-cli/cli-go/internal/updater"
	"github.com/spf13/cobra"
)

func newUpgrade(options Options, load loadConfig) *cobra.Command {
	var check, force bool
	cmd := &cobra.Command{
		Use: "upgrade", Short: "检查并升级 WiseRec CLI", Args: maximumArgs(0),
		Long:    "检查并升级 WiseRec CLI。\n\n请先登录并选择业务。自动安装仅支持 Windows x64 的 MSI 安装，需在安装窗口手动同意使用协议。安装会替换 wiserec-platform 目录并更新 /ml 快捷命令。",
		Example: "# 仅检查更新\nml upgrade --check\n\n# 下载并打开安装程序\nml upgrade\n\n# 强制重新安装推荐版本\nml upgrade --force",
		RunE: func(cmd *cobra.Command, _ []string) error {
			paths, cfg, err := load()
			if err != nil {
				return err
			}
			result, err := updater.Run(cmd.Context(), platform.Session{Paths: paths, Config: cfg, CLIVersion: options.Version}, cmd.OutOrStdout(), check, force, agentMode(cmd))
			if err != nil {
				return err
			}
			if agentMode(cmd) {
				return agentResult(cmd, result)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "仅检查更新，不下载或安装")
	cmd.Flags().BoolVar(&force, "force", false, "重新下载并允许同版本重装，禁止降级")
	cmd.MarkFlagsMutuallyExclusive("check", "force")
	return cmd
}
