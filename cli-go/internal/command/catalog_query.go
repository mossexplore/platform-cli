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
	checkPageTotal       bool
	preserve             bool
	paginationFromServer bool
	fullListFallback     bool
	optionalCode         bool
	columns              []recordColumn
	fields               []recordColumn
	empty                string
	emptyPage            string
	emptyHint            string
	firstPageEmptyHint   func(map[string]any, platform.Record) string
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
		if description != "" {
			setOptionHelp(cmd, flag, description)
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
			return serviceViewError(q.route, payload, err)
		}
		if q.selectData != nil {
			result, err = q.selectData(result)
			if err != nil {
				return err
			}
		}
		view := q
		if format == "table" && page == 1 && q.firstPageEmptyHint != nil {
			view.emptyHint = q.firstPageEmptyHint(body, result)
		}
		return view.render(cmd.OutOrStdout(), result, payload, format, page, size, allBusinessRequested(cmd))
	})
	return cmd
}

var catalogFilterHelp = map[string]string{
	"name":               "名称",
	"bucket-name":        "存储桶名称",
	"category":           "特征任务类型",
	"create-user":        "创建者账号",
	"definition-id":      "样本定义 ID",
	"env":                "模板所属部署环境（仅用于筛选，不切换当前连接环境）",
	"feature-value-type": "特征值类型（支持代码或中文，不区分大小写）",
	"framework-name":     "推理框架组件包名称",
	"framework-type":     "推理框架类型",
	"indicator-type":     "指标类型（支持代码或中文，不区分大小写）",
	"model-name":         "服务关联的模型名称",
	"model-version":      "服务关联的模型版本",
	"owner":              "模型归属者账号",
	"pod-ip":             "主机 Pod IP（无需端口）",
	"resource-type":      "资源类型",
	"set-id":             "宽表特征集 ID",
	"table-name":         "特征表名称",
	"team-id":            "团队 ID",
	"template-type":      "模板类型",
	"type":               "模型类型",
	"update-user":        "修改者账号",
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
	return q.renderItems(out, items, raw, format, page, size, total, allBusiness, false)
}

func (q catalogQuery) renderItems(out io.Writer, items []platform.Record, raw json.RawMessage, format string, page, size int, total *int, allBusiness, allPages bool) error {
	value := q.value
	if value == nil {
		value = catalogValue
	}
	displayTotal := total
	if q.checkPageTotal && !allPages {
		displayTotal = checkedPageTotal(total, page, size, len(items))
	}
	columns := allBusinessColumns(q.columns, allBusiness && q.appendBusinessColumn)
	if output.IsAgent(out) {
		mode := "paged"
		if allPages {
			mode = "unpaged"
		} else if !q.paged {
			mode = "fixedFirstPage"
		}
		rows, fields := agentCatalogProjection(q, items, allBusiness)
		for key, spec := range q.enums {
			spec.describeField(fields, rows, key)
		}
		result := agentTableList(columns, items, rows, value, fields, mode, page, size, displayTotal)
		return output.JSON(out, result)
	}
	if format == "json" {
		if q.preserve {
			return output.JSON(out, raw)
		}
		result := map[string]any{"items": items}
		if !allPages {
			result["pageIndex"], result["pageSize"] = page, size
		}
		if total != nil {
			result[q.totalJSON] = *total
		}
		return output.JSON(out, result)
	}
	if err := renderRecordTable(out, columns, items, value, q.enums); err != nil {
		return err
	}
	if len(items) == 0 && q.empty != "" {
		message := q.empty
		if total != nil && *total > 0 && q.emptyPage != "" {
			message = q.emptyPage
		}
		fmt.Fprintln(out, message)
	}
	if allPages {
		_, err := fmt.Fprintf(out, "共 %d 条\n", len(items))
		return err
	}
	if total != nil {
		if err := writePageFooter(out, page, size, len(items), displayTotal); err != nil {
			return err
		}
	}
	if len(items) == 0 && q.emptyHint != "" {
		return output.WriteHint(out, q.emptyHint)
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
	setOptionHelp(cmd, "name", subject+"名称（默认模糊匹配，加 --exact 精确查询）")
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
