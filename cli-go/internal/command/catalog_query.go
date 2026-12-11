package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

type catalogQuery struct {
	route                string
	command              string
	summary              string
	args                 int
	paged                bool
	allowAllBusiness     bool
	exactName            string
	appendBusinessColumn bool
	maxPage              int
	nameHelp             string
	strings              []string
	nullable             []string
	defaults             map[string]string
	fixed                map[string]any
	assign               map[string]string
	wiseref              bool
	body                 func(map[string]any, *cobra.Command, []string, *platform.API) (any, error)
	selectData           func(platform.Record) (platform.Record, error)
	items                string
	total                string
	totalJSON            string
	optionalTotal        bool
	preserve             bool
	paginationFromServer bool
	fullListFallback     bool
	optionalCode         bool
	columns              []recordColumn
	fields               []recordColumn
	empty                string
	value                func(platform.Record, string) string
	enums                map[string]EnumSpec
}

func (q catalogQuery) build(options Options, load loadConfig) *cobra.Command {
	cmd := &cobra.Command{Use: q.command, Short: q.summary, Args: positional(q.args)}
	if q.wiseref {
		cmd.Annotations = map[string]string{"platform": "wiserec"}
	}
	outputFlag(cmd)
	if q.allowAllBusiness {
		addAllBusinessFlag(cmd)
	}
	if q.paged {
		pagination(cmd, 10, q.maxPage)
	}
	for _, flag := range append(append([]string{}, q.strings...), q.nullable...) {
		description := catalogFilterHelp[flag]
		if flag == "name" && q.nameHelp != "" {
			description = q.nameHelp
		}
		cmd.Flags().String(flag, q.defaults[flag], description)
		if q.paged && q.defaults[flag] == "" && strings.HasPrefix(description, "按") && (strings.Contains(description, "筛选") || strings.Contains(description, "查询")) {
			setOptionHelp(cmd, flag, description+"，省略时不限")
		}
	}
	if q.exactName != "" {
		addExactFlag(cmd, q.exactName)
	}
	cmd.RunE = authorized(options, load, func(cmd *cobra.Command, args []string, api *platform.API, format string) error {
		page, size := 1, 10
		body := map[string]any{}
		for key, value := range q.fixed {
			body[key] = value
		}
		if q.paged {
			page, _ = cmd.Flags().GetInt("page")
			size, _ = cmd.Flags().GetInt("page-size")
			if err := validatePagination(page, size, q.maxPage); err != nil {
				return err
			}
			body["pageIndex"], body["pageSize"] = page, size
		}
		for flag, field := range q.assign {
			value, _ := cmd.Flags().GetString(flag)
			body[field] = value
		}
		for _, flag := range q.nullable {
			if !cmd.Flags().Changed(flag) {
				body[q.assign[flag]] = nil
			}
		}
		request := any(body)
		if q.body != nil {
			var err error
			request, err = q.body(body, cmd, args, api)
			if err != nil {
				return err
			}
		}
		if q.exactName != "" {
			field := q.assign["name"]
			current, _ := body[field].(string)
			next, err := applyExactName(cmd, current)
			if err != nil {
				return err
			}
			if exact, _ := cmd.Flags().GetBool("exact"); exact {
				body[field] = next
			}
		}
		payload, err := api.JSON(cmd.Context(), http.MethodPost, q.route, nil, request)
		if err != nil {
			return err
		}
		result, err := catalogResult(payload, q.summary, q.optionalCode)
		if err != nil {
			return err
		}
		if q.selectData != nil {
			result, err = q.selectData(result)
			if err != nil {
				return err
			}
		}
		return q.render(cmd.OutOrStdout(), result, payload, format, page, size, allBusinessRequested(cmd))
	})
	return cmd
}

var catalogFilterHelp = map[string]string{
	"name":               "按名称筛选",
	"bucket-name":        "按存储桶名称筛选",
	"category":           "按特征任务类型筛选",
	"create-user":        "按创建者账号筛选",
	"definition-id":      "装配样本定义 ID",
	"env":                "按模板环境筛选",
	"feature-value-type": "按特征值类型筛选，接受类型代码或中文名称",
	"framework-name":     "按推理框架组件包名称筛选",
	"framework-type":     "按推理框架类型筛选",
	"indicator-type":     "按指标类型筛选，接受类型代码或中文名称",
	"model-name":         "按服务关联的模型名称筛选",
	"model-version":      "按服务关联的模型版本筛选",
	"owner":              "按模型归属者账号筛选",
	"pod-ip":             "按 Pod IP 筛选主机，无需端口",
	"resource-type":      "按资源类型筛选",
	"set-id":             "宽表特征集 ID",
	"table-name":         "按特征表名筛选",
	"team-id":            "按团队 ID 筛选",
	"template-type":      "按模板类型筛选",
	"type":               "按模型类型筛选",
	"update-user":        "按修改者账号筛选",
}

func catalogResult(payload json.RawMessage, label string, optional bool) (platform.Record, error) {
	if optional {
		var envelope platform.Record
		if json.Unmarshal(payload, &envelope) == nil {
			if result := envelope.Object("result"); result != nil && len(result["code"]) == 0 {
				return result, nil
			}
		}
	}
	return platform.Result(payload, label, false)
}

func (q catalogQuery) render(out io.Writer, record platform.Record, raw json.RawMessage, format string, page, size int, allBusiness bool) error {
	value := q.value
	if value == nil {
		value = catalogValue
	}
	if q.items == "" {
		if output.IsAgent(out) && len(q.fields) > 0 {
			return output.JSON(out, agentRecord(record, columnKeys(q.fields)...))
		}
		if format == "json" {
			if q.preserve {
				return output.JSON(out, raw)
			}
			return output.JSON(out, record)
		}
		if len(q.fields) == 0 {
			data, err := json.Marshal(record)
			if err != nil {
				return err
			}
			return output.ResultTable(out, data)
		}
		fields := output.Fields{}
		for _, field := range q.fields {
			fields = append(fields, output.Field{Key: field.title, Value: value(record, field.key)})
		}
		return fields.Table(out)
	}
	var items []platform.Record
	if json.Unmarshal(record[q.items], &items) != nil || items == nil {
		return fmt.Errorf("响应缺少有效的 %s 数组", q.items)
	}
	for _, item := range items {
		if item == nil {
			return fmt.Errorf("%s 包含无效条目", q.items)
		}
	}
	total := (*int)(nil)
	if q.total != "" {
		if field := record[q.total]; len(field) > 0 {
			if json.Unmarshal(field, &total) != nil || total != nil && *total < 0 {
				return fmt.Errorf("响应缺少有效的 %s", q.total)
			}
		}
		if total == nil && !q.optionalTotal {
			return fmt.Errorf("响应缺少有效的 %s", q.total)
		}
	}
	if q.paginationFromServer {
		for key, target := range map[string]*int{"pageIndex": &page, "pageSize": &size} {
			if field, exists := record[key]; exists && (json.Unmarshal(field, target) != nil || *target < 1 || string(field) == "null") {
				return errors.New("响应分页信息无效")
			}
		}
	}
	if q.fullListFallback && total != nil {
		var err error
		items, err = pageCatalogItems(items, *total, page, size)
		if err != nil {
			return err
		}
	}
	if output.IsAgent(out) {
		mode := "paged"
		if !q.paged {
			mode = "fixedFirstPage"
		}
		rows, fields := agentCatalogProjection(q, items, allBusiness)
		for key, spec := range q.enums {
			spec.describeField(fields, rows, key)
		}
		return output.JSON(out, output.AgentList(rows, fields, mode, page, size, total))
	}
	if format == "json" {
		if q.preserve {
			return output.JSON(out, raw)
		}
		result := map[string]any{"items": items, "pageIndex": page, "pageSize": size}
		if total != nil {
			result[q.totalJSON] = *total
		}
		return output.JSON(out, result)
	}
	if err := renderRecordTable(out, allBusinessColumns(q.columns, allBusiness && q.appendBusinessColumn), items, value, q.enums); err != nil {
		return err
	}
	if len(items) == 0 && q.empty != "" {
		fmt.Fprintln(out, q.empty)
	}
	if total != nil {
		_, err := fmt.Fprintf(out, "第 %d 页 · 每页 %d 条 · 共 %d 条\n", page, size, *total)
		return err
	}
	return nil
}

func pageCatalogItems(items []platform.Record, total, page, size int) ([]platform.Record, error) {
	if len(items) == total && (page > 1 || len(items) > size) {
		// Check the offset before multiplying so an arbitrarily large page is safe.
		if page-1 > len(items)/size {
			return items[:0], nil
		}
		start := (page - 1) * size
		return items[start : start+min(size, len(items)-start)], nil
	}
	if len(items) <= size {
		return items, nil
	}
	if page == 1 {
		return items[:size], nil
	}
	return nil, errors.New("接口返回条数超出每页上限，且未返回全部匹配记录，无法确定当前页")
}

func addExactFlag(cmd *cobra.Command, subject string) {
	flags := cmd.Flags()
	setOptionHelp(cmd, "name", "按"+subject+"名称筛选（默认模糊匹配，精确查询加 --exact），省略时不限")
	flags.Bool("exact", false, "按完整"+subject+"名称精确查询，须与 --name 一起使用")
}

func applyExactName(cmd *cobra.Command, value string) (string, error) {
	exact, _ := cmd.Flags().GetBool("exact")
	if !exact {
		return value, nil
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", usageError{errors.New("使用 --exact 时必须提供名称")}
	}
	if strings.Contains(trimmed, ",") {
		return "", usageError{errors.New("--exact 不支持包含英文逗号的名称")}
	}
	return trimmed + "," + trimmed, nil
}

func withBusiness(body map[string]any, cmd *cobra.Command, _ []string, api *platform.API) (any, error) {
	setListBusiness(body, cmd, api.BusinessID())
	return body, nil
}

func dataRecord(record platform.Record) (platform.Record, error) {
	if data := record.Object("data"); data != nil {
		return data, nil
	}
	return nil, errors.New("响应缺少有效的 result.data")
}

func catalogValue(record platform.Record, field string) string {
	switch field {
	case "createTime", "updateTime", "modifyTime", "useTime", "latestRunTime", "checkTime", "statusTime", "createDate", "updateDate", "startTime", "endTime", "lastModifyDate":
		raw := record[field]
		if number, err := strconv.ParseFloat(string(raw), 64); err == nil && math.Abs(number) < 100_000_000_000 {
			seconds, fraction := math.Modf(number)
			return time.Unix(int64(seconds), int64(fraction*1e9)).In(beijing).Format("2006-01-02 15:04:05")
		}
		return dateText(raw)
	case "latestFlag":
		return yesNo(record[field])
	default:
		return trainValue(record, field)
	}
}

func defaultFields(blank, null, arrays string) map[string]any {
	data := map[string]any{}
	for _, field := range strings.Fields(blank) {
		data[field] = ""
	}
	for _, field := range strings.Fields(null) {
		data[field] = nil
	}
	for _, field := range strings.Fields(arrays) {
		data[field] = []string{}
	}
	return data
}

func readableBytes(value string) string {
	size, err := strconv.ParseFloat(value, 64)
	if err != nil || size < 0 || math.IsNaN(size) || math.IsInf(size, 0) {
		return value
	}
	if size < 1024 {
		return value + " B"
	}
	for _, unit := range []string{"KB", "MB", "GB", "TB", "PB", "EB"} {
		size /= 1024
		if size < 1024 || unit == "EB" {
			return fmt.Sprintf("%.2f %s", size, unit)
		}
	}
	return value
}
