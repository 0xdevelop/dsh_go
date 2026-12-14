package dg_ability_user

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_user/dg_ability_user_model"
	"github.com/0xdevelop/dsh_go/dg_storage"
	"gorm.io/gorm"
)

// Initialize 在空用户库中创建配置指定的初始账户。
func Initialize(ctx context.Context, cfg *dg_ability_user_model.InitialUser) (bool, error) {
	if cfg == nil {
		return false, errors.New("initial_user configuration is missing")
	}
	db, err := dg_storage.GormDB(ctx)
	if err != nil {
		return false, err
	}
	created := false
	err = db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Unscoped().Model(&dg_ability_user_model.User{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return nil
		}
		userName, err := NormalizeUserName(cfg.UserName)
		if err != nil {
			return errors.New("initial_user.user_name is invalid")
		}
		email := strings.ToLower(strings.TrimSpace(cfg.Email))
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email || len(email) > 320 {
			return errors.New("initial_user.email is invalid")
		}
		if err := ValidatePassword(cfg.Password); err != nil {
			return errors.New("initial_user.password must contain 15 to 128 characters")
		}
		if _, err := Create(tx, userName, email, cfg.Password, time.Now().UTC()); err != nil {
			return err
		}
		created = true
		return nil
	})
	return created && err == nil, err
}
