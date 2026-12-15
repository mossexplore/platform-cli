package command

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/mossexplore/platform-cli/cli-go/internal/workflowreport"
)

const continuousElapsedPath = "/ai/backend/experiment/taskElapsedTime"

// The elapsed-time endpoint is optional on older deployments. Keep the pipeline
// fields from the graph even when no execution timestamps are available.
func continuousJobSummary(ctx context.Context, api *platform.API, job continuousJobDetail, graph platform.Record) workflowreport.ExecutionSummary {
	created, _ := summaryTimestamp(graph["createTime"])
	finished, _ := summaryTimestamp(graph["statusTime"])
	summary := workflowreport.ExecutionSummary{
		Status:  continuousStatusStyle(graph.Text("status")),
		Created: created, Finished: finished, Started: "-", Ended: "-", Elapsed: "-",
	}
	if strings.TrimSpace(job.ExperimentID) == "" {
		return summary
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	payload, err := api.JSON(ctx, http.MethodPost, continuousElapsedPath, nil, map[string]any{
		"version": "1.0", "meta": map[string]string{"uuid": localstate.NewID()},
		"data": map[string]string{"businessId": api.BusinessID(), "experimentId": job.ExperimentID, "experimentJobId": job.ExperimentJobID},
	})
	if err != nil {
		return summary
	}
	result, err := platform.Result(payload, "查询执行耗时", false)
	if err != nil {
		return summary
	}
	var tasks []platform.Record
	if json.Unmarshal(result.Object("data")["task"], &tasks) != nil || len(tasks) == 0 {
		return summary
	}
	var begin, finish int64
	for _, task := range tasks {
		if text, ms := summaryTimestamp(task["beginTime"]); ms > 0 && (begin == 0 || ms < begin) {
			summary.Started, begin = text, ms
		}
		if text, ms := summaryTimestamp(task["statusTime"]); ms > finish {
			summary.Ended, finish = text, ms
		}
	}
	if begin > 0 && finish > 0 {
		summary.Elapsed = continuousElapsedText(finish - begin)
	}
	return summary
}

func summaryTimestamp(raw json.RawMessage) (string, int64) {
	date, ok := recordTime(raw)
	if !ok || date.UnixMilli() <= 0 || date.In(beijing).Year() > 9999 {
		return "-", 0
	}
	return date.In(beijing).Format(time.DateTime), date.UnixMilli()
}

func continuousElapsedText(millis int64) string {
	if millis < 0 {
		return "-"
	}
	seconds := millis / 1000
	text := fmt.Sprintf("%d秒", seconds%60)
	if seconds >= 60 {
		text = fmt.Sprintf("%d分 %s", seconds/60%60, text)
	}
	if seconds >= 3600 {
		text = fmt.Sprintf("%d小时 %s", seconds/3600%24, text)
	}
	if seconds >= 86400 {
		text = fmt.Sprintf("%d天 %s", seconds/86400, text)
	}
	return text
}
