package localstate

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
)

var messageCommand = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)
var messagePackage = regexp.MustCompile(`^(@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$`)

func (w MessageSettings) Configured() bool {
	return w.Name != "" && !strings.ContainsFunc(w.Name, unicode.IsControl) && messageCommand.MatchString(w.CLI) && messageCommand.MatchString(w.AccountField)
}

type MessageSettings struct {
	Name, CLI    string
	AccountField string `json:"account_field"`
	LoginTimeout int    `json:"login_timeout"`
	Install      struct {
		Enabled                    bool
		Package, Registry, Version string
		Timeout                    int
		StrictSSL                  *bool  `json:"strict_ssl"`
		URL                        string `json:"install_url"`
	} `json:"install"`
}

// Installation sources are trusted only from the distribution configuration.
func (p Paths) MessageSettings() MessageSettings {
	var w MessageSettings
	if p.packaged != nil {
		if json.Unmarshal(p.packaged.Message, &w) != nil {
			return MessageSettings{}
		}
	}
	w.Name = strings.TrimSpace(w.Name)
	if w.AccountField == "" {
		w.AccountField = "accountId"
	}
	if w.LoginTimeout <= 0 || w.LoginTimeout > 3600 {
		w.LoginTimeout = 300
	}
	i := &w.Install
	if !messagePackage.MatchString(i.Package) {
		i.Package = ""
		i.Enabled = false
	}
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
