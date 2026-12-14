//go:build darwin

package dg_ability_desktop

import "os/exec"

func DGOpenURL(value string) error  { return exec.Command("open", value).Start() }
func DGOpenPath(value string) error { return exec.Command("open", value).Start() }
