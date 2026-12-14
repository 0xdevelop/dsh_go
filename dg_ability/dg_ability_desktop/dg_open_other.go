//go:build !darwin && !linux && !windows

package dg_ability_desktop

import "errors"

func DGOpenURL(string) error  { return errors.New("opening URLs is unsupported") }
func DGOpenPath(string) error { return errors.New("opening paths is unsupported") }
