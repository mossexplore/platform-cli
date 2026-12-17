package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

const qualityPrefix = "/ai/backend/dpp/proxy/featurestore/quality-visualization/features"

var qualityTypes = EnumSpec{
	{"CONTINUOUS", "连续", ""},
	{"DISCRETE", "离散", ""},
	{"ORDINAL", "有序", ""},
	{"CATEGORICAL", "分类", ""},
	{"SEQUENCE", "序列", ""},
	{"LONG_SEQUENCE", "长序列", ""},
	{"VECTOR", "向量", ""},
}

var qualityFilters = func() filterOptions {
	options := make(filterOptions, 0, len(qualityTypes))
	for _, entry := range qualityTypes {
		options = append(options, FilterParamOption{Input: entry.Code, APICode: entry.Code, Label: entry.Label, Aliases: []string{entry.Label}})
	}
	return options
}()

// Older responses put all fields directly under result. Prefer the nested
// counter even when the list or pagination fields remain at the outer level.
func qualityFeaturePage(result platform.Record) (platform.Record, error) {
	if _, ok := result["data"]; !ok {
		return result, nil
	}
	data, err := dataRecord(result)
	if err != nil {
		return nil, err
	}
	page := platform.Record{"totalCount": data["totalCount"]}
	for _, key := range []string{"featureList", "pageIndex", "pageSize"} {
		value, ok := data[key]
		if !ok {
			value = result[key]
		}
		if value != nil {
			page[key] = value
		}
	}
	return page, nil
}

func newQuality(options Options, load loadConfig) *cobra.Command {
	group := &cobra.Command{Use: "quality", Short: "查询特征与宽表特征集质量监控"}
	feature := &cobra.Command{Use: "feature", Short: "查询特征质量记录"}
	wide := &cobra.Command{Use: "wide-featureset", Short: "查询宽表特征集及装配质量"}
	list := catalogQuery{route: qualityPrefix, command: "list", summary: "分页查询当前业务下的特征质量记录", paged: true, maxPage: 100, wiseref: true,
		nameHelp: "特征名称",
		strings:  []string{"name", "table-name", "feature-value-type", "indicator-type"},
		assign:   map[string]string{"name": "featureName", "table-name": "tableName"},
		body: func(body map[string]any, cmd *cobra.Command, _ []string, _ *platform.API) (any, error) {
			for flag, key := range map[string]string{"feature-value-type": "featureValueType", "indicator-type": "indicatorType"} {
				if !cmd.Flags().Changed(flag) {
					continue
				}
				value, _ := cmd.Flags().GetString(flag)
				option, ok := qualityFilters.find(strings.ToUpper(strings.TrimSpace(value)))
				if !ok {
					return nil, usageError{fmt.Errorf("%s 不支持指定的类型", flag)}
				}
				body[key] = option.APICode
			}
			return body, nil
		}, selectData: qualityFeaturePage, items: "featureList", total: "totalCount", totalJSON: "count", paginationFromServer: true, checkPageTotal: true,
		empty: "暂无特征质量记录", value: qualityValue,
		enums: map[string]EnumSpec{"featureValueType": qualityTypes, "indicatorType": qualityTypes},
		columns: []recordColumn{{"特征id", "featureId"}, {"特征名", "featureName"}, {"特征表名", "featTableName"}, {"特征类型", "featureType"},
			{"特征值类型", "featureValueType"}, {"指标类型", "indicatorType"}, {"创建人", "creator"}, {"特征产出时间", "latestCycleTime"},
			{"时效性", "freshnessValue"}, {"空值率", "nullValueRate"}},
	}
	wideList := catalogQuery{route: qualityPrefix + "/wide-feature-sets", command: "list", summary: "分页查询当前业务下的宽表特征集质量记录", paged: true, maxPage: 100, wiseref: true,
		nameHelp: "宽表特征集名称",
		strings:  []string{"name"}, assign: map[string]string{"name": "setName"},
		items: "featureSetList", total: "totalCount", totalJSON: "count", paginationFromServer: true, empty: "暂无宽表特征集质量记录",
		columns: []recordColumn{{"特征集id", "setId"}, {"特征集名称", "setName"}, {"版本", "version"}, {"特征装配输出表名", "outTableName"},
			{"场景", "scene"}, {"创建时间", "createTime"}, {"更新时间", "updateTime"}, {"创建人", "creator"}, {"更新人", "modifier"}},
	}
	featureList := list.build(options, load)
	for _, flag := range []string{"feature-value-type", "indicator-type"} {
		setOptionHelp(featureList, flag, catalogFilterHelp[flag], qualityFilters.labeledInputs()...)
	}
	featureList.Example = "# 按特征表名与特征值类型查询特征质量\nml quality feature list --table-name TABLE_NAME --feature-value-type CONTINUOUS"
	feature.AddCommand(featureList)
	wide.AddCommand(wideList.build(options, load))
	wide.AddCommand(newAssembly(options, load, "feature-assemble", "特征装配"), newAssembly(options, load, "label-assemble", "标签装配"))
	group.AddCommand(feature, wide)
	return group
}

func newAssembly(options Options, load loadConfig, kind, label string) *cobra.Command {
	group := &cobra.Command{Use: kind, Short: "查询" + label + "样本定义与特征质量"}
	child := &cobra.Command{Use: "feature", Short: "查询" + label + "下的特征质量"}
	list := &cobra.Command{Use: "list", Short: "查询" + label + "样本定义列表", Args: positional(0), Annotations: map[string]string{"platform": "wiserec"}}
	setID := list.Flags().String("set-id", "", "宽表特征集 ID")
	_ = list.MarkFlagRequired("set-id")
	outputFlag(list)
	list.RunE = authorized(options, load, func(cmd *cobra.Command, _ []string, api *platform.API, format string) error {
		set := strings.TrimSpace(*setID)
		if set == "" {
			return usageError{errors.New("set-id 不能为空")}
		}
		payload, err := api.JSON(cmd.Context(), http.MethodPost, qualityPrefix+"/feature-sets/query", nil,
			map[string]string{"setId": set, "type": strings.ReplaceAll(kind, "-", "_")})
		if err != nil {
			return err
		}
		result, err := platform.Result(payload, "查询装配样本定义", false)
		if err != nil {
			return err
		}
		var items []platform.Record
		if json.Unmarshal(result["sampleDefinitionList"], &items) != nil || items == nil {
			return errors.New("响应缺少有效的 sampleDefinitionList")
		}
		for _, item := range items {
			if item == nil {
				return errors.New("sampleDefinitionList 包含无效条目")
			}
		}
		cols := []recordColumn{
			{"样本定义ID", "definitionId"}, {"样本定义名称", "definitionName"}, {"装配输出表名", "outputTable"},
			{"装配最新周期", "latestCycle"}, {"正负样本比例", "latestRatio"},
		}
		if agentMode(cmd) {
			v := agentTableList(cols, items, agentRows(items, cols), assemblyValue, map[string]string{
				"definitionId": "定义 ID", "definitionName": "定义名称",
				"outputTable": "输出表", "latestCycle": "最新周期",
				"latestRatio": "最新比例",
			}, "unpaged", 0, 0, nil)
			if id := result.Text("featureSetId"); id != "" {
				v["featureSetId"] = id
			} else {
				v["featureSetId"] = set
			}
			return agentResult(cmd, v)
		}
		if format == "json" {
			data := map[string]any{"items": items, "count": len(items)}
			if id := result["featureSetId"]; len(id) != 0 {
				data["featureSetId"] = id
			}
			return output.JSON(cmd.OutOrStdout(), data)
		}
		if id := result.Text("featureSetId"); id != "" && id != set {
			fmt.Fprintf(cmd.ErrOrStderr(), "[提示] 接口返回 featureSetId=%s，与请求 setId=%s 不同\n", id, set)
		}
		if err := renderRecordTable(cmd.OutOrStdout(), cols, items, assemblyValue); err != nil {
			return err
		}
		if len(items) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "暂无"+label+"样本定义")
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "本次返回 %d 条\n", len(items))
		return err
	})
	features := catalogQuery{route: qualityPrefix + "/feature-sets/query/feature-indicators", command: "list", summary: "分页查询" + label + "样本定义下的特征列表", paged: true, maxPage: 100, wiseref: true,
		strings: []string{"set-id", "definition-id"}, assign: map[string]string{"set-id": "setId", "definition-id": "definitionId"},
		body: func(body map[string]any, _ *cobra.Command, _ []string, _ *platform.API) (any, error) {
			for _, key := range []string{"setId", "definitionId"} {
				value := strings.TrimSpace(body[key].(string))
				if value == "" {
					return nil, usageError{fmt.Errorf("%s 不能为空", key)}
				}
				body[key] = value
			}
			body["type"] = strings.ReplaceAll(kind, "-", "_")
			return body, nil
		}, items: "featureList", total: "totalCount", totalJSON: "count", paginationFromServer: true, empty: "暂无特征记录", value: assemblyValue,
		columns: []recordColumn{{"特征ID", "featureId"}, {"特征名", "featureName"}, {"特征类型", "featureType"},
			{"特征值类型", "featureValueType"}, {label + "最新周期", "latestCycleTime"}, {"空值率", "nullValueRate"}},
	}.build(options, load)
	setOptionHelp(features, "definition-id", label+"样本定义 ID")
	_ = features.MarkFlagRequired("set-id")
	_ = features.MarkFlagRequired("definition-id")
	child.AddCommand(features)
	group.AddCommand(list, child)
	return group
}

func qualityValue(record platform.Record, field string) string {
	text := catalogValue(record, field)
	switch field {
	case "featureValueType", "indicatorType":
		return qualityTypes.Label(text)
	case "nullValueRate":
		if value, err := strconv.ParseFloat(text, 64); err == nil && !math.IsInf(value, 0) && !math.IsNaN(value) {
			return strconv.FormatFloat(value*100, 'f', -1, 64) + "%"
		}
	case "latestCycleTime":
		if !isHourlyPartition(text) {
			return dateText(record[field])
		}
	}
	return text
}

func isHourlyPartition(value string) bool {
	_, err := time.Parse("2006010215", value)
	return err == nil
}

func assemblyValue(record platform.Record, field string) string {
	if field == "latestRatio" || field == "nullValueRate" {
		text := fieldText(record[field])
		if value, err := strconv.ParseFloat(text, 64); err == nil && !math.IsInf(value, 0) && !math.IsNaN(value) {
			return strconv.FormatFloat(math.Round(value*100), 'f', 0, 64) + "%"
		}
	}
	if field == "latestCycleTime" {
		return dateText(record[field])
	}
	return fieldText(record[field])
}
