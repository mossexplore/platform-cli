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

func newServiceMetrics(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use: "metrics MODEL_NAME [MODEL_VERSION]", Short: "查看模型服务最近 24 小时的请求数、成功率和时延等指标",
		Long: "按模型名称和版本查看服务最近 24 小时的监控。省略模型版本时使用 " + serviceMonitorDefaultVersion +
			"。默认在 Windows 的 " + metricsreport.DirectoryPath + " 生成 HTML 报告并打开。" +
			"默认目录不可用或非 Windows 系统时，改存到执行命令的当前目录，并跳过历史清理。\n\n" +
			"默认目录最多保留 10 份 HTML 报告。目录中已有 10 份及以上时，需要先清理历史报告再生成新报告。" +
			"如需保留全部历史并继续生成，请加 --keep-history。",
		Annotations: map[string]string{"html_output": "true"},
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				return usageError{errors.New("模型名称不能为空")}
			}
			return maximumArgs(2)(cmd, args)
		},
	}
	cmd.Flags().StringP("output", "o", "html", "输出格式为 html、table 或 json")
	keepHistory := cmd.Flags().Bool("keep-history", false, "保留全部历史并继续生成报告，仅用于 HTML 输出")
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		name, version := strings.TrimSpace(args[0]), serviceMonitorDefaultVersion
		if len(args) == 2 && strings.TrimSpace(args[1]) != "" {
			version = strings.TrimSpace(args[1])
		}
		ctx := cmd.Context()
		if err := api.RequireRelatedCommand(ctx, "service list"); err != nil {
			return fmt.Errorf("查询服务列表失败：%w", err)
		}
		target, err := findServiceMonitorTarget(ctx, api, name, version)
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
