package workflowreport

import (
	_ "embed"
	"html/template"
	"io"
)

//go:embed workflow.html
var page string

//go:embed workflow.css
var stylesheet string

//go:embed workflow.js
var script string

var workflowTemplate = template.Must(template.New("workflow").Parse(page))

func Render(out io.Writer, diagram Diagram) error {
	return workflowTemplate.Execute(out, struct {
		Diagram Diagram
		CSS     template.CSS
		Script  template.JS
	}{diagram, template.CSS(stylesheet), template.JS(script)})
}
