//go:build windows

package dg_ability_desktop

/*
#cgo LDFLAGS: -lshell32 -luser32 -lgdi32
#include <stdlib.h>
int dg_tray_start(const char *tooltip, const unsigned char *pixels, int width, int height);
void dg_tray_set_running(int running);
void dg_tray_stop(void);
*/
import "C"

import (
	"errors"
	"unsafe"
)

var dgWindowsTrayCallback func(int)

func dgTrayStart(callback func(int), icon []byte) error {
	dgWindowsTrayCallback = callback
	tooltip := C.CString("DeepSeek Harness Manager")
	defer C.free(unsafe.Pointer(tooltip))
	var pixels *C.uchar
	var width C.int
	var height C.int
	if image := dgStatusIcon(icon, 32); image != nil {
		packed := make([]byte, 32*32*4)
		for index := 0; index < len(image.Pix); index += 4 {
			packed[index] = image.Pix[index+2]
			packed[index+1] = image.Pix[index+1]
			packed[index+2] = image.Pix[index]
			packed[index+3] = image.Pix[index+3]
		}
		pixels = (*C.uchar)(unsafe.Pointer(&packed[0]))
		width = 32
		height = 32
	}
	if C.dg_tray_start(tooltip, pixels, width, height) == 0 {
		return errors.New("create Windows notification icon failed")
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
	dgWindowsTrayCallback = nil
}

//export dgWindowsTrayAction
func dgWindowsTrayAction(action C.int) {
	if dgWindowsTrayCallback != nil {
		dgWindowsTrayCallback(int(action))
	}
}
