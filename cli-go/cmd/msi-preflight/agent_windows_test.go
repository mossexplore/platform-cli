package main

import (
	"archive/zip"
	"bytes"
	"github.com/mossexplore/platform-cli/cli-go/internal/pathresolve"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestInvalidPayloadKeepsOldSkill(t *testing.T) {
	for _, name := range []string{"missing.md", "../outside.md", `..\outside.md`, "C:/outside.md"} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			target := filepath.Join(parent, skillName)
			if err := os.Mkdir(target, 0700); err != nil {
				t.Fatal(err)
			}
			old := filepath.Join(target, "old.md")
			if err := os.WriteFile(old, []byte("keep"), 0600); err != nil {
				t.Fatal(err)
			}
			var data bytes.Buffer
			w := zip.NewWriter(&data)
			if _, err := w.Create("skills/" + skillName + "/" + name); err != nil {
				t.Fatal(err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			archive, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
			if err != nil {
				t.Fatal(err)
			}
			if err := replaceResource(target, true, archive); err == nil {
				t.Fatal("accepted invalid payload")
			}
			if got, err := os.ReadFile(old); err != nil || string(got) != "keep" {
				t.Fatalf("old file changed: %s %v", got, err)
			}
			if entries, err := os.ReadDir(parent); err != nil || len(entries) != 1 {
				t.Fatalf("unexpected staging leftovers %v %v", entries, err)
			}
		})
	}
}

func TestRejectExclusiveShortcut(t *testing.T) {
	target := filepath.Join(t.TempDir(), skillName)
	if err := os.WriteFile(target+".lnk", []byte("user shortcut"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := discard(target, true); err == nil {
		t.Fatal("accepted linked Skill")
	}
	if _, err := os.Stat(target + ".lnk"); err != nil {
		t.Fatal(err)
	}
}

func TestJunctionAsParentAndNestedEntry(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	alias := filepath.Join(root, "junction")
	if out, err := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", alias, outside).CombinedOutput(); err != nil {
		t.Fatalf("create junction: %v %s", err, out)
	}
	target, err := pathresolve.Directory(alias)
	if err != nil {
		t.Fatal(err)
	}
	a, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.Stat(outside)
	if err != nil || !os.SameFile(a, b) {
		t.Fatalf("wrong target %q (%v)", target, err)
	}
	if err := unlinkNested(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(alias); !os.IsNotExist(err) {
		t.Fatalf("junction still exists: %v", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal(err)
	}
}
