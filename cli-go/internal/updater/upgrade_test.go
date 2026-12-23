package updater

import (
	"testing"

	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

func TestUpgradePlan(t *testing.T) {
	for _, tc := range []struct {
		target       string
		check, force bool
		want         string
	}{
		{"1.0.10", false, false, "starting"},
		{"1.0.10", true, false, "available"},
		{"1.0.10", false, true, "starting"},
		{"1.0.9.0", false, false, "current"},
		{"1.0.9", false, true, "starting"},
		{"1.0.9.1", false, false, "starting"},
		{"1.0.8", false, false, "newer"},
		{"1.0.8", false, true, ""},
	} {
		got, err := plan(platform.UpgradeInfo{Current: "1.0.9", Recommended: tc.target}, tc.check, tc.force)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("%+v got %q %v", tc, got, err)
		}
	}
}
