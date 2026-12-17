package main

import (
	"strings"
	"testing"
	"unsafe"
)

func TestTrayABI(t *testing.T) {
	var n notifyIcon
	if unsafe.Sizeof(n) != 976 || unsafe.Offsetof(n.icon) != 32 || unsafe.Offsetof(n.tip) != 40 {
		t.Fatal("NOTIFYICONDATAW layout")
	}
}
func TestStartupCommand(t *testing.T) {
	path := `C:\Program Files\同听\TongTing.exe`
	cmd, err := startupCommand(path)
	if err != nil || cmd != `"C:\Program Files\同听\TongTing.exe" --tray` {
		t.Fatal(cmd, err)
	}
	for _, bad := range []string{"", strings.Repeat("a", 255), `a"b`} {
		if _, err = startupCommand(bad); err == nil {
			t.Fatal(bad)
		}
	}
}
