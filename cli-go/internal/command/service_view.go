package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

// Keep the preflight and its service-list permission dependency disabled together.
var checkNuwaViews = false

const nuwaViewMessage = "云原生（nuwa）服务暂不支持查询主机视图或部署视图，请等待后续开放"

var errNuwaView = errors.New(nuwaViewMessage)

func serviceViewEmptyHint(view string) string {
	return fmt.Sprintf("提示：云原生部署方式暂不支持%s视图查询。\n如需确认服务的部署方式，请通过 ml service list 查询。", view)
}

// The host's infraType describes its runtime, not the service deployment.
// Query only cloud-native services in the selected business, once per view lookup.
func checkServiceView(cmd *cobra.Command, api *platform.API, id string) error {
	if !checkNuwaViews {
		return nil
	}
	if err := api.RequireRelatedCommand(cmd.Context(), "service list"); err != nil {
		return err
	}
	req := serviceListDefaults()
	req["serviceName"], req["modelName"], req["modelVersion"] = nil, nil, nil
	req["businessId"], req["clusterBusinessId"] = api.BusinessID(), api.BusinessID()
	req["infraType"], req["pageSize"] = "nuwa", 200
	seen := map[string]bool{}
	for page := 1; ; page++ {
		req["pageIndex"] = page
		result, err := servicePost(cmd, api, servicePrefix+"queryList", req)
		if err != nil {
			return fmt.Errorf("核对服务部署方式失败：%w", err)
		}
		var total *int
		if json.Unmarshal(result["count"], &total) != nil || total == nil || *total < 0 {
			return errors.New("服务列表缺少有效的 count，无法核对服务部署方式")
		}
		if *total == 0 && page == 1 && !hasAgentValue(result["services"]) {
			return nil
		}
		rows, err := responseRecords(result, "services")
		if err != nil {
			return err
		}
		for _, row := range rows {
			key := strings.TrimSpace(row.Text("serviceId"))
			if key == "" || seen[key] {
				return errors.New("服务列表缺少服务 ID 或分页重复，无法核对服务部署方式")
			}
			seen[key] = true
			if key == id {
				if infra := strings.TrimSpace(row.Text("infraType")); infra == "" || infra == "nuwa" {
					return errNuwaView
				}
				return nil
			}
		}
		if len(seen) == *total {
			return nil
		}
		if len(rows) == 0 || len(seen) > *total {
			return errors.New("服务列表分页不完整，无法核对服务部署方式")
		}
	}
}

// Include the backend diagnosis for view queries, never the configuration payload.
func serviceViewError(path string, raw json.RawMessage, cause error) error {
	switch path {
	case containerPrefix + "queryServiceHostList", containerPrefix + "queryDetail", containerPrefix + "queryServiceBlockDetail":
	default:
		return cause
	}
	var envelope struct {
		Result platform.Record `json:"result"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return cause
	}
	code := fieldText(envelope.Result["code"])
	if code == "-" || code == "0" {
		return cause
	}
	return fmt.Errorf("%w（code=%s，des=%s）", cause, safeText(code), safeText(envelope.Result.Text("des")))
}
