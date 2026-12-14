//go:build windows || (linux && desktop)

package dg_ability_desktop

import "errors"

func dgBringForward() {}

func dgManagerOrderFront() bool { return true }

func dgOrderFront(string) bool { return true }

func dgHarnessOpen(string) error {
	return errors.New("这一平台还没有进程内的原版 DSH 页面宿主")
}
