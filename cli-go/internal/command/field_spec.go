package command

import (
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

type EnumOption struct {
	Code, Label, Color string
}

const enumOther = "其他"

type EnumSpec []EnumOption

func (spec EnumSpec) option(code string) EnumOption {
	for _, option := range spec {
		if option.Code == code {
			return option
		}
	}
	// A final catch-all also supplies the color for unrecognized response codes.
	if len(spec) > 0 && spec[len(spec)-1].Code == enumOther {
		return spec[len(spec)-1]
	}
	return EnumOption{}
}

func (spec EnumSpec) Label(code string) string {
	return labelOrID(spec.option(code).Label, labelOrID(code, "-"))
}

func (spec EnumSpec) Color(code string) string {
	return spec.option(code).Color
}

func (spec EnumSpec) FieldDesc(title string) string {
	return spec.describe(title, nil)
}

func (spec EnumSpec) FieldDescForValues(title string, codes []string) string {
	matches := make(map[string]bool, len(codes))
	for _, code := range codes {
		matches[code] = true
	}
	return spec.describe(title, matches)
}

func (spec EnumSpec) describe(title string, matches map[string]bool) string {
	var entries []string
	for _, option := range spec {
		if matches == nil || matches[option.Code] {
			entries = append(entries, option.Code+"="+option.Label)
		}
	}
	if len(entries) == 0 {
		return title
	}
	return title + "（" + strings.Join(entries, ", ") + "）"
}

func (spec EnumSpec) describeField(fields map[string]string, rows []platform.Record, key string) {
	if len(spec) <= 10 {
		fields[key] = spec.FieldDesc(fields[key])
		return
	}
	codes := make([]string, 0, len(rows))
	for _, row := range rows {
		codes = append(codes, fieldText(row[key]))
	}
	fields[key] = spec.FieldDescForValues(fields[key], codes)
}

type FilterParamOption struct {
	Input, APICode, Label string
	Aliases               []string
}

type filterOptions []FilterParamOption

var listSortOrders = filterOptions{
	{Input: "ascend", APICode: "ascend", Label: "升序"},
	{Input: "descend", APICode: "descend", Label: "降序"},
}

func (options filterOptions) find(value string) (FilterParamOption, bool) {
	for _, option := range options {
		if option.Input == value {
			return option, true
		}
		for _, alias := range option.Aliases {
			if alias == value {
				return option, true
			}
		}
	}
	return FilterParamOption{}, false
}

func (options filterOptions) inputs() []string {
	inputs := make([]string, 0, len(options))
	for _, option := range options {
		inputs = append(inputs, option.Input)
	}
	return inputs
}

func (options filterOptions) labeledInputs() []string {
	labels := make([]string, 0, len(options))
	for _, option := range options {
		labels = append(labels, option.Input+" "+option.Label)
	}
	return labels
}

func (spec EnumSpec) allFilters() filterOptions {
	options := make(filterOptions, 0, len(spec))
	for _, entry := range spec {
		options = append(options, FilterParamOption{Input: entry.Code, APICode: entry.Code, Label: entry.Label})
	}
	return options
}

func (spec EnumSpec) filters(codes ...string) filterOptions {
	options := make(filterOptions, 0, len(codes))
	for _, code := range codes {
		options = append(options, FilterParamOption{Input: code, APICode: code, Label: spec.Label(code)})
	}
	return options
}
