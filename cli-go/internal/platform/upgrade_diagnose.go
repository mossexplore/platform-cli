package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// UpgradeDownload includes only bounded, public protocol metadata, never the URL,
// raw response bytes, proxy address, or arbitrary server-supplied error text.
type UpgradeDownload struct {
	Protocol    string `json:"protocol"`
	Proxy       string `json:"proxy"`
	Redirects   int    `json:"redirects"`
	HTTP        int    `json:"http_status,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Encoding    string `json:"content_encoding,omitempty"`
	Length      int64  `json:"content_length"`
	Received    int64  `json:"bytes_read"`
	Kind        string `json:"response_type,omitempty"`
	OBSCode     string `json:"obs_code,omitempty"`
	HeaderOK    bool   `json:"msi_header_matched"`
}

func (r *UpgradeDownload) headers(resp *http.Response) {
	r.HTTP, r.Length = resp.StatusCode, resp.ContentLength
	media, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
	switch value := strings.ToLower(strings.TrimSpace(media)); value {
	case "text/html", "text/plain", "text/xml", "application/xml", "application/json", "application/octet-stream",
		"application/x-msi", "application/msi", "application/x-msdownload", "application/zip", "application/gzip", "application/x-ole-storage", "application/x-www-form-urlencoded":
		r.ContentType = value
	case "":
		r.ContentType = "未提供"
	default:
		r.ContentType = "其他"
	}
	switch value := strings.ToLower(resp.Header.Get("Content-Encoding")); value {
	case "gzip", "deflate", "br", "zstd", "identity":
		r.Encoding = value
	case "":
		r.Encoding = "无"
	default:
		r.Encoding = "其他"
	}
	if resp.Uncompressed {
		r.Encoding = "gzip（已自动解压）"
	}
}

func (r *UpgradeDownload) classify(data []byte) {
	r.Received = int64(len(data))
	text := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	prefix := strings.ToLower(string(text))
	switch {
	case len(data) == 0:
		r.Kind = "空响应"
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		r.Kind = "ZIP 压缩包"
	case bytes.HasPrefix(data, []byte{0x1f, 0x8b}):
		r.Kind = "Gzip 压缩数据"
	case strings.HasPrefix(prefix, "<!doctype html"), strings.HasPrefix(prefix, "<html"), strings.HasPrefix(prefix, "<head"), strings.HasPrefix(prefix, "<body"):
		r.Kind = "HTML 网页"
	case strings.HasPrefix(prefix, "<"):
		r.Kind = "XML 或其他标记文本"
	case strings.HasPrefix(prefix, "{"), strings.HasPrefix(prefix, "["):
		r.Kind = "JSON 格式文本"
	default:
		r.Kind = "未知格式"
	}
	var detail struct{ Code string }
	if strings.HasPrefix(prefix, "<") {
		_ = xml.Unmarshal(text, &detail)
	}
	if strings.HasPrefix(prefix, "{") {
		_ = json.Unmarshal(text, &detail)
	}
	switch detail.Code {
	case "AccessDenied", "SignatureDoesNotMatch", "ExpiredToken", "RequestTimeTooSkewed", "NoSuchKey", "InvalidAccessKeyId", "InvalidToken", "NoSuchBucket", "RequestExpired", "AuthorizationQueryParametersError":
		r.OBSCode = detail.Code
	}
}

func (r UpgradeDownload) description() string {
	s := fmt.Sprintf("HTTP %d，Content-Type %s，内容编码 %s，响应类型 %s", r.HTTP, r.ContentType, r.Encoding, r.Kind)
	if r.OBSCode != "" {
		s += "，OBS 错误码 " + r.OBSCode
	}
	return s
}

// DiagnoseUpgrade fetches the recommended object once, even for same-version
// reinstalls. It never invokes the Windows installer or pauses keepalive.
func DiagnoseUpgrade(ctx context.Context, info UpgradeInfo) (report UpgradeDownload, err error) {
	report.Length = -1
	address, err := info.DownloadURL()
	if err != nil {
		return report, err
	}
	dir, err := os.MkdirTemp("", "ml-upgrade-check-")
	if err != nil {
		return report, errors.New("无法创建下载诊断临时目录")
	}
	defer func() {
		if os.RemoveAll(dir) != nil {
			err = errors.Join(err, errors.New("无法清理下载诊断临时目录"))
		}
	}()
	err = fetchUpgrade(ctx, address, filepath.Join(dir, "download.msi"), nil, &report)
	return report, err
}

func inspectFailure(body io.Reader, r *UpgradeDownload) {
	data, _ := io.ReadAll(io.LimitReader(body, 4096))
	r.classify(data)
}
