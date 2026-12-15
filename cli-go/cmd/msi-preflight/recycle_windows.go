package main

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var shellDelete = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")

// SHFILEOPSTRUCTW. The source is a double-NUL-terminated list containing
// exactly one absolute path. Shell must not group other files with the item.
type fileOperation struct {
	window        uintptr
	operation     uint32
	from, to      *uint16
	flags         uint16
	aborted       int32
	mappings      uintptr
	progressTitle *uint16
}

func recycle(path string) error {
	const (
		deleteItem          = 3
		silent              = 0x0004
		noConfirmation      = 0x0010
		allowUndo           = 0x0040
		noErrorUI           = 0x0400
		noConnectedElements = 0x2000
	)
	from, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return err
	}
	defer windows.CoUninitialize()
	// ALLOWUNDO lets Windows recycle when possible and delete directly on
	// volumes without a bin. Never retry an arbitrary Shell failure with RemoveAll.
	op := fileOperation{operation: deleteItem, from: &from[0], flags: silent | noConfirmation | allowUndo | noErrorUI | noConnectedElements}
	result, _, _ := shellDelete.Call(uintptr(unsafe.Pointer(&op)))
	if op.aborted != 0 || result != 0 {
		return fmt.Errorf("Windows 未完成清理 %s（代码 0x%x，取消 %t）", path, result, op.aborted != 0)
	}
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		return fmt.Errorf("无法确认清理结果：%s", path)
	}
	return nil
}
