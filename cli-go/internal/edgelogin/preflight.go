package edgelogin

import (
	"context"
	"crypto/tls"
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
	case "TLS_HANDSHAKE_FAILED":
		return "目标环境 HTTPS 握手失败，请检查证书和企业网络配置后再试"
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

// Check only the configured origin. No HTTP request or credentials are sent.
func preflight(ctx context.Context, origin string, config *tls.Config) error {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return errors.New("请检查当前环境的 HTTPS 平台地址")
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	probe, cancel := context.WithTimeout(ctx, preflightTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(probe, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var dns *net.DNSError
		if errors.As(err, &dns) {
			return &ConnectionError{"DNS_RESOLUTION_FAILED"}
		}
		return &ConnectionError{"TCP_CONNECTION_FAILED"}
	}
	defer conn.Close()
	cfg := config.Clone()
	cfg.ServerName = u.Hostname()
	if err := tls.Client(conn, cfg).HandshakeContext(probe); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if probe.Err() != nil {
			return &ConnectionError{"PREFLIGHT_TIMEOUT"}
		}
		return &ConnectionError{"TLS_HANDSHAKE_FAILED"}
	}
	return nil
}
