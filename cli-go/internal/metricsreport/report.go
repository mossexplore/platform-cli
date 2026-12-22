package metricsreport

import (
	_ "embed"
	"encoding/json"
	"html/template"
	"io"
)

type Report struct {
	Model       string  `json:"model"`
	Version     string  `json:"version"`
	Environment string  `json:"environment"`
	Begin       int64   `json:"begin"`
	End         int64   `json:"end"`
	Times       []int64 `json:"times"`
	Panels      []Panel `json:"panels"`
}

func (r Report) Title() string {
	if r.Environment == "lms" {
		return "大模型服务模型网关监控"
	}
	return "服务监控"
}

type Panel struct {
	Label      string     `json:"label"`
	Unit       string     `json:"unit"`
	Color      string     `json:"color"`
	Values     []*float64 `json:"values,omitempty"`
	Categories []*string  `json:"categories,omitempty"`
}

//go:embed dashboard.html
var layout string

//go:embed dashboard.js
var renderer string

// Kept at the beginning of each generated file for ownership checks during cleanup.
const reportHeader = "<!doctype html>\n<!-- WiseRec CLI service metrics report -->\n"

var dashboard = template.Must(template.New("monitor").Parse(layout))

func render(out io.Writer, report Report) error {
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(out, reportHeader); err != nil {
		return err
	}
	// json.Marshal escapes HTML control characters in the data. The renderer is a bundled asset.
	return dashboard.Execute(out, struct {
		Title  string
		Data   template.JS
		Script template.JS
	}{Title: report.Title(), Data: template.JS(data), Script: template.JS(renderer)})
}
