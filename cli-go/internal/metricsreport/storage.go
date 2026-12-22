package metricsreport

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const DirectoryPath = `D:\tmp\cli_service_metrics`
const maxReports = 10

var reportName = regexp.MustCompile(`^metrics_[\pL\pN._-]+_[\pL\pN._-]+_[0-9]{8}-[0-9]{6}(_[0-9]{2,})?\.html$`)
var errNotReport = errors.New("文件不是可识别的历史监控报告")
var errDirectoryUnavailable = errors.New("报告目录不可用")

type snapshot struct {
	info   os.FileInfo
	digest [sha256.Size]byte
}

type historyFile struct {
	path string
	snapshot
}

type directory struct {
	path    string
	inspect func(string) (snapshot, error)
	remove  func(context.Context, []historyFile) error
	publish func(string, string) error
	close   func()
}

type SaveOptions struct {
	In          io.Reader
	Out         io.Writer
	Interactive bool
	KeepHistory bool
}

func saveWithFallback(ctx context.Context, report Report, now time.Time, options SaveOptions, openDefault, openWorking func() (directory, error)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	saveTo := func(open func() (directory, error), options SaveOptions) (string, error) {
		dir, err := open()
		if err != nil {
			return "", err
		}
		if dir.close != nil {
			defer dir.close()
		}
		return dir.save(ctx, report, now, options)
	}
	path, err := saveTo(openDefault, options)
	if !errors.Is(err, errDirectoryUnavailable) {
		return path, err
	}
	if contextErr := ctx.Err(); contextErr != nil {
		return "", contextErr
	}
	options.KeepHistory = true
	path, fallbackErr := saveTo(openWorking, options)
	if fallbackErr != nil {
		return "", fmt.Errorf("默认目录和当前目录均无法保存监控报告：%w", errors.Join(err, fallbackErr))
	}
	return path, nil
}

func (dir directory) save(ctx context.Context, report Report, now time.Time, options SaveOptions) (string, error) {
	temp, err := os.CreateTemp(dir.path, ".metrics-*.tmp")
	if err != nil {
		if errors.Is(err, os.ErrPermission) || errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%w：%w", errDirectoryUnavailable, err)
		}
		return "", fmt.Errorf("创建监控报告临时文件失败：%w", err)
	}
	published := false
	defer func() {
		_ = temp.Close()
		if !published {
			_ = os.Remove(temp.Name())
		}
	}()
	var count int
	var history []historyFile
	if !options.KeepHistory {
		count, history, err = dir.planCleanup(options.Interactive)
		if err != nil {
			return "", err
		}
	}

	if err := render(temp, report); err != nil {
		return "", fmt.Errorf("生成监控报告失败：%w", err)
	}
	if err := temp.Sync(); err != nil {
		return "", fmt.Errorf("保存监控报告失败：%w", err)
	}

	if len(history) > 0 {
		if err := confirmCleanup(options.In, options.Out, dir.path, count, history); err != nil {
			return "", err
		}
		if err := dir.remove(ctx, history); err != nil {
			return "", err
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !options.KeepHistory {
		count, _, err := dir.inventory()
		if err != nil {
			return "", err
		}
		if count >= maxReports {
			return "", fmt.Errorf("%s 中已有 %d 个 HTML，请清理后重试，或使用 --keep-history 继续生成", dir.path, count)
		}
	}
	if err := temp.Close(); err != nil {
		return "", fmt.Errorf("关闭监控报告临时文件失败：%w", err)
	}
	prefix := "metrics_"
	if report.Environment == "lms" {
		prefix += "lms_"
	}
	base := fmt.Sprintf("%s%s_%s_%s", prefix, filenamePart(report.Model), filenamePart(report.Version), now.Format("20060102-150405"))
	for suffix := 1; ; suffix++ {
		name := base
		if suffix > 1 {
			name += fmt.Sprintf("_%02d", suffix)
		}
		path := filepath.Join(dir.path, name+".html")
		err := dir.publish(temp.Name(), path)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("保存监控报告到 %s 失败：%w", path, err)
		}
		published = true
		return path, nil
	}
}

func (dir directory) planCleanup(interactive bool) (int, []historyFile, error) {
	count, entries, err := dir.inventory()
	if err != nil || count < maxReports {
		return count, nil, err
	}
	if !interactive {
		return count, nil, fmt.Errorf("%s 中已有 %d 个 HTML，请清理后重试，或使用 --keep-history 继续生成", dir.path, count)
	}
	var history []historyFile
	for _, entry := range entries {
		if !reportName.MatchString(entry.Name()) {
			continue
		}
		path := filepath.Join(dir.path, entry.Name())
		if info, err := dir.inspect(path); err == nil {
			history = append(history, historyFile{path: path, snapshot: info})
		}
	}
	if count-len(history) >= maxReports {
		return count, nil, fmt.Errorf("%s 中的可清理报告不足，请手动清理后重试，或使用 --keep-history 继续生成", dir.path)
	}
	return count, history, nil
}

func (dir directory) inventory() (int, []os.DirEntry, error) {
	files, err := os.ReadDir(dir.path)
	if err != nil {
		return 0, nil, fmt.Errorf("读取报告目录 %s 失败：%w", dir.path, err)
	}
	entries := make([]os.DirEntry, 0, maxReports)
	for _, file := range files {
		if !file.IsDir() && strings.EqualFold(filepath.Ext(file.Name()), ".html") {
			entries = append(entries, file)
		}
	}
	return len(entries), entries, nil
}

func confirmCleanup(in io.Reader, out io.Writer, path string, count int, history []historyFile) error {
	var list strings.Builder
	for _, file := range history {
		fmt.Fprintln(&list, "  "+file.path)
	}
	if _, err := fmt.Fprintf(out, "目录 %s 已有 %d 个 HTML。可清理的历史报告（%d 个）：\n%s是否继续清理？[y/N] ",
		path, count, len(history), list.String()); err != nil {
		return err
	}
	reader := bufio.NewReader(in)
	answer, err := reader.ReadString('\n')
	if err != nil || !strings.EqualFold(strings.TrimSpace(answer), "y") {
		return errors.New("已取消清理，本次未生成监控报告")
	}
	if _, err := fmt.Fprintf(out, "将从 %s 删除以下 %d 个报告：\n%s请输入 DELETE 确认删除：",
		path, len(history), list.String()); err != nil {
		return err
	}
	answer, err = reader.ReadString('\n')
	if err != nil || strings.TrimSpace(answer) != "DELETE" {
		return errors.New("已取消清理，本次未生成监控报告")
	}
	return nil
}

func readSnapshot(file *os.File) (snapshot, error) {
	info, err := file.Stat()
	if err != nil {
		return snapshot{}, err
	}
	header := make([]byte, len(reportHeader))
	if _, err := io.ReadFull(file, header); err != nil || string(header) != reportHeader {
		return snapshot{}, errNotReport
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return snapshot{}, err
	}
	var sum [sha256.Size]byte
	copy(sum[:], hash.Sum(nil))
	return snapshot{info: info, digest: sum}, nil
}

func (s snapshot) sameAs(other snapshot) bool {
	return os.SameFile(s.info, other.info) && s.info.Size() == other.info.Size() &&
		s.info.ModTime().Equal(other.info.ModTime()) && s.digest == other.digest
}

func filenamePart(text string) string {
	var part strings.Builder
	for index, r := range []rune(text) {
		if index >= 32 {
			break
		}
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !strings.ContainsRune("._-", r) {
			r = '_'
		}
		part.WriteRune(r)
	}
	if result := strings.Trim(part.String(), "._-"); result != "" {
		return result
	}
	return "unknown"
}
