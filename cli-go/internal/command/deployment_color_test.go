package command

import (
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestDeploymentCellColors(t *testing.T) {
	for _, key := range []string{"envCount", "hostMappingCount"} {
		for _, tc := range []struct{ raw, want string }{{"2", "green"}, {"0", ""}, {"null", ""}, {"", ""}} {
			if got := deploymentCountColor(platform.Record{key: []byte(tc.raw)}, key); got != tc.want {
				t.Errorf("%s %s: %s", key, tc.raw, got)
			}
		}
	}
	for _, tc := range []struct{ raw, label, color string }{{"true", "可查看", "green"}, {"false", "-", ""}, {"", "-", ""}} {
		row := platform.Record{"hasYaml": []byte(tc.raw)}
		if blockValue(row, "hasYaml") != tc.label || lmDeploymentValue(row, "hasYaml") != tc.label || deploymentYAMLColors["hasYaml"].Color(tc.raw) != tc.color {
			t.Fatal(tc)
		}
	}
}
