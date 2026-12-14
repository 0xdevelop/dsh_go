// Package ability_sys_check detects whether the current process can safely start a desktop shell.
package dg_ability_sys_check

import (
	"os"
	"runtime"
	"strings"
)

const (
	DGDesktopNone    = "none"
	DGDesktopWindows = "windows"
	DGDesktopMacOS   = "macos"
	DGDesktopX11     = "x11"
	DGDesktopWayland = "wayland"
)

type DGSystemEnvironment struct {
	GOOS            string `json:"goos"`
	GOARCH          string `json:"goarch"`
	GUIAvailable    bool   `json:"gui_available"`
	Desktop         string `json:"desktop"`
	SessionBusReady bool   `json:"session_bus_ready"`
	Reason          string `json:"reason"`
}

func DGCheck() DGSystemEnvironment {
	environment := DGSystemEnvironment{
		GOOS:    runtime.GOOS,
		GOARCH:  runtime.GOARCH,
		Desktop: DGDesktopNone,
	}
	if dgHeadlessRequested() {
		environment.Reason = "headless mode requested"
		return environment
	}
	return dgCheckPlatform(environment)
}

func dgHeadlessRequested() bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv("DG_HEADLESS")))
	return value == "1" || value == "true" || value == "yes" || value == "on"
}
