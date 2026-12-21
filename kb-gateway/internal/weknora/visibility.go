package weknora

import (
	"fmt"
	"regexp"
	"strings"
)

type Visibility struct {
	public, preview map[string]bool
	users           map[string]bool
}

var identifier = regexp.MustCompile("^[A-Za-z0-9_-]+$")

func validUsername(user string) bool {
	return user != "" && user == strings.TrimSpace(user) && !strings.ContainsAny(user, ":*?\r\n")
}

func ParseVisibility(public, preview, users string) (Visibility, error) {
	v := Visibility{map[string]bool{}, map[string]bool{}, map[string]bool{}}
	for i, raw := range []string{public, preview} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		for _, entry := range strings.Split(raw, ",") {
			id := strings.TrimSpace(entry)
			if !identifier.MatchString(id) || v.public[id] || v.preview[id] {
				return Visibility{}, fmt.Errorf("invalid or overlapping knowledge base IDs")
			}
			if i == 0 {
				v.public[id] = true
			} else {
				v.preview[id] = true
			}
		}
	}
	if strings.TrimSpace(users) != "" {
		for _, entry := range strings.Split(users, ",") {
			user := strings.TrimSpace(entry)
			if !validUsername(user) {
				return Visibility{}, fmt.Errorf("KB_PREVIEW_USERS 须填写逗号分隔的具体账号，请核对跨环境授权后移除环境前缀和通配符")
			}
			v.users[user] = true
		}
	}
	return v, nil
}

func (v Visibility) allows(id, user string) bool {
	return v.visibleType(id, user) != ""
}

func (v Visibility) visibleType(id, user string) string {
	if v.public[id] {
		return "public"
	}
	if v.preview[id] && v.users[user] {
		return "preview"
	}
	return ""
}

type fileGrant struct{ id, user string }

type FileGrants map[fileGrant]bool

func (g FileGrants) allows(id, user string) bool {
	return g[fileGrant{id, user}]
}

func ParseFileGrants(raw string) (FileGrants, error) {
	grants := make(FileGrants)
	if strings.TrimSpace(raw) == "" {
		return grants, nil
	}
	for _, entry := range strings.Split(raw, ",") {
		user, id, ok := strings.Cut(strings.TrimSpace(entry), ":")
		if !ok || !validUsername(user) || !identifier.MatchString(id) {
			return nil, fmt.Errorf("文件授权项须使用 账号:知识库ID，请核对跨环境授权后移除环境前缀和通配符")
		}
		grants[fileGrant{id, user}] = true
	}
	return grants, nil
}
