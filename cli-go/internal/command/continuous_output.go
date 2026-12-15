package command

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/mossexplore/platform-cli/cli-go/internal/workflowreport"
)

const continuousOutputPath = continuousTrainingListPath + "/model-release/output/status"

var continuousPublishStatuses = EnumSpec{
	{Code: "success", Label: "成功", Color: "green"},
	{Code: "failed", Label: "失败", Color: "red"},
	{Code: "running", Label: "发布中", Color: "blue"},
	{Code: "init", Label: "初始化", Color: "gray"},
	{Code: "NoReleased", Label: "未发布", Color: "gray"},
}

var continuousServiceUpdates = EnumSpec{
	{Code: "0", Label: "开始更新", Color: "blue"},
}

var continuousServiceUpdateResults = EnumSpec{
	{Code: "0", Label: "更新成功", Color: "green"},
	{Code: "3", Label: "部分失败", Color: "yellow"},
	{Code: "4", Label: "全部失败", Color: "red"},
	{Code: "5", Label: "忽略", Color: "gray"},
}

var continuousServiceDeployResults = EnumSpec{
	{Code: "0", Label: "部署成功", Color: "green"},
}

func (scope executionScope) outputs(ctx context.Context, api *platform.API, runID string) ([]platform.Record, error) {
	query := url.Values{"businessId": {api.BusinessID()}, "runId": {runID}}
	raw, err := api.JSON(ctx, http.MethodGet, continuousOutputPath, query, nil)
	if err != nil {
		return nil, fmt.Errorf("%s失败：%w", scope.describe("查询", "模型输出"), err)
	}
	result, err := platform.Result(raw, scope.describe("查询", "模型输出"), false)
	if err != nil {
		return nil, err
	}
	rows, err := responseRecords(result, "data")
	if err != nil {
		return nil, fmt.Errorf("%s失败：%w", scope.describe("查询", "模型输出"), err)
	}
	return rows, nil
}

func continuousModelOutputs(rows []platform.Record) []workflowreport.ModelOutput {
	var outputs []workflowreport.ModelOutput
	for _, row := range rows {
		publish := row.Object("publishStatus")
		var deploys, services []platform.Record
		_ = json.Unmarshal(publish["deployInfo"], &deploys)
		_ = json.Unmarshal(row["serviceStatus"], &services)
		base := workflowreport.ModelOutput{
			ModelName: row.Text("modelName"), ModelVersion: row.Text("modelVersion"),
			OutputNodeID: strings.TrimSpace(row.Text("outputNodeId")),
		}
		if len(deploys) == 0 {
			outputs = append(outputs, base)
		}
		for j, deploy := range deploys {
			card := base
			card.TargetModelName = deploy.Text("targetModelName")
			code := deploy.Text("result")
			card.PublishStatus = workflowreport.StatusStyle{Label: continuousPublishStatuses.Label(code), Color: continuousPublishStatuses.Color(code)}
			if id := strings.TrimSpace(deploy.Text("outputNodeId")); id != "" {
				card.OutputNodeID = id
			}
			if j < len(services) {
				event := firstContinuousServiceEvent(services[j])
				card.ServiceName = event.Text("serviceName")
				card.ServiceStatus = continuousServiceStatus(event)
			}
			outputs = append(outputs, card)
		}
	}
	return outputs
}

func firstContinuousServiceEvent(service platform.Record) platform.Record {
	code := fieldText(service["code"])
	if code != "0" && code != "-" {
		return nil
	}
	var events []platform.Record
	if json.Unmarshal(service["data"], &events) != nil || len(events) == 0 {
		return nil
	}
	return events[0]
}

func continuousServiceStatus(event platform.Record) workflowreport.StatusStyle {
	message := event.Text("msgType")
	code := fieldText(event["updateStatus"])
	if message == "" || code == "-" {
		return workflowreport.StatusStyle{}
	}
	if _, err := strconv.Atoi(code); err != nil {
		return workflowreport.StatusStyle{Label: message + " (" + code + ")"}
	}
	var option EnumOption
	switch message {
	case "UpdateModel":
		option = continuousServiceUpdates.option(code)
		if option.Label == "" {
			option = EnumOption{Label: "更新异常", Color: "red"}
		}
	case "FinishUpdateModel":
		option = continuousServiceUpdateResults.option(code)
	case "DeployModel":
		option = continuousServiceDeployResults.option(code)
		if option.Label == "" {
			option = EnumOption{Label: "部署失败", Color: "red"}
		}
	}
	if option.Label == "" {
		return workflowreport.StatusStyle{Label: message + " (" + code + ")"}
	}
	return workflowreport.StatusStyle{Label: option.Label, Color: option.Color}
}
