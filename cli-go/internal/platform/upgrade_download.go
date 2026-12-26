package platform

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

var ErrUpgradeRetry = errors.New("升级包下载未完成")

const maxUpgradeBytes = 256 << 20

var msiFileHeader = []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}

// DownloadUpgradeMSI uses HTTPS with certificate verification and sends no platform credentials.
func DownloadUpgradeMSI(ctx context.Context, address, destination string, progress func(int64, int64)) error {
	return fetchUpgrade(ctx, address, destination, progress, &UpgradeDownload{})
}

var errUpgradeRedirect = errors.New("升级下载重定向过多或目标不是有效的 HTTPS 地址")

func fetchUpgrade(ctx context.Context, address, destination string, progress func(int64, int64), report *UpgradeDownload) error {
	transport := signedTransport(ctx, report)
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport, Timeout: 10 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 || !validSignedURL(req.URL) {
				return errUpgradeRedirect
			}
			// The previous URL may contain an OBS signature.
			req.Header.Del("Referer")
			report.Redirects++
			return nil
		},
	}
	return downloadUpgradeMSI(ctx, client, address, destination, progress, report)
}

func downloadUpgradeMSI(ctx context.Context, client *http.Client, address, destination string, progress func(int64, int64), report *UpgradeDownload) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || !validSignedURL(request.URL) {
		return errors.New("升级下载地址必须使用 HTTPS")
	}
	report.Protocol = "HTTPS"
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, errUpgradeRedirect) {
			return errUpgradeRedirect
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w：%v", ErrUpgradeRetry, downloadNetworkError(err))
	}
	defer response.Body.Close()
	return saveUpgradeMSI(response, destination, progress, report)
}

func saveUpgradeMSI(response *http.Response, destination string, progress func(int64, int64), report *UpgradeDownload) error {
	report.headers(response)
	if response.StatusCode != http.StatusOK {
		inspectFailure(response.Body, report)
		if response.StatusCode == 401 || response.StatusCode == 403 || response.StatusCode >= 500 {
			return fmt.Errorf("%w，%s", ErrUpgradeRetry, report.description())
		}
		return fmt.Errorf("升级包下载失败，%s", report.description())
	}
	if response.ContentLength > maxUpgradeBytes {
		return errors.New("升级包超过 256 MiB")
	}
	body := bufio.NewReader(response.Body)
	header, err := body.Peek(len(msiFileHeader))
	if errors.Is(err, gzip.ErrHeader) {
		report.Kind = "Gzip 格式错误"
		return fmt.Errorf("升级包下载响应无法解压，请检查对象的 Content-Encoding 与实际内容是否一致，%s", report.description())
	}
	if err != nil && !errors.Is(err, io.EOF) {
		report.classify(header)
		return fmt.Errorf("%w，读取 MSI 文件头中断（已读 %d/8 字节），%s", ErrUpgradeRetry, len(header), report.description())
	}
	if !bytes.Equal(header, msiFileHeader) {
		inspectFailure(body, report)
		if err != nil {
			return fmt.Errorf("升级包文件头不足 8 字节（已读 %d），%s", len(header), report.description())
		}
		return fmt.Errorf("升级说明地址未返回 MSI 安装包，%s。请核对推荐版本的 OBS 对象和代理设置", report.description())
	}
	report.Kind = "复合文档（MSI 文件头匹配）"
	report.HeaderOK = true
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("无法创建本地升级包")
	}
	var writer io.Writer = file
	if progress != nil {
		writer = &downloadProgressWriter{Writer: file, total: response.ContentLength, report: progress}
	}
	size, err := io.Copy(writer, io.LimitReader(body, maxUpgradeBytes+1))
	report.Received = size
	closeErr := file.Close()
	if size > maxUpgradeBytes {
		return errors.New("升级包超过 256 MiB")
	}
	if closeErr != nil {
		return errors.New("无法保存本地升级包，请检查磁盘空间和写入权限")
	}
	if err != nil {
		var disk *os.PathError
		if errors.As(err, &disk) && disk.Op == "write" {
			return errors.New("无法写入本地升级包，请检查磁盘空间和写入权限")
		}
		if errors.Is(err, gzip.ErrChecksum) {
			return fmt.Errorf("%w，Gzip 数据校验失败，已读 %d 字节", ErrUpgradeRetry, size)
		}
		return fmt.Errorf("%w，响应读取中断，已下载 %d 字节", ErrUpgradeRetry, size)
	}
	if response.ContentLength >= 0 && size != response.ContentLength {
		return fmt.Errorf("%w，预期 %d 字节，实际 %d 字节", ErrUpgradeRetry, response.ContentLength, size)
	}
	return nil
}
