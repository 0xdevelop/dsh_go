// Package ability_user_model ability/dg_ability_user/dg_ability_user_model/dg_ability_user_model.go
package dg_ability_user_model

import (
	"time"

	"gorm.io/gorm"
)

type InitialUser struct {
	UserName string `yaml:"user_name" json:"user_name" toml:"user_name"`
	Email    string `yaml:"email" json:"email" toml:"email"`
	Password string `yaml:"password" json:"password" toml:"password"`
}

type User struct {
	gorm.Model      `json:"-"`
	UserID          string     `gorm:"type:char(36);not null;uniqueIndex:uk_users_user_id" json:"user_id"`
	UserName        string     `gorm:"size:255;not null;uniqueIndex:uk_users_user_name;serializer:dg_encryption" json:"user_name"`
	NickName        string     `gorm:"size:255;not null;serializer:dg_encryption" json:"nick_name"`
	BindEmail       *string    `gorm:"size:1024;uniqueIndex:uk_users_bind_email;serializer:dg_encryption" json:"bind_email"`
	BindPhone       *string    `gorm:"size:255;uniqueIndex:uk_users_bind_phone;serializer:dg_encryption" json:"bind_phone"`
	PasswordHash    string     `gorm:"size:255;not null" json:"-"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	PhoneVerifiedAt *time.Time `json:"phone_verified_at"`
}
