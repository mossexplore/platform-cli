package metricsreport

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStandaloneHTMLFallsBackWithoutReplacingFiles(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	preferred := filepath.Join(blocker, "reports")
	base := "continuous_job_123"
	existing := filepath.Join(dir, base+".html")
	if err := os.WriteFile(existing, []byte("previous report"), 0600); err != nil {
		t.Fatal(err)
	}
	path, err := SaveStandaloneHTML(context.Background(), preferred, base, func(out io.Writer) error {
		_, err := io.WriteString(out, "<html>new report</html>")
		return err
	})
	if err != nil || filepath.Base(path) != base+"_02.html" {
		t.Fatalf("path = %q, error = %v", path, err)
	}
	previous, err := os.ReadFile(existing)
	if err != nil || string(previous) != "previous report" {
		t.Fatalf("previous report changed: %q, %v", previous, err)
	}
	report, err := os.ReadFile(path)
	if err != nil || string(report) != "<html>new report</html>" {
		t.Fatalf("saved report = %q, %v", report, err)
	}
}

func TestStandaloneHTMLInRequestedDirectory(t *testing.T) {
	working := t.TempDir()
	t.Chdir(working)
	render := func(out io.Writer) error {
		_, err := io.WriteString(out, "<html>report</html>")
		return err
	}
	directory := filepath.Join("执行报告", "持续训练")
	for _, filename := range []string{"report.html", "report_02.html"} {
		path, err := SaveStandaloneHTMLInDirectory(context.Background(), directory, "report", render)
		if err != nil || path != filepath.Join(working, directory, filename) {
			t.Fatalf("path = %q, error = %v", path, err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "<html>report</html>" {
			t.Fatalf("saved report = %q, error = %v", data, err)
		}
	}
	blocker := filepath.Join(directory, "report.html")
	if path, err := SaveStandaloneHTMLInDirectory(context.Background(), blocker, "fallback", render); path != "" ||
		err == nil || !strings.Contains(err.Error(), "HTML 报告目录") {
		t.Fatalf("unexpected fallback: path = %q, error = %v", path, err)
	}
	if _, err := os.Stat(filepath.Join(working, "fallback.html")); !os.IsNotExist(err) {
		t.Fatalf("unexpected file in working directory: %v", err)
	}
}
