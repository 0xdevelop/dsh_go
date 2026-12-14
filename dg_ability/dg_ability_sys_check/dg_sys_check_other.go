//go:build !darwin && !linux && !windows

package dg_ability_sys_check

func dgCheckPlatform(environment DGSystemEnvironment) DGSystemEnvironment {
	environment.Reason = "desktop detection is unsupported on this operating system"
	return environment
}
