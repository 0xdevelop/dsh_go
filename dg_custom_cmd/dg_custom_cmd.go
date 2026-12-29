package dg_custom_cmd

import (
	"fmt"
	"os"

	"github.com/0xdevelop/dsh_go/dg_config"
)

func versionAction(app *dg_config.ExtendApp) {
	fmt.Printf("  名       字  :  %s\n", app.AppName)
	fmt.Printf("  包       名  :  %s\n", app.BundleID)
	fmt.Printf("  版       本  :  %s\n", app.Version)
	fmt.Printf("  描       述  :  %s\n", app.Description)
	fmt.Printf("打  包  模  式 :  %s\n", app.CurrentRunMode.String())

	if len(app.GitCommitHash) > 0 {
		fmt.Printf("Git 提 交 Hash :  %s\n", app.GitCommitHash[:10])
	} else {
		fmt.Printf("Git 提 交 Hash :  %s\n", app.GitCommitHash)

	}
	fmt.Printf("Git提交时间 UTC:  %s\n", app.GitCommitTime)
	fmt.Printf("构  建  语  言 :  %s\n", app.GoVersion)
	fmt.Printf("构  建  系  统 :  %s\n", app.PackageOS)
	fmt.Printf("构 建 时 间 UTC:  %s\n", app.PackageTime)
}

func HandleCustomCmds(args []string, sApp *dg_config.ExtendApp) {
	if len(args) == 1 {
		return
	}
	dgAttachParentConsole()

	switch args[1] {
	case "version":
		versionAction(sApp)
	case "help", "-h", "--help":
		dgHelp()
	case "seed":
		if err := seedAction(args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "seed failed: %v\n", err)
			os.Exit(1)
		}
	case "update":
		if err := dgUpdateAction(args[2:], sApp); err != nil {
			fmt.Fprintf(os.Stderr, "update: %v\n", err)
			os.Exit(1)
		}
	case "rollback":
		if err := dgRollbackAction(args[2:], sApp); err != nil {
			fmt.Fprintf(os.Stderr, "rollback: %v\n", err)
			os.Exit(1)
		}
	case "go":
	default:
		fmt.Fprintln(os.Stderr, "not allow cmd")
		os.Exit(1)
	}
	os.Exit(0)
}
