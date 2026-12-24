package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func newKBSearch(options Options, load loadConfig, cfg localstate.KnowledgeBase) *cobra.Command {
	cmd := &cobra.Command{Use: "search QUERY...", Short: "按关键词检索已发布的知识库页面",
		Long: "按关键词检索已发布的知识库页面。\n\n搜索全部可见库需要列库权限，附带正文预览需要页面查看权限。多个关键词分别传入，含空格的词请加引号。",
		Example: `# 在指定库中搜索
ml kb search "训练日志" --kb KB_ID

# 跨库搜索任一关键词并附带正文预览
ml kb search "显存不足" "OOM" --all-kb --include-content 2 --agent`}
	kb := cmd.Flags().String("kb", cfg.Default, "知识库名称或 ID，省略时使用默认库")
	all := cmd.Flags().Bool("all-kb", false, "搜索全部可见知识库，忽略默认库")
	cmd.MarkFlagsMutuallyExclusive("kb", "all-kb")
	limit := cmd.Flags().Int("limit", 5, "每个知识库最多返回的检索结果条数")
	content := cmd.Flags().Int("include-content", 0, "每库附带正文预览的条数，不能超过 --limit，0 表示仅返回摘要")
	setOptionRange(cmd, "limit", "[1<=x<=20]")
	setOptionRange(cmd, "include-content", "[0<=x<=3]")
	outputFlag(cmd)
	cmd.Args = func(_ *cobra.Command, args []string) error {
		if len(args) < 1 || len(args) > 3 {
			return usageError{errors.New("请提供 1～3 个检索关键词")}
		}
		for _, term := range args {
			if strings.ContainsRune(term, 0) || strings.TrimSpace(term) == "" || !utf8.ValidString(term) || utf8.RuneCountInString(term) > 512 {
				return usageError{errors.New("关键词不能为空或超过 512 个字符")}
			}
		}
		if *limit < 1 || *limit > 20 {
			return usageError{errors.New("--limit 必须在 1～20 之间")}
		}
		if *content < 0 || *content > min(3, *limit) {
			return usageError{errors.New("--include-content 必须在 0～3 之间且不能超过 --limit")}
		}
		return nil
	}
	loadKB := func() (localstate.Paths, localstate.Config, error) {
		paths, config, err := load()
		if err == nil {
			var settings localstate.KnowledgeBase
			settings, err = paths.KBSettings()
			if err == nil && !settings.Enable {
				err = errors.New("知识库未启用")
			}
		}
		return paths, config, err
	}
	cmd.RunE = authorized(options, loadKB, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		q := url.Values{"limit": {strconv.Itoa(*limit)}}
		for _, term := range args {
			term = strings.TrimSpace(term)
			if !slices.Contains(q["q"], term) {
				q.Add("q", term)
			}
		}
		if !*all && *kb != "" {
			q.Set("kb", *kb)
		}
		route := "search"
		if len(args) > 1 || *all || *content > 0 {
			route = "search/batch"
			scope := "single"
			if *all {
				scope = "all"
			}
			q.Set("scope", scope)
			q.Set("include_content", strconv.Itoa(*content))
		}
		raw, err := api.SearchKB(cmd.Context(), route, q)
		if err != nil {
			return err
		}
		if route == "search" {
			return writeKBResult(cmd, route, format, raw)
		}
		return writeKBBatch(cmd, format, raw, q.Get("scope"))
	})
	return cmd
}

func writeKBBatch(cmd *cobra.Command, format string, raw json.RawMessage, scope string) error {
	var data struct {
		Scope    string
		Complete bool `json:"coverage_complete"`
		Planned  *int `json:"planned_kb_count"`
		Success  *int `json:"successful_kb_count"`
		Failed   *int `json:"failed_kb_count"`
		Results  []struct {
			ID     string `json:"kb_id"`
			Name   string `json:"kb_name"`
			Status string
			Full   bool `json:"window_full"`
			Items  []struct {
				kbItem
				Content   *string
				Truncated bool
				Refs      []string `json:"source_refs"`
				Missing   bool     `json:"needs_detail"`
				Omitted   bool     `json:"preview_omitted"`
			}
		}
	}
	if json.Unmarshal(raw, &data) != nil || data.Results == nil || data.Scope != scope ||
		!data.Complete || data.Planned == nil || data.Success == nil || data.Failed == nil ||
		*data.Failed != 0 || *data.Planned != len(data.Results) ||
		*data.Success != *data.Planned || scope == "single" && *data.Planned != 1 {
		return errors.New("网关不支持扩展搜索或知识库检索覆盖不完整")
	}
	seen := map[string]bool{}
	for _, lib := range data.Results {
		if lib.ID == "" || seen[lib.ID] || lib.Status != "ok" || lib.Items == nil {
			return errors.New("知识库检索结果无效")
		}
		seen[lib.ID] = true
	}
	out := cmd.OutOrStdout()
	if agentMode(cmd) {
		var v map[string]any
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		v["fields"] = map[string]string{"results": "按知识库分组的结果", "matched_queries": "已匹配关键词", "coverage_complete": "目标库均已查询", "window_full": "上游候选窗口已满", "needs_detail": "需补读详情", "preview_omitted": "预览因大小限制省略", "source_refs": "来源引用", "truncated": "正文预览已截断"}
		return agentResult(cmd, v)
	}
	if format == "json" {
		return output.JSON(out, raw)
	}
	if len(data.Results) == 0 {
		fmt.Fprintln(out, "当前没有可见的 Wiki 知识库")
	}
	for _, lib := range data.Results {
		fmt.Fprintf(out, "%s（%s）共返回 %d 条\n", lib.Name, lib.ID, len(lib.Items))
		rows := [][]string{}
		for _, p := range lib.Items {
			rows = append(rows, []string{p.Slug, p.Title, p.Updated, p.Summary})
		}
		if len(rows) > 0 {
			if err := output.Table(out, columnTitles(kbPageColumns), rows, 0); err != nil {
				return err
			}
		}
		if lib.Full {
			fmt.Fprintln(out, "候选窗口已满，可用精确关键词补查")
		}
		for _, p := range lib.Items {
			if p.Content != nil {
				fmt.Fprintf(out, "\n%s（%s）\n%s\n", p.Title, p.Slug, *p.Content)
				if p.Truncated {
					fmt.Fprintln(out, "正文预览已截断")
				}
				for _, ref := range p.Refs {
					fmt.Fprintln(out, "来源", ref)
				}
			}
			if p.Missing || p.Omitted {
				fmt.Fprintf(out, "%s 的正文或来源不完整，请用 ml kb page show 查看\n", p.Slug)
			}
		}
	}
	return nil
}
