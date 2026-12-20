//go:build windows

package main

import (
	"testing"
	"unsafe"
)

func TestWindowsNotifyIconDataSize(t *testing.T) {
	got := unsafe.Sizeof(notifyIconData{})
	if unsafe.Sizeof(uintptr(0)) == 8 && got != 976 {
		t.Fatalf("unexpected 64-bit NOTIFYICONDATAW size: got %d, want 976", got)
	}
	if unsafe.Sizeof(uintptr(0)) == 4 && got != 956 {
		t.Fatalf("unexpected 32-bit NOTIFYICONDATAW size: got %d, want 956", got)
	}
}

func TestCopyUTF16Truncation(t *testing.T) {
	var buf [5]uint16
	copyUTF16(buf[:], "SSHPanel桌面")
	if buf[4] != 0 {
		t.Fatalf("expected NUL terminator at last slot, got %d", buf[4])
	}

	// Surrogate pair (U+1F680 = 2 UTF-16 code units) right at the boundary must not split.
	var sbuf [4]uint16
	copyUTF16(sbuf[:], "ab🚀")
	if sbuf[2] != 0 || sbuf[3] != 0 {
		t.Fatalf("expected high surrogate to be trimmed at boundary, got %v", sbuf)
	}
}
