package output

import (
	"bytes"
	"testing"
)

func TestDiagnosticLines(t *testing.T) {
	for _, tc := range []struct {
		label, color, want string
	}{
		{"[警告]", boldYellow, "\x1b[1;33m[警告] 消息\x1b[0m"},
		{"[错误]", boldRed, "\x1b[1;31m[错误] 消息\x1b[0m"},
	} {
		if got := paintANSI(tc.label+" 消息", tc.color); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
	var buf bytes.Buffer
	if err := WriteWarningLine(&buf, "服务响应码异常"); err != nil {
		t.Fatal(err)
	}
	if err := WriteErrorLine(&buf, "报文无效"); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), "[警告] 服务响应码异常\n[错误] 报文无效\n"; got != want {
		t.Errorf("redirected diagnostics = %q, want %q", got, want)
	}
}
