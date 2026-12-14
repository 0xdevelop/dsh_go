// Package api api/dg_api_services.go
package dg_api

import (
	"github.com/0xdevelop/dsh_go/dg_ability"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_auth/dg_api_auth_bridge"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_auth/dg_api_auth_config"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_auth/dg_api_auth_session"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_config"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_grpc"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_jsonRPC"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_mcp"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_websocket"
	"github.com/george012/gtbox/gtbox_log"
)

func StartAPIServices(apiCfg *dg_api_config.ApiConfig) {
	dg_ability.LoadAbilityAPIMethods()
	dg_api_config.CurrentApiCfg = apiCfg

	// bridge 形态启动期预加载 IdP 公钥（fail-fast）：失败明示告警，
	// 门禁保持 fail-closed 全拒，不静默降级。
	if authType, authTypeErr := dg_api_auth_config.CurrentAuthType(); authTypeErr == nil &&
		authType == dg_api_auth_config.AuthTypeBridge {
		if err := dg_api_auth_session.InitializeBridge(); err != nil {
			gtbox_log.LogErrorf("bridge 初始化失败(auth_cfg.bridge/公钥): %v — 全部受保护方法将被拒绝", err)
		} else if dg_api_auth_config.RevocationEnabled() && !dg_api_auth_bridge.RevocationConfigured() {
			gtbox_log.LogWarnf("bridge 本地吊销未装配(SetupRevocation 未调用): 登出后令牌在过期前仍可用")
		}
	}

	if dg_api_config.CurrentApiCfg.APICfgJsonRPC != nil {
		if dg_api_config.CurrentApiCfg.APICfgJsonRPC.Enabled == true {
			dg_api_jsonRPC.StartAPIServiceWithJsonRPC(apiCfg.APICfgJsonRPC)
		}

	} else {
		gtbox_log.LogErrorf("StartAPIServices API not setup")
	}

	if dg_api_config.CurrentApiCfg.APICfgMCP != nil {
		if dg_api_config.CurrentApiCfg.APICfgMCP.Enabled == true {
			dg_api_mcp.StartAPIServiceWithMCP(apiCfg.APICfgMCP)
		}

	} else {
		gtbox_log.LogErrorf("StartAPIServices API not setup")
	}

	if dg_api_config.CurrentApiCfg.APICfgWebSocket != nil &&
		dg_api_config.CurrentApiCfg.APICfgWebSocket.Enabled {
		dg_api_websocket.StartAPIServiceWithWebSocket(
			apiCfg.APICfgWebSocket,
		)
	}

	if dg_api_config.CurrentApiCfg.APICfgGRPC != nil &&
		dg_api_config.CurrentApiCfg.APICfgGRPC.Enabled {
		dg_api_grpc.StartAPIServiceWithGRPC(apiCfg.APICfgGRPC)
	}
}

func StopApiServices() {
	dg_api_grpc.StopApiServiceWithGRPC()
	dg_api_websocket.StopApiServiceWithWebSocket()
	dg_api_mcp.StopApiServiceWithMCP()
	dg_api_jsonRPC.StopApiServiceWithJsonRPC()
}
