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
}{
	{"totalNum", "请求总数", "次"},
	{"successRatePct", "成功率", "%"},
	{"successNum", "请求成功数", "次"},
	{"failNum", "请求失败数", "次"},
	{"avgReqLength", "平均请求长度", "字节"},
	{"avgRspLength", "平均响应长度", "字节"},
	{"avgTimeout", "平均时延", "毫秒"},
	{"maxConcurrent", "最大并行数", "次"},
	{"maxTps", "最大QPS", "次/秒"},
	{"p95Timeout", "P95耗时", "毫秒"},
	{"p99Timeout", "P99耗时", "毫秒"},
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
	result["topErrorCodes"] = summarizeMonitorErrorCodes(codeCounts)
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

type monitorErrorCodeCount struct {
	Code       string `json:"code"`
	PointCount int    `json:"pointCount"`
}

func summarizeMonitorErrorCodes(counts map[string]int) map[string]any {
	codes := make([]monitorErrorCodeCount, 0, len(counts))
	for code, count := range counts {
		codes = append(codes, monitorErrorCodeCount{code, count})
	}
	sort.Slice(codes, func(i, j int) bool {
		if codes[i].PointCount != codes[j].PointCount {
			return codes[i].PointCount > codes[j].PointCount
		}
		return codes[i].Code < codes[j].Code
	})
	limit, other := min(5, len(codes)), 0
	for _, code := range codes[limit:] {
		other += code.PointCount
	}
	return map[string]any{"codes": codes[:limit], "otherPointCount": other}
}
