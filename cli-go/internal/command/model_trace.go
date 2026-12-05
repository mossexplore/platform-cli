package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const defaultTraceVersion = "1.0.0"

func newModelTrace(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use: "trace MODEL_NAME [MODEL_VERSION]", Short: "按模型名称和版本汇总来源、训练详情及任务上下游依赖",
		Long: "按模型名称和版本汇总来源、训练详情及任务上下游依赖。\n" +
			"若想看完整训练链路，对模型进行溯源，用此命令。\n模型名称必填，版本默认 " + defaultTraceVersion + "。",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				return usageError{errors.New("模型名称不能为空")}
			}
			return maximumArgs(2)(cmd, args)
		},
	}
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		name, version := strings.TrimSpace(args[0]), defaultTraceVersion
		if len(args) == 2 && strings.TrimSpace(args[1]) != "" {
			version = strings.TrimSpace(args[1])
		}
		trace, err := queryModelTrace(cmd.Context(), api, name, version)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if output.IsAgent(out) {
			return output.JSON(out, map[string]any{
				"model": trace.Model,
				"source": modelTraceSource{
					OutputVersion:    agentRecord(trace.Source.OutputVersion, modelSourceAgentFields...),
					JobHistoryDetail: agentRecord(trace.Source.JobHistoryDetail, modelSourceTaskAgentFields...),
				},
				"task": agentTrainDetail(trace.Task), "upstream": trace.Upstream.agent(), "downstream": trace.Downstream.agent(),
			})
		}
		if format == "json" {
			return output.JSON(out, trace)
		}
		return trace.table(out)
	})
	return cmd
}

type modelTraceSource struct {
	OutputVersion    platform.Record `json:"outputVersion"`
	JobHistoryDetail platform.Record `json:"jobHistoryDetail"`
}

type modelTraceResult struct {
	Model      modelTraceIdentity  `json:"model"`
	Source     modelTraceSource    `json:"source"`
	Task       platform.Record     `json:"task"`
	Upstream   trainDependencyPage `json:"upstream"`
	Downstream trainDependencyPage `json:"downstream"`
}

type modelTraceIdentity struct {
	ID      string `json:"modelId"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

func queryModelTrace(ctx context.Context, api *platform.API, name, version string) (modelTraceResult, error) {
	var trace modelTraceResult
	if err := api.RequireRelatedCommand(ctx, "model list"); err != nil {
		return trace, fmt.Errorf("查询模型列表失败：%w", err)
	}
	modelID, err := findTraceModel(ctx, api, name, version)
	if err != nil {
		return trace, err
	}
	trace.Model = modelTraceIdentity{ID: modelID, Name: name, Version: version}
	if err := api.RequireRelatedCommand(ctx, "model source"); err != nil {
		return trace, fmt.Errorf("查询模型来源失败：%w", err)
	}
	source, raw, err := queryModelSource(ctx, api, modelID)
	if err != nil {
		var envelope struct{ Result json.RawMessage }
		if json.Unmarshal(raw, &envelope) == nil {
			var result platform.Record
			if len(envelope.Result) == 0 || json.Unmarshal(envelope.Result, &result) == nil && len(result) == 0 {
				return trace, errors.New("模型来源为空，无法继续溯源")
			}
		}
		return trace, fmt.Errorf("查询模型来源失败：%w", err)
	}
	hasSource := false
	for key, value := range source {
		if key != "code" && key != "des" && key != "message" && hasAgentValue(value) {
			hasSource = true
			break
		}
	}
	if !hasSource {
		return trace, errors.New("模型来源为空，无法继续溯源")
	}
	linked, _, err := queryModelSourceTask(ctx, api, source.Text("jobId"))
	if err != nil {
		return trace, fmt.Errorf("查询关联训练任务失败：%w", err)
	}
	taskID := strings.TrimSpace(linked.Text("taskId"))
	if taskID == "" {
		return trace, errors.New("模型来源缺少有效的 result.jobHistoryDetail.taskId，无法查询训练任务详情和依赖")
	}
	trace.Source = modelTraceSource{OutputVersion: source, JobHistoryDetail: linked}
	if err := api.RequireRelatedCommand(ctx, "train detail"); err != nil {
		return trace, fmt.Errorf("查询训练任务详情失败：%w", err)
	}
	trace.Task, err = api.TrainDetail(ctx, taskID, "", false)
	if err != nil {
		return trace, fmt.Errorf("查询训练任务详情失败：%w", err)
	}
	for _, direction := range []struct {
		command, label string
		upper          bool
		page           *trainDependencyPage
	}{
		{"train dependency up", "上游依赖", true, &trace.Upstream},
		{"train dependency down", "下游任务", false, &trace.Downstream},
	} {
		if err := api.RequireRelatedCommand(ctx, direction.command); err != nil {
			return trace, fmt.Errorf("查询%s失败：%w", direction.label, err)
		}
		page, _, err := queryTrainDependencies(ctx, api, taskID, direction.upper, "查询"+direction.label)
		if err != nil {
			return trace, fmt.Errorf("查询%s失败：%w", direction.label, err)
		}
		*direction.page = page
	}
	return trace, nil
}

func findTraceModel(ctx context.Context, api *platform.API, name, version string) (string, error) {
	const pageSize = 10
	request := modelListDefaults()
	request["modelName"], request["teamId"], request["modelType"], request["owner"] = name, "", nil, nil
	request["businessId"], request["pageSize"] = api.BusinessID(), pageSize
	matches := map[string]bool{}
	seenPages := map[string]bool{}
	returned := 0
	for page := 1; ; page++ {
		request["pageIndex"] = page
		payload, err := api.JSON(ctx, http.MethodPost, modelPrefix+"queryList", nil, request)
		if err != nil {
			return "", fmt.Errorf("查询模型列表失败：%w", err)
		}
		result, err := catalogResult(payload, "查询模型列表", true)
		if err != nil {
			return "", err
		}
		var total *int
		if json.Unmarshal(result["count"], &total) != nil || total == nil || *total < 0 {
			return "", errors.New("模型列表响应缺少有效的 count")
		}
		if *total == 0 && !hasAgentValue(result["models"]) {
			break
		}
		items, err := responseRecords(result, "models")
		if err != nil {
			return "", err
		}
		pageData := string(result["models"])
		if len(items) == 0 && returned < *total || seenPages[pageData] && len(items) != 0 {
			return "", errors.New("模型列表分页结果不完整或重复，无法确认唯一模型")
		}
		seenPages[pageData] = true
		for _, item := range items {
			if item.Text("name") != name || item.Text("version") != version {
				continue
			}
			id := strings.TrimSpace(item.Text("modelId"))
			if id == "" {
				return "", errors.New("匹配的模型缺少有效的 modelId")
			}
			matches[id] = true
		}
		returned += len(items)
		if returned >= *total {
			break
		}
	}
	ids := make([]string, 0, len(matches))
	for id := range matches {
		ids = append(ids, id)
	}
	switch len(ids) {
	case 0:
		return "", fmt.Errorf("当前业务下未找到名称为 %q、版本为 %q 的模型", name, version)
	case 1:
		return ids[0], nil
	default:
		sort.Strings(ids)
		return "", fmt.Errorf("找到多个名称为 %q、版本为 %q 的模型，候选 modelId：%s", name, version, strings.Join(ids, "、"))
	}
}

func (trace modelTraceResult) table(out io.Writer) error {
	if err := output.WriteSectionHeading(out, "模型溯源", 1); err != nil {
		return err
	}
	if err := (output.Fields{{Key: "模型名称", Value: trace.Model.Name}, {Key: "模型版本", Value: trace.Model.Version}, {Key: "模型 ID", Value: trace.Model.ID}}).Table(out); err != nil {
		return err
	}
	if err := renderModelSource(out, trace.Source.OutputVersion, trace.Source.JobHistoryDetail, 1); err != nil {
		return err
	}
	if err := output.WriteSectionHeading(out, "训练任务详情", 2); err != nil {
		return err
	}
	if err := renderTrainDetailTable(out, trace.Task, 2); err != nil {
		return err
	}
	if err := output.WriteSectionHeading(out, "上游依赖", 3); err != nil {
		return err
	}
	if err := trace.Upstream.table(out, "上游依赖"); err != nil {
		return err
	}
	if err := output.WriteSectionHeading(out, "下游任务", 4); err != nil {
		return err
	}
	return trace.Downstream.table(out, "下游任务")
}
