//go:build windows

package dg_ability_desktop

import "os/exec"

func DGOpenURL(value string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", value).Start()
}
func DGOpenPath(value string) error { return exec.Command("explorer", value).Start() }
