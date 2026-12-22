package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/metricsreport"
	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const serviceMonitorPath = "/ai/backend/mep/monitor/queryServiceMonitorInfo"
const serviceMonitorDefaultVersion = "1.0.0"

type serviceMonitorTarget struct {
	ModelName    string `json:"modelName"`
	ModelVersion string `json:"modelVersion"`
	Env          string `json:"env"`
}

type serviceMonitorRange struct {
	Start time.Time
	End   time.Time
}

type monitorCommandSpec struct {
	group, nameArg, versionArg string
	subject, title             string
	resolve                    func(context.Context, *platform.API, string, string) (serviceMonitorTarget, error)
}

func newServiceMetrics(options Options, load loadConfig) *cobra.Command {
	return newMonitorCommand(options, load, monitorCommandSpec{
		group: "service", nameArg: "MODEL_NAME", versionArg: "MODEL_VERSION",
		subject: "模型", title: "模型服务", resolve: findServiceMonitorTarget,
	})
}

func newLMServiceMetrics(options Options, load loadConfig) *cobra.Command {
	return newMonitorCommand(options, load, monitorCommandSpec{
		group: "lm-service", nameArg: "LMS_NAME", versionArg: "LMS_VERSION",
		subject: "大模型服务", title: "大模型服务的模型网关",
		resolve: func(_ context.Context, _ *platform.API, name, version string) (serviceMonitorTarget, error) {
			return serviceMonitorTarget{ModelName: name, ModelVersion: version, Env: "lms"}, nil
		},
	})
}

func newMonitorCommand(options Options, load loadConfig, spec monitorCommandSpec) *cobra.Command {
	example := "ml " + spec.group + " metrics " + spec.nameArg
	cmd := &cobra.Command{
		Use:   "metrics " + spec.nameArg + " [" + spec.versionArg + "]",
		Short: "查看" + spec.title + "最近 24 小时的监控指标",
		Long: "查询" + spec.title + "最近 24 小时的请求数、成功率与时延，默认生成 HTML 报告并自动打开。\n\n" +
			"报告默认保存至 " + metricsreport.DirectoryPath + "，目录不可用时回退至当前目录且不触发清理。\n\n" +
			"默认目录中 HTML 文件达到 10 个时，交互终端会列出本工具生成的普通服务和模型网关历史报告，两次确认后删除。非交互模式直接报错。加 --keep-history 可跳过清理。",
		Annotations: map[string]string{"html_output": "true"},
		Example: "# 生成默认版本最近 24 小时的监控报告\n" + example + " --keep-history\n\n" +
			"# 以表格输出指定版本的监控指标\n" + example + " " + spec.versionArg + " -o table",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				return usageError{errors.New(spec.subject + "名称不能为空")}
			}
			return maximumArgs(2)(cmd, args)
		},
	}
	outputFlag(cmd)
	keepHistory := cmd.Flags().Bool("keep-history", false, "跳过默认目录历史报告清理并继续生成（仅 HTML 输出生效）")
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		name, version := strings.TrimSpace(args[0]), serviceMonitorDefaultVersion
		if len(args) == 2 && strings.TrimSpace(args[1]) != "" {
			version = strings.TrimSpace(args[1])
		}
		ctx := cmd.Context()
		target, err := spec.resolve(ctx, api, name, version)
		if err != nil {
			return err
		}
		end := time.Now().Truncate(time.Millisecond).In(beijing)
		window := serviceMonitorRange{Start: end.Add(-24 * time.Hour), End: end}
		payload, result, err := queryServiceMonitor(ctx, api, target, window)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if format == "json" {
			return output.JSON(out, payload)
		}
		var rows []platform.Record
		if err := json.Unmarshal(result["data"], &rows); err != nil {
			return errors.New("服务监控响应缺少有效的 data 列表")
		}
		points, err := serviceMonitorPoints(rows)
		if err != nil {
			return err
		}
		if len(points) == 0 {
			_, err := fmt.Fprintln(out, "该时间范围暂无监控数据")
			return err
		}
		if format == "table" {
			return serviceMonitorTable(out, points)
		}
		return saveServiceMonitorReport(cmd, target, window, points, *keepHistory)
	})
	return cmd
}

func findServiceMonitorTarget(ctx context.Context, api *platform.API, name, version string) (serviceMonitorTarget, error) {
	var empty serviceMonitorTarget
	if err := api.RequireRelatedCommand(ctx, "service list"); err != nil {
		return empty, fmt.Errorf("查询服务列表失败：%w", err)
	}
	request := serviceListDefaults()
	request["modelName"], request["modelVersion"] = name, version
	request["serviceName"], request["businessId"], request["clusterBusinessId"] = nil, api.BusinessID(), api.BusinessID()
	request["pageSize"] = 100
	var returned int
	seenPages := map[string]bool{}
	environments := map[string]bool{}
	for page := 1; ; page++ {
		request["pageIndex"] = page
		payload, err := api.JSON(ctx, http.MethodPost, "/ai/backend/mep/services/queryList", nil, request)
		if err != nil {
			return empty, fmt.Errorf("查询服务列表失败：%w", err)
		}
		result, err := platform.Result(payload, "查询服务列表", false)
		if err != nil {
			return empty, err
		}
		var total *int
		if json.Unmarshal(result["count"], &total) != nil || total == nil || *total < 0 {
			return empty, errors.New("服务列表响应缺少有效的 count")
		}
		if *total == 0 && !hasAgentValue(result["services"]) {
			break
		}
		rows, err := responseRecords(result, "services")
		if err != nil {
			return empty, err
		}
		pageData := string(result["services"])
		if len(rows) == 0 && returned < *total || len(rows) > 0 && seenPages[pageData] {
			return empty, errors.New("服务列表分页结果不完整或重复，无法确定监控环境")
		}
		seenPages[pageData] = true
		for _, row := range rows {
			if row.Text("modelName") != name || row.Text("modelVersion") != version {
				continue
			}
			env := strings.TrimSpace(row.Text("env"))
			if env == "" {
				return empty, errors.New("匹配的服务缺少有效的 env，无法定位监控环境")
			}
			environments[env] = true
		}
		returned += len(rows)
		if returned >= *total {
			break
		}
	}
	var names []string
	for env := range environments {
		names = append(names, env)
	}
	switch len(names) {
	case 0:
		return empty, fmt.Errorf("当前业务未找到模型 %q 版本 %q 的服务", name, version)
	case 1:
		return serviceMonitorTarget{ModelName: name, ModelVersion: version, Env: names[0]}, nil
	default:
		sort.Strings(names)
		return empty, fmt.Errorf("模型 %q 版本 %q 匹配多个监控环境：%s", name, version, strings.Join(names, "、"))
	}
}

func queryServiceMonitor(ctx context.Context, api *platform.API, target serviceMonitorTarget, window serviceMonitorRange) (json.RawMessage, platform.Record, error) {
	request := struct {
		serviceMonitorTarget
		BeginTime int64 `json:"beginTime"`
		EndTime   int64 `json:"endTime"`
	}{target, window.Start.UnixMilli(), window.End.UnixMilli()}
	payload, err := api.JSON(ctx, http.MethodPost, serviceMonitorPath, nil, request)
	if err != nil {
		return nil, nil, fmt.Errorf("查询服务监控失败：%w", err)
	}
	result, err := platform.Result(payload, "查询服务监控", false)
	if err != nil {
		return nil, nil, err
	}
	return payload, result, nil
}
