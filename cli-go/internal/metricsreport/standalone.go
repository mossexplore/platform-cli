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
	if err := validateStandaloneHTML(ctx, base); err != nil {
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

// SaveStandaloneHTMLInDirectory saves a report into the requested directory only.
func SaveStandaloneHTMLInDirectory(ctx context.Context, directory, base string, render func(io.Writer) error) (string, error) {
	if err := validateStandaloneHTML(ctx, base); err != nil {
		return "", err
	}
	dir, err := filepath.Abs(directory)
	if err != nil {
		return "", fmt.Errorf("无法定位 HTML 报告目录 %q：%w", directory, err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("无法创建 HTML 报告目录 %q：%w", dir, err)
	}
	path, err := writeStandaloneHTML(ctx, dir, base, render)
	if err != nil {
		return "", fmt.Errorf("无法将 HTML 报告保存到 %q：%w", dir, err)
	}
	return path, nil
}

func validateStandaloneHTML(ctx context.Context, base string) error {
	if base == "" || base == "." || base == ".." || filepath.Base(base) != base {
		return errors.New("HTML 报告文件名无效")
	}
	return ctx.Err()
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
