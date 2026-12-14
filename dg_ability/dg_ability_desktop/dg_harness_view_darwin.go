//go:build darwin

package dg_ability_desktop

/*
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
void dg_app_activate(void);
int dg_harness_view_open(const char *url, int x, int y, int w, int h);
*/
import "C"
import (
	"errors"
	"unsafe"
)

func dgBringForward() { C.dg_app_activate() }

func dgHarnessOpen(value string) error {
	text := C.CString(value)
	defer C.free(unsafe.Pointer(text))
	x, y, w, h := dgPlaceOnScreen(1100, 760)
	if C.dg_harness_view_open(text, C.int(x), C.int(y), C.int(w), C.int(h)) == 0 {
		return errors.New("打开原版 DSH 页面失败")
	}
	return nil
}
