// The MSI runs this helper with the installing user's permissions.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"golang.org/x/sys/windows"
)

func main() {
	level := 0
	var err error
	args := os.Args
	if len(args) > 1 {
		index := map[string]int{"prepare": 3, "apply": 3, "rollback": 2, "commit": 2}[args[1]]
		if index > 0 && len(args) > index {
			args[index], err = journalPath(args[index])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
	}
	switch {
	case len(args) == 4 && args[1] == "resolve-install":
		level, _ = strconv.Atoi(args[3])
		err = resolveInstall(args[2] == "maintenance")
	case len(args) == 2 && args[1] == "clear-install":
		err = clearInstall()
	case len(args) == 6 && args[1] == "prepare":
		level, _ = strconv.Atoi(args[4])
		err = preparePathSwitch(args[2], args[3], args[5] == "1")
	case len(args) == 4 && args[1] == "apply":
		err = applyPathSwitch(args[2], args[3])
	case len(args) == 3 && args[1] == "rollback":
		err = restorePath(args[2])
	case len(args) == 3 && args[1] == "commit":
		err = removePathJournal(args[2])
	case len(args) == 3 && args[1] == "install-skills":
		err = runOptionalInstall("Skill 安装失败", args[2], manageSkills)
	case len(args) == 3 && args[1] == "install-shortcuts":
		err = runOptionalInstall("/ml 命令注册失败", args[2], manageShortcuts)
	case len(args) == 2 && args[1] == "remove-skills":
		err = runAgentAction(manageSkills, false)
	case len(args) == 2 && args[1] == "remove-shortcuts":
		err = runAgentAction(manageShortcuts, false)
	default:
		err = errors.New("Invalid MSI helper arguments.")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		if level >= 4 {
			showMessage(err.Error(), windows.MB_ICONERROR)
		}
		os.Exit(1)
	}
}

func runAgentAction(manage func(string, bool) error, install bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return manage(home, install)
}

func runOptionalInstall(label, ui string, manage func(string, bool) error) error {
	err := runAgentAction(manage, true)
	if err == nil {
		return nil
	}
	err = fmt.Errorf("%s：%w", label, err)
	if level, _ := strconv.Atoi(ui); level >= 4 {
		showMessage(fmt.Sprintf("%v\n\nCLI 已安装，可继续使用。", err), windows.MB_ICONWARNING)
	}
	return err
}

func showMessage(message string, icon uint32) {
	content, err := windows.UTF16PtrFromString(message)
	if err != nil {
		return
	}
	title, _ := windows.UTF16PtrFromString("WiseRec CLI")
	_, _ = windows.MessageBox(0, content, title, icon|windows.MB_SETFOREGROUND)
}
