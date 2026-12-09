package metricsreport

import (
	"context"
	"io"
	"os"
	"path/filepath"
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
