package command

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestEnumDescriptions(t *testing.T) {
	if got := trainInstanceStatus.Label("STOPPING"); got != "STOPPING" {
		t.Fatalf("unknown label = %q", got)
	}
	if got := trainInstanceStatus.Label(""); got != "-" {
		t.Fatalf("empty label = %q", got)
	}
	fields := map[string]string{"category": "类型", "taskSubCategory": "类型"}
	sampleLegacyTypes.describeField(fields, nil, "category")
	if !strings.Contains(fields["category"], "spark_jar=spark_jar") {
		t.Fatal(fields)
	}
	rows := []platform.Record{
		{"taskSubCategory": []byte(`"FEATURE_SYNC"`)},
		{"taskSubCategory": []byte(`"UNKNOWN"`)},
		{"taskSubCategory": []byte(`"FEATURE_SYNC"`)},
	}
	sampleNewTypes.describeField(fields, rows, "taskSubCategory")
	if got := fields["taskSubCategory"]; got != "类型（FEATURE_SYNC=特征同步任务）" {
		t.Fatalf("page description = %q", got)
	}
	if got := sampleNewTypes.FieldDescForValues("类型", []string{"UNKNOWN"}); got != "类型" {
		t.Fatalf("unknown-only description = %q", got)
	}
	row := rows[0]
	if err := row.Put("taskSubCategoryCn", "后端文案"); err != nil {
		t.Fatal(err)
	}
	if got := sampleTaskValue(row, "taskSubCategoryCn"); got != "后端文案" {
		t.Fatalf("display label = %q", got)
	}
	delete(row, "taskSubCategoryCn")
	if got := sampleTaskValue(row, "taskSubCategoryCn"); got != "特征同步任务" {
		t.Fatalf("fallback label = %q", got)
	}
}

func TestQualityEnumAliasesAndAgentPartition(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertBusinessHeader(t, r)
		switch r.URL.Path {
		case qualityPrefix:
			body := readRequest(t, r)
			if body["featureValueType"] != "CONTINUOUS" || body["indicatorType"] != "CONTINUOUS" {
				t.Errorf("wrong type filters: %v", body)
			}
			fmt.Fprint(w, `{"result":{"code":0,"totalCount":1,"featureList":[{"featureValueType":"CONTINUOUS","indicatorType":"CONTINUOUS","latestCycleTime":2026102800}]}}`)
		default:
			assertAccess(t, w, r, "ml quality feature list")
		}
	}))
	defer server.Close()
	paths := fixtureConfig(t, t.TempDir(), server.URL, server.URL, false, "wiserec", "")
	saveState(t, paths, server.URL)
	for _, input := range []string{"连续", "continuous", " CONTINUOUS "} {
		result := compactResult(t, paths, "quality", "feature", "list", "--feature-value-type", input, "--indicator-type", input, "--agent")
		row := result["items"].([]any)[0].(map[string]any)
		if row["latestCycleTime"] != float64(2026102800) || row["featureValueType"] != "CONTINUOUS" {
			t.Fatalf("enum or partition value changed: %v", row)
		}
		fields := result["fields"].(map[string]any)
		for _, key := range []string{"featureValueType", "indicatorType"} {
			if !strings.Contains(fields[key].(string), "CONTINUOUS=连续") {
				t.Fatalf("%s missing enum mapping: %v", key, fields)
			}
		}
	}
}

func TestTrainHistoryStatusHelpFitsDefaultWidth(t *testing.T) {
	t.Setenv("TERMINAL_WIDTH", "80")
	t.Setenv("COLUMNS", "80")
	paths := fixtureConfig(t, t.TempDir(), "https://platform.example", "https://access.example", false, "wiserec", "")
	code, help, stderr := run(t, paths, "train", "history", "list", "--help")
	if code != 0 || stderr != "" || !strings.Contains(help, "--status") {
		t.Fatalf("help: %d %s %s", code, help, stderr)
	}
	for _, status := range []string{"COMPLETED", "FAILED", "TIMEOUT", "CANCELED"} {
		if !strings.Contains(help, status) {
			t.Errorf("help omitted or split %s:\n%s", status, help)
		}
	}
	if strings.Contains(help, "LACK_RESOURCE") {
		t.Fatalf("response-only status listed as filter:\n%s", help)
	}
}
