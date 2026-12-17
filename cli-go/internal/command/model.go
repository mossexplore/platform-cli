package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const modelPrefix = "/ai/backend/mep/models/"

var modelSourceAgentFields = strings.Fields("modelName modelVersion sourceId jobId sensitive businessId status createTime description source bucketName")
var modelSourceTaskAgentFields = strings.Fields("jobId taskId taskName businessId jobType image imageSpecificInfo maxHistoryNum")

func modelListDefaults() map[string]any {
	fixed := defaultFields("sfsId selectModel scene subScene", "modelStatus sourceEnv source approvalStrategy", "tags noticeTime")
	fixed["modelUsage"] = "cloud"
	return fixed
}

func newModel(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "model", Short: "查询、溯源与部署模型"}
	list := catalogQuery{
		route: modelPrefix + "queryList", command: "list", summary: "分页查询当前业务下的模型列表", paged: true, checkWiseRecTotal: true, maxPage: 200, allowAllBusiness: true, exactName: "模型",
		strings: []string{"name", "team-id"}, nullable: []string{"type", "owner"},
		fixed: modelListDefaults(), assign: map[string]string{"name": "modelName", "team-id": "teamId", "type": "modelType", "owner": "owner"},
		body: withBusiness, items: "models", total: "count", preserve: true, optionalCode: true, empty: "暂无模型",
		columns: []recordColumn{{"模型 ID", "modelId"}, {"模型名称", "name"}, {"模型版本", "version"}, {"业务编码", "businessId"},
			{"类型", "type"}, {"创建时间", "createTime"}, {"更新时间", "updateTime"}, {"归属者", "owner"}, {"团队", "teamId"}},
	}
	detail := &cobra.Command{Use: "detail MODEL_ID", Short: "查询模型详情", Args: positional(1)}
	outputFlag(detail)
	detail.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		cols := []recordColumn{{"算法类型", "algorithm"}, {"版本标签", "modelTag"}, {"模型大小", "pkgSize"}, {"存储方式", "storeType"},
			{"SFS标识", "sfsId"}, {"数据源", "source"}, {"数据源标签", "sourceId"}, {"更新方式", "contentMode"}, {"模型来源环境", "sourceEnv"}}
		payload, err := api.JSON(cmd.Context(), http.MethodPost, modelPrefix+"queryDetail", nil, map[string]string{"modelId": args[0]})
		if err != nil {
			return err
		}
		record, err := platform.Result(payload, "查询模型详情", false)
		if err != nil {
			return err
		}
		if agentMode(cmd) {
			r := agentRecord(record, columnKeys(cols)...)
			_ = r.Put("modelId", args[0])
			return agentResult(cmd, r)
		}
		if format == "json" {
			return output.JSON(cmd.OutOrStdout(), payload)
		}
		for _, col := range cols {
			value := catalogValue(record, col.key)
			if col.key == "pkgSize" && value != "-" {
				value = readableBytes(value)
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s：%s\n", col.title, value); err != nil {
				return err
			}
		}
		return nil
	})
	listCommand := list.build(options, load)
	listCommand.Example = "# 按完整模型名称精确查询\nml model list --name MODEL_NAME --exact\n\n" +
		"# 跨租户按名称查询并输出 JSON\nml model list --name MODEL_NAME --exact -A -o json"
	group.AddCommand(listCommand, detail, newModelSource(options, load), newModelTrace(options, load), newDeployModel(options, load))
	return group
}

func newModelSource(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: "source MODEL_ID", Short: "按模型 ID 查询输出版本及关联训练任务", Args: positional(1)}
	train := cmd.Flags().Bool("train-task", false, "仅输出关联的训练任务信息")
	outputFlag(cmd)
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		ctx, out := cmd.Context(), cmd.OutOrStdout()
		source, rawSource, err := queryModelSource(ctx, api, args[0])
		if err != nil {
			return err
		}
		if agentMode(cmd) && !*train {
			return agentResult(cmd, agentRecord(source, modelSourceAgentFields...))
		}
		if format == "json" && !*train {
			return output.JSON(out, json.RawMessage(rawSource))
		}
		var task platform.Record
		job := source.Text("jobId")
		if *train || strings.TrimSpace(job) != "" {
			var raw json.RawMessage
			task, raw, err = queryModelSourceTask(ctx, api, job)
			if err != nil {
				return err
			}
			if format == "json" {
				if agentMode(cmd) {
					return agentResult(cmd, agentRecord(task, modelSourceTaskAgentFields...))
				}
				return output.JSON(out, json.RawMessage(raw))
			}
		}
		if *train {
			taskFields := []recordColumn{{"jobId", "jobId"}, {"任务Id", "taskId"}, {"任务名称", "taskName"}, {"业务编码", "businessId"},
				{"任务类型", "jobType"}, {"镜像", "image"}, {"资源规格", "imageSpecificInfo"}, {"历史记录数目", "maxHistoryNum"}}
			for _, col := range taskFields {
				fmt.Fprintf(out, "%s：%s\n", col.title, catalogValue(task, col.key))
			}
			return nil
		}
		return renderModelSource(out, source, task, 0)
	})
	return cmd
}

func queryModelSource(ctx context.Context, api *platform.API, modelID string) (platform.Record, json.RawMessage, error) {
	detail, _, err := postModelSource(ctx, api, modelPrefix+"queryDetail", "modelId", modelID)
	if err != nil {
		return nil, nil, err
	}
	sourceID := detail.Text("sourceId")
	if strings.TrimSpace(sourceID) == "" {
		return nil, nil, errors.New("模型来源为空，无法继续溯源（模型详情缺少 result.sourceId）")
	}
	return postModelSource(ctx, api, "/ai/backend/mtp/offlinemodel/version/queryDetail", "versionId", sourceID)
}

func queryModelSourceTask(ctx context.Context, api *platform.API, jobID string) (platform.Record, json.RawMessage, error) {
	if strings.TrimSpace(jobID) == "" {
		return nil, nil, errors.New("模型溯源缺少有效的 result.jobId，无法查询训练任务")
	}
	linked, raw, err := postModelSource(ctx, api, "/ai/backend/mtp/traintask/queryModelTaskDetail", "jobId", jobID)
	if err != nil {
		return nil, nil, err
	}
	task := linked.Object("jobHistoryDetail")
	if task == nil {
		return nil, nil, errors.New("训练任务响应缺少有效的 result.jobHistoryDetail")
	}
	return task, raw, nil
}

func postModelSource(ctx context.Context, api *platform.API, path, key, value string) (platform.Record, json.RawMessage, error) {
	payload, err := api.JSON(ctx, http.MethodPost, path, nil, map[string]string{key: value})
	if err != nil {
		return nil, nil, err
	}
	record, err := platform.Result(payload, "查询模型溯源", false)
	return record, payload, err
}

func renderModelSource(out io.Writer, source, task platform.Record, parentSection int) error {
	writeHeading := func(section int, title string) error {
		if parentSection != 0 {
			return output.WriteSectionHeading(out, title, parentSection, section)
		}
		if task != nil {
			return output.WriteSectionHeading(out, title, section)
		}
		return output.WriteSectionHeading(out, title)
	}
	fields := output.Fields{}
	for _, col := range []recordColumn{{"输出名称", "modelName"}, {"模型版本", "modelVersion"}, {"敏感", "sensitive"}, {"业务编码", "businessId"},
		{"状态", "status"}, {"创建时间", "createTime"}, {"描述", "description"}, {"来源", "source"}, {"存储桶", "bucketName"}} {
		value := catalogValue(source, col.key)
		if col.key == "sensitive" {
			value = "否"
			if string(source[col.key]) == "1" {
				value = "是"
			}
		}
		if col.key == "status" {
			value = "未发布"
			if string(source[col.key]) == "1" {
				value = "已发布"
			}
		}
		fields = append(fields, output.Field{Key: col.title, Value: value})
	}
	if err := writeHeading(1, "输出版本基本信息"); err != nil {
		return err
	}
	if err := fields.Table(out); err != nil {
		return err
	}
	if task != nil {
		taskFields := []recordColumn{{"任务id", "taskId"}, {"任务名称", "taskName"}, {"业务编码", "businessId"}, {"业务场景", "scene"}, {"业务子场景", "subScene"},
			{"任务类型", "jobType"}, {"镜像", "image"}, {"资源规格", "imageSpecificInfo"}, {"工作节点数", "infraSize"}, {"执行时间", "createTime"},
			{"历史记录数目", "maxHistoryNum"}, {"超时时间(s)", "taskMaxTime"}}
		fields = output.Fields{}
		for _, col := range taskFields {
			fields = append(fields, output.Field{Key: col.title, Value: catalogValue(task, col.key)})
		}
		if err := writeHeading(2, "任务基本信息"); err != nil {
			return err
		}
		return fields.Table(out)
	}
	return nil
}
