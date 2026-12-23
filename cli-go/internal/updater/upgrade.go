package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/mossexplore/platform-cli/cli-go/internal/localstate"
	"github.com/mossexplore/platform-cli/cli-go/internal/platform"
)

type Result struct {
	platform.UpgradeInfo
	Status    string `json:"status"`
	Force     bool   `json:"force"`
	TaskID    string `json:"task_id,omitempty"`
	StateFile string `json:"state_file,omitempty"`
}

func plan(info platform.UpgradeInfo, check, force bool) (string, error) {
	switch platform.CompareVersions(info.Recommended, info.Current) {
	case -1:
		if force {
			return "", errors.New("当前版本高于推荐版本，禁止降级")
		}
		return "newer", nil
	case 0:
		if !force {
			return "current", nil
		}
	}
	if check {
		return "available", nil
	}
	return "starting", nil
}

// Run is shared by explicit upgrades and an accepted interactive version denial.
func Run(ctx context.Context, s platform.Session, out io.Writer, check, force, agent bool) (Result, error) {
	var result Result
	for attempt := 0; ; attempt++ {
		info, err := s.LatestVersion(ctx)
		if err != nil {
			return result, err
		}
		status, err := plan(info, check, force)
		result = Result{UpgradeInfo: info, Status: status, Force: force}
		if !agent {
			fmt.Fprintf(out, "当前版本：%s\n推荐版本：%s\n", info.Current, info.Recommended)
		}
		if err != nil {
			return result, err
		}
		if status != "starting" {
			if !agent {
				switch status {
				case "available":
					fmt.Fprintln(out, "发现新版本，执行 ml upgrade 升级")
				case "newer":
					fmt.Fprintln(out, "当前版本高于推荐版本，已保留当前版本")
				case "current":
					fmt.Fprintln(out, "已是最新版本，无需升级")
				}
			}
			return result, nil
		}
		if force && !info.Available && !agent {
			fmt.Fprintln(out, "将重新下载并安装相同版本，请在安装窗口确认重装")
		}
		address, err := info.DownloadURL()
		if err != nil {
			return result, err
		}
		result.TaskID = localstate.NewID()
		result.StateFile = filepath.Join(s.Paths.Dir, "upgrade-"+result.TaskID+".json")
		if agent {
			out = io.Discard
		}
		err = stageUpgrade(ctx, s.Paths, out, result, address, agent)
		if attempt == 0 && errors.Is(err, platform.ErrUpgradeRetry) {
			fmt.Fprintln(out, "下载未完成，正在重新查询升级策略并重试")
			continue
		}
		return result, err
	}
}
