package localstate

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

type WikiSettings struct {
	LoginTimeoutSeconds int          `json:"login_timeout"`
	Install             *WikiInstall `json:"cli_install"`
	Prefixes            []string     `json:"url_prefixes"`
	InstallURL          string       `json:"cli_install_url"`
}

func (p Paths) WikiSettings() (WikiSettings, error) {
	if p.packaged == nil {
		return WikiSettings{}, errors.New("Go CLI 未加载内置配置")
	}
	return p.packaged.Wiki, nil
}

func wikiURL(raw string) (*url.URL, error) {
	u, err := parseHTTPURL(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.ContainsAny(raw, " \\") {
		return nil, errors.New("需要不含账号信息的 HTTPS 地址")
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == ".." || segment == "." || strings.Contains(segment, "\\") {
			return nil, errors.New("文档地址包含无效路径")
		}
	}
	return u, nil
}

func (w *WikiSettings) validate() error {
	if w.LoginTimeoutSeconds <= 0 || int64(w.LoginTimeoutSeconds) > int64((1<<63-1)/time.Second) {
		return errors.New("wiki.login_timeout 须为有效的正整数秒数")
	}
	var prefixes []string
	seen := map[string]bool{}
	for i, raw := range w.Prefixes {
		if _, err := wikiURL(raw); err != nil || strings.ContainsAny(raw, "?#") {
			return fmt.Errorf("wiki.url_prefixes[%d] 必须为不含凭据、查询或片段的 HTTPS 地址", i)
		}
		if !strings.HasSuffix(raw, "/") {
			raw += "/"
		}
		if !seen[raw] {
			prefixes = append(prefixes, raw)
			seen[raw] = true
		}
	}
	if w.InstallURL != "" {
		if _, err := wikiURL(w.InstallURL); err != nil {
			return fmt.Errorf("wiki.cli_install_url 无效：%w", err)
		}
	}
	w.Prefixes = prefixes
	if w.Install != nil {
		return w.Install.validate()
	}
	return nil
}

func (w WikiSettings) Supports(raw string) (bool, error) {
	if _, err := wikiURL(raw); err != nil {
		return false, err
	}
	for _, prefix := range w.Prefixes {
		if strings.HasPrefix(raw, prefix) {
			return true, nil
		}
	}
	return false, nil
}
