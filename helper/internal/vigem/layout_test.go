package vigem

import (
	"testing"
	"unsafe"
)

// The driver expects these exact sizes and request codes (ViGEmBus).
func TestLayout(t *testing.T) {
	if s := unsafe.Sizeof(pluginTarget{}); s != 16 {
		t.Fatalf("plugin request is %d bytes, want 16", s)
	}
	if s := unsafe.Sizeof(submitReport{}); s != 20 {
		t.Fatalf("report is %d bytes, want 20", s)
	}
	if ioctlPlugin != 0x2AA004 || ioctlSubmitReport != 0x2AA808 {
		t.Fatalf("request codes %#x %#x", ioctlPlugin, ioctlSubmitReport)
	}
}
