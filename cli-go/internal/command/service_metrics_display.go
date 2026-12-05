package command

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

const (
	monitorTotal = iota
	monitorRate
	monitorSuccess
	monitorFailure
)

var serviceMonitorMetrics = [...]struct {
	key, label, unit string
	baseline         output.SeriesBaseline
}{
	{"totalNum", "请求总数", "次", output.SeriesZero},
	{"successRatePct", "成功率", "%", output.SeriesPercent},
	{"successNum", "请求成功数", "次", output.SeriesZero},
	{"failNum", "请求失败数", "次", output.SeriesZero},
	{"avgReqLength", "平均请求长度", "字节", output.SeriesAuto},
	{"avgRspLength", "平均响应长度", "字节", output.SeriesAuto},
	{"avgTimeout", "平均时延", "毫秒", output.SeriesAuto},
	{"maxConcurrent", "最大并行数", "次", output.SeriesZero},
	{"maxTps", "最大QPS", "次/秒", output.SeriesZero},
	{"p95Timeout", "P95耗时", "毫秒", output.SeriesAuto},
	{"p99Timeout", "P99耗时", "毫秒", output.SeriesAuto},
}

type serviceMonitorPoint struct {
	time       time.Time
	values     [len(serviceMonitorMetrics)]*float64
	rateStatus string
	errorCode  *string
}

func serviceMonitorPoints(rows []platform.Record) ([]serviceMonitorPoint, error) {
	points := make([]serviceMonitorPoint, 0, len(rows))
	for i, row := range rows {
		at, ok := recordTime(row["staticTime"])
		if !ok {
			return nil, fmt.Errorf("服务监控第 %d 个数据点缺少有效的 staticTime", i+1)
		}
		point := serviceMonitorPoint{time: at.In(beijing), rateStatus: "missing"}
		for j, spec := range serviceMonitorMetrics {
			if j == monitorRate {
				continue
			}
			point.values[j] = monitorNumber(row, spec.key)
		}
		if total := point.values[monitorTotal]; total != nil && *total == 0 {
			point.rateStatus = "noRequests"
		} else if rate := monitorNumber(row, "successRate"); rate != nil && *rate <= 1 {
			percent := *rate * 100
			point.values[monitorRate], point.rateStatus = &percent, "available"
		}
		if hasAgentValue(row["topErrCode"]) {
			code := fieldText(row["topErrCode"])
			point.errorCode = &code
		}
		points = append(points, point)
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].time.Before(points[j].time) })
	return points, nil
}

func monitorNumber(row platform.Record, key string) *float64 {
	number, err := strconv.ParseFloat(fieldText(row[key]), 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || number < 0 {
		return nil
	}
	return &number
}

type serviceMonitorExtreme struct {
	Time  time.Time `json:"time"`
	Value float64   `json:"value"`
}

type serviceMonitorSummary struct {
	Unit        string                 `json:"unit"`
	ValidPoints int                    `json:"validPoints"`
	Min         *serviceMonitorExtreme `json:"min"`
	Max         *serviceMonitorExtreme `json:"max"`
	Sum         *float64               `json:"sum,omitempty"`
	Overall     *float64               `json:"overall,omitempty"`
}

func summarizeServiceMonitor(target serviceMonitorTarget, window serviceMonitorRange, points []serviceMonitorPoint) map[string]any {
	result := map[string]any{
		"modelName": target.ModelName, "modelVersion": target.ModelVersion, "env": target.Env,
		"range": window, "sampleCount": len(points), "dataStatus": "ok",
	}
	if len(points) == 0 {
		result["dataStatus"] = "noData"
	}
	if interval, ok := monitorSampleInterval(points); ok {
		result["sampleIntervalMillis"] = interval
	}
	metrics, reasons := serviceMonitorNumericSummary(points)
	var noRequests, missingRate int
	codeCounts := map[string]int{}
	keyPoints := make([]map[string]any, 0, len(reasons))
	for i, point := range points {
		switch point.rateStatus {
		case "noRequests":
			noRequests++
		case "missing":
			missingRate++
		}
		if point.errorCode != nil {
			codeCounts[*point.errorCode]++
		}
		if reasons[i] != nil {
			row := map[string]any{"time": point.time, "reasons": reasons[i], "rateStatus": point.rateStatus, "topErrCode": point.errorCode}
			for i, spec := range serviceMonitorMetrics {
				row[spec.key] = point.values[i]
			}
			keyPoints = append(keyPoints, row)
		}
	}
	result["metrics"], result["keyPoints"] = metrics, keyPoints
	result["noRequestPoints"], result["missingRatePoints"] = noRequests, missingRate
	result["topErrorCodes"] = output.TopSeriesCategories(codeCounts, 5)
	return result
}

func serviceMonitorNumericSummary(points []serviceMonitorPoint) (map[string]serviceMonitorSummary, map[int][]string) {
	metrics := make(map[string]serviceMonitorSummary, len(serviceMonitorMetrics))
	reasons := map[int][]string{}
	for index, spec := range serviceMonitorMetrics {
		summary := serviceMonitorSummary{Unit: spec.unit}
		minIndex, maxIndex := -1, -1
		var sum float64
		for i, point := range points {
			value := point.values[index]
			if value == nil {
				continue
			}
			summary.ValidPoints++
			sum += *value
			if minIndex < 0 || *value < *points[minIndex].values[index] {
				minIndex = i
			}
			if maxIndex < 0 || *value > *points[maxIndex].values[index] {
				maxIndex = i
			}
		}
		if minIndex >= 0 {
			summary.Min = &serviceMonitorExtreme{points[minIndex].time, *points[minIndex].values[index]}
			summary.Max = &serviceMonitorExtreme{points[maxIndex].time, *points[maxIndex].values[index]}
			reasons[minIndex] = append(reasons[minIndex], spec.key+"Min")
			reasons[maxIndex] = append(reasons[maxIndex], spec.key+"Max")
		}
		if len(points) > 0 && summary.ValidPoints == len(points) && !math.IsInf(sum, 0) &&
			(index == monitorTotal || index == monitorSuccess || index == monitorFailure) {
			summary.Sum = &sum
		}
		metrics[spec.key] = summary
	}
	total, success := metrics["totalNum"].Sum, metrics["successNum"].Sum
	if total != nil && success != nil && *total > 0 && *success <= *total {
		percent := *success / *total * 100
		rate := metrics["successRatePct"]
		rate.Overall = &percent
		metrics["successRatePct"] = rate
	}
	return metrics, reasons
}

func monitorSampleInterval(points []serviceMonitorPoint) (int64, bool) {
	if len(points) < 2 {
		return 0, false
	}
	interval := points[1].time.Sub(points[0].time)
	if interval <= 0 || interval%time.Millisecond != 0 {
		return 0, false
	}
	for i := 2; i < len(points); i++ {
		if points[i].time.Sub(points[i-1].time) != interval {
			return 0, false
		}
	}
	return interval.Milliseconds(), true
}

func serviceMonitorTable(out io.Writer, points []serviceMonitorPoint) error {
	headers := []string{"时间（北京时间）"}
	for _, spec := range serviceMonitorMetrics {
		headers = append(headers, spec.label+"（"+spec.unit+"）")
	}
	headers = append(headers, "Top错误码")
	rows := make([][]string, 0, len(points))
	for _, point := range points {
		row := []string{point.time.Format("2006-01-02 15:04:05")}
		for i, value := range point.values {
			cell := "-"
			if value != nil {
				cell = strconv.FormatFloat(*value, 'f', -1, 64)
			} else if i == monitorRate && point.rateStatus == "noRequests" {
				cell = "无请求"
			}
			row = append(row, cell)
		}
		code := "-"
		if point.errorCode != nil {
			code = *point.errorCode
		}
		rows = append(rows, append(row, code))
	}
	return output.Table(out, headers, rows, 0)
}

func serviceMonitorDashboard(out io.Writer, target serviceMonitorTarget, window serviceMonitorRange, points []serviceMonitorPoint, ascii bool) error {
	if _, err := fmt.Fprintf(out, "模型 %s · 版本 %s · 环境 %s\n%s 至 %s（北京时间） · %d 个采样点\n",
		target.ModelName, target.ModelVersion, target.Env, window.Start.Format("2006-01-02 15:04:05"),
		window.End.Format("2006-01-02 15:04:05"), len(points)); err != nil {
		return err
	}
	metrics, _ := serviceMonitorNumericSummary(points)
	if total := metrics["totalNum"].Sum; total != nil {
		summary := "请求总数 " + strconv.FormatFloat(*total, 'f', -1, 64)
		if rate := metrics["successRatePct"].Overall; rate != nil {
			summary += fmt.Sprintf(" · 整体成功率 %.2f%%", *rate)
		} else if *total == 0 {
			summary += " · 无请求"
		}
		if _, err := fmt.Fprintln(out, summary); err != nil {
			return err
		}
	}
	panels := make([]output.SeriesPanel, 0, len(serviceMonitorMetrics)+1)
	for i, spec := range serviceMonitorMetrics {
		panel := output.SeriesPanel{Title: spec.label + "（" + spec.unit + "）", Baseline: spec.baseline}
		summary := metrics[spec.key]
		if summary.Max != nil {
			label, extreme := "最高", summary.Max
			if i == monitorRate {
				label, extreme = "最低", summary.Min
			}
			panel.Note = fmt.Sprintf("%s %s%s · %s", label, strconv.FormatFloat(extreme.Value, 'f', -1, 64), spec.unit, extreme.Time.Format("01-02 15:04:05"))
		}
		for _, point := range points {
			panel.Samples = append(panel.Samples, output.SeriesSample{Time: point.time, Value: point.values[i]})
		}
		panels = append(panels, panel)
	}
	codes := output.SeriesPanel{Title: "Top错误码", Categorical: true}
	for _, point := range points {
		if point.errorCode != nil {
			codes.Samples = append(codes.Samples, output.SeriesSample{Time: point.time, Category: *point.errorCode})
		}
	}
	return output.WriteSeriesDashboard(out, window.Start, window.End, append(panels, codes), ascii)
}
