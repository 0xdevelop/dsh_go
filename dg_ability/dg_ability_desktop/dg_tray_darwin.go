//go:build darwin

package dg_ability_desktop

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
int dg_tray_start(const char *tooltip, const unsigned char *iconBytes, int iconLength);
void dg_tray_set_running(int running);
void dg_tray_stop(void);
int dg_order_front(const char *title);
*/
import "C"

import (
	"errors"
	"unsafe"
)

var dgDarwinTrayCallback func(int)

func dgTrayStart(callback func(int), icon []byte) error {
	dgDarwinTrayCallback = callback
	tooltip := C.CString("DeepSeek Harness Manager")
	defer C.free(unsafe.Pointer(tooltip))
	var bytes *C.uchar
	if len(icon) > 0 {
		bytes = (*C.uchar)(unsafe.Pointer(&icon[0]))
	}
	if C.dg_tray_start(tooltip, bytes, C.int(len(icon))) == 0 {
		return errors.New("create macOS status item failed")
	}
	return nil
}

func dgTraySetRunning(running bool) {
	value := C.int(0)
	if running {
		value = 1
	}
	C.dg_tray_set_running(value)
}

func dgTrayStop() {
	C.dg_tray_stop()
	dgDarwinTrayCallback = nil
}

func dgManagerOrderFront() bool {
	return dgOrderFront(dgManagerTitle)
}

func dgOrderFront(title string) bool {
	value := C.CString(title)
	defer C.free(unsafe.Pointer(value))
	return C.dg_order_front(value) != 0
}

//export dgDarwinRequestShow
func dgDarwinRequestShow() {
	dgPostMain(dgManagerShow)
}

//export dgDarwinTrayAction
func dgDarwinTrayAction(action C.int) {
	if dgDarwinTrayCallback != nil {
		dgDarwinTrayCallback(int(action))
	}
}
