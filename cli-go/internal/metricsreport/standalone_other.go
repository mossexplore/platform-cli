//go:build !windows

package metricsreport

import (
	"os"
	"os/exec"
	"runtime"
)

func pinStandaloneDirectory(string) (func(), error) { return nil, errDirectoryUnavailable }

func publishStandaloneReport(temp, path string) error { return os.Link(temp, path) }

func OpenStandaloneHTML(path string) error {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	return exec.Command(opener, path).Run()
}
