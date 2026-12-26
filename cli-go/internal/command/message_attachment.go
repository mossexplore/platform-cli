package command

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Keep the path in the CLI. Only the basename and media kind belong in a card.
type messageAttachment struct {
	kind, path, name, key string
}

func inspectAttachment(kind, path string) (messageAttachment, bool) {
	if (kind != "file" && kind != "image") || strings.TrimSpace(path) == "" || !utf8.ValidString(path) ||
		strings.ContainsFunc(path, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) {
		return messageAttachment{}, false
	}
	abs, err := filepath.Abs(path)
	if err != nil || (runtime.GOOS == "windows" && (strings.HasPrefix(abs, `\\`) || strings.Contains(abs[len(filepath.VolumeName(abs)):], ":"))) {
		return messageAttachment{}, false
	}
	a := messageAttachment{kind: kind, path: abs, name: filepath.Base(abs)}
	if strings.ContainsAny(a.name, `/\`) {
		return messageAttachment{}, false
	}
	a.key, err = a.fingerprint()
	return a, err == nil
}

func (a messageAttachment) fingerprint() (string, error) {
	info, err := os.Lstat(a.path)
	if err != nil || !info.Mode().IsRegular() {
		return "", os.ErrInvalid
	}
	f, err := os.Open(a.path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return "", os.ErrInvalid
	}
	h := sha256.New()
	io.WriteString(h, a.kind+"\x00"+a.path+"\x00")
	n, err := io.Copy(h, f)
	if err != nil {
		return "", err
	}
	end, err := os.Lstat(a.path)
	if err != nil || !os.SameFile(info, end) || !info.ModTime().Equal(end.ModTime()) || n != end.Size() {
		return "", os.ErrInvalid
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
