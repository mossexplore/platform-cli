package localstate

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type WikiInstall struct {
	Version string            `json:"version"`
	Shell   string            `json:"shell"`
	Steps   []WikiInstallStep `json:"steps"`
}

type WikiInstallStep struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Description   string   `json:"description,omitempty"`
	Condition     string   `json:"condition"`
	BeforeVersion string   `json:"before_version,omitempty"`
	Commands      []string `json:"commands"`
}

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

func (g *WikiInstall) validate() error {
	if len(g.Steps) == 0 {
		return nil
	}
	if g.Shell != "cmd" || !ValidWikiVersion(g.Version) {
		return fmt.Errorf("wiki.cli_install 需要 cmd 和三段数字版本号")
	}
	seen := map[string]bool{}
	regular := false
	for i, s := range g.Steps {
		invalid := func(field string) error { return fmt.Errorf("wiki.cli_install.steps[%d].%s 无效", i, field) }
		if strings.TrimSpace(s.ID) == "" || seen[s.ID] || strings.IndexFunc(s.ID, unicode.IsControl) >= 0 {
			return invalid("id")
		}
		seen[s.ID] = true
		if strings.TrimSpace(s.Title) == "" || strings.IndexFunc(s.Title+s.Description, unicode.IsControl) >= 0 {
			return invalid("title/description")
		}
		switch s.Condition {
		case "always":
			regular = true
		case "download_timeout", "after_install":
		case "legacy_upgrade":
			if !ValidWikiVersion(s.BeforeVersion) {
				return invalid("before_version")
			}
		default:
			return invalid("condition")
		}
		if s.Condition != "legacy_upgrade" && s.BeforeVersion != "" {
			return invalid("before_version")
		}
		if len(s.Commands) == 0 {
			return invalid("commands")
		}
		for _, c := range s.Commands {
			if strings.TrimSpace(c) == "" || strings.IndexFunc(c, unicode.IsControl) >= 0 {
				return invalid("commands")
			}
		}
	}
	if !regular {
		return fmt.Errorf("wiki.cli_install.steps 缺少常规安装步骤")
	}
	return nil
}
