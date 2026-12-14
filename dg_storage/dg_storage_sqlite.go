package dg_storage

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_encryption"
	"github.com/0xdevelop/dsh_go/dg_storage/dg_storage_config"
	"github.com/george012/gtbox/gtbox_orm/gtbox_orm_sqlite"
)

func openSqlite(cfg *dg_storage_config.StorageSqliteConfig) error {
	if cfg == nil {
		return errors.New("storage_sqlite is not configured")
	}
	if err := os.MkdirAll(filepath.Dir(cfg.DBFilePath), 0755); err != nil {
		return err
	}
	opened, err := gtbox_orm_sqlite.New(cfg.GTORMSqliteConfig)
	if err != nil {
		return err
	}
	opened.SqliteDB.Config.NowFunc = func() time.Time { return time.Now().UTC() }
	dg_ability_encryption.DGRegisterSQLiteSerializer()
	sqlDB, err := opened.SqliteDB.DB()
	if err != nil {
		_ = opened.Close()
		return err
	}
	sqlDB.SetMaxOpenConns(1)
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
	} {
		if err = opened.SqliteDB.Exec(pragma).Error; err != nil {
			_ = opened.Close()
			return err
		}
	}
	if err = os.Chmod(cfg.DBFilePath, 0600); err != nil {
		_ = opened.Close()
		return err
	}
	globalSqlite = opened
	return nil
}
