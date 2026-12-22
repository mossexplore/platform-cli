package metricsreport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReportHistoryLimit(t *testing.T) {
	for _, tc := range []struct {
		name, input              string
		interactive, keepHistory bool
		reports                  int
		foreignHTML              int
		wantDelete               int
		wantSave                 bool
	}{
		{"manual cleanup", "", false, false, 0, 0, 0, true},
		{"one slot", "", false, false, 8, 1, 0, true},
		{"non-interactive", "y\nDELETE\n", false, false, 9, 1, 0, false},
		{"declined", "\n", true, false, 9, 1, 0, false},
		{"declined second confirmation", "y\nno\n", true, false, 9, 1, 0, false},
		{"both confirmed", "y\nDELETE\n", true, false, 9, 1, 9, true},
		{"user files fill directory", "y\nDELETE\n", true, false, 0, 10, 0, false},
		{"keep history at limit", "y\nDELETE\n", true, true, 9, 1, 0, true},
		{"keep history over limit in non-interactive mode", "", false, true, 11, 1, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := testDirectory(t)
			for i := range tc.reports {
				path := filepath.Join(dir.path, fmt.Sprintf("metrics_old_1_20261205-%06d.html", i))
				writeFixture(t, path, reportHeader)
			}
			for i := range tc.foreignHTML {
				// Even names matching the report pattern need the ownership marker.
				ext := ".html"
				if i%2 == 1 {
					ext = ".HTML"
				}
				path := filepath.Join(dir.path, fmt.Sprintf("metrics_external_1_20261205-%06d%s", i, ext))
				writeFixture(t, path, "user document")
			}
			deleted := 0
			dir.remove = func(_ context.Context, files []historyFile) error {
				for _, file := range files {
					if !strings.HasPrefix(filepath.Base(file.path), "metrics_old_") {
						t.Fatalf("attempted to delete %s", file.path)
					}
					if err := os.Remove(file.path); err != nil {
						return err
					}
					deleted++
				}
				return nil
			}
			var prompts bytes.Buffer
			saved, err := dir.save(context.Background(), Report{Model: "model", Version: "1.0.0"},
				time.Date(2026, 12, 5, 12, 30, 0, 0, time.UTC), SaveOptions{
					In: strings.NewReader(tc.input), Out: &prompts, Interactive: tc.interactive, KeepHistory: tc.keepHistory,
				})
			if (err == nil) != tc.wantSave || (saved != "") != tc.wantSave || deleted != tc.wantDelete {
				t.Fatalf("saved=%q err=%v deleted=%d, prompts:\n%s", saved, err, deleted, &prompts)
			}
			entries, err := os.ReadDir(dir.path)
			if err != nil {
				t.Fatal(err)
			}
			count := tc.reports + tc.foreignHTML - tc.wantDelete
			if tc.wantSave {
				count++
			}
			if len(entries) != count {
				t.Fatalf("files: %v", entries)
			}
			if tc.keepHistory && prompts.Len() != 0 {
				t.Fatal(prompts.String())
			}
			if tc.wantDelete > 0 {
				path := filepath.Join(dir.path, "metrics_old_1_20261205-000000.html")
				if strings.Count(prompts.String(), path) != 2 || !strings.Contains(prompts.String(), "DELETE") {
					t.Fatal(prompts.String())
				}
			}
		})
	}
}

func TestReportNameCollisionPreservesOriginal(t *testing.T) {
	dir := testDirectory(t)
	now := time.Date(2026, 12, 5, 12, 30, 0, 0, time.UTC)
	report := Report{Model: `../模型/异常<>`, Version: "1.0.0"}
	path, err := dir.save(context.Background(), report, now, SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	original := "original report"
	writeFixture(t, path, original)
	second, err := dir.save(context.Background(), report, now, SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(second) != dir.path || !strings.HasSuffix(second, "20261205-123000_02.html") {
		t.Fatal(second)
	}
	body, err := os.ReadFile(path)
	if string(body) != original || err != nil {
		t.Fatalf("original replaced: %q (%v)", body, err)
	}
}

func TestSaveFallsBackWithoutClearingWorkingDirectory(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 30, 0, 0, time.UTC)
	report := Report{Model: "model", Version: "1.0.0"}
	for _, tc := range []struct {
		name string
		open func() (directory, error)
	}{
		{"default directory rejected", func() (directory, error) {
			return directory{}, fmt.Errorf("%w：目标路径为目录联接", errDirectoryUnavailable)
		}},
		{"default directory unavailable during file creation", func() (directory, error) {
			return directory{path: filepath.Join(t.TempDir(), "missing")}, nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			working := testDirectory(t)
			for i := range 10 {
				writeFixture(t, filepath.Join(working.path, fmt.Sprintf("metrics_old_1_20261205-%06d.html", i)), reportHeader)
			}
			existing := filepath.Join(working.path, "metrics_model_1.0.0_20261205-123000.html")
			writeFixture(t, existing, "existing")

			working.inspect = nil
			var prompts bytes.Buffer
			path, err := saveWithFallback(context.Background(), report, now, SaveOptions{
				In: strings.NewReader("y\nDELETE\n"), Out: &prompts, Interactive: true,
			}, tc.open, func() (directory, error) { return working, nil })
			if err != nil || path != filepath.Join(working.path, "metrics_model_1.0.0_20261205-123000_02.html") || prompts.Len() != 0 {
				t.Fatalf("path=%q err=%v prompts=%q", path, err, prompts.String())
			}
			files, err := os.ReadDir(working.path)
			if err != nil || len(files) != 12 {
				t.Fatalf("files=%v err=%v", files, err)
			}
			body, err := os.ReadFile(existing)
			if err != nil || string(body) != "existing" {
				t.Fatalf("existing file changed: %q (%v)", body, err)
			}
		})
	}
}

func TestSaveDoesNotFallBackWhenHistoryLimitIsReached(t *testing.T) {
	preferred := testDirectory(t)
	for i := range 10 {
		writeFixture(t, filepath.Join(preferred.path, fmt.Sprintf("old-%d.html", i)), "existing")
	}
	path, err := saveWithFallback(context.Background(), Report{}, time.Now(), SaveOptions{},
		func() (directory, error) { return preferred, nil },
		func() (directory, error) {
			t.Fatal("attempted fallback from the history limit")
			return directory{}, nil
		})
	if path != "" || err == nil || errors.Is(err, errDirectoryUnavailable) {
		t.Fatalf("path=%q err=%v", path, err)
	}
}

func TestRenderEscapesScriptSentinel(t *testing.T) {
	var out bytes.Buffer
	name := "</script><script>document.title='replaced'</script>"
	if err := render(&out, Report{Model: name, Times: []int64{42}}); err != nil {
		t.Fatal(err)
	}
	page := out.String()
	if !strings.HasPrefix(page, reportHeader) || strings.Contains(page, name) ||
		!strings.Contains(page, `\u003c/script\u003e`) || !strings.Contains(page, `"times":[42]`) {
		t.Fatal("report content failed escaping or did not include the complete data")
	}
}

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func testDirectory(t *testing.T) directory {
	t.Helper()
	return directory{
		path: t.TempDir(),
		inspect: func(path string) (snapshot, error) {
			file, err := os.Open(path)
			if err != nil {
				return snapshot{}, err
			}
			defer file.Close()
			return readSnapshot(file)
		},
		publish: func(temp, path string) error {
			if err := os.Link(temp, path); err != nil {
				return err
			}
			return os.Remove(temp)
		},
	}
}

func TestGatewayReport(t *testing.T) {
	dir := testDirectory(t)
	path, err := dir.save(context.Background(), Report{Model: "gateway", Version: "1.0.0", Environment: "lms"}, time.Now(), SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(filepath.Base(path), "metrics_lms_gateway_") || !reportName.MatchString(filepath.Base(path)) || !bytes.Contains(data, []byte("<h1>大模型服务模型网关监控</h1>")) {
		t.Fatalf("unexpected gateway report %s", path)
	}
}
