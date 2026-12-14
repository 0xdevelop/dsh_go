//go:build windows

package dg_ability_sys_check

import (
	"os"
	"strings"
)

func dgCheckPlatform(environment DGSystemEnvironment) DGSystemEnvironment {
	sessionName := strings.ToLower(strings.TrimSpace(os.Getenv("SESSIONNAME")))
	if sessionName == "services" {
		environment.Reason = "windows service session is non-interactive"
		return environment
	}
	environment.GUIAvailable = true
	environment.Desktop = DGDesktopWindows
	environment.SessionBusReady = true
	environment.Reason = "interactive Windows session"
	return environment
}
