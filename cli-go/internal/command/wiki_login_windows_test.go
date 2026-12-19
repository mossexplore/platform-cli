package command

import (
	"strings"
	"testing"
)

func TestWikiWindowsLoginArgs(t *testing.T) {
	exe := `C:\Program Files\wiki.exe`
	if app, line, err := wikiLoginCommand(exe); err != nil || app != exe || line != `"C:\Program Files\wiki.exe" auth login` {
		t.Fatal(app, line, err)
	}
	shim := `C:\Users\Example User\npm\wiki.cmd`
	if app, line, err := wikiLoginCommand(shim); err != nil || !strings.HasSuffix(strings.ToLower(app), `\cmd.exe`) || !strings.HasSuffix(line, ` /d /v:off /s /c ""`+shim+`" auth login"`) {
		t.Fatal(app, line, err)
	}
	for _, bad := range []string{`wiki.cmd`, `C:\%TEMP%\wiki.cmd`, `C:\x" & other.cmd`, `C:\wiki.ps1`} {
		if _, _, err := wikiLoginCommand(bad); err == nil {
			t.Fatal(bad)
		}
	}
}
