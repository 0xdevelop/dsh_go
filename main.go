package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_desktop"
	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_desktop/dg_ability_desktop_model"
	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_dsh"
	"github.com/0xdevelop/dsh_go/dg_api"
	"github.com/0xdevelop/dsh_go/dg_common"
	"github.com/0xdevelop/dsh_go/dg_config"
	"github.com/0xdevelop/dsh_go/dg_custom_cmd"
	"github.com/0xdevelop/dsh_go/dg_frontend"
	"github.com/0xdevelop/dsh_go/dg_policy"
	"github.com/0xdevelop/dsh_go/dg_storage"
	"github.com/0xdevelop/dsh_go/dg_test_ui"
	"github.com/0xdevelop/dsh_go/dg_web"
	"github.com/george012/gtbox"
	"github.com/george012/gtbox/gtbox_cmd"
	"github.com/george012/gtbox/gtbox_log"
)

//go:embed resources/imgs/Icon.png
var appIconPNG []byte

var (
	mRunMode       = ""
	mGitCommitHash = ""
	mGitCommitTime = ""
	mPackageOS     = ""
	mPackageTime   = ""
	mGoVersion     = ""
)

func setupApp() {
	runMode := gtbox.RunModeDebug
	switch mRunMode {
	case "debug":
		runMode = gtbox.RunModeDebug
	case "test":
		runMode = gtbox.RunModeTest
	case "release":
		runMode = gtbox.RunModeRelease
	default:
		runMode = gtbox.RunModeDebug
	}

	dg_config.CurrentApp = dg_config.NewApp(
		dg_config.ProjectName,
		dg_config.ProjectBundleID,
		fmt.Sprintf("%s service",
			dg_config.ProjectName,
		),
		runMode,
	)

	if dg_config.CurrentApp.CurrentRunMode == gtbox.RunModeDebug {
		cmdMap := map[string]string{
			"git_commit_hash": "git show -s --format=%H",
			"git_commit_time": "git show -s --format=\"%ci\" | cut -d ' ' -f 1,2 | sed 's/ /_/'",
			"build_os":        "go env GOOS",
			"go_version":      "go version | awk '{print $3}'",
		}
		cmdRes := gtbox_cmd.RunWith(cmdMap)

		if cmdRes != nil {
			mGitCommitHash = cmdRes["git_commit_hash"]
			mGitCommitTime = cmdRes["git_commit_time"]
			mPackageOS = cmdRes["build_os"]
			mGoVersion = cmdRes["go_version"]
			mPackageTime = time.Now().UTC().Format("2006-01-02_15:04:05")
		}
	}

	dg_config.CurrentApp.GitCommitHash = mGitCommitHash
	dg_config.CurrentApp.GitCommitTime = mGitCommitTime
	dg_config.CurrentApp.GoVersion = mGoVersion
	dg_config.CurrentApp.PackageOS = mPackageOS
	dg_config.CurrentApp.PackageTime = mPackageTime

	dg_custom_cmd.HandleCustomCmds(os.Args, dg_config.CurrentApp)

	gtbox.SetupGTBox(dg_config.CurrentApp.AppName,
		dg_config.CurrentApp.CurrentRunMode,
		dg_config.CurrentApp.AppLogPath,
		30,
		gtbox_log.GTLogSaveHours,
		dg_config.CurrentApp.HTTPRequestTimeOut,
	)
}

func main() {
	// 这个 goroutine 固定在进程主线程。AppKit 与 FLTK 只能由它调用。
	runtime.LockOSThread()

	setupApp()

	defer dg_common.PanicHandler()

	if dg_config.CurrentApp.CurrentRunMode == gtbox.RunModeDebug {
		dg_config.CurrentApp.AppConfigFilePath = "./example_files/config_local.yaml"
	} else {
		dg_config.CurrentApp.AppConfigFilePath = filepath.Join(dg_config.CurrentApp.AppRunAsDir, "conf", "config.yaml")
		if err := os.Chdir(dg_config.CurrentApp.AppRunAsDir); err != nil {
			gtbox_log.LogErrorf("enter executable directory failed: %v", err)
			return
		}
	}

	var configLoadErr error
	dg_config.SyncConfigFile(func(err error) {
		configLoadErr = err
		gtbox_log.LogErrorf("config load failed: %v", err)
	})
	if configLoadErr != nil {
		return
	}
	if dg_config.CurrentApp.CurrentRunMode == gtbox.RunModeDebug && dg_config.GlobalConfig != nil && dg_config.GlobalConfig.InitialUser != nil {
		initialUser := dg_config.GlobalConfig.InitialUser
		gtbox_log.LogInfof("debug initial admin user_name=%s email=%s password=%s", initialUser.UserName, initialUser.Email, initialUser.Password)
	}
	if err := dg_storage.OpenStorage(); err != nil {
		gtbox_log.LogErrorf("storage open failed: %v", err)
		return
	}
	defer func() {
		dg_web.Stop()
		if err := dg_storage.CloseStorage(); err != nil {
			gtbox_log.LogErrorf("storage close failed: %v", err)
		}
	}()
	if err := dg_storage.GormAutoMigrate(); err != nil {
		gtbox_log.LogErrorf("gorm AutoMigrate failed: %v", err)
		return
	}
	gtbox_log.LogInfof("storage migrated")

	if err := dg_config.GlobalConfig.ApiCfg.Validate(); err != nil {
		gtbox_log.LogErrorf("api config invalid: %v; refusing to start", err)
		return
	}

	dg_api.StartAPIServices(dg_config.GlobalConfig.ApiCfg)
	stopPolicy := dg_policy.PolicyServicesStart()
	defer stopPolicy()
	defer dg_api.StopApiServices()
	if dg_config.CurrentApp.CurrentRunMode != gtbox.RunModeRelease {
		dg_test_ui.LoadTestWeb()
	}

	frontendServer, err := dg_frontend.FrontendServicesStart(dg_config.GlobalConfig.FrontendCfg)
	if err != nil {
		gtbox_log.LogErrorf("frontend start failed: %v", err)
		return
	}
	if frontendServer != nil {
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := frontendServer.Shutdown(ctx); err != nil {
				gtbox_log.LogErrorf("frontend shutdown failed: %v", err)
			}
		}()
	}

	if dg_ability_desktop.DGRun(dg_ability_desktop_model.DGOptions{
		Title:        "DeepSeek Harness Manager",
		StartService: func() error { return dg_ability_dsh.DGStart(dg_config.GlobalConfig.DshCfg) },
		StopService:  dg_ability_dsh.DGStop,
		ServiceReady: func() bool { return dg_ability_dsh.DGCurrentStatus().Running },
		LogPath:      dg_config.CurrentApp.AppLogPath,
		IconPNG:      appIconPNG,
	}) {
		return
	}

	if err := dg_web.Start(dg_config.GlobalConfig.DshCfg); err != nil {
		gtbox_log.LogErrorf("DG manager start failed: %v", err)
	}
	dg_common.LoadSigHandle(nil, nil)
}
