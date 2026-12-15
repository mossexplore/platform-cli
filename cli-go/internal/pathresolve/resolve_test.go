package pathresolve

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveSegments(t *testing.T) {
	base := t.TempDir()
	root, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	makeDir := func(name string) string {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write := func(name, target string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(target), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) (string, error) { data, err := os.ReadFile(name); return string(data), err }
	first := makeDir("用户 目录")
	second := makeDir("shared")
	write("agent.lnk", first)
	write("用户 目录/skills.lnk", second)
	write("shared.lnk", first)
	write("dead.lnk", filepath.Join(root, "missing"))
	write("loop.lnk", filepath.Join(root, "loop"))
	write("file", "data")
	write("bad.lnk", filepath.Join(root, "file"))
	for _, name := range []string{"dead", "loop", "bad", "file"} {
		if _, err := walk(filepath.Join(root, name, "child"), read, 0); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	for _, name := range []string{"agent/skills/new", "shared/new"} {
		got, err := walk(filepath.Join(root, name), read, 0)
		if err != nil || got != filepath.Join(second, "new") {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "agent")); !os.IsNotExist(err) {
		t.Fatal("created shadow directory")
	}
}

func TestDirectoryLink(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "alias")
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	got, err := walk(filepath.Join(link, "new"), nil, 0)
	if err != nil || filepath.Base(got) != "new" {
		t.Fatalf("unexpected resolution %q %v", got, err)
	}
	// Windows may preserve the 8.3 spelling of the temporary directory.
	actual, err := os.Lstat(filepath.Dir(got))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(real)
	if err != nil || !os.SameFile(actual, want) {
		t.Fatalf("resolved %q, want %q (%v)", got, real, err)
	}
}
