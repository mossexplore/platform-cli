package edgelogin

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPreflightHTTPS(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected HTTP request") }))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	if err := preflight(t.Context(), server.URL, &tls.Config{RootCAs: roots}); err != nil {
		t.Fatal(err)
	}
	var failure *ConnectionError
	if err := preflight(t.Context(), server.URL, &tls.Config{RootCAs: x509.NewCertPool()}); !errors.As(err, &failure) || failure.Reason != "TLS_HANDSHAKE_FAILED" {
		t.Fatalf("untrusted certificate: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := preflight(ctx, server.URL, &tls.Config{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
