package dg_ability_encryption

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/0xdevelop/dsh_go/dg_config"
	"gorm.io/gorm/schema"
)

// DGCipherPrefix 是落库密文的固定前缀。旧数据和新数据都带它，重写时用它把密文和明文分开。
const DGCipherPrefix = "dgenc:v1:"

var dgRegisterSerializerOnce sync.Once

// DGEnc 使用项目密钥加密 SQLite 字段值。
func DGEnc(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if strings.TrimSpace(dg_config.ProjectEncKey) == "" {
		return "", errors.New("dg_config.ProjectEncKey is empty")
	}
	encrypted, err := dgFatalEnc(value, dg_config.ProjectEncKey)
	if err != nil || encrypted == "" {
		return "", errors.New("field encryption failed")
	}
	return DGCipherPrefix + encrypted, nil
}

// DGCanonicalCiphertext 把已经落库的密文收成确定性密文。
// libgtgo 在明文长度模 8 不是 0 或 7 时会把堆上的字节编进末组，同一明文的等值查询会漏。
// 解密仍停在第一个 0 上，所以旧密文能读出原文，再按 0 填充写回。已经是确定性密文时 changed 为 false。
func DGCanonicalCiphertext(stored string) (string, bool, error) {
	if stored == "" || !strings.HasPrefix(stored, DGCipherPrefix) {
		return stored, false, nil
	}
	plain, err := DGDec(stored)
	if err != nil {
		return "", false, err
	}
	next, err := DGEnc(plain)
	if err != nil {
		return "", false, err
	}
	return next, next != stored, nil
}

// DGDec 使用项目密钥解密 SQLite 字段值。
func DGDec(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if !strings.HasPrefix(value, DGCipherPrefix) {
		return "", errors.New("encrypted SQLite field has an invalid prefix")
	}
	if strings.TrimSpace(dg_config.ProjectEncKey) == "" {
		return "", errors.New("dg_config.ProjectEncKey is empty")
	}
	decrypted, err := dgFatalDec(strings.TrimPrefix(value, DGCipherPrefix), dg_config.ProjectEncKey)
	if err != nil || decrypted == "" {
		return "", errors.New("field decryption failed")
	}
	return decrypted, nil
}

// DGRegisterSQLiteSerializer 注册 GORM 字段加解密壳。
func DGRegisterSQLiteSerializer() {
	dgRegisterSerializerOnce.Do(func() {
		schema.RegisterSerializer("dg_encryption", dgSQLiteSerializer{})
	})
}

// DGQueryValue 生成与 serializer:dg_encryption 一致的精确查询值。
func DGQueryValue(value interface{}) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return DGEnc(string(encoded))
}

type dgSQLiteSerializer struct{}

func (dgSQLiteSerializer) Value(_ context.Context, _ *schema.Field, _ reflect.Value, fieldValue interface{}) (interface{}, error) {
	if fieldValue == nil {
		return nil, nil
	}
	value := reflect.ValueOf(fieldValue)
	if (value.Kind() == reflect.Ptr || value.Kind() == reflect.Interface) && value.IsNil() {
		return nil, nil
	}
	encoded, err := json.Marshal(fieldValue)
	if err != nil {
		return nil, err
	}
	return DGEnc(string(encoded))
}

func (dgSQLiteSerializer) Scan(ctx context.Context, field *schema.Field, dst reflect.Value, dbValue interface{}) error {
	if dbValue == nil {
		field.ReflectValueOf(ctx, dst).Set(reflect.Zero(field.FieldType))
		return nil
	}
	var encrypted string
	switch value := dbValue.(type) {
	case string:
		encrypted = value
	case []byte:
		encrypted = string(value)
	default:
		return fmt.Errorf("unsupported encrypted SQLite value type %T", dbValue)
	}
	decrypted, err := DGDec(encrypted)
	if err != nil {
		return err
	}
	fieldValue := reflect.New(field.FieldType)
	if err = json.Unmarshal([]byte(decrypted), fieldValue.Interface()); err != nil {
		return err
	}
	field.ReflectValueOf(ctx, dst).Set(fieldValue.Elem())
	return nil
}
