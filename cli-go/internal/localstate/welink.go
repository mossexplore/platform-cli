package localstate

import "strings"

type WeLinkSettings struct {
	LoginTimeout int `json:"login_timeout"`
	Install      struct {
		Enabled           bool
		Registry, Version string
		Timeout           int
		StrictSSL         *bool  `json:"strict_ssl"`
		URL               string `json:"install_url"`
	} `json:"install"`
}

// Installation sources are trusted only from the distribution configuration.
func (p Paths) WeLinkSettings() WeLinkSettings {
	var w WeLinkSettings
	if p.packaged != nil {
		w = p.packaged.WeLink
	}
	if w.LoginTimeout <= 0 || w.LoginTimeout > 3600 {
		w.LoginTimeout = 300
	}
	i := &w.Install
	if i.Timeout <= 0 || i.Timeout > 3600 {
		i.Timeout = 600
	}
	if u, e := wikiURL(i.Registry); e != nil || u.RawQuery != "" || u.Fragment != "" || strings.HasSuffix(u.Hostname(), ".example.com") || i.Version != "" && !ValidWikiVersion(i.Version) {
		i.Enabled = false
	}
	if u, e := wikiURL(i.URL); e != nil || strings.HasSuffix(u.Hostname(), ".example.com") {
		i.URL = ""
	}
	return w
}
