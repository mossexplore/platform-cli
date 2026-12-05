//go:build !windows

package metricsreport

import "fmt"

func openDirectory() (directory, error) {
	return directory{}, fmt.Errorf("HTML 报告需在具有 %s 的 Windows 环境生成，可使用 -o table 或 -o json", DirectoryPath)
}

func Open(path string) error {
	return fmt.Errorf("当前平台无法自动打开报告 %s", path)
}
