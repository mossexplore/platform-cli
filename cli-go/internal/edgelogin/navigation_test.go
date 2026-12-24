package edgelogin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNavigationResult(t *testing.T) {
	expired, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	for _, tc := range []struct {
		name    string
		ctx     context.Context
		failure string
		err     error
		reason  string
		warning bool
	}{
		{"normal", t.Context(), "", nil, "", false},
		{"untrusted", t.Context(), "net::ERR_CERT_AUTHORITY_INVALID", nil, "", true},
		{"mismatch", t.Context(), "net::ERR_CERT_COMMON_NAME_INVALID", nil, "", true},
		{"offline", t.Context(), "net::ERR_CONNECTION_TIMED_OUT", nil, "NAVIGATION_FAILED", false},
		{"driver", t.Context(), "net::ERR_CERT_AUTHORITY_INVALID", errors.New("closed"), "NAVIGATION_FAILED", false},
		{"timeout", expired, "", context.DeadlineExceeded, "NAVIGATION_TIMEOUT", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var progress strings.Builder
			err := navigationResult(tc.ctx, tc.failure, tc.err, &progress)
			var failure *ConnectionError
			if tc.reason == "" && err != nil || tc.reason != "" && (!errors.As(err, &failure) || failure.Reason != tc.reason) {
				t.Fatalf("unexpected result: %v", err)
			}
			if strings.Contains(progress.String(), "证书异常") != tc.warning {
				t.Fatal(progress.String())
			}
		})
	}
}
