package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func newFeatureSet(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "featureset", Short: "查询与导出特征集"}
	const prefix = "/ai/backend/dpp/proxy/featureStore/featureset/"
	for _, set := range []struct{ name, label, kind string }{{"wide", "查询与导出宽表特征集", "宽表特征集"}, {"model", "查询与导出模型特征集", "模型特征集"}} {
		child := &cobra.Command{Use: set.name, Short: set.label}
		fixed := defaultFields("teamId scene subscene operator modifier tagIdList", "", "")
		fixed["setType"] = set.name
		list := catalogQuery{
			route: prefix + "names", command: "list", summary: "分页查询当前业务下的" + set.kind, paged: true, checkWiseRecTotal: true, maxPage: 200, wiseref: true,
			nameHelp: set.kind + "名称",
			strings:  []string{"name"}, fixed: fixed, assign: map[string]string{"name": "setName"}, body: withBusiness,
			items: "featureSetInfoList", total: "totalCount", totalJSON: "count", empty: "暂无特征集",
			columns: []recordColumn{{"特征集 ID", "setId"}, {"特征集名称", "setName"}, {"特征集类型", "setType"}, {"场景", "scene"},
				{"创建者", "creator"}, {"创建时间", "createTime"}, {"修改者", "modifier"}, {"修改时间", "updateTime"}},
		}
		config := &cobra.Command{
			Use:         "config SET_ID",
			Short:       "查询" + set.kind + "配置",
			Long:        "查询指定" + set.kind + "的配置，固定输出 JSON 格式。仅 wiserec 管理台可用。",
			Args:        positional(1),
			Annotations: map[string]string{"platform": "wiserec"},
		}
		config.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
			body := map[string]string{"businessId": api.BusinessID(), "setId": args[0]}
			raw, err := api.JSON(cmd.Context(), http.MethodPost, prefix+"config", nil, body)
			if err != nil {
				return err
			}
			result, err := platform.Result(raw, "查询特征集配置", true)
			if err != nil {
				return err
			}
			config := bytes.TrimSpace([]byte(result.Text("featureJson")))
			if len(config) == 0 || config[0] != '{' || !json.Valid(config) {
				return errors.New("featureJson 必须是有效的 JSON 对象")
			}
			if agentMode(cmd) {
				return agentResult(cmd, map[string]any{"data": json.RawMessage(config)})
			}
			return output.JSON(cmd.OutOrStdout(), json.RawMessage(config))
		})
		child.AddCommand(list.build(options, load), config, newFeatureExport(options, load, set.kind))
		group.AddCommand(child)
	}
	return group
}

func newFeatureExport(options Options, load loadConfig, kind string) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "export SET_ID",
		Short:       "导出" + kind + "中的特征为 CSV 文件",
		Long:        "导出指定" + kind + "中的特征列表为 CSV 文件。仅 wiserec 管理台可用。",
		Args:        positional(1),
		Annotations: map[string]string{"platform": "wiserec", "text_output": "true"},
	}
	lang := cmd.Flags().String("lang", "zh_cn", "")
	file := cmd.Flags().String("file", "", "本地 CSV 保存路径，父目录须已存在，省略时保存到当前目录并自动命名")
	setOptionType(cmd, "file", "PATH")
	setOptionHelp(cmd, "lang", "CSV 列名语言", "zh_cn 简体中文", "en_us 英文")
	cmd.Flags().StringP("output", "o", "text", "输出格式为 text 或 json")
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		if *lang != "zh_cn" && *lang != "en_us" {
			return usageError{errors.New("lang 仅支持 zh_cn 或 en_us")}
		}
		if err := requireParent(*file); err != nil {
			return err
		}
		target, size, err := api.ExportFeatures(cmd.Context(), args[0], *lang, *file)
		if err != nil {
			return err
		}
		if format == "json" {
			return output.JSON(cmd.OutOrStdout(), map[string]any{"setId": args[0], "lang": *lang, "file": target, "bytes": size})
		}
		fmt.Fprintln(cmd.ErrOrStderr(), "[成功] 导出成功")
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "文件：%s\n大小：%s\n", target, readableBytes(strconv.FormatInt(size, 10)))
		return err
	})
	return cmd
}
