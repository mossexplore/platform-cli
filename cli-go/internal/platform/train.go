package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
)

const trainPrefix = "/ai/backend/modelDev/modelTrain/"
const trainInstancePrefix = "/ai/backend/mtp/traintask/"

const TrainMaxPageSize = 200

type Record map[string]json.RawMessage

func (record Record) Text(key string) string {
	var value string
	_ = json.Unmarshal(record[key], &value)
	return value
}

func (record Record) Object(key string) Record {
	var value Record
	_ = json.Unmarshal(record[key], &value)
	return value
}

func (record Record) Put(key string, value any) error {
	encoded, err := json.Marshal(value)
	if err == nil {
		record[key] = encoded
	}
	return err
}

func Result(payload json.RawMessage, action string, requireDescription bool) (Record, error) {
	var envelope struct {
		Result Record `json:"result"`
	}
	if json.Unmarshal(payload, &envelope) != nil || envelope.Result == nil {
		return nil, fmt.Errorf("%s失败：响应缺少 result", action)
	}
	var code *int
	if json.Unmarshal(envelope.Result["code"], &code) != nil || code == nil || *code != 0 ||
		requireDescription && envelope.Result.Text("des") != "success" {
		return nil, fmt.Errorf("%s失败：服务端未确认成功", action)
	}
	return envelope.Result, nil
}

type Page struct {
	Count     int      `json:"count"`
	PageIndex int      `json:"pageIndex"`
	PageSize  int      `json:"pageSize"`
	Items     []Record `json:"items"`
}

func trainPage(source Record, field string, page, size int, allowOmittedEmpty bool) (Page, error) {
	value := Page{PageIndex: page, PageSize: size, Items: []Record{}}
	var count *int
	if json.Unmarshal(source["count"], &count) != nil || count == nil || *count < 0 {
		return value, errors.New("查询响应缺少有效的 count")
	}
	value.Count = *count
	if value.Count == 0 && allowOmittedEmpty {
		return value, nil
	}
	if json.Unmarshal(source[field], &value.Items) != nil || value.Items == nil {
		return value, fmt.Errorf("查询响应缺少有效的 %s 数组", field)
	}
	for _, record := range value.Items {
		if record == nil {
			return value, fmt.Errorf("查询响应中的 %s 包含无效记录", field)
		}
	}
	return value, nil
}

type TrainListQuery struct {
	Page, Size           int
	Name, TaskID, JobID  string
	SortField, SortOrder string
	Statuses             []string
	AllBusiness          bool
}

func (a *API) TrainList(ctx context.Context, query TrainListQuery) (Page, error) {
	if query.Page < 1 || query.Size < 1 || query.Size > TrainMaxPageSize {
		return Page{}, fmt.Errorf("page 必须大于等于 1，page-size 必须为 1 到 %d", TrainMaxPageSize)
	}
	statuses := query.Statuses
	if statuses == nil {
		statuses = []string{}
	}
	mlops := a.PlatformType() == "mlops"
	data := map[string]any{
		"taskName": query.Name, "taskType": nil, "taskType1": "mtp-all", "businessId": a.BusinessID(),
		"category": "mtp-all", "tags": nil, "pageIndex": query.Page, "pageSize": query.Size,
		"jobStatus": statuses, "taskId": query.TaskID, "jobId": query.JobID,
	}
	if query.AllBusiness {
		data["businessId"] = nil
	}
	if query.SortField != "" {
		data["sortField"] = query.SortField
	}
	if query.SortOrder != "" {
		data["sortOrder"] = query.SortOrder
	}
	for _, field := range strings.Fields("cronFlag depTask scene subScene teamId noRunDays createUser updateUser trainEngine trainMode distFramework isDeleted region scope inputName algorithmName algoInputName algorithmVersion taskOwner imagePackageId bucketName inputTaskId taskStr customLabels") {
		data[field] = ""
	}
	for _, field := range []string{"noticeTime", "updateNoticeTime", "taskTags"} {
		data[field] = []string{}
	}
	for _, field := range []string{"private", "baseInfo", "external", "sharing", "running", "excludeSpecFlag"} {
		data[field] = false
	}
	for _, field := range []string{"beginTime", "endTime", "updateBeginTime", "updateEndTime"} {
		data[field] = nil
	}
	path, body := trainPrefix+"list", any(map[string]any{"data": data})
	if mlops {
		path, body = trainInstancePrefix+"queryList", data
		data["inputJobId"], data["jobStr"] = "", ""
	} else {
		data["reverseTaskTags"], data["reverseTags"] = []string{}, []string{}
	}
	payload, err := a.JSON(ctx, http.MethodPost, path, nil, body)
	if err != nil {
		return Page{}, err
	}
	result, err := Result(payload, "查询训练任务", false)
	if err != nil {
		return Page{}, err
	}
	if !mlops {
		result = result.Object("data")
	}
	return trainPage(result, "taskInfos", query.Page, query.Size, mlops)
}

func findTrainRecord(ctx context.Context, id, key string, query func(context.Context, int) (Page, error)) (Record, error) {
	seen := make(map[string]bool)
	for page := 1; ; page++ {
		result, err := query(ctx, page)
		if err != nil {
			return nil, err
		}
		newItems := false
		for _, item := range result.Items {
			value := item.Text(key)
			if value == id {
				return item, nil
			}
			if value != "" && !seen[value] {
				seen[value] = true
				newItems = true
			}
		}
		if len(result.Items) == 0 || page > (result.Count-1)/result.PageSize {
			return nil, fmt.Errorf("当前业务下未找到 %s %s", key, id)
		}
		if !newItems {
			return nil, errors.New("分页未返回新记录，无法确认查找结果")
		}
	}
}

func (a *API) TrainTask(ctx context.Context, taskID string) (Record, error) {
	// Filter on the server and verify the exact ID before using any task metadata.
	result, err := a.TrainList(ctx, TrainListQuery{TaskID: taskID, Page: 1, Size: 10})
	if err != nil {
		return nil, err
	}
	for _, task := range result.Items {
		if task.Text("taskId") == taskID {
			return task, nil
		}
	}
	return nil, fmt.Errorf("当前业务下未找到 taskId %s", taskID)
}

func (a *API) TrainDetail(ctx context.Context, taskID, teamID string, strict bool) (Record, error) {
	payload, err := a.JSON(ctx, http.MethodPost, trainPrefix+"detailNew", nil,
		map[string]any{"data": map[string]string{"id": taskID, "businessId": a.BusinessID(), "teamId": teamID}})
	if err != nil {
		return nil, err
	}
	result, err := Result(payload, "获取训练任务详情", strict)
	if err != nil {
		return nil, err
	}
	detail := result.Object("data")
	if detail == nil {
		return nil, errors.New("训练任务详情缺少有效的 result.data")
	}
	return detail, nil
}

func IsPeriodicTrainTask(task Record) bool {
	cron := task.Object("trainTaskCron")
	if cron == nil {
		return false
	}
	rawPeriod := bytes.TrimSpace(cron["cronPeriod"])
	if len(rawPeriod) == 0 || rawPeriod[0] == '"' {
		return false
	}
	var period float64
	if json.Unmarshal(rawPeriod, &period) != nil || period != 5 {
		return false
	}
	rawInterval := bytes.TrimSpace(cron["cronInterval"])
	return len(rawInterval) > 0 && string(rawInterval) != "null"
}

type TrainHistoryQuery struct {
	Page       int
	Size       int
	LatestFlag string
	SortField  string
	SortOrder  string
	Statuses   []string
}

func (a *API) TrainInstances(ctx context.Context, task Record, page, size int, sortField string) (Page, error) {
	for _, field := range []string{"taskId", "businessId", "taskType"} {
		if strings.TrimSpace(task.Text(field)) == "" {
			return Page{}, fmt.Errorf("训练任务缺少有效的 %s", field)
		}
	}
	body := map[string]any{
		"taskId": task.Text("taskId"), "businessId": task.Text("businessId"), "jobType": task.Text("taskType"),
		"pageIndex": page, "pageSize": size, "sortField": sortField, "sortOrder": "ascend",
	}
	return a.trainJobPage(ctx, "queryJobInstanceByTaskId", page, size, body)
}

func (a *API) TrainHistory(ctx context.Context, taskID string, q TrainHistoryQuery) (Page, error) {
	latestFlag := q.LatestFlag
	if latestFlag == "" {
		latestFlag = "true"
	}
	sortField := q.SortField
	if sortField == "" {
		sortField = "createTime"
	}
	sortOrder := q.SortOrder
	if sortOrder == "" {
		sortOrder = "descend"
	}
	statuses := q.Statuses
	if statuses == nil {
		statuses = []string{}
	}
	body := map[string]any{
		"taskId": taskID, "pageIndex": q.Page, "pageSize": q.Size,
		"sortField": sortField, "sortOrder": sortOrder,
		"source": "history", "latestFlag": latestFlag, "status": statuses,
	}
	return a.trainJobPage(ctx, "queryScheduleTaskList", q.Page, q.Size, body)
}

func (a *API) trainJobPage(ctx context.Context, action string, page, size int, body map[string]any) (Page, error) {
	if page < 1 || size < 1 || size > TrainMaxPageSize {
		return Page{}, fmt.Errorf("page 必须大于等于 1，page-size 必须为 1 到 %d", TrainMaxPageSize)
	}
	payload, err := a.JSON(ctx, http.MethodPost, trainInstancePrefix+action, nil, body)
	if err != nil {
		return Page{}, err
	}
	result, err := Result(payload, "查询执行记录", false)
	if err != nil {
		return Page{}, err
	}
	return trainPage(result, "jobs", page, size, false)
}

func (a *API) TrainHistoryRecord(ctx context.Context, taskID, jobID, latestFlag string) (Record, error) {
	return findTrainRecord(ctx, jobID, "jobId", func(ctx context.Context, page int) (Page, error) {
		return a.TrainHistory(ctx, taskID, TrainHistoryQuery{Page: page, Size: 200, LatestFlag: latestFlag})
	})
}

func trainEvent(data map[string]string) map[string]any {
	return map[string]any{
		"version": "1.0", "meta": map[string]string{"uuid": localstate.NewID()}, "data": data,
	}
}
