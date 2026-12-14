package dg_custom_cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_user"
	"github.com/0xdevelop/dsh_go/dg_config"
	"github.com/0xdevelop/dsh_go/dg_storage"
)

func seedAction(args []string) (err error) {
	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	configPath := flags.String("config", "", "账户初始化配置文件路径")
	if err = flags.Parse(args); err != nil {
		return err
	}
	if *configPath == "" || flags.NArg() != 0 {
		return errors.New("usage: dsh_go seed --config <path>")
	}
	if err = dg_config.LoadConfig(*configPath); err != nil {
		return err
	}
	cfg := dg_config.GlobalConfig
	if cfg.StorageCfg == nil || cfg.InitialUser == nil {
		return errors.New("storage_cfg and initial_user are required")
	}
	if err = dg_storage.OpenStorage(); err != nil {
		return err
	}
	defer func() {
		if closeErr := dg_storage.CloseStorage(); err == nil {
			err = closeErr
		}
	}()
	if err = dg_storage.GormAutoMigrate(); err != nil {
		return err
	}
	created, err := dg_ability_user.Initialize(context.Background(), cfg.InitialUser)
	if err != nil {
		return err
	}
	if created {
		fmt.Println("seed: initial user created")
	} else {
		fmt.Println("seed: users already exist; skipped without changing credentials")
	}
	return nil
}
