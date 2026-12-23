package command

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"

	"github.com/mossexplore/platform-cli/cli-go/internal/output"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
	"github.com/spf13/cobra"
)

type ambiguousTemplates []platform.Record

func (ambiguousTemplates) Error() string {
	return "匹配多个 YAML 模板，请指定 --version、--business-id、--region 或 --run-type"
}

func templateIdentity(r platform.Record) platform.Record {
	return agentRecord(r, "yamlId", "name", "version", "businessId", "region", "runType", "status")
}

var errTemplatePage = errors.New("YAML 模板列表发生变化或分页数据不完整，请重新查询")

func findTemplate(cmd *cobra.Command, api *platform.API, body map[string]any, regions EnumSpec, interactive bool) (platform.Record, error) {
	const size = 10
	total := -1
	fetch := func(page int) ([]platform.Record, error) {
		body["pageIndex"], body["pageSize"] = page, size
		raw, err := api.JSON(cmd.Context(), http.MethodPost, yamlRoute, nil, body)
		if err != nil {
			return nil, err
		}
		result, err := platform.Result(raw, "查询 YAML 模板", false)
		if err != nil {
			return nil, err
		}
		items, err := responseRecords(result, "deployYamlInfos")
		if err != nil {
			return nil, err
		}
		n := validPageTotal(result["count"], page, size, len(items))
		if n == nil || total >= 0 && *n != total || len(items) != min(size, *n-(page-1)*size) {
			return nil, errTemplatePage
		}
		total = *n
		return items, nil
	}
	var candidates ambiguousTemplates
	var positions []int
	var first platform.Record
	for page := 1; ; page++ {
		items, err := fetch(page)
		if err != nil {
			return nil, err
		}
	records:
		for i, r := range items {
			for _, key := range []string{"name", "version", "businessId", "region", "runType"} {
				if body[key] != nil && body[key] != r.Text(key) {
					continue records
				}
			}
			if first == nil {
				first = r
			}
			candidates = append(candidates, templateIdentity(r))
			positions = append(positions, (page-1)*size+i)
		}
		if page*size >= total {
			break
		}
	}
	switch len(candidates) {
	case 0:
		return nil, errors.New("未找到匹配的 YAML 模板")
	case 1:
		return first, nil
	}
	if agentMode(cmd) {
		return nil, candidates
	}
	headers := []string{"序号", "YAML 模板名称", "YAML 模板版本", "业务编码", "运行环境", "区域", "状态"}
	var rows [][]string
	for i, r := range candidates {
		rows = append(rows, []string{strconv.Itoa(i + 1), r.Text("name"), r.Text("version"), r.Text("businessId"), r.Text("runType"), regions.Label(r.Text("region")), yamlStatus.Label(fieldText(r["status"]))})
	}
	if !interactive {
		if err := output.Table(cmd.ErrOrStderr(), headers, rows); err != nil {
			return nil, err
		}
		return nil, candidates
	}
	index, err := chooseServiceLog(cmd, bufio.NewReader(cmd.InOrStdin()), headers, rows, "模板序号", "--version", true)
	if err != nil {
		return nil, err
	}
	// Keep only summaries while scanning, then verify the selected page again.
	pos := positions[index]
	items, err := fetch(pos/size + 1)
	if err != nil {
		return nil, err
	}
	selected := items[pos%size]
	if !reflect.DeepEqual(templateIdentity(selected), candidates[index]) {
		return nil, errTemplatePage
	}
	return selected, nil
}

// A nil slice represents unavailable data. An empty array means no risks.
// Keep JSON numbers and malformed entries intact, even in a mixed array.
func parseYAMLRisks(raw json.RawMessage) ([]json.RawMessage, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false
	}
	data := raw
	if raw[0] == '"' {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return []json.RawMessage{raw}, true
		}
		data = []byte(s)
	}
	var items []json.RawMessage
	if json.Unmarshal(data, &items) != nil || items == nil {
		return []json.RawMessage{raw}, true
	}
	bad := false
	for i, v := range items {
		if v[0] == '"' {
			var s string
			if json.Unmarshal(v, &s) == nil {
				obj := bytes.TrimSpace([]byte(s))
				if len(obj) > 0 && obj[0] == '{' && json.Valid(obj) {
					items[i] = obj
					continue
				}
			}
		}
		if v[0] != '{' {
			bad = true
		}
	}
	return items, bad
}

func renderYAMLRisk(cmd *cobra.Command, info platform.Record, raw json.RawMessage, format string) error {
	items, bad := parseYAMLRisks(raw)
	out := cmd.OutOrStdout()
	if bad {
		fmt.Fprintln(cmd.ErrOrStderr(), "[警告] 风险项解析异常，已保留无法解析的原文")
	}
	if format == "json" {
		_ = info.Put("riskItems", items)
		_ = info.Put("riskParseError", bad)
		return output.JSON(out, info)
	}
	fmt.Fprintf(out, "YAML 模板名称  %s\nYAML 模板版本  %s\n业务编码       %s\n", safeText(info.Text("name")), safeText(info.Text("version")), safeText(info.Text("businessId")))
	if items == nil {
		return errors.New("未返回模板风险项，无法确认风险情况")
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(out, "该 YAML 模板暂无风险项。")
		return err
	}
	if !bad {
		fmt.Fprintf(out, "风险项数量     %d\n", len(items))
	}
	for i, v := range items {
		fmt.Fprintf(out, "\n风险项 %d\n", i+1)
		if err := output.JSON(out, v); err != nil {
			return err
		}
	}
	return nil
}
