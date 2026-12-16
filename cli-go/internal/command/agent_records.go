package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func hasAgentValue(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) != 0 && string(raw) != "null" && string(raw) != `""`
}

func agentRecord(record platform.Record, keys ...string) platform.Record {
	result := platform.Record{}
	for _, key := range keys {
		raw := record[key]
		if key == "" || !hasAgentValue(raw) {
			continue
		}
		switch key {
		case "createTime", "updateTime", "modifyTime", "useTime", "latestRunTime", "checkTime", "statusTime", "createDate", "updateDate", "startTime", "endTime", "lastModifyDate":
			_ = result.Put(key, catalogValue(record, key))
		case "accessTime", "create_time", "update_time", "updated_at", "last_activity", "lastTimestamp":
			_ = result.Put(key, dateText(raw))
		case "latestCycleTime":
			// Some quality sources identify an hourly partition by YYYYMMDDHH.
			if isHourlyPartition(fieldText(raw)) {
				result[key] = raw
			} else {
				_ = result.Put(key, dateText(raw))
			}
		default:
			result[key] = raw
		}
	}
	return result
}

func agentFields(columns []recordColumn, extra map[string]string) map[string]string {
	fields := make(map[string]string, len(columns)+len(extra))
	for _, col := range columns {
		if col.key == "" {
			continue
		}
		// The field key is already present in the Agent mapping.
		label := strings.TrimSuffix(col.title, "（"+col.key+"）")
		switch col.key {
		case "fileSize", "pkgSize":
			label += "（字节）"
		case "runningTime", "queueTime":
			label += "（分钟）"
		case "waitTime":
			label += "（秒）"
		}
		fields[col.key] = label
	}
	for key, label := range extra {
		fields[key] = label
	}
	return fields
}

func columnKeys(columns []recordColumn, extra ...string) []string {
	keys := make([]string, 0, len(columns)+len(extra))
	for _, col := range columns {
		keys = append(keys, col.key)
	}
	return append(keys, extra...)
}

func agentRows(records []platform.Record, columns []recordColumn, extra ...string) []platform.Record {
	keys := columnKeys(columns, extra...)
	rows := make([]platform.Record, 0, len(records))
	for _, record := range records {
		rows = append(rows, agentRecord(record, keys...))
	}
	return rows
}

func fillAgentRunningTime(item, row platform.Record, now time.Time) {
	if item.Text("status") != "RUNNING" || hasAgentValue(row["runningTime"]) {
		return
	}
	if started, ok := recordTime(item["createTime"]); ok && !started.After(now) {
		_ = row.Put("runningTime", int64(now.Sub(started)/time.Minute))
	}
}

func agentInstance(record, projected platform.Record, taskType string, now time.Time) (bool, error) {
	fillAgentRunningTime(record, projected, now)
	if raw := record["jobType"]; hasAgentValue(raw) {
		projected["jobType"] = raw
	} else if taskType != "" {
		if err := projected.Put("jobType", taskType); err != nil {
			return false, err
		}
	}
	raw := bytes.TrimSpace(record["roleJobInfo"])
	if len(raw) == 0 || string(raw) == "null" {
		return false, nil
	}
	var roles []platform.Record
	if err := json.Unmarshal(raw, &roles); err != nil {
		return false, err
	}
	rows := agentRows(roles, trainRoles)
	for _, role := range roles {
		if role == nil {
			return false, errors.New("roleJobInfo 包含无效记录")
		}
	}
	if err := projected.Put("roleJobInfo", rows); err != nil {
		return false, err
	}
	return true, nil
}

func agentHistory(record platform.Record, projected platform.Record) error {
	if raw := record["jobType"]; hasAgentValue(raw) {
		projected["jobType"] = raw
	}
	if record.Text("jobType") != "dps-train" {
		return projected.Put("plogReady", platform.HasPlog(record))
	}
	roles := []platform.Record{}
	if raw := bytes.TrimSpace(record["roleJobInfo"]); len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &roles); err != nil {
			return err
		}
	}
	rows := agentRows(roles, trainRoles)
	for i, role := range roles {
		if role == nil {
			return errors.New("roleJobInfo 包含无效记录")
		}
		_ = rows[i].Put("plogReady", platform.HasPlog(role))
	}
	return projected.Put("roleJobInfo", rows)
}

func agentCatalogProjection(q catalogQuery, records []platform.Record, all bool) ([]platform.Record, map[string]string) {
	extra := map[string]string{}
	columns := append(slices.Clone(q.columns), q.fields...)
	if strings.HasSuffix(q.route, "rtcContainer/queryDetail") {
		columns = slices.DeleteFunc(slices.Clone(columns), func(col recordColumn) bool {
			return col.key == "image" || col.key == "resourceSpec" || col.key == "framework"
		})
		extra = map[string]string{
			"imageName": "镜像名称", "imageVersion": "镜像版本",
			"wiseEyeName": "组件名称", "wiseEyeVersion": "组件版本",
			"cpuLimit": "CPU 上限", "memoryLimit": "内存上限",
			"gpuLimit": "GPU 上限", "npuLimit": "NPU 上限",
		}
	}
	if all {
		extra["businessId"] = "业务 ID"
	}
	keys := make([]string, 0, len(extra))
	for key := range extra {
		keys = append(keys, key)
	}
	rows := agentRows(records, columns, keys...)
	fields := agentFields(columns, extra)
	if q.route == datasetPrefix+"queryList" {
		fields["_truncated"] = "截断字段的原始长度"
		fields["_truncated.description"] = "描述截断前的字符数"
		for i, row := range rows {
			runes := []rune(records[i].Text("description"))
			if len(runes) > 256 {
				_ = row.Put("description", string(runes[:256]))
				_ = row.Put("_truncated", map[string]int{"description": len(runes)})
			}
		}
	}
	return rows, fields
}

type agentColumn struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

func agentColumns(columns []recordColumn) []agentColumn {
	schema := make([]agentColumn, len(columns))
	for i, col := range columns {
		schema[i] = agentColumn{Key: col.key, Title: col.title}
	}
	return schema
}

func columnTitles(columns []recordColumn) []string {
	titles := make([]string, len(columns))
	for i, col := range columns {
		titles[i] = col.title
	}
	return titles
}

// Agent rows retain their original values. Compare with the terminal formatter
// on the source record, including computed columns absent from the projection.
func agentTableList(columns []recordColumn, records, rows []platform.Record, value func(platform.Record, string) string, fields map[string]string, mode string, page, size int, total *int) map[string]any {
	result := output.AgentList(rows, fields, mode, page, size, total)
	result["columns"] = agentColumns(columns)
	for i, row := range rows {
		var display map[string]string
		var truncated platform.Record
		if row["_truncated"] != nil {
			truncated = row.Object("_truncated")
		}
		for _, col := range columns {
			if _, limited := truncated[col.key]; limited {
				continue
			}
			text := value(records[i], col.key)
			if text == fieldText(row[col.key]) {
				continue
			}
			if display == nil {
				display = make(map[string]string)
			}
			display[col.key] = text
		}
		if display != nil {
			// A string-to-string map always has a JSON representation.
			_ = row.Put("display", display)
			fields["display"] = "按字段名映射的表格展示值"
		}
	}
	return result
}
