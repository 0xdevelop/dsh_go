//go:build darwin

package dg_ability_sys_check

import "os"

func dgCheckPlatform(environment DGSystemEnvironment) DGSystemEnvironment {
	if os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
		environment.Reason = "remote shell has no local macOS desktop ownership"
		return environment
	}
	environment.GUIAvailable = true
	environment.Desktop = DGDesktopMacOS
	environment.SessionBusReady = true
	environment.Reason = "local macOS session"
	return environment
}
