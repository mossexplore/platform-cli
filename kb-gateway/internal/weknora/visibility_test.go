package weknora

import "testing"

func TestAccountGrants(t *testing.T) {
	v, err := ParseVisibility("public", "preview", "alice, bob")
	if err != nil {
		t.Fatal(err)
	}
	files, err := ParseFileGrants("alice:preview,bob:preview,alice:public")
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"alice", "bob", "Alice", "carol", ""} {
		want := user == "alice" || user == "bob"
		if v.allows("preview", user) != want || files.allows("preview", user) != want ||
			!v.allows("public", user) || files.allows("public", user) != (user == "alice") ||
			v.allows("other", user) || files.allows("other", user) {
			t.Errorf("unexpected grants for %q", user)
		}
	}
	empty, err := ParseVisibility("public", "preview", "")
	if err != nil || empty.allows("preview", "alice") {
		t.Fatal(empty, err)
	}
	none, err := ParseFileGrants("")
	if err != nil || len(none) != 0 {
		t.Fatal(none, err)
	}
}

func TestRejectLegacyAndMalformedGrants(t *testing.T) {
	for _, user := range []string{"test:alice", "*:alice", "test:*", "*:*", "*", "ali*", "a?", "a\nb", "alice,", "alice,prod:bob"} {
		if _, err := ParseVisibility("", "preview", user); err == nil {
			t.Errorf("accepted preview entry %q", user)
		}
	}
	for _, grant := range []string{"test:alice:kb", "*:alice:kb", "test:*:kb", "*:*:kb", "*:kb", "ali?:kb", "alice:*", ":kb", "alice:", "alice", "alice:kb,", "alice:kb,prod:bob:kb", "alice:bad/id"} {
		if _, err := ParseFileGrants(grant); err == nil {
			t.Errorf("accepted file grant %q", grant)
		}
	}
}
