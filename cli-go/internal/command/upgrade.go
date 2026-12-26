package command

import (
	"fmt"
	"strconv"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/mossexplore/platform-cli/cli-go/internal/updater"
	"github.com/spf13/cobra"
)

func newUpgrade(options Options, load loadConfig) *cobra.Command {
	var check, diagnose, force bool
	cmd := &cobra.Command{
		Use: "upgrade", Short: "检查并升级 WiseRec CLI", Args: maximumArgs(0),
		Long:    "检查并升级 WiseRec CLI。\n\n请先登录并选择业务。--diagnose 下载推荐版本到临时目录，检查文件头和传输完整性后清理，不启动安装。自动安装仅支持 Windows x64 的 MSI 安装，需在安装窗口手动同意使用协议。安装会替换 wiserec-platform 目录并更新 /ml 快捷命令。",
		Example: "# 仅检查更新\nml upgrade --check\n\n# 诊断推荐版本的下载\nml upgrade --diagnose\n\n# 强制重新安装推荐版本\nml upgrade --force",
		RunE: func(cmd *cobra.Command, _ []string) error {
			paths, cfg, err := load()
			if err != nil {
				return err
			}
			session := platform.Session{Paths: paths, Config: cfg, CLIVersion: options.Version}
			if diagnose {
				return diagnoseUpgrade(cmd, session)
			}
			result, err := updater.Run(cmd.Context(), session, cmd.OutOrStdout(), check, force, agentMode(cmd))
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
	cmd.Flags().BoolVar(&diagnose, "diagnose", false, "诊断升级包下载，不启动安装")
	cmd.Flags().BoolVar(&force, "force", false, "重新下载并允许同版本重装，禁止降级")
	cmd.MarkFlagsMutuallyExclusive("check", "diagnose", "force")
	return cmd
}

func diagnoseUpgrade(cmd *cobra.Command, session platform.Session) error {
	info, err := session.LatestVersion(cmd.Context())
	if err != nil {
		return err
	}
	report, problem := platform.DiagnoseUpgrade(cmd.Context(), info)
	if agentMode(cmd) {
		result := map[string]any{"current_version": info.Current, "recommended_version": info.Recommended, "status": "diagnosed", "download": report}
		if problem != nil {
			result["status"] = "failed"
			result["error"] = map[string]any{"code": "UPGRADE_DIAGNOSIS_FAILED", "message": problem.Error(), "retryable": false}
		}
		if err := agentResult(cmd, result); err != nil {
			return err
		}
		return problem
	}
	fields := output.Fields{{Key: "当前版本", Value: info.Current}, {Key: "推荐版本", Value: info.Recommended}}
	if report.Protocol != "" {
		fields = append(fields, output.Field{Key: "下载协议", Value: report.Protocol}, output.Field{Key: "代理来源", Value: report.Proxy},
			output.Field{Key: "重定向次数", Value: strconv.Itoa(report.Redirects)})
	}
	if report.HTTP != 0 {
		length := "未知"
		if report.Length >= 0 {
			length = fmt.Sprintf("%d 字节", report.Length)
		}
		header := "未检查"
		if report.HeaderOK {
			header = "匹配"
		} else if report.HTTP == 200 && report.Kind != "" {
			header = "未通过"
		}
		fields = append(fields, output.Fields{
			{Key: "HTTP 状态码", Value: strconv.Itoa(report.HTTP)},
			{Key: "Content-Type", Value: report.ContentType},
			{Key: "Content-Encoding", Value: report.Encoding},
			{Key: "声明长度", Value: length},
			{Key: "已读数据", Value: fmt.Sprintf("%d 字节", report.Received)},
			{Key: "响应类型", Value: report.Kind},
			{Key: "MSI 文件头", Value: header},
		}...)
		if report.OBSCode != "" {
			fields = append(fields, output.Field{Key: "OBS 错误码", Value: report.OBSCode})
		}
	}
	conclusion := "下载完成，文件头匹配，未安装"
	if problem != nil {
		conclusion = "下载诊断失败，未安装"
	}
	fields = append(fields, output.Field{Key: "诊断结果", Value: conclusion})
	if err := fields.Table(cmd.OutOrStdout()); err != nil {
		return err
	}
	return problem
}
