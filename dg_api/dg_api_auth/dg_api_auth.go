// Package api_auth implements protocol-neutral Auth abilities.
package dg_api_auth

import (
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_auth/dg_api_auth_register"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_auth/dg_api_auth_session"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_auth/dg_api_auth_verify_code"
)

func LoadAPIMethods() {
	dg_api_auth_verify_code.LoadAPIMethods()
	dg_api_auth_register.LoadAPIMethods()
	dg_api_auth_session.LoadAPIMethods()
}
