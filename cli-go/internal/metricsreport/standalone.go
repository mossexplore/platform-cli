package metricsreport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// SaveStandaloneHTML saves a report without managing other files in its directory.
func SaveStandaloneHTML(ctx context.Context, preferred, base string, render func(io.Writer) error) (string, error) {
	if base == "" || base == "." || base == ".." || filepath.Base(base) != base {
		return "", errors.New("HTML 报告文件名无效")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	closeDir, err := pinStandaloneDirectory(preferred)
	if err == nil {
		path, saveErr := writeStandaloneHTML(ctx, preferred, base, render)
		closeDir()
		if !errors.Is(saveErr, errDirectoryUnavailable) {
			return path, saveErr
		}
		err = saveErr
	}
	working, lookupErr := os.Getwd()
	if lookupErr != nil {
		return "", fmt.Errorf("无法定位当前目录：%w", lookupErr)
	}
	path, fallbackErr := writeStandaloneHTML(ctx, working, base, render)
	if fallbackErr != nil {
		return "", fmt.Errorf("无法保存 HTML 报告：%w", errors.Join(err, fallbackErr))
	}
	return path, nil
}

func writeStandaloneHTML(ctx context.Context, dir, base string, render func(io.Writer) error) (string, error) {
	temp, err := os.CreateTemp(dir, ".cli-report-*.tmp")
	if err != nil {
		return "", fmt.Errorf("%w：%w", errDirectoryUnavailable, err)
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if err := render(temp); err != nil {
		return "", err
	}
	if err := temp.Sync(); err != nil {
		return "", fmt.Errorf("%w：%w", errDirectoryUnavailable, err)
	}
	if err := temp.Close(); err != nil {
		return "", err
	}
	for suffix := 1; ; suffix++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		name := base
		if suffix > 1 {
			name = fmt.Sprintf("%s_%02d", base, suffix)
		}
		path := filepath.Join(dir, name+".html")
		err := publishStandaloneReport(temp.Name(), path)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("%w：%w", errDirectoryUnavailable, err)
		}
		return path, nil
	}
}
