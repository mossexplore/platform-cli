package output

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

type SeriesBaseline uint8

const (
	SeriesAuto SeriesBaseline = iota
	SeriesZero
	SeriesPercent
)

type SeriesSample struct {
	Time     time.Time
	Value    *float64
	Category string
}

type SeriesPanel struct {
	Title       string
	Note        string
	Baseline    SeriesBaseline
	Categorical bool
	Samples     []SeriesSample
}

type SeriesCategoryCount struct {
	Code       string `json:"code"`
	PointCount int    `json:"pointCount"`
}

type SeriesCategorySummary struct {
	Codes           []SeriesCategoryCount `json:"codes"`
	OtherPointCount int                   `json:"otherPointCount"`
}

func TopSeriesCategories(counts map[string]int, limit int) SeriesCategorySummary {
	codes := make([]SeriesCategoryCount, 0, len(counts))
	for code, count := range counts {
		codes = append(codes, SeriesCategoryCount{code, count})
	}
	sort.Slice(codes, func(i, j int) bool {
		if codes[i].PointCount != codes[j].PointCount {
			return codes[i].PointCount > codes[j].PointCount
		}
		return codes[i].Code < codes[j].Code
	})
	limit = min(limit, len(codes))
	summary := SeriesCategorySummary{Codes: codes[:limit]}
	for _, code := range codes[limit:] {
		summary.OtherPointCount += code.PointCount
	}
	return summary
}

const (
	seriesHeight  = 9
	seriesLabel   = 10
	seriesDivider = "    "
)

// WriteSeriesDashboard renders two panels per row on a shared time axis.
func WriteSeriesDashboard(out io.Writer, start, end time.Time, panels []SeriesPanel, ascii bool) error {
	width := max(29, (terminalWidth(out)-len(seriesDivider))/2)
	dot := '·'
	if ascii || cells.RuneWidth(dot) > 1 {
		dot = '.'
	}
	colored, restore := terminalColor(out)
	if restore != nil {
		defer restore()
	}
	var dashboard strings.Builder
	for i := 0; i < len(panels); i += 2 {
		left := seriesPanelLines(panels[i], start, end, width, dot)
		var right []string
		if i+1 < len(panels) {
			right = seriesPanelLines(panels[i+1], start, end, width, dot)
		}
		for line, value := range left {
			if line == 0 && colored {
				value = paintANSI(value, boldBrightCyan)
			}
			dashboard.WriteString(value)
			if right != nil {
				dashboard.WriteString(strings.Repeat(" ", max(0, width-cells.StringWidth(left[line]))))
				dashboard.WriteString(seriesDivider)
				value = right[line]
				if line == 0 && colored {
					value = paintANSI(value, boldBrightCyan)
				}
				dashboard.WriteString(value)
			}
			dashboard.WriteByte('\n')
		}
		if i+2 < len(panels) {
			dashboard.WriteByte('\n')
		}
	}
	_, err := io.WriteString(out, dashboard.String())
	return err
}

func seriesPanelLines(panel SeriesPanel, start, end time.Time, width int, dot rune) []string {
	columns := width - seriesLabel - 2
	grid := make([][]rune, seriesHeight)
	for i := range grid {
		grid[i] = []rune(strings.Repeat(" ", columns))
	}
	column := func(at time.Time) int {
		position := float64(at.Sub(start)) / float64(end.Sub(start))
		return min(columns-1, max(0, int(math.Round(position*float64(columns-1)))))
	}
	labels := make([]string, seriesHeight)
	note := panel.Note
	var hasData bool
	if panel.Categorical {
		note, hasData = plotSeriesCategories(grid, labels, panel.Samples, column, dot)
	} else {
		hasData = plotSeriesNumbers(grid, labels, panel, column, dot)
	}
	if !hasData {
		note = "暂无数据"
	}
	lines := []string{cells.Truncate(panel.Title, width, "…")}
	for i, row := range grid {
		label := cells.Truncate(labels[i], seriesLabel, "…")
		lines = append(lines, strings.Repeat(" ", seriesLabel-cells.StringWidth(label))+label+" |"+string(row))
	}
	left, right := start.Format("01-02 15:04"), end.Format("01-02 15:04")
	if columns < len(left)+len(right)+1 {
		left, right = start.Format("15:04"), end.Format("15:04")
	}
	prefix := strings.Repeat(" ", seriesLabel+2)
	return append(lines, prefix+strings.Repeat("-", columns),
		prefix+left+strings.Repeat(" ", columns-len(left)-len(right))+right, cells.Truncate(note, width, "…"))
}

type seriesExtrema struct {
	low, high float64
	present   bool
}

func (r *seriesExtrema) add(value float64) {
	if !r.present {
		r.low, r.high, r.present = value, value, true
		return
	}
	r.low, r.high = min(r.low, value), max(r.high, value)
}

func plotSeriesNumbers(grid [][]rune, labels []string, panel SeriesPanel, column func(time.Time) int, dot rune) bool {
	var bounds seriesExtrema
	buckets := make([]seriesExtrema, len(grid[0]))
	for _, sample := range panel.Samples {
		if sample.Value != nil {
			bounds.add(*sample.Value)
			buckets[column(sample.Time)].add(*sample.Value)
		}
	}
	if !bounds.present {
		return false
	}
	low, high, step := seriesAxis(bounds.low, bounds.high, panel.Baseline)
	row := func(value float64) int {
		position := (high - value) / (high - low)
		return min(seriesHeight-1, max(0, int(math.Round(position*float64(seriesHeight-1)))))
	}
	labels[0], labels[seriesHeight-1] = seriesAxisLabel(high, step), seriesAxisLabel(low, step)
	for tick := 1; tick <= 6; tick++ {
		value := low + float64(tick)*step
		if value >= high {
			break
		}
		if index := row(value); labels[index] == "" {
			labels[index] = seriesAxisLabel(value, step)
		}
	}
	for col, bucket := range buckets {
		if bucket.present {
			grid[row(bucket.low)][col], grid[row(bucket.high)][col] = dot, dot
		}
	}
	return true
}

func seriesAxis(low, high float64, baseline SeriesBaseline) (float64, float64, float64) {
	if baseline == SeriesZero {
		low = 0
	}
	if low == high {
		padding := 1.0
		if baseline == SeriesPercent {
			padding = 0.1
		} else if low > 0 {
			padding = low * 0.1
		}
		low, high = max(0, low-padding), min(math.MaxFloat64, high+padding)
	}
	step := niceSeriesStep((high - low) / 4)
	if baseline == SeriesZero {
		step = max(1, math.Ceil(step))
	}
	axisLow, axisHigh := math.Floor(low/step)*step, math.Ceil(high/step)*step
	if baseline == SeriesPercent {
		axisHigh = min(100, axisHigh)
	}
	if math.IsInf(axisHigh, 0) {
		axisHigh = high
	}
	return axisLow, axisHigh, step
}

func niceSeriesStep(raw float64) float64 {
	if raw <= 0 || math.IsInf(raw, 0) {
		return 1
	}
	order := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, scale := range []float64{1, 2, 2.5, 5, 10} {
		if step := scale * order; step >= raw {
			return step
		}
	}
	return raw
}

func seriesAxisLabel(value, step float64) string {
	decimals := 0
	if step < 1 {
		decimals = min(6, int(math.Ceil(-math.Log10(step)))+1)
	} else if step != math.Trunc(step) {
		decimals = 1
	}
	label := strconv.FormatFloat(value, 'f', decimals, 64)
	if decimals > 0 {
		label = strings.TrimRight(strings.TrimRight(label, "0"), ".")
	}
	if len(label) > seriesLabel || value != 0 && label == "0" {
		return strconv.FormatFloat(value, 'g', 4, 64)
	}
	return label
}

func plotSeriesCategories(grid [][]rune, labels []string, samples []SeriesSample, column func(time.Time) int, dot rune) (string, bool) {
	counts := map[string]int{}
	for _, sample := range samples {
		counts[sample.Category]++
	}
	if len(counts) == 0 {
		return "", false
	}
	summary := TopSeriesCategories(counts, 5)
	rows := map[string]int{}
	for i, item := range summary.Codes {
		rows[item.Code] = i
		labels[i] = cleanCell(strings.ReplaceAll(item.Code, "\n", " "))
	}
	other := len(summary.Codes)
	if summary.OtherPointCount > 0 {
		labels[other] = "其他"
	}
	for _, sample := range samples {
		row, ok := rows[sample.Category]
		if !ok {
			row = other
		}
		grid[row][column(sample.Time)] = dot
	}
	return fmt.Sprintf("%d 种错误码 · %d 个采样点", len(counts), len(samples)), true
}
