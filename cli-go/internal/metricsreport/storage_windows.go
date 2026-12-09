package metricsreport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

func Save(ctx context.Context, report Report, now time.Time, options SaveOptions) (string, error) {
	return saveWithFallback(ctx, report, now, options, openDirectory, openWorkingDirectory)
}

func openWorkingDirectory() (directory, error) {
	path, err := os.Getwd()
	if err != nil {
		return directory{}, fmt.Errorf("无法定位当前目录：%w", err)
	}
	return directory{path: path, publish: publishReport}, nil
}

func openDirectory() (directory, error) {
	closeHandles, err := pinReportDirectory(DirectoryPath)
	if err != nil {
		return directory{}, err
	}
	lockPath := filepath.Join(DirectoryPath, ".metrics.lock")
	lock, err := checkedHandle(lockPath, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, windows.OPEN_ALWAYS, false)
	if err != nil {
		closeHandles()
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return directory{}, errors.New("另一个监控报告命令正在处理此目录")
		}
		return directory{}, fmt.Errorf("%w %s：%w", errDirectoryUnavailable, lockPath, err)
	}
	return directory{path: DirectoryPath, inspect: inspectHistoryFile, remove: func(ctx context.Context, history []historyFile) error {
		return deleteHistory(ctx, DirectoryPath, history)
	}, publish: publishReport, close: func() {
		_ = windows.CloseHandle(lock)
		closeHandles()
	}}, nil
}

func pinReportDirectory(path string) (func(), error) {
	paths := []string{filepath.VolumeName(path) + string(filepath.Separator), filepath.Dir(path), path}
	var handles []windows.Handle
	closeHandles := func() {
		for i := len(handles) - 1; i >= 0; i-- {
			_ = windows.CloseHandle(handles[i])
		}
	}
	fail := func(path string, err error) (func(), error) {
		closeHandles()
		return nil, fmt.Errorf("%w %s：%w", errDirectoryUnavailable, path, err)
	}
	for i, path := range paths {
		if i > 0 {
			if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				return fail(path, err)
			}
		}
		handle, err := checkedHandle(path, windows.FILE_LIST_DIRECTORY|windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, windows.OPEN_EXISTING, true)
		if err != nil {
			return fail(path, err)
		}
		handles = append(handles, handle)
	}

	return closeHandles, nil
}

// Omitting FILE_SHARE_DELETE keeps each verified directory or file pinned by its handle.
func checkedHandle(path string, access, share, disposition uint32, directory bool) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}
	handle, err := windows.CreateFile(name, access, share, nil, disposition,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return windows.InvalidHandle, err
	}
	if err := verifyHandle(handle, path, directory); err != nil {
		_ = windows.CloseHandle(handle)
		return windows.InvalidHandle, err
	}
	return handle, nil
}

func verifyHandle(handle windows.Handle, path string, directory bool) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("路径为符号链接、目录联接或其他重解析点")
	}
	if directory != (info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) ||
		!directory && info.NumberOfLinks != 1 {
		return errors.New("路径类型不符或文件有多个硬链接")
	}
	var buffer [512]uint16
	n, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], uint32(len(buffer)), 0)
	if err != nil {
		return err
	}
	if n >= uint32(len(buffer)) ||
		!strings.EqualFold(strings.TrimRight(windows.UTF16ToString(buffer[:n]), `\`), strings.TrimRight(`\\?\`+path, `\`)) {
		return errors.New("实际路径与预期的报告路径不一致")
	}
	return nil
}

func inspectHistoryFile(path string) (snapshot, error) {
	handle, err := checkedHandle(path, windows.GENERIC_READ, windows.FILE_SHARE_READ, windows.OPEN_EXISTING, false)
	if err != nil {
		return snapshot{}, err
	}
	file := os.NewFile(uintptr(handle), path)
	defer file.Close()
	return readSnapshot(file)
}

func deleteHistory(ctx context.Context, dir string, history []historyFile) error {
	files := make([]*os.File, 0, len(history))
	defer func() {
		for _, file := range files {
			_ = file.Close()
		}
	}()
	// Reopen and verify every file before marking any for deletion.
	for _, entry := range history {
		if filepath.Dir(entry.path) != dir || !reportName.MatchString(filepath.Base(entry.path)) {
			return fmt.Errorf("拒绝清理报告目录以外或无法识别的文件 %s", entry.path)
		}
		handle, err := checkedHandle(entry.path, windows.GENERIC_READ|windows.DELETE, windows.FILE_SHARE_READ, windows.OPEN_EXISTING, false)
		if err != nil {
			return fmt.Errorf("无法重新核对历史报告 %s：%w", entry.path, err)
		}
		file := os.NewFile(uintptr(handle), entry.path)
		files = append(files, file)
		current, err := readSnapshot(file)
		if err != nil || !entry.sameAs(current) {
			return fmt.Errorf("历史报告在确认期间发生变化，已停止清理：%s", entry.path)
		}
	}

	var deleted []string
	var failed []error
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			failed = append(failed, fmt.Errorf("清理中断，尚未处理 %s 及其后文件：%w", file.Name(), err))
			break
		}
		deleteFile := byte(1)
		if err := windows.SetFileInformationByHandle(windows.Handle(file.Fd()), windows.FileDispositionInfo, &deleteFile, 1); err != nil {
			failed = append(failed, fmt.Errorf("%s：%w", file.Name(), err))
			continue
		}
		deleted = append(deleted, file.Name())
	}
	if len(failed) > 0 {
		return fmt.Errorf("清理历史报告失败，已删除或标记删除 %d 个：%v\n未删除：%w", len(deleted), deleted, errors.Join(failed...))
	}
	return nil
}

func publishReport(temp, path string) error {
	source, err := windows.UTF16PtrFromString(temp)
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	// MoveFile does not replace an existing destination.
	return windows.MoveFile(source, target)
}

func Open(path string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, name, nil, nil, windows.SW_SHOWNORMAL)
}
