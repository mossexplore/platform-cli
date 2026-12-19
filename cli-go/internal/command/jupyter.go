package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/jupyter"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const jupyterStudioIDHelp = "目标 Web Studio 实例 ID，省略时使用当前绑定的默认实例"

func newJupyter(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "jupyter", Short: "管理远端 Jupyter 文件、命令执行、Notebook 与终端"}
	doctor := &cobra.Command{
		Use:   "doctor",
		Short: "检查 Jupyter 连接与接口状态",
		Long:  "检查 Jupyter 连接状态，验证认证凭据、业务上下文、Kernel 及终端接口，不创建任何远端资源。",
		Args:  positional(0),
	}
	doctor.Flags().String("studio-id", "", jupyterStudioIDHelp)
	doctor.RunE = withJupyter(options, load, func(cmd *cobra.Command, _ []string, client *jupyter.Client, _ string) error {
		ctx := cmd.Context()
		payload, err := client.JSON(ctx, http.MethodGet, "api/kernelspecs", nil, nil)
		if err != nil {
			return err
		}
		var specs struct {
			Specs map[string]json.RawMessage `json:"kernelspecs"`
		}
		if json.Unmarshal(payload, &specs) != nil || specs.Specs == nil {
			return errors.New("Jupyter kernelspecs 响应无效")
		}
		if !agentMode(cmd) {
			fmt.Fprintln(cmd.OutOrStdout(), "Kernel 接口：通过")
		}
		items, err := jupyterTerminals(cmd, client)
		if err != nil {
			return err
		}
		names := make([]string, 0, len(specs.Specs))
		for name := range specs.Specs {
			names = append(names, name)
		}
		sort.Strings(names)
		if agentMode(cmd) {
			return agentResult(cmd, map[string]any{"kernels": names, "terminalCount": len(items), "authenticated": true})
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Jupyter HTTP 认证成功；businessid 已携带")
		fmt.Fprintln(cmd.OutOrStdout(), "可用 Kernel："+strings.Join(names, ", "))
		fmt.Fprintf(cmd.OutOrStdout(), "Terminal 接口可用，现有终端 %d 个\n", len(items))
		fmt.Fprintln(cmd.ErrOrStderr(), "WebSocket 通道在实际执行或 attach 时验证。")
		return nil
	})
	terminal := &cobra.Command{Use: "terminal", Short: "管理远端 Jupyter 交互终端"}
	list := &cobra.Command{Use: "list", Short: "列出当前 Jupyter 身份可见的远端终端", Args: positional(0)}
	list.Flags().String("studio-id", "", jupyterStudioIDHelp)
	list.RunE = withJupyter(options, load, func(cmd *cobra.Command, _ []string, client *jupyter.Client, _ string) error {
		items, err := jupyterTerminals(cmd, client)
		if err != nil {
			return err
		}
		cols := []recordColumn{{"终端名称", "name"}, {"最后活动（北京时间）", "last_activity"}}
		if agentMode(cmd) {
			v := output.AgentList(agentRows(items, cols), map[string]string{
				"name": "终端名称", "last_activity": "最后活动时间",
			}, "unpaged", 0, 0, nil)
			v["columns"] = agentColumns(cols)
			return agentResult(cmd, v)
		}
		rows := make([][]string, 0, len(items))
		for _, item := range items {
			rows = append(rows, []string{item.Text("name"), dateText(item["last_activity"])})
		}
		return output.Table(cmd.OutOrStdout(), columnTitles(cols), rows)
	})
	closeCmd := &cobra.Command{
		Use:   "close NAME",
		Short: "关闭指定远端终端及其 Shell",
		Long:  "关闭指定远端终端及其 Shell（立即执行，无确认），将中断在其中运行的进程。",
		Args:  positional(1),
	}
	closeCmd.Flags().String("studio-id", "", jupyterStudioIDHelp)
	closeCmd.RunE = withJupyter(options, load, func(cmd *cobra.Command, args []string, client *jupyter.Client, _ string) error {
		if strings.ContainsAny(args[0], "/\\") || args[0] == "." || args[0] == ".." {
			return errors.New("终端名称无效")
		}
		if _, err := client.JSON(cmd.Context(), http.MethodDelete, "api/terminals/"+url.PathEscape(args[0]), nil, nil); err != nil {
			return err
		}
		if agentMode(cmd) {
			return agentResult(cmd, map[string]string{"name": args[0], "status": "closed"})
		}
		_, err := fmt.Fprintln(cmd.ErrOrStderr(), "[成功] 已关闭远程终端："+args[0])
		return err
	})
	terminal.AddCommand(list, closeCmd, newTerminalConnect(options, load, true), newTerminalConnect(options, load, false))
	group.AddCommand(doctor, terminal, newJupyterFiles(options, load), newJupyterExec(options, load), newJupyterNotebook(options, load))
	return group
}

func jupyterTerminals(cmd *cobra.Command, client *jupyter.Client) ([]platform.Record, error) {
	raw, err := client.JSON(cmd.Context(), http.MethodGet, "api/terminals", nil, nil)
	if err != nil {
		return nil, err
	}
	var items []platform.Record
	if json.Unmarshal(raw, &items) != nil || items == nil {
		return nil, errors.New("Jupyter terminals 响应无效")
	}
	for _, item := range items {
		if item.Text("name") == "" {
			return nil, errors.New("Jupyter 终端记录缺少名称")
		}
	}
	return items, nil
}

func withJupyter(options Options, load loadConfig, f func(*cobra.Command, []string, *jupyter.Client, string) error) func(*cobra.Command, []string) error {
	return authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		paths, cfg, err := load()
		if err != nil {
			return err
		}
		if err := api.CheckTarget(); err != nil {
			return err
		}
		if api.Controlled() && (cmd.CommandPath() == "ml jupyter files write" || cmd.CommandPath() == "ml jupyter files upload" || cmd.CommandPath() == "ml jupyter notebook run") {
			data, err := jupyterInput(cmd, args)
			if err != nil {
				return err
			}
			overwrite, _ := cmd.Flags().GetBool("overwrite")
			plan := platform.Plan{Target: args[len(args)-1], Impact: fmt.Sprintf("%s，允许覆盖 %t", digest(data), overwrite)}
			if cmd.Name() == "run" {
				plan.Impact = "上传并执行 Notebook，" + digest(data)
			}
			if err := api.Confirm(cmd.Context(), plan); err != nil {
				return err
			}
			cmd.SetContext(context.WithValue(cmd.Context(), jupyterInputKey{}, data))
		}
		id, _ := cmd.Flags().GetString("studio-id")
		client, err := jupyter.Open(cmd.Context(), api, paths, cfg, id)
		if err != nil {
			return err
		}
		defer client.Close()
		return f(cmd, args, client, format)
	})
}
