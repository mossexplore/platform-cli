// Package pathresolve resolves directory aliases before callers create any files.
package pathresolve

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Walk from the volume root. Only a missing segment can be replaced by a
// sibling .lnk. Its target must already exist, unlike the caller's new suffix.
func walk(path string, readLink func(string) (string, error), depth int) (string, error) {
	if !filepath.IsAbs(path) || depth > 32 {
		return "", fmt.Errorf("目录不是绝对路径或快捷方式嵌套过深：%s", path)
	}
	path = filepath.Clean(path)
	dir := filepath.VolumeName(path) + string(filepath.Separator)
	for _, part := range strings.Split(strings.TrimPrefix(path, dir), string(filepath.Separator)) {
		if part == "" {
			continue
		}
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			link := dir + ".lnk"
			if _, err = os.Lstat(link); errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return "", err
			}
			target, err := readLink(link)
			if err == nil {
				target, err = walk(target, readLink, depth+1)
			}
			if err == nil {
				info, err = os.Stat(target)
			}
			if err != nil {
				return "", fmt.Errorf("快捷方式 %s 无法访问目标：%w", link, err)
			}
			dir = target
		} else if err != nil {
			return "", err
		} else if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			// Go reports Windows junctions as ModeIrregular. Readlink
			// recognizes both mount points and symlinks, but not arbitrary tags.
			target, err := os.Readlink(dir)
			if err != nil {
				return "", err
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(dir), target)
			}
			dir, err = walk(target, readLink, depth+1)
			if err != nil {
				return "", err
			}
			info, err = os.Stat(dir)
			if err != nil {
				return "", err
			}
		}
		if !info.IsDir() {
			return "", fmt.Errorf("目录路径被文件占用：%s", dir)
		}
	}
	return dir, nil
}
