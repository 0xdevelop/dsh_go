//go:build darwin || windows || (linux && desktop)

package dg_ability_desktop

import (
	"context"
	"runtime"
	"sync"
	"time"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_desktop/dg_ability_desktop_model"
	"github.com/0xdevelop/fltk2go"
	"github.com/0xdevelop/fltk2go/fltk_bridge"
	"github.com/george012/gtbox/gtbox_log"
)

var (
	dgMainQueueMu sync.Mutex
	dgMainQueue   []func()
)

// dgPostMain 把界面动作交给调用过 LockOSThread 的 goroutine。其它 goroutine 不得直接调用 AppKit 或 FLTK。
func dgPostMain(fn func()) {
	if fn == nil {
		return
	}
	dgMainQueueMu.Lock()
	dgMainQueue = append(dgMainQueue, fn)
	dgMainQueueMu.Unlock()
	fltk_bridge.AwakeNullMessage()
}

func dgDrainMain() {
	for {
		dgMainQueueMu.Lock()
		if len(dgMainQueue) == 0 {
			dgMainQueueMu.Unlock()
			return
		}
		batch := dgMainQueue
		dgMainQueue = nil
		dgMainQueueMu.Unlock()
		for _, fn := range batch {
			fn()
		}
	}
}

func DGAvailable() bool { return true }

// dgPlaceOnScreen 把窗口放进当前主屏工作区的正中。坐标原点在工作区左上角，宽高超出工作区时先缩小再居中。
func dgPlaceOnScreen(width, height int) (x, y, w, h int) {
	sx, sy, sw, sh := fltk_bridge.ScreenWorkArea(0)
	if sw < 240 || sh < 180 {
		return 80, 48, width, height
	}
	const margin = 16
	w, h = width, height
	if w > sw-margin*2 {
		w = sw - margin*2
	}
	if h > sh-margin*2 {
		h = sh - margin*2
	}
	x = sx + (sw-w)/2
	y = sy + (sh-h)/2
	return
}

func dgConfigureNativeFonts(goos string) {
	sans, sansBold := "Noto Sans CJK SC", "Noto Sans CJK SC Medium"
	switch goos {
	case "darwin":
		sans, sansBold = "PingFang SC", "PingFang SC Semibold"
	case "windows":
		sans, sansBold = "Microsoft YaHei UI", "Microsoft YaHei UI Bold"
	}
	fltk_bridge.SetFont(fltk_bridge.HELVETICA, sans)
	fltk_bridge.SetFont(fltk_bridge.HELVETICA_BOLD, sansBold)
	fltk_bridge.SetFont(fltk_bridge.HELVETICA_ITALIC, sans)
	fltk_bridge.SetFont(fltk_bridge.HELVETICA_BOLD_ITALIC, sansBold)
}

func dgRun(ctx context.Context, options dg_ability_desktop_model.DGOptions) error {
	fltk2go.Lock()
	dgConfigureNativeFonts(runtime.GOOS)
	if err := dgTrayStart(func(action int) { dgDispatch(options, action) }, options.IconPNG); err != nil {
		return err
	}
	defer dgTrayStop()
	dgManagerShow()
	gtbox_log.LogInfof("DG manager window opened")
	if options.ServiceReady != nil && !options.ServiceReady() && options.StartService != nil {
		go func() {
			if err := options.StartService(); err != nil {
				gtbox_log.LogErrorf("DG runtime start failed: %v", err)
			}
		}()
	}

	lastReady := false
	if options.ServiceReady != nil {
		lastReady = options.ServiceReady()
	}
	dgTraySetRunning(lastReady)
	nextStatusRefresh := time.Now()
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		dgDrainMain()
		fltk_bridge.Wait(0.2)
		dgDrainMain()
		if options.ServiceReady != nil && time.Now().After(nextStatusRefresh) {
			ready := options.ServiceReady()
			if ready != lastReady {
				dgTraySetRunning(ready)
				lastReady = ready
			}
			nextStatusRefresh = time.Now().Add(time.Second)
		}
	}
}
