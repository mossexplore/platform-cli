package command

import (
	"fmt"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/spf13/cobra"
)

func wikiGuideCommand() *cobra.Command {
	return &cobra.Command{Use: "install-guide", Short: "查看 wiki-cli 安装与重装指南", Args: positional(0),
		Long:        "查看 wiki-cli 安装与重装指南。\n\n只检查本机工具并展示适用的 Windows CMD 步骤。请自行逐条执行，安装失败时查阅手动安装指南。",
		Example:     "# 查看适用的安装或升级步骤\nml wiki install-guide\n\n# 查看重新安装步骤\nml wiki install-guide --reinstall",
		Annotations: map[string]string{"text_output": "true"}}
}

func (r *wikiResult) addInstallInfo(cfg localstate.WikiSettings) {
	if cfg.Install == nil || len(cfg.Install.Steps) == 0 {
		return
	}
	r.GuideAvailable = true
	r.RecommendedVersion = cfg.Install.Version
	if cmp, ok := localstate.CompareWikiVersions(r.InstalledVersion, r.RecommendedVersion); ok {
		upgrade := cmp < 0
		r.UpgradeAvailable = &upgrade
	}
}

var guideScenarios = EnumSpec{
	{Code: "first_install", Label: "首次安装，请先确认 PATH 中没有遗漏已安装的工具"},
	{Code: "upgrade", Label: "升级已安装的工具"},
	{Code: "reinstall", Label: "重新安装，若无法覆盖安装请查阅手动指南"},
	{Code: "current", Label: "已安装推荐版本，如需重装请加 --reinstall"},
	{Code: "newer", Label: "已安装更高版本，不建议降级"},
	{Code: "unknown", Label: "无法可靠判断当前版本，请检查工具或参考手动指南"},
	{Code: "manual", Label: "未提供安装步骤，请手动安装"},
}

type wikiGuide struct {
	InstallNotice      string                       `json:"install_notice,omitempty"`
	Status             string                       `json:"status"`
	Scenario           string                       `json:"scenario"`
	Shell              string                       `json:"shell"`
	InstalledVersion   string                       `json:"installed_version,omitempty"`
	RecommendedVersion string                       `json:"recommended_version,omitempty"`
	InstallURL         string                       `json:"install_url,omitempty"`
	Steps              []localstate.WikiInstallStep `json:"steps"`
	Optional           []localstate.WikiInstallStep `json:"optional_steps"`
	Warning            string                       `json:"warning,omitempty"`
	Verify             string                       `json:"verify_command"`
	Fields             map[string]string            `json:"fields,omitempty"`
}

func buildWikiGuide(r wikiResult, cfg localstate.WikiSettings, reinstall bool) wikiGuide {
	g := wikiGuide{Status: "success", Shell: "cmd", InstallURL: cfg.InstallURL, InstalledVersion: r.InstalledVersion, RecommendedVersion: r.RecommendedVersion,
		Steps: []localstate.WikiInstallStep{}, Optional: []localstate.WikiInstallStep{}, Verify: "ml wiki status"}
	cmp, known := localstate.CompareWikiVersions(r.InstalledVersion, r.RecommendedVersion)
	switch {
	case !r.GuideAvailable:
		g.Scenario = "manual"
		return g
	case r.Status == "not_installed":
		g.Scenario = "first_install"
	case !known:
		g.Scenario = "unknown"
		return g
	case cmp > 0:
		g.Scenario = "newer"
		return g
	case reinstall:
		g.Scenario = "reinstall"
	case cmp < 0:
		g.Scenario = "upgrade"
	default:
		g.Scenario = "current"
	}
	if g.Scenario == "first_install" || g.Scenario == "reinstall" {
		g.InstallNotice = "安装wiki-cli需要大概2分钟，请耐心等待"
	}
	for _, s := range cfg.Install.Steps {
		if g.Scenario == "current" && !(s.Condition == "after_install" && r.Status == "not_authenticated") {
			continue
		}
		switch s.Condition {
		case "legacy_upgrade":
			before, ok := localstate.CompareWikiVersions(g.InstalledVersion, s.BeforeVersion)
			target, _ := localstate.CompareWikiVersions(g.RecommendedVersion, s.BeforeVersion)
			if !ok || before >= 0 || target < 0 {
				continue
			}
		case "after_install":
			if r.Authenticated != nil && *r.Authenticated {
				continue
			}
		}
		commands := make([]string, len(s.Commands))
		for i, c := range s.Commands {
			commands[i] = strings.ReplaceAll(c, "{version}", g.RecommendedVersion)
			if strings.Contains(strings.ToLower(c), "strict-ssl=false") {
				g.Warning = "以下命令会关闭 npm 证书校验，写入配置后还会影响后续下载。请先确认企业要求，优先使用可信企业 CA。"
			}
		}
		s.Commands = commands
		if s.Condition == "download_timeout" {
			g.Optional = append(g.Optional, s)
		} else {
			g.Steps = append(g.Steps, s)
		}
	}
	return g
}

func writeWikiGuide(cmd *cobra.Command, format string, g wikiGuide) error {
	if format == "json" {
		if agentMode(cmd) {
			g.Fields = map[string]string{"scenario": guideScenarios.FieldDescForValues("安装场景", []string{g.Scenario})}
		}
		return output.JSON(cmd.OutOrStdout(), g)
	}
	var b strings.Builder
	fmt.Fprintln(&b, "wiki-cli 安装指南（Windows CMD）")
	fmt.Fprintln(&b, guideScenarios.Label(g.Scenario))
	if g.InstalledVersion != "" {
		fmt.Fprintln(&b, "已安装版本", g.InstalledVersion)
	}
	if g.RecommendedVersion != "" {
		fmt.Fprintln(&b, "推荐版本", g.RecommendedVersion)
	}
	if g.Warning != "" {
		fmt.Fprintln(&b, g.Warning)
	}
	render := func(steps []localstate.WikiInstallStep) {
		for i, s := range steps {
			fmt.Fprintf(&b, "\n%d. %s\n", i+1, s.Title)
			if s.Description != "" {
				fmt.Fprintln(&b, s.Description)
			}
			for _, line := range s.Commands {
				fmt.Fprintln(&b, line)
			}
		}
	}
	if len(g.Steps) > 0 {
		fmt.Fprintln(&b, "请在 CMD 中依次执行以下命令。")
		if g.InstallNotice != "" {
			fmt.Fprintln(&b, g.InstallNotice)
		}
		render(g.Steps)
	}
	if len(g.Optional) > 0 {
		fmt.Fprintln(&b, "\n仅在下载超时时按需执行，然后重试")
		render(g.Optional)
	}
	fmt.Fprintln(&b, "\n完成后检查安装与登录状态")
	fmt.Fprintln(&b, g.Verify)
	if g.InstallURL != "" {
		fmt.Fprintln(&b, "\n手动安装指南（安装失败时请自行查阅）")
		fmt.Fprintln(&b, g.InstallURL)
	} else {
		fmt.Fprintln(&b, "\n需要手动安装帮助时，请联系内部工具管理员。")
	}
	_, err := fmt.Fprint(cmd.OutOrStdout(), b.String())
	return err
}
