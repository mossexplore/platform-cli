package localstate

import "testing"

func TestWikiSettings(t *testing.T) {
	w := WikiSettings{Prefixes: []string{"https://wiki.test/domains", "https://wiki.test/domains/"}}
	if err := w.validate(); err != nil || len(w.Prefixes) != 1 {
		t.Fatal(w, err)
	}
	for _, raw := range []string{"", "http://wiki.test/", "https://user@wiki.test/", "https://wiki.test/?x", "https://wiki.test/#x"} {
		bad := WikiSettings{Prefixes: []string{raw}}
		if bad.validate() == nil {
			t.Fatal(raw)
		}
	}
	bad := WikiSettings{InstallURL: "file:///install"}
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
