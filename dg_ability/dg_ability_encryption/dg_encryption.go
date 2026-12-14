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
	"github.com/george012/gtbox/gtbox_encryption"
	"gorm.io/gorm/schema"
)

const dgCipherPrefix = "dgenc:v1:"

var dgRegisterSerializerOnce sync.Once

// DGEnc 使用项目密钥加密 SQLite 字段值。
func DGEnc(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if strings.TrimSpace(dg_config.ProjectEncKey) == "" {
		return "", errors.New("dg_config.ProjectEncKey is empty")
	}
	encrypted := gtbox_encryption.GTEnc(value, dg_config.ProjectEncKey)
	if encrypted == "" {
		return "", errors.New("gtbox encryption failed")
	}
	return dgCipherPrefix + encrypted, nil
}

// DGDec 使用项目密钥解密 SQLite 字段值。
func DGDec(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if !strings.HasPrefix(value, dgCipherPrefix) {
		return "", errors.New("encrypted SQLite field has an invalid prefix")
	}
	if strings.TrimSpace(dg_config.ProjectEncKey) == "" {
		return "", errors.New("dg_config.ProjectEncKey is empty")
	}
	decrypted := gtbox_encryption.GTDec(strings.TrimPrefix(value, dgCipherPrefix), dg_config.ProjectEncKey)
	if decrypted == "" {
		return "", errors.New("gtbox decryption failed")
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
