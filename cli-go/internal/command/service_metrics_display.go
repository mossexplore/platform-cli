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
)

var serviceMonitorMetrics = [...]struct {
	key, label, unit string
}{
	{"totalNum", "请求总数", "次"},
	{"successRate", "成功率", "%"},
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
	noRequests bool
	errorCode  *string
}

func serviceMonitorPoints(rows []platform.Record) ([]serviceMonitorPoint, error) {
	points := make([]serviceMonitorPoint, 0, len(rows))
	for i, row := range rows {
		at, ok := recordTime(row["staticTime"])
		if !ok {
			return nil, fmt.Errorf("服务监控第 %d 个数据点缺少有效的 staticTime", i+1)
		}
		point := serviceMonitorPoint{time: at.In(beijing)}
		for j, spec := range serviceMonitorMetrics {
			if j == monitorRate {
				continue
			}
			point.values[j] = monitorNumber(row, spec.key)
		}
		if total := point.values[monitorTotal]; total != nil && *total == 0 {
			point.noRequests = true
		} else if rate := monitorNumber(row, "successRate"); rate != nil && *rate <= 1 {
			percent := *rate * 100
			point.values[monitorRate] = &percent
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
			} else if i == monitorRate && point.noRequests {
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
