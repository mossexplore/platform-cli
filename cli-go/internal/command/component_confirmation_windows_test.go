package command

import (
	"io"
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
	checkPluginPipe(t, func() (io.ReadWriteCloser, error) { return connectConfirmationPipe(path) })
}
