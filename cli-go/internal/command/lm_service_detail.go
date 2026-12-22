package command

import (
	"fmt"
	"net/http"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

var lmDetailColumns = []recordColumn{
	{"模型名称", "modelName"}, {"模型版本", "modelVersion"}, {"角色", "roleType"}, {"模型类型", "modelType"},
	{"每个 Group 实例数", "replicasPerGroup"}, {"每个实例 Pod 数", "replicasPerInstance"},
}

func newLMDetail(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use: "detail LMS_ID", Args: positional(1), Short: "查看大模型服务概览",
		Long:    "查看大模型服务概览，展示关联模型、角色及实例和 Pod 配置。\n\n每行对应一项角色配置，实际运行情况可通过 Pod 视图查询。",
		Example: "# 查看大模型服务概览\nml lm-service detail LMS_ID\n\n# 查看完整服务详情\nml lm-service detail LMS_ID -o json",
	}
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		payload, err := api.JSON(cmd.Context(), http.MethodPost, "/ai/backend/mep/services/lmsmgr/queryLMSDetail", nil, map[string]any{
			"lmsId": args[0], "businessId": api.BusinessID(),
		})
		if err != nil {
			return err
		}
		result, err := platform.Result(payload, "查询大模型服务概览", false)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if format == "json" && !agentMode(cmd) {
			return output.JSON(out, payload)
		}
		detail := result.Object("lmsDetail")
		items, err := responseRecords(detail, "lmsDetailInfo")
		if err != nil {
			return err
		}
		if agentMode(cmd) {
			extra := []recordColumn{{"部署项 ID", "lmsDeployItemId"}, {"业务编码", "businessId"}, {"模型 ID", "modelId"}, {"角色序号", "roleIndex"}}
			fields := agentFields(lmDetailColumns, agentFields(extra, nil))
			rows := agentRows(items, lmDetailColumns, columnKeys(extra)...)
			data := agentTableList(lmDetailColumns, items, rows, catalogValue, fields, "unpaged", 0, 0, nil)
			if v, ok := detail["trafficAccessPoint"]; ok {
				data["trafficAccessPoint"] = v
			}
			return output.JSON(out, data)
		}
		if len(items) == 0 {
			_, err := fmt.Fprintln(out, "暂无大模型服务概览信息")
			return err
		}
		return renderRecordTable(out, lmDetailColumns, items, catalogValue)
	})
	return cmd
}
