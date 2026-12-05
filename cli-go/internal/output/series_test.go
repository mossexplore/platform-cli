package output

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestSeriesDashboardKeepsDenseExtremesAndGaps(t *testing.T) {
	t.Setenv("COLUMNS", "100")
	start := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	low, spike := 0.0, 1000.0
	points := make([]SeriesSample, 0, 2000)
	for i := range 2000 {
		at := start.Add(time.Duration(i) * time.Second)
		value := &low
		if i == 1 {
			value = &spike
		}
		points = append(points, SeriesSample{Time: at, Value: value})
	}
	panels := []SeriesPanel{
		{Title: "请求数", Baseline: SeriesZero, Samples: points},
		{Title: "错误码", Categorical: true, Samples: []SeriesSample{{Time: end, Category: "502"}}},
	}
	var out bytes.Buffer
	if err := WriteSeriesDashboard(&out, start, end, panels, true); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out.String(), "\n")
	if !strings.Contains(lines[0], "请求数") || !strings.Contains(lines[0], "错误码") {
		t.Fatal(lines[0])
	}
	highRow, baseRow := lines[1], lines[seriesHeight]
	if !strings.Contains(highRow, "1000 |.") || !strings.HasSuffix(highRow, ".") ||
		!strings.Contains(baseRow, "0 |.") || strings.Contains(out.String(), "|·") {
		t.Fatal(out.String())
	}
	for _, row := range lines[1 : seriesHeight+1] {
		if dot := row[seriesLabel+2+20]; dot != ' ' {
			t.Fatalf("gap rendered as %q in %q", dot, row)
		}
	}
}

func TestSeriesAxisForConstantSuccessRate(t *testing.T) {
	low, high, step := seriesAxis(100, 100, SeriesPercent)
	if low < 99 || low >= high || high != 100 || step <= 0 {
		t.Fatalf("low=%g high=%g step=%g", low, high, step)
	}
}
