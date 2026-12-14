//go:build linux

package dg_ability_sys_check

import (
	"os"
	"path/filepath"
	"strings"
)

func dgCheckPlatform(environment DGSystemEnvironment) DGSystemEnvironment {
	environment.SessionBusReady = strings.TrimSpace(os.Getenv("DBUS_SESSION_BUS_ADDRESS")) != ""
	if dgWaylandReady() {
		environment.GUIAvailable = true
		environment.Desktop = DGDesktopWayland
		environment.Reason = "Wayland display socket is available"
		return environment
	}
	if dgX11Ready() {
		environment.GUIAvailable = true
		environment.Desktop = DGDesktopX11
		environment.Reason = "X11 display is available"
		return environment
	}
	environment.Reason = "DISPLAY and WAYLAND_DISPLAY are unavailable or unusable"
	return environment
}

func dgWaylandReady() bool {
	display := strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY"))
	if display == "" {
		return false
	}
	if !filepath.IsAbs(display) {
		runtimeDir := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR"))
		if runtimeDir == "" {
			return false
		}
		display = filepath.Join(runtimeDir, display)
	}
	info, err := os.Stat(display)
	return err == nil && info.Mode()&os.ModeSocket != 0
}

func dgX11Ready() bool {
	display := strings.TrimSpace(os.Getenv("DISPLAY"))
	if display == "" {
		return false
	}
	if !strings.HasPrefix(display, ":") {
		return true
	}
	displayNumber := strings.TrimPrefix(strings.SplitN(display, ".", 2)[0], ":")
	if displayNumber == "" {
		return false
	}
	info, err := os.Stat(filepath.Join("/tmp", ".X11-unix", "X"+displayNumber))
	return err == nil && info.Mode()&os.ModeSocket != 0
}
