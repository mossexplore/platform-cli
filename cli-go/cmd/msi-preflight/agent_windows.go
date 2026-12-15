package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/mossexplore/platform-cli/cli-go/internal/pathresolve"
	"golang.org/x/sys/windows"
)

//go:embed agent-resources.zip.in
var agentArchive []byte

const skillName = "wiserec-platform"

func manageSkills(home string, install bool) error    { return manage(home, install, true) }
func manageShortcuts(home string, install bool) error { return manage(home, install, false) }

func manage(home string, install, skills bool) error {
	agents, cac, openCode := filepath.Join(home, ".agents"), filepath.Join(home, ".cac"), filepath.Join(home, ".config", "opencode")
	roots, sub, name := []string{openCode, cac, agents}, "commands", "ml.md"
	if skills {
		roots, sub, name = []string{agents, cac, openCode}, "skills", skillName
	}
	var archive *zip.Reader
	if install {
		var err error
		archive, err = zip.NewReader(bytes.NewReader(agentArchive), int64(len(agentArchive)))
		if err != nil {
			return err
		}
	}
	// The third root only has legacy resources. Resolve active copies first,
	// so a shared OpenCode skills directory never loses the new SKILL.md.
	var failures error
	var seen []os.FileInfo
	for i, root := range roots {
		legacy := i == 2
		if legacy && !install {
			continue
		}
		parent, err := pathresolve.Directory(filepath.Join(root, sub))
		if err == nil && install && !legacy {
			err = os.MkdirAll(parent, 0755)
		}
		if err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		info, err := os.Stat(parent)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		duplicate := false
		for _, prev := range seen {
			if os.SameFile(info, prev) {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		seen = append(seen, info)
		target := filepath.Join(parent, name)
		if !legacy {
			err = replaceResource(target, skills, archive)
			if err != nil {
				failures = errors.Join(failures, fmt.Errorf("无法更新 %s：%w", target, err))
				continue
			}
		}
		if install {
			if skills {
				failures = errors.Join(failures, removeLegacySkill(filepath.Join(parent, "wiserec-platform-detailed")))
				if legacy && failures == nil {
					failures = errors.Join(failures, removeLegacySkill(target))
				}
			} else {
				failures = errors.Join(failures, discard(filepath.Join(parent, "ml-lab.md"), false))
			}
		}
	}
	return failures
}

// The parent may be redirected. The owned entry itself must never be an alias.
func inspect(path string, dir bool) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if dir {
			if _, err := os.Lstat(path + ".lnk"); err == nil {
				return false, fmt.Errorf("专属目录不能是快捷方式：%s.lnk", path)
			} else if !errors.Is(err, os.ErrNotExist) {
				return false, err
			}
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.IsDir() != dir || info.Sys().(*syscall.Win32FileAttributeData).FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return false, fmt.Errorf("资源类型冲突或存在目录链接：%s", path)
	}
	return true, nil
}

func removeLegacySkill(dir string) error {
	ok, err := inspect(dir, true)
	if !ok {
		return err
	}
	return discard(filepath.Join(dir, "SKILL.md"), false)
}

func discard(path string, dir bool) error {
	ok, err := inspect(path, dir)
	if !ok {
		return err
	}
	if dir {
		if err := unlinkNested(path); err != nil {
			return err
		}
	}
	return recycle(path)
}

// Shell's FOF_NORECURSEREPARSE flag is unused. Remove nested junctions and
// symlinks themselves through a bounded handle before passing a tree to Shell.
func unlinkNested(path string) error {
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	return fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		local, err := filepath.Localize(name)
		if err != nil {
			return err
		}
		info, err := root.Lstat(local)
		if err != nil {
			return err
		}
		if info.Sys().(*syscall.Win32FileAttributeData).FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			if _, err := root.Readlink(local); err != nil {
				return fmt.Errorf("无法安全清理重解析点 %s：%w", name, err)
			}
			if err := root.Remove(local); err != nil {
				return err
			}
			if entry.IsDir() {
				return fs.SkipDir
			}
		}
		return nil
	})
}

// Only private staging trees are removed recursively. Never merge an existing
// Skill with the new payload, even for a same-version repair.
func replaceResource(target string, skills bool, archive *zip.Reader) error {
	if archive == nil {
		return discard(target, skills)
	}
	stage, err := os.MkdirTemp(filepath.Dir(target), ".wiserec-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	next := filepath.Join(stage, filepath.Base(target))
	if err = extract(archive, next, skills); err != nil {
		return err
	}
	if err = discard(target, skills); err != nil {
		return err
	}
	return os.Rename(next, target)
}

func extract(archive *zip.Reader, next string, skills bool) error {
	found := false
	for _, resource := range archive.File {
		path := next
		if skills {
			rel, ok := strings.CutPrefix(resource.Name, "skills/"+skillName+"/")
			if !ok {
				continue
			}
			if !fs.ValidPath(rel) || strings.ContainsAny(rel, `\:`) || !filepath.IsLocal(rel) {
				return fmt.Errorf("无效的安装资源路径 %q", resource.Name)
			}
			path = filepath.Join(next, filepath.FromSlash(rel))
			found = found || rel == "SKILL.md"
		} else if resource.Name == "commands/ml.md" {
			found = true
		} else {
			continue
		}
		if err := installAgentFile(resource, path); err != nil {
			return err
		}
	}
	if !found {
		return errors.New("安装包缺少必要的 Agent 资源")
	}
	return nil
}

func installAgentFile(resource *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	source, err := resource.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, writeErr := io.Copy(file, source)
	return errors.Join(writeErr, file.Close())
}
