//go:build !windows

package metricsreport

import (
	"context"
	"errors"
	"fmt"
	"time"
)

func Save(_ context.Context, _ Report, _ time.Time, _ SaveOptions) (string, error) {
	return "", errors.New("HTML 报告需在 Windows 环境生成，可使用 -o table 或 -o json")
}

func Open(path string) error {
	return fmt.Errorf("当前平台无法自动打开报告 %s", path)
}
