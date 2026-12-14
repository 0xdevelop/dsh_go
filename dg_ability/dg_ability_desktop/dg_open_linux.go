//go:build linux

package dg_ability_desktop

import "os/exec"

func DGOpenURL(value string) error  { return exec.Command("xdg-open", value).Start() }
func DGOpenPath(value string) error { return exec.Command("xdg-open", value).Start() }
