// Package ability ability/dg_ability.go
package dg_ability

import (
	"context"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_dsh"
	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_task"
	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_user/dg_ability_user_profile"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_auth"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_supported_methods"
)

const MethodTest = "test"

func Test(context.Context, interface{}) (interface{}, error) {
	return "this is test method, request is success", nil
}

func LoadAbilityAPIMethods() {
	dg_api_supported_methods.SupportedMethodsSetup()
	dg_api_supported_methods.AddMethod(
		&dg_api_supported_methods.SupportedMethod{
			Name:        MethodTest,
			Description: "检查统一 API 调用链是否可用",
			Public:      true,
			InputSchema: map[string]interface{}{
				"type":                 "object",
				"additionalProperties": false,
			},
			Execute: Test,
		})
	dg_api_auth.LoadAPIMethods()
	// user_profile 调用父包 ability_user 的数据方法，父包带子包装配会成 import 环
	//（user → profile → user），故作为契约明记的唯一例外由顶层装配。
	dg_ability_user_profile.LoadAPIMethods()
	dg_ability_task.LoadAPIMethods()
	dg_ability_dsh.LoadAPIMethods()
}
