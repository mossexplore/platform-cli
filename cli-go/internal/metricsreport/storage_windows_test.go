package metricsreport

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsCleanupChecksEntireListBeforeDeleting(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	var history []historyFile
	for _, name := range []string{"metrics_first_1_20261205-103000.html", "metrics_second_1_20261205-103000.html"} {
		path := filepath.Join(dir, name)
		writeFixture(t, path, reportHeader)
		info, err := inspectHistoryFile(path)
		if err != nil {
			t.Fatal(err)
		}
		history = append(history, historyFile{path: path, snapshot: info})
	}
	second := history[1].path
	writeFixture(t, second, reportHeader+"changed")
	if err := deleteHistory(context.Background(), dir, history); err == nil {
		t.Fatal("cleanup accepted a modified file")
	}
	if _, err := os.Stat(history[0].path); err != nil {
		t.Fatal("first report should have been preserved:", err)
	}
	if err := deleteHistory(context.Background(), dir, history[:1]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(history[0].path); !os.IsNotExist(err) {
		t.Fatalf("confirmed report was not deleted: %v", err)
	}
}
