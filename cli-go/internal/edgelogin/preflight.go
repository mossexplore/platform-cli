package edgelogin

import (
	"context"
	"errors"
	"net"
	"net/url"
	"runtime"
	"syscall"
	"time"
)

const (
	preflightTimeout  = 5 * time.Second
	navigationTimeout = 15 * time.Second
)

type ConnectionError struct {
	Reason string
	Port   string
}

func (e *ConnectionError) Error() string {
	switch e.Reason {
	case "PREFLIGHT_TIMEOUT":
		return "直连目标 TCP 端口 " + e.Port + " 超时，请检查企业 VPN 和代理设置"
	case "TCP_CONNECTION_REFUSED":
		return "目标 TCP 端口 " + e.Port + " 拒绝连接，请核对端口和服务状态"
	case "DNS_RESOLUTION_FAILED":
		return "无法解析目标主机名，请检查企业 VPN 和 DNS 设置"
	case "NAVIGATION_TIMEOUT":
		return "Edge 打开登录页超时，请检查企业 VPN 和登录服务后再试"
	case "NAVIGATION_FAILED":
		return "Edge 无法加载登录页，请检查企业 VPN、证书和登录服务后再试"
	case "EDGE_START_FAILED":
		return "无法启动专用 Edge，请检查浏览器策略及专用目录占用"
	default:
		return "无法直连目标 TCP 端口 " + e.Port + "，请检查企业 VPN、路由和代理设置"
	}
}

func probeAddress(origin string) (string, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("请检查当前环境的平台地址")
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	return net.JoinHostPort(u.Hostname(), port), nil
}

// Only establish TCP connectivity. Edge handles the application protocol.
func preflight(ctx context.Context, origin string) error {
	address, err := probeAddress(origin)
	if err != nil {
		return err
	}
	probe, cancel := context.WithTimeout(ctx, preflightTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(probe, "tcp", address)
	if err == nil {
		_ = conn.Close()
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	_, port, _ := net.SplitHostPort(address)
	return &ConnectionError{Reason: dialFailure(err), Port: port}
}

func dialFailure(err error) string {
	var dns *net.DNSError
	var netErr net.Error
	switch {
	case errors.As(err, &netErr) && netErr.Timeout():
		return "PREFLIGHT_TIMEOUT"
	case errors.As(err, &dns):
		return "DNS_RESOLUTION_FAILED"
	case errors.Is(err, syscall.ECONNREFUSED) || (runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(10061))): // WSAECONNREFUSED
		return "TCP_CONNECTION_REFUSED"
	default:
		return "TCP_CONNECTION_FAILED"
	}
}
