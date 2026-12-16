package platform

import (
	"encoding/json"
	"testing"
)

func TestPlatformResultStatus(t *testing.T) {
	for _, tc := range []struct {
		code string
		want error
	}{
		{"401", ErrSessionExpired}, {`"SESSION_EXPIRED"`, ErrSessionExpired}, {"403", ErrPermissionDenied}, {"500", nil}, {"0", nil},
	} {
		ok, err := platformResultStatus(json.RawMessage(`{"result":{"code":` + tc.code + `}}`))
		if ok != (tc.code == "0") || err != tc.want {
			t.Fatalf("code %s: %v %v", tc.code, ok, err)
		}
	}
}
