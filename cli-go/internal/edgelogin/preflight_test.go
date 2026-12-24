package edgelogin

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

func TestProbeAddress(t *testing.T) {
	for origin, want := range map[string]string{
		"http://example.test":    "example.test:80",
		"https://example.test":   "example.test:443",
		"https://192.0.2.1":      "192.0.2.1:443",
		"https://192.0.2.1:8443": "192.0.2.1:8443",
		"http://192.0.2.1:8080":  "192.0.2.1:8080",
		"https://[::1]:8443":     "[::1]:8443",
	} {
		if got, err := probeAddress(origin); err != nil || got != want {
			t.Errorf("%s: %q, %v", origin, got, err)
		}
	}
}

func TestPreflightOnlyOpensTCP(t *testing.T) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	for _, scheme := range []string{"http://", "https://"} {
		origin := scheme + listener.Addr().String()
		if err := preflight(t.Context(), origin); err != nil {
			t.Fatal(err)
		}
		listener.SetDeadline(time.Now().Add(time.Second))
		conn, err := listener.Accept()
		if err != nil {
			t.Fatal(err)
		}
		conn.SetReadDeadline(time.Now().Add(time.Second))
		n, err := conn.Read(make([]byte, 1))
		conn.Close()
		if n != 0 || err != io.EOF {
			t.Fatalf("%s expected immediate close without application data, got %d bytes, %v", scheme, n, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := preflight(ctx, "http://"+listener.Addr().String()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestDialFailure(t *testing.T) {
	for err, want := range map[error]string{
		context.DeadlineExceeded:        "PREFLIGHT_TIMEOUT",
		&net.DNSError{IsNotFound: true}: "DNS_RESOLUTION_FAILED",
		errors.New("unreachable"):       "TCP_CONNECTION_FAILED",
	} {
		if got := dialFailure(&net.OpError{Op: "dial", Net: "tcp", Err: err}); got != want {
			t.Fatalf("got %s want %s", got, want)
		}
	}
}
