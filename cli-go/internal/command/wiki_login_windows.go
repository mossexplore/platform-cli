package command

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func hideWikiProbe(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func wikiLoginCommand(path string) (string, string, error) {
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\"\r\n") {
		return "", "", errors.New("无效的 wiki-cli 路径")
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".com", ".cmd", ".bat":
	default:
		return "", "", errors.New("不支持的 wiki-cli 类型")
	}
	// CMD expands percent variables even inside quotes. Disable AutoRun and
	// delayed expansion, and run only the absolute path checked by the probe.
	if strings.Contains(path, "%") {
		return "", "", errors.New("不支持含变量的登录路径")
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return "", "", err
	}
	shell := filepath.Join(system, "cmd.exe")
	// Echo to the new console, never to stdin: a synthetic Enter could
	// otherwise submit an empty answer to the first interactive prompt.
	return shell, windows.EscapeArg(shell) + ` /d /v:off /s /c "echo wiki auth login&"` + path + `" auth login"`, nil
}

func startWikiConsole(path string) (wikiConsole, error) {
	app, line, err := wikiLoginCommand(path)
	if err != nil {
		return wikiConsole{}, err
	}
	exe, err := windows.UTF16PtrFromString(app)
	if err != nil {
		return wikiConsole{}, err
	}
	args, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return wikiConsole{}, err
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return wikiConsole{}, err
	}

	// No inherited handles or STARTF_USESTDHANDLES: credentials stay in the
	// new console. Attach before starting so cancellation also stops shim children.
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	err = windows.CreateProcess(exe, args, nil, nil, false, windows.CREATE_NEW_CONSOLE|windows.CREATE_SUSPENDED, nil, nil, &si, &pi)
	if err != nil {
		windows.CloseHandle(job)
		return wikiConsole{}, err
	}
	defer windows.CloseHandle(pi.Thread)
	if err = windows.AssignProcessToJobObject(job, pi.Process); err == nil {
		_, err = windows.ResumeThread(pi.Thread)
	}
	if err != nil {
		windows.TerminateProcess(pi.Process, 1)
		windows.CloseHandle(pi.Process)
		windows.CloseHandle(job)
		return wikiConsole{}, err
	}
	exited := make(chan struct{})
	go func() {
		windows.WaitForSingleObject(pi.Process, windows.INFINITE)
		windows.CloseHandle(pi.Process)
		close(exited)
	}()
	return wikiConsole{exited: exited, close: func(abort bool) {
		if abort {
			windows.TerminateJobObject(job, 1)
		}
		windows.CloseHandle(job)
	}}, nil
}
