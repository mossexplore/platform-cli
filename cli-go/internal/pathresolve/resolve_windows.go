package pathresolve

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func Directory(path string) (string, error) { return walk(path, shortcut, 0) }

var createInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")

// Load the Shell link as data. Never invoke the shortcut or search for a moved target.
func shortcut(path string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return "", err
	}
	defer windows.CoUninitialize()
	class := windows.GUID{Data1: 0x21401, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	linkID := class
	linkID.Data1 = 0x214f9 // IShellLinkW
	persistID := class
	persistID.Data1 = 0x10b // IPersistFile
	type object struct{ methods *[6]uintptr }
	var link, file *object
	hr, _, _ := createInstance.Call(uintptr(unsafe.Pointer(&class)), 0, 1, uintptr(unsafe.Pointer(&linkID)), uintptr(unsafe.Pointer(&link)))
	if hr != 0 {
		return "", fmt.Errorf("创建 ShellLink 失败 0x%x", hr)
	}
	defer syscall.SyscallN(link.methods[2], uintptr(unsafe.Pointer(link)))
	hr, _, _ = syscall.SyscallN(link.methods[0], uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(&persistID)), uintptr(unsafe.Pointer(&file)))
	if hr != 0 {
		return "", fmt.Errorf("读取 IPersistFile 失败 0x%x", hr)
	}
	defer syscall.SyscallN(file.methods[2], uintptr(unsafe.Pointer(file)))
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	// IPersistFile::Load is slot 5 (IUnknown, GetClassID, IsDirty, Load).
	hr, _, _ = syscall.SyscallN(file.methods[5], uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(name)), 0)
	if hr != 0 {
		return "", fmt.Errorf("加载快捷方式失败 0x%x", hr)
	}
	buf := make([]uint16, 32768)
	hr, _, _ = syscall.SyscallN(link.methods[3], uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
	if hr != 0 || buf[0] == 0 {
		return "", fmt.Errorf("无法读取目录目标 0x%x", hr)
	}
	return windows.UTF16ToString(buf), nil
}
