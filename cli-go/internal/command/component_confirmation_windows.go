package command

import (
	"io"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func confirmationPipe() string {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return ""
	}
	return `\\.\pipe\wiserec-dsh-confirm-` + user.User.Sid.String()
}

func openConfirmationPipe() (io.ReadWriteCloser, error) {
	return connectConfirmationPipe(confirmationPipe())
}

func connectConfirmationPipe(path string) (io.ReadWriteCloser, error) {
	if path == "" {
		return nil, pluginRequired
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
	if err != nil {
		return nil, err
	}
	var pid uint32
	if windows.GetNamedPipeServerProcessId(h, &pid) != nil || pid == 0 || !walkParents(pid) {
		windows.CloseHandle(h)
		return nil, pluginRequired
	}
	return os.NewFile(uintptr(h), "dsh-confirm"), nil
}

func hasDSHAncestor() bool { return walkParents(0) }

// An unmanaged shell must not be prompted solely because another DSH instance
// is open. Only inspect its own ancestors. Never send data before PID checks.
func independentShell() bool {
	managed, known := parentStatus(0)
	return known && !managed
}
func walkParents(server uint32) bool { found, _ := parentStatus(server); return found }
func parentStatus(server uint32) (bool, bool) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, false
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	processes := map[uint32]windows.ProcessEntry32{}
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		processes[entry.ProcessID] = entry
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return false, false
	}
	pid := uint32(os.Getpid())
	var child int64
	for depth := 0; depth < 32 && pid != 0; depth++ {
		p, ok := processes[pid]
		if !ok {
			return false, false
		}
		start, err := processStart(pid)
		if err != nil || (depth > 0 && start > child) {
			return false, false
		}
		if depth > 0 {
			if pid == server {
				return true, true
			}
			if server == 0 {
				switch strings.ToLower(windows.UTF16ToString(p.ExeFile[:])) {
				case "dsh.exe", "deepseek harness.exe", "deepseek-harness.exe":
					return true, true
				}
			}
		}
		if server == 0 && strings.EqualFold(windows.UTF16ToString(p.ExeFile[:]), "explorer.exe") {
			return false, true
		}
		child, pid = start, p.ParentProcessID
	}
	return false, pid == 0
}

func processStart(pid uint32) (int64, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(h)
	var start, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &start, &exit, &kernel, &user); err != nil {
		return 0, err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return 0, err
	}
	if code != 259 {
		return 0, pluginRequired
	}
	return start.Nanoseconds(), nil
}
