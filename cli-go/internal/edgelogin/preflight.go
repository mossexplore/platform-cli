package edgelogin

import (
	"context"
	"errors"
	"net"
	"net/url"
	"time"
)

const (
	preflightTimeout  = 5 * time.Second
	navigationTimeout = 15 * time.Second
)

type ConnectionError struct {
	Reason string
}

func (e *ConnectionError) Error() string {
	switch e.Reason {
	case "NAVIGATION_TIMEOUT":
		return "Edge 打开登录页超时，请检查企业 VPN 和登录服务后再试"
	case "NAVIGATION_FAILED":
		return "Edge 无法加载登录页，请检查企业 VPN、证书和登录服务后再试"
	case "EDGE_START_FAILED":
		return "无法启动专用 Edge，请检查浏览器策略及专用目录占用"
	default:
		return "目标环境网络不可达，请检查企业 VPN 和网络连接后再试"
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
	if errors.Is(err, context.DeadlineExceeded) {
		return &ConnectionError{"PREFLIGHT_TIMEOUT"}
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return &ConnectionError{"DNS_RESOLUTION_FAILED"}
	}
	return &ConnectionError{"TCP_CONNECTION_FAILED"}
}
