package command

import (
	"crypto/rand"
	"os"
	"strings"
	"testing"
)

// The Windows plugin test launches this test process beneath its Node host.
// Never connect to the installed plugin's production pipe in a unit test.
func TestWindowsPluginPipe(t *testing.T) {
	path := os.Getenv("WISEREC_TEST_PIPE")
	if path == "" {
		t.Skip("run via confirmation.test.mjs")
	}
	if !strings.HasPrefix(path, `\\.\pipe\wiserec-test-`) {
		t.Fatal("expected test pipe")
	}
	conn, err := connectConfirmationPipe(path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := exchangeConfirmation(conn, componentConfirmation{
		Protocol: confirmationProtocol, ID: rand.Text(), Session: "A", Environment: "custom",
		Platform: "mlops", Username: "alice", BusinessID: "biz", Type: "mix", Page: 2, Size: 50, All: true,
	}); err != nil {
		t.Fatal(err)
	}
}
