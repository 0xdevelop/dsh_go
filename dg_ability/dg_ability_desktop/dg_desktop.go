package dg_ability_desktop

import (
	"context"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_desktop/dg_ability_desktop_model"
	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_sys_check"
	"github.com/0xdevelop/dsh_go/dg_common"
	"github.com/george012/gtbox/gtbox_log"
)

// DGRun 在支持的环境运行桌面并等待退出，未启用桌面时返回 false。
func DGRun(options dg_ability_desktop_model.DGOptions) bool {
	environment := dg_ability_sys_check.DGCheck()
	gtbox_log.LogInfof(
		"DG system check: os=%s arch=%s gui=%v desktop=%s session_bus=%v reason=%s",
		environment.GOOS, environment.GOARCH, environment.GUIAvailable,
		environment.Desktop, environment.SessionBusReady, environment.Reason,
	)
	if !environment.GUIAvailable {
		return false
	}
	if !DGAvailable() {
		gtbox_log.LogInfof("desktop environment detected, but this binary was built without desktop support")
		return false
	}
	ctx, stopDesktop := context.WithCancel(context.Background())
	defer stopDesktop()
	signalDone := make(chan struct{})
	go func() {
		dg_common.LoadSigHandle(stopDesktop, nil)
		close(signalDone)
	}()
	if err := dgRun(ctx, options); err != nil {
		gtbox_log.LogErrorf("DG desktop shell unavailable, continue headless: %v", err)
	}
	<-signalDone
	return true
}

func dgDispatch(options dg_ability_desktop_model.DGOptions, action int) {
	switch action {
	case 1:
		dgOpenManager()
		go func() {
			if options.ServiceReady != nil && !options.ServiceReady() && options.StartService != nil {
				if err := options.StartService(); err != nil {
					gtbox_log.LogErrorf("DG runtime start failed: %v", err)
				}
			}
		}()
	case 2:
		go func() {
			if options.ServiceReady != nil && options.ServiceReady() {
				if options.StopService != nil {
					options.StopService()
				}
				return
			}
			if options.StartService != nil {
				if err := options.StartService(); err != nil {
					gtbox_log.LogErrorf("DG manager start failed: %v", err)
				}
			}
		}()
	case 3:
		if options.LogPath != "" {
			go func() {
				if err := DGOpenPath(options.LogPath); err != nil {
					gtbox_log.LogErrorf("open logs failed: %v", err)
				}
			}()
		}
	case 4:
		dg_common.ExitApp()
	}
}
