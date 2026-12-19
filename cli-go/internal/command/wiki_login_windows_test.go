package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestWikiWindowsLoginArgs(t *testing.T) {
	for _, path := range []string{`C:\Program Files\wiki.exe`, `C:\Users\Example User\npm\wiki.cmd`, `C:\tools\wiki.COM`, `C:\tools & apps\wiki.bat`} {
		app, line, err := wikiLoginCommand(path)
		if err != nil || !strings.HasSuffix(strings.ToLower(app), `\cmd.exe`) || !strings.HasSuffix(line, ` /d /v:off /s /c "echo wiki auth login&"`+path+`" auth login"`) {
			t.Fatal(app, line, err)
		}
	}
	for _, bad := range []string{`wiki.cmd`, `C:\%TEMP%\wiki.cmd`, `C:\%TEMP%\wiki.exe`, `C:\x" & other.cmd`, `C:\wiki.ps1`} {
		if _, _, err := wikiLoginCommand(bad); err == nil {
			t.Fatal(bad)
		}
	}
}

// Run the exact CMD command line with a test program, never the user's wiki.
func TestWikiWindowsLoginDisplay(t *testing.T) {
	bin := wikiStub(t)
	dir := filepath.Join(bin, "Wiki & Tools")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "wiki.exe")
	if err := os.Rename(filepath.Join(bin, "wiki.exe"), exe); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(dir, "wiki.cmd")
	if err := os.WriteFile(shim, []byte("@echo off\r\n\"%~dp0wiki.exe\" %*\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WIKI_AUTH", "test-prompt")
	for _, path := range []string{exe, shim} {
		calls := path + ".calls"
		t.Setenv("WIKI_CALLS", calls)
		app, line, err := wikiLoginCommand(path)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(app)
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line, HideWindow: true}
		out, err := cmd.CombinedOutput()
		if err != nil || strings.ReplaceAll(string(out), "\r\n", "\n") != "wiki auth login\nprivate_cookie test-prompt\n" {
			t.Fatalf("%s: %q %v", path, out, err)
		}
		if b, err := os.ReadFile(calls); err != nil || string(b) != "auth|login\n" {
			t.Fatalf("%s: %q %v", path, b, err)
		}
	}
}
