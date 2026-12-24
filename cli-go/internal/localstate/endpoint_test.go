package localstate

import (
	"fmt"
	"testing"
)

func TestPlatformIPEndpoint(t *testing.T) {
	for raw, want := range map[string]string{
		"192.0.2.1:8080":         "http://192.0.2.1:8080",
		"[::1]:8080":             "http://[::1]:8080",
		"https://192.0.2.1":      "https://192.0.2.1",
		"https://192.0.2.1:8443": "https://192.0.2.1:8443",
		"http://platform.test":   "http://platform.test",
		"192.0.2.1:99999":        "",
		"192.0.2.1:0":            "",
		"user@192.0.2.1:8080":    "",
	} {
		cfg, err := decodeConfig([]byte(fmt.Sprintf(`{"current":"dev","profiles":[{"name":"dev","api_endpoint":%q}]}`, raw)))
		if want == "" {
			if err == nil {
				t.Errorf("accepted %q", raw)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if p := cfg.Profiles[0]; p.Endpoint != want || p.Origin() != want {
			t.Errorf("%s: endpoint %s, origin %s", raw, p.Endpoint, p.Origin())
		}
	}
}
