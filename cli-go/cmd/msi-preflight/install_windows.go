package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mossexplore/platform-cli/cli-go/internal/pathresolve"
	"golang.org/x/sys/windows/registry"
)

const installKey = `Software\WiseRec\CLIGo`

// An EXE custom action cannot set session properties. AppSearch reads the
// result under this user's key before CostFinalize, including silent installs.
func resolveInstall(maintenance bool) error {
	local, err := pathresolve.Directory(os.Getenv("LOCALAPPDATA"))
	if err != nil {
		return err
	}
	dir := filepath.Join(local, "Programs", "WiseRecCLIGo")
	if maintenance {
		key, err := registry.OpenKey(registry.CURRENT_USER, installKey, registry.QUERY_VALUE)
		if err == nil {
			defer key.Close()
			if saved, _, err := key.GetStringValue("Path"); err == nil && filepath.IsAbs(saved) {
				dir = filepath.Clean(saved)
			}
		}
	} else {
		dir, err = pathresolve.Directory(dir)
		if err != nil {
			return err
		}
	}
	if strings.Contains(dir, ";") || filepath.Dir(dir) == dir {
		return fmt.Errorf("无法将安装目录加入 PATH：%s", dir)
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, installKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue("PendingDirectory", dir)
}

func journalPath(path string) (string, error) {
	dir, err := pathresolve.Directory(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.Base(path)), nil
}

func clearInstall() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, installKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.DeleteValue("PendingDirectory")
}
