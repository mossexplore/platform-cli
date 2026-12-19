package localstate

import "testing"

func TestWikiSettings(t *testing.T) {
	w := WikiSettings{LoginTimeoutSeconds: 300, Prefixes: []string{"https://wiki.test/domains", "https://wiki.test/domains/"}}
	if err := w.validate(); err != nil || len(w.Prefixes) != 1 {
		t.Fatal(w, err)
	}
	for _, raw := range []string{"", "http://wiki.test/", "https://user@wiki.test/", "https://wiki.test/?x", "https://wiki.test/#x"} {
		bad := WikiSettings{LoginTimeoutSeconds: 300, Prefixes: []string{raw}}
		if bad.validate() == nil {
			t.Fatal(raw)
		}
	}
	bad := WikiSettings{LoginTimeoutSeconds: 300, InstallURL: "file:///install"}
	if bad.validate() == nil {
		t.Fatal("invalid install URL")
	}
	for _, raw := range []string{"https://wiki.test/domains/%2e%2e/x", "https://wiki.test.evil/domains/x", "https://other.test/?url=https://wiki.test/domains/x", "https://user@wiki.test/domains/x"} {
		if ok, _ := w.Supports(raw); ok {
			t.Fatal(raw)
		}
	}
	if ok, _ := (WikiSettings{}).Supports("https://wiki.test/domains/x"); ok {
		t.Fatal("disabled")
	}
}

func TestWikiInstallValidation(t *testing.T) {
	valid := WikiInstall{Version: "1.1.4", MarketRegistry: "https://market.test:8443/npm/", LegacyBeforeVersion: "1.1.4"}
	if err := valid.validate(); err != nil || valid.TimeoutSeconds != 600 {
		t.Fatal(err)
	}
	for _, u := range []string{"http://market.test", "https://user@market.test", "https://market.test/?x", "https://market.test/%TEMP%", "https://market.test/a&whoami", "https://market.test/..", "https://market.test/dir|echo", "https://market.test/!var!", "https://market.test/dir\ncommand"} {
		g := valid
		g.MarketRegistry = u
		if g.validate() == nil {
			t.Fatal(u)
		}
	}
	for _, change := range []func(*WikiInstall){
		func(g *WikiInstall) { g.Version = "1.2.3 & echo" },
		func(g *WikiInstall) { g.LegacyBeforeVersion = "old" },
		func(g *WikiInstall) { g.TimeoutSeconds = -1 },
	} {
		g := valid
		change(&g)
		if g.validate() == nil {
			t.Fatal(g)
		}
	}
}

func TestWikiLoginTimeout(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  int
	}{{"", 300}, {`"login_timeout":25`, 25}, {`"login_timeout":0`, 0}, {`"login_timeout":-1`, 0}, {`"login_timeout":99999999999`, 0}} {
		cfg, err := decodeConfig([]byte(`{"current":"dev","profiles":[{"name":"dev","api_endpoint":"https://platform.test"}],"access_control":{"url":"https://permission.test"},"wiki":{` + tc.value + `}}`))
		if (err == nil) != (tc.want != 0) || cfg.Wiki.LoginTimeoutSeconds != tc.want {
			t.Fatalf("%s: %d %v", tc.value, cfg.Wiki.LoginTimeoutSeconds, err)
		}
	}
}
