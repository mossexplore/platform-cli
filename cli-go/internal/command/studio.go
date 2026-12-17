package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/jupyter"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func newStudio(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "webstudio", Short: "管理 Web Studio 实例与 Jupyter 登录"}
	list := &cobra.Command{Use: "list", Short: "分页查询当前业务下的 Web Studio 实例", Args: positional(0)}
	const maxPageSize = 100
	page, size := pagination(list, 10, maxPageSize)
	name := list.Flags().String("name", "", "Web Studio 实例名称（模糊匹配）")
	status := list.Flags().String("status", "", "Web Studio 实例状态（例如 online）")
	relator := list.Flags().String("relator", "", "实例关联人账号")
	envID := list.Flags().String("env-id", "", "Web Studio 实例 ID")
	id := list.Flags().String("business-id", "", "当前业务 ID（须与当前选中业务一致，与 --all-business 互斥）")
	_ = list.Flags().MarkHidden("business-id")
	outputFlag(list)
	addAllBusinessFlag(list)
	list.Args = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed(allBusinessFlag) && cmd.Flags().Changed("business-id") {
			return usageError{errors.New("--all-business 与 --business-id 不能同时使用")}
		}
		return positional(0)(cmd, args)
	}
	list.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
		if err := validatePagination(*page, *size, maxPageSize); err != nil {
			return err
		}
		if cmd.Flags().Changed("business-id") && *id != api.BusinessID() {
			return usageError{errors.New("business-id 须与当前选择一致，请先运行 ml business use")}
		}
		body := jupyter.StudioListBody(api.BusinessID(), *name, *status, *relator, *envID, *page, *size)
		setListBusiness(body, cmd, api.BusinessID())
		payload, err := api.JSON(cmd.Context(), http.MethodPost, jupyter.StudioPrefix+"queryEnvList", nil, body)
		if err != nil {
			return err
		}
		result, err := platform.Result(payload, "查询 Web Studio", false)
		if err != nil {
			return err
		}
		var items []platform.Record
		var count *int
		if json.Unmarshal(result["envs"], &items) != nil || items == nil || json.Unmarshal(result["count"], &count) != nil || count == nil || *count < 0 {
			return errors.New("Web Studio 列表结构无效")
		}
		for _, row := range items {
			if row == nil {
				return errors.New("Web Studio 列表包含无效记录")
			}
		}

		cols := []recordColumn{{"envId", "envId"}, {"名称", "labelName"}, {"集群类型", "clusterType"}, {"资源规格", "imageSpecific"},
			{"状态", "status"}, {"创建者", "operator"}, {"修改者", "modifier"}, {"启动时间", "accessTime"}}
		columns := allBusinessColumns(cols, allBusinessRequested(cmd))
		value := func(item platform.Record, key string) string {
			if key == "accessTime" {
				return dateText(item[key])
			}
			return fieldText(item[key])
		}
		if api.PlatformType() == "wiserec" {
			count = checkedPageTotal(count, *page, *size, len(items))
		}
		if agentMode(cmd) {
			return agentResult(cmd, agentTableList(columns, items, agentRows(items, columns), value, agentFields(columns, nil), "paged", *page, *size, count))
		}
		if format == "json" {
			return output.JSON(cmd.OutOrStdout(), payload)
		}
		err = renderRecordTable(cmd.OutOrStdout(), columns, items, value)
		if err != nil {
			return err
		}
		if api.PlatformType() == "wiserec" {
			return writePageFooter(cmd.OutOrStdout(), *page, *size, len(items), count)
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "第 %d 页 · 本页 %d 条 · 总计 %d 条\n", *page, len(items), *count)
		return err
	})
	login := &cobra.Command{
		Use:   "login ENV_ID",
		Short: "建立并验证 Jupyter 连接，保存默认实例",
		Long:  "重新建立并验证指定 Web Studio 的 Jupyter 连接，保存为默认实例并缓存短期会话。",
		Args:  positional(1),
	}
	login.Flags().Bool("refresh", false, "忽略本地缓存，强制重新获取 Jupyter 连接凭据与会话")
	login.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
		paths, cfg, err := load()
		if err != nil {
			return err
		}
		if err := jupyter.StudioLogin(cmd.Context(), api, paths, cfg, args[0]); err != nil {
			return err
		}
		if agentMode(cmd) {
			return agentResult(cmd, map[string]string{"envId": args[0], "status": "loggedIn"})
		}
		_, err = fmt.Fprintln(cmd.ErrOrStderr(), "[成功] Web Studio 登录成功，默认实例："+args[0])
		return err
	})
	show := &cobra.Command{
		Use:   "show",
		Short: "查看当前绑定的默认 Web Studio 实例",
		Long:  "查看当前环境、账号和业务下本地记录的默认 Web Studio 实例，不代表远端实时状态。",
		Args:  positional(0),
	}
	show.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, _ string) error {
		paths, cfg, err := load()
		if err != nil {
			return err
		}
		saved, err := jupyter.StudioStatus(paths, cfg, api)
		if err != nil {
			return err
		}
		return output.JSON(cmd.OutOrStdout(), saved)
	})
	group.AddCommand(list, login, show)
	for _, action := range []struct {
		name, chinese, long string
	}{
		{"start", "启动", "启动指定 Web Studio 实例，接口通常需约 15 秒返回。"},
		{"stop", "停止", "停止指定 Web Studio 实例。立即执行，无交互确认。"},
	} {
		action := action
		cmd := &cobra.Command{Use: action.name + " ENV_ID", Short: action.chinese + "指定 Web Studio 实例", Long: action.long, Args: positional(1)}
		cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, _ string) error {
			body := map[string]string{"businessId": api.BusinessID(), "envId": args[0]}
			if action.name == "start" {
				api.SetMinimumTimeout(60 * time.Second)
				body["operator"] = api.Username()
			}
			payload, err := api.Mutation(cmd.Context(), http.MethodPost, jupyter.StudioPrefix+action.name, nil, body)
			if err != nil {
				return err
			}
			if _, err := platform.Result(payload, action.chinese+" Web Studio", false); err != nil {
				return err
			}
			if agentMode(cmd) {
				return agentResult(cmd, map[string]string{"envId": args[0], "action": action.name, "status": "accepted"})
			}
			_, err = fmt.Fprintf(cmd.ErrOrStderr(), "[成功] Web Studio %s成功：%s\n", action.chinese, args[0])
			return err
		})
		group.AddCommand(cmd)
	}
	return group
}
