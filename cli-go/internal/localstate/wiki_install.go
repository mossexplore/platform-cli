package localstate

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type WikiInstall struct {
	Version             string `json:"version"`
	TimeoutSeconds      int    `json:"timeout"`
	MarketRegistry      string `json:"market_registry"`
	LegacyBeforeVersion string `json:"legacy_before_version"`
}

func (g *WikiInstall) Enabled() bool { return g != nil && g.MarketRegistry != "" }

// Only stable three-part releases may trigger a legacy uninstall.
func wikiVersion(raw string) []uint64 {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return nil
	}
	numbers := make([]uint64, 3)
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 32)
		if err != nil || strconv.FormatUint(n, 10) != part {
			return nil
		}
		numbers[i] = n
	}
	return numbers
}

func ValidWikiVersion(raw string) bool { return wikiVersion(raw) != nil }

func CompareWikiVersions(a, b string) (int, bool) {
	left, right := wikiVersion(a), wikiVersion(b)
	if left == nil || right == nil {
		return 0, false
	}
	return slices.Compare(left, right), true
}

// Only a literal HTTPS registry may enter the CMD command line. In
// particular, reject shell expansion, credentials, queries and fragments.
var registryPattern = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]+)?(/[A-Za-z0-9._~/-]*)?$`)

func (g *WikiInstall) validate() error {
	// Older packages provided display-only steps. Never execute those strings.
	if !g.Enabled() {
		return nil
	}
	if !ValidWikiVersion(g.Version) || (g.LegacyBeforeVersion != "" && !ValidWikiVersion(g.LegacyBeforeVersion)) {
		return fmt.Errorf("wiki.cli_install 的 version 和可选的 legacy_before_version 必须为三段数字版本号")
	}
	if _, err := wikiURL(g.MarketRegistry); err != nil || !registryPattern.MatchString(g.MarketRegistry) {
		return fmt.Errorf("wiki.cli_install.market_registry 必须是无凭据、参数或特殊字符的 HTTPS 地址")
	}
	if g.TimeoutSeconds == 0 {
		g.TimeoutSeconds = 600
	}
	if g.TimeoutSeconds < 0 || int64(g.TimeoutSeconds) > int64((1<<63-1)/time.Second)-10 {
		return fmt.Errorf("wiki.cli_install.timeout 超出有效范围")
	}
	return nil
}
