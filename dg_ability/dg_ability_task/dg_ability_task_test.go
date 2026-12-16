package dg_ability_task

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_task/dg_ability_task_model"
	"github.com/0xdevelop/dsh_go/dg_config"
	"github.com/0xdevelop/dsh_go/dg_storage"
	"github.com/0xdevelop/dsh_go/dg_storage/dg_storage_config"
	"github.com/george012/gtbox/gtbox_orm/gtbox_orm_sqlite"
)

func TestTaskAcceptsOnSqlitePrimary(t *testing.T) {
	dir := t.TempDir()
	previous := dg_config.GlobalConfig
	t.Cleanup(func() {
		if err := dg_storage.CloseStorage(); err != nil {
			t.Error(err)
		}
		dg_config.GlobalConfig = previous
	})
	dg_config.GlobalConfig = &dg_config.FileConfig{StorageCfg: &dg_storage_config.StorageConfig{
		Primary: "sqlite",
		Sqlite: &dg_storage_config.StorageSqliteConfig{
			Enabled:           true,
			GTORMSqliteConfig: gtbox_orm_sqlite.GTORMSqliteConfig{DBFilePath: filepath.Join(dir, "app.db")},
		},
	}}
	if err := dg_storage.OpenStorage(); err != nil {
		t.Fatal(err)
	}
	if err := dg_storage.GormAutoMigrate(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := AcceptAsyncTask(ctx, "unregistered", map[string]interface{}{}); err != nil {
		t.Fatalf("sqlite primary must accept a task: %v", err)
	}
	ran, err := ExecuteNextQueuedTask(ctx)
	if err != nil || !ran {
		t.Fatalf("sqlite primary must run the queued task: ran=%v err=%v", ran, err)
	}
	db, err := dg_storage.GormDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&dg_ability_task_model.AsyncTask{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("sqlite task record: count=%d err=%v", count, err)
	}
}
