package dg_ability_dsh

import (
	"context"
	"errors"
	"strings"

	"github.com/0xdevelop/dsh_go/dg_api/dg_api_auth/dg_api_auth_session"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_error_code"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_supported_methods"
)

func LoadAPIMethods() {
	for _, method := range []struct {
		name, description string
		keys              []string
		execute           func(context.Context, interface{}) (interface{}, error)
	}{
		{"dsh.context.get", "获取当前用户的租户、个人工作区与管理服务状态", nil, DGContextGet},
		{"dsh.tenant.create", "创建租户并将当前用户设为所有者", []string{"name"}, DGTenantCreate},
		{"dsh.member.set", "设置租户成员及角色", []string{"tenant_id", "user_id", "role"}, DGMemberSet},
		{"dsh.workspace.list", "列出当前用户可访问的租户工作区", []string{"tenant_id"}, DGWorkspaceList},
		{"dsh.workspace.create", "在租户目录内创建工作区", []string{"tenant_id", "name", "relative_path"}, DGWorkspaceCreate},
		{"dsh.runtime.start", "为当前用户启动或复用工作区的 DSH 运行时", []string{"tenant_id", "workspace_id"}, DGRuntimeStart},
		{"dsh.runtime.get", "获取当前用户有权访问的运行时", []string{"runtime_id"}, DGRuntimeGet},
		{"dsh.runtime.stop", "停止当前用户的运行时并等待退出", []string{"runtime_id"}, DGRuntimeStop},
	} {
		properties := map[string]interface{}{}
		for _, key := range method.keys {
			properties[key] = map[string]interface{}{"type": "string", "minLength": 1}
		}
		schema := map[string]interface{}{"type": "object", "properties": properties, "additionalProperties": false}
		if len(method.keys) > 0 {
			schema["required"] = method.keys
		}
		dg_api_supported_methods.AddMethod(&dg_api_supported_methods.SupportedMethod{
			Name: method.name, Description: method.description, InputSchema: schema, Execute: method.execute,
		})
	}
}

func dgArguments(input interface{}, keys ...string) (map[string]interface{}, error) {
	params, ok := input.(map[string]interface{})
	if !ok || len(params) != len(keys) {
		return nil, dg_api_error_code.ErrInvalidArguments
	}
	for _, key := range keys {
		value, ok := params[key].(string)
		if !ok || strings.TrimSpace(value) == "" {
			return nil, dg_api_error_code.ErrInvalidArguments
		}
	}
	return params, nil
}

func dgManager() (*DGManager, error) {
	dgGlobalMu.RLock()
	defer dgGlobalMu.RUnlock()
	if dgGlobalManager == nil {
		return nil, dg_api_error_code.ErrMethodNotSupported
	}
	return dgGlobalManager, nil
}

func DGContextGet(ctx context.Context, input interface{}) (interface{}, error) {
	if _, err := dgArguments(input); err != nil {
		return nil, err
	}
	user, _, err := dg_api_auth_session.AuthenticatedUser(ctx)
	if err != nil {
		return nil, err
	}
	m, err := dgManager()
	if err != nil {
		return nil, err
	}
	tenant, workspace, err := m.dgEnsurePersonalContext(ctx, user)
	if err != nil {
		return nil, err
	}
	tenants, err := m.dgListTenants(ctx, user.UserID)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"user": user, "tenants": tenants, "personal_tenant": tenant, "personal_workspace": workspace, "manager": DGCurrentStatus()}, nil
}

func DGTenantCreate(ctx context.Context, input interface{}) (interface{}, error) {
	p, err := dgArguments(input, "name")
	if err != nil {
		return nil, err
	}
	user, _, err := dg_api_auth_session.AuthenticatedUser(ctx)
	if err != nil {
		return nil, err
	}
	m, err := dgManager()
	if err != nil {
		return nil, err
	}
	return m.dgCreateTenant(ctx, user.UserID, p["name"].(string))
}

func DGMemberSet(ctx context.Context, input interface{}) (interface{}, error) {
	p, err := dgArguments(input, "tenant_id", "user_id", "role")
	if err != nil {
		return nil, err
	}
	user, _, err := dg_api_auth_session.AuthenticatedUser(ctx)
	if err != nil {
		return nil, err
	}
	m, err := dgManager()
	if err != nil {
		return nil, err
	}
	if err = m.dgAddMember(ctx, p["tenant_id"].(string), user.UserID, p["user_id"].(string), p["role"].(string)); err != nil {
		return nil, err
	}
	return map[string]interface{}{"updated": true}, nil
}

func DGWorkspaceList(ctx context.Context, input interface{}) (interface{}, error) {
	p, err := dgArguments(input, "tenant_id")
	if err != nil {
		return nil, err
	}
	user, _, err := dg_api_auth_session.AuthenticatedUser(ctx)
	if err != nil {
		return nil, err
	}
	m, err := dgManager()
	if err != nil {
		return nil, err
	}
	return m.dgListWorkspaces(ctx, p["tenant_id"].(string), user.UserID)
}

func DGWorkspaceCreate(ctx context.Context, input interface{}) (interface{}, error) {
	p, err := dgArguments(input, "tenant_id", "name", "relative_path")
	if err != nil {
		return nil, err
	}
	user, _, err := dg_api_auth_session.AuthenticatedUser(ctx)
	if err != nil {
		return nil, err
	}
	m, err := dgManager()
	if err != nil {
		return nil, err
	}
	return m.dgCreateWorkspace(ctx, p["tenant_id"].(string), user.UserID, p["name"].(string), p["relative_path"].(string))
}

func DGRuntimeStart(ctx context.Context, input interface{}) (interface{}, error) {
	p, err := dgArguments(input, "tenant_id", "workspace_id")
	if err != nil {
		return nil, err
	}
	user, _, err := dg_api_auth_session.AuthenticatedUser(ctx)
	if err != nil {
		return nil, err
	}
	m, err := dgManager()
	if err != nil {
		return nil, err
	}
	run, err := m.dgStartRuntime(ctx, p["tenant_id"].(string), user.UserID, p["workspace_id"].(string))
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"runtime": run, "open_url": run.TargetURL}, nil
}

func DGRuntimeGet(ctx context.Context, input interface{}) (interface{}, error) {
	p, err := dgArguments(input, "runtime_id")
	if err != nil {
		return nil, err
	}
	user, _, err := dg_api_auth_session.AuthenticatedUser(ctx)
	if err != nil {
		return nil, err
	}
	m, err := dgManager()
	if err != nil {
		return nil, err
	}
	run, err := m.dgRuntimeForUser(ctx, p["runtime_id"].(string), user.UserID)
	if err != nil {
		return nil, err
	}
	if run.TenantID != "" {
		if _, err = m.dgRequireRole(ctx, run.TenantID, user.UserID, "member"); err != nil {
			return nil, err
		}
	}
	return map[string]interface{}{"runtime": run, "target_url": run.TargetURL}, nil
}

func DGRuntimeStop(ctx context.Context, input interface{}) (interface{}, error) {
	p, err := dgArguments(input, "runtime_id")
	if err != nil {
		return nil, err
	}
	user, _, err := dg_api_auth_session.AuthenticatedUser(ctx)
	if err != nil {
		return nil, err
	}
	m, err := dgManager()
	if err != nil {
		return nil, err
	}
	run, err := m.dgRuntimeForUser(ctx, p["runtime_id"].(string), user.UserID)
	if err != nil {
		return nil, err
	}
	m.dgStopRuntime(run)
	if dgRuntimeProcessAlive(run) {
		return nil, errors.New("原版 DSH 没有停下来")
	}
	return map[string]interface{}{"stopped": true}, nil
}
