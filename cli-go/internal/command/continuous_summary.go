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

type continuousExecution struct {
	Status      string          `json:"status"`
	CreateTime  json.RawMessage `json:"createTime"`
	StatusTime  json.RawMessage `json:"statusTime"`
	BeginTime   *int64          `json:"beginTime"`
	EndTime     *int64          `json:"endTime"`
	ElapsedTime *int64          `json:"elapsedTime"`
}

// The elapsed-time endpoint is optional on older deployments. Keep the pipeline
// fields from the graph even when no execution timestamps are available.
func queryContinuousExecution(ctx context.Context, api *platform.API, job continuousJobDetail, graph platform.Record) *continuousExecution {
	summary := &continuousExecution{
		Status: graph.Text("status"), CreateTime: graph["createTime"], StatusTime: graph["statusTime"],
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
	summary.setTaskTimes(tasks)
	return summary
}

func (e *continuousExecution) setTaskTimes(tasks []platform.Record) {
	// Task order is not chronological. Either endpoint may be missing.
	var begin, finish int64
	for _, task := range tasks {
		if ms := summaryMillis(task["beginTime"]); ms > 0 && (begin == 0 || ms < begin) {
			begin = ms
		}
		finish = max(finish, summaryMillis(task["statusTime"]))
	}
	if begin > 0 {
		e.BeginTime = &begin
	}
	if finish > 0 {
		e.EndTime = &finish
	}
	if begin > 0 && finish >= begin {
		elapsed := finish - begin
		e.ElapsedTime = &elapsed
	}
}

func (e *continuousExecution) htmlSummary() workflowreport.ExecutionSummary {
	summary := workflowreport.ExecutionSummary{
		Status:   continuousStatusStyle(e.Status),
		Created:  summaryDate(summaryMillis(e.CreateTime)),
		Finished: summaryDate(summaryMillis(e.StatusTime)),
		Started:  "-", Ended: "-", Elapsed: "-",
	}
	if e.BeginTime != nil {
		summary.Started = summaryDate(*e.BeginTime)
	}
	if e.EndTime != nil {
		summary.Ended = summaryDate(*e.EndTime)
	}
	if e.ElapsedTime != nil {
		summary.Elapsed = continuousElapsedText(*e.ElapsedTime)
	}
	return summary
}

func summaryDate(ms int64) string {
	if ms <= 0 {
		return "-"
	}
	return time.UnixMilli(ms).In(beijing).Format(time.DateTime)
}

func summaryMillis(raw json.RawMessage) int64 {
	date, ok := recordTime(raw)
	if !ok || date.UnixMilli() <= 0 || date.In(beijing).Year() > 9999 {
		return 0
	}
	return date.UnixMilli()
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
