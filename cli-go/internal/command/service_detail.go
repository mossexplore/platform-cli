package command

import (
	"errors"
	"net/http"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

func newServiceDetail(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use: "detail SERVICE_ID", Short: "查询服务基本信息", Args: positional(1),
		Long:    "查询服务基本信息。\n\n使用 -o json 查看完整响应，可能包含敏感配置。此命令不会发起 Mock 测试。",
		Example: "# 查看服务基本信息的完整响应\nml service detail SERVICE_ID -o json",
	}
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		raw, err := api.JSON(cmd.Context(), http.MethodPost, containerPrefix+"queryServiceBaseInfoDetail", nil, map[string]string{"serviceId": args[0]})
		if err != nil {
			return err
		}
		if format == "json" {
			return output.JSON(cmd.OutOrStdout(), raw)
		}
		result, err := platform.Result(raw, cmd.Short, false)
		if err != nil {
			return err
		}
		info := result.Object("serviceInfo")
		if info == nil {
			return errors.New("响应缺少服务基本信息 serviceInfo")
		}
		return renderRecordTable(cmd.OutOrStdout(), []recordColumn{{"服务名称", "serviceName"}, {"服务版本", "serviceVersion"}}, []platform.Record{info}, serviceValue)
	})
	return cmd
}
