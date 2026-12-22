package command

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/metricsreport"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func saveServiceMonitorReport(cmd *cobra.Command, target serviceMonitorTarget, window serviceMonitorRange, points []serviceMonitorPoint, keepHistory bool) error {
	report := buildServiceMonitorReport(target, window, points)
	in, inFile := cmd.InOrStdin().(*os.File)
	out, outFile := cmd.OutOrStdout().(*os.File)
	interactive := inFile && outFile && term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(out.Fd()))
	path, err := metricsreport.Save(cmd.Context(), report, window.End, metricsreport.SaveOptions{
		In: cmd.InOrStdin(), Out: cmd.OutOrStdout(), Interactive: interactive, KeepHistory: keepHistory,
	})
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Dir(path), metricsreport.DirectoryPath) {
		fmt.Fprintln(cmd.ErrOrStderr(), "[提示] 默认报告目录不可用，已改存到当前目录")
	}
	if _, err := fmt.Fprintln(cmd.OutOrStdout(), "已生成"+report.Title()+"报告："+path); err != nil {
		return err
	}
	if err := metricsreport.Open(path); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "[提示] 无法自动打开浏览器，请手动打开 %s（%v）\n", path, err)
	}
	return nil
}

func buildServiceMonitorReport(target serviceMonitorTarget, window serviceMonitorRange, points []serviceMonitorPoint) metricsreport.Report {
	report := metricsreport.Report{
		Model: target.ModelName, Version: target.ModelVersion, Environment: target.Env,
		Begin: window.Start.UnixMilli(), End: window.End.UnixMilli(),
		Times: make([]int64, len(points)),
	}
	colors := [...]string{
		"#22d3ee", "#4ade80", "#5eead4", "#fb7185", "#60a5fa", "#818cf8",
		"#fbbf24", "#a78bfa", "#38bdf8", "#fb923c", "#facc15",
	}
	for index, spec := range serviceMonitorMetrics {
		panel := metricsreport.Panel{
			Label: spec.label, Unit: spec.unit, Color: colors[index], Values: make([]*float64, len(points)),
		}
		for i, point := range points {
			panel.Values[i] = point.values[index]
		}
		report.Panels = append(report.Panels, panel)
	}
	errCodes := metricsreport.Panel{Label: "Top 错误码", Color: "#f472b6", Categories: make([]*string, len(points))}
	for i, point := range points {
		report.Times[i] = point.time.UnixMilli()
		errCodes.Categories[i] = point.errorCode
	}
	report.Panels = append(report.Panels, errCodes)
	return report
}
