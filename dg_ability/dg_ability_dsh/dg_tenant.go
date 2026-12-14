package dg_ability_dsh

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_dsh/dg_ability_dsh_model"
	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_encryption"
	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_user/dg_ability_user_model"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_error_code"
	"github.com/0xdevelop/dsh_go/dg_storage"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var dgSafeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

func (m *DGManager) dgEnsurePersonalContext(ctx context.Context, user *dg_ability_user_model.User) (*dg_ability_dsh_model.DGTenant, *dg_ability_dsh_model.DGWorkspace, error) {
	if user == nil || user.UserID == "" {
		return nil, nil, dg_api_error_code.ErrPermissionDenied
	}
	db, err := dg_storage.GormDB(ctx)
	if err != nil {
		return nil, nil, err
	}
	tenantID := "personal-" + user.UserID
	tenant := &dg_ability_dsh_model.DGTenant{
		TenantID: tenantID,
		Name:     user.UserName,
		OwnerID:  user.UserID,
		Personal: true,
	}
	member := &dg_ability_dsh_model.DGTenantMember{TenantID: tenantID, UserID: user.UserID, Role: dg_ability_dsh_model.DGRoleOwner}
	workspace := &dg_ability_dsh_model.DGWorkspace{
		WorkspaceID: uuid.NewString(),
		TenantID:    tenantID,
		Name:        "personal",
		RootPath:    filepath.Join(m.workspaceRoot, tenantID, "personal"),
		CreatedBy:   user.UserID,
	}
	encryptedPersonalName, err := dg_ability_encryption.DGQueryValue(workspace.Name)
	if err != nil {
		return nil, nil, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if txErr := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(tenant).Error; txErr != nil {
			return txErr
		}
		if txErr := tx.Where("tenant_id = ?", tenantID).Take(tenant).Error; txErr != nil {
			return txErr
		}
		if txErr := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(member).Error; txErr != nil {
			return txErr
		}
		existing := &dg_ability_dsh_model.DGWorkspace{}
		findErr := tx.Where("tenant_id = ? AND name = ?", tenantID, encryptedPersonalName).Take(existing).Error
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			if txErr := tx.Create(workspace).Error; txErr != nil {
				return txErr
			}
		} else if findErr != nil {
			return findErr
		} else {
			workspace = existing
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if err = os.MkdirAll(workspace.RootPath, 0750); err != nil {
		return nil, nil, err
	}
	if err = dgRequireResolvedPathBelow(m.workspaceRoot, workspace.RootPath); err != nil {
		return nil, nil, err
	}
	return tenant, workspace, nil
}

func (m *DGManager) dgListTenants(ctx context.Context, userID string) ([]dg_ability_dsh_model.DGTenant, error) {
	db, err := dg_storage.GormDB(ctx)
	if err != nil {
		return nil, err
	}
	var tenants []dg_ability_dsh_model.DGTenant
	err = db.Table("dg_tenants").
		Select("dg_tenants.*").
		Joins("JOIN dg_tenant_members ON dg_tenant_members.tenant_id = dg_tenants.tenant_id").
		Where("dg_tenant_members.user_id = ?", userID).
		Scan(&tenants).Error
	if err == nil {
		sort.SliceStable(tenants, func(i, j int) bool {
			if tenants[i].Personal != tenants[j].Personal {
				return tenants[i].Personal
			}
			return tenants[i].Name < tenants[j].Name
		})
	}
	return tenants, err
}

func (m *DGManager) dgListWorkspaces(ctx context.Context, tenantID string, userID string) ([]dg_ability_dsh_model.DGWorkspace, error) {
	if _, err := m.dgRequireRole(ctx, tenantID, userID, dg_ability_dsh_model.DGRoleViewer); err != nil {
		return nil, err
	}
	db, err := dg_storage.GormDB(ctx)
	if err != nil {
		return nil, err
	}
	var workspaces []dg_ability_dsh_model.DGWorkspace
	err = db.Where("tenant_id = ?", tenantID).Find(&workspaces).Error
	if err == nil {
		sort.SliceStable(workspaces, func(i, j int) bool { return workspaces[i].Name < workspaces[j].Name })
	}
	return workspaces, err
}

func (m *DGManager) dgCreateTenant(ctx context.Context, userID string, name string) (*dg_ability_dsh_model.DGTenant, error) {
	name = strings.TrimSpace(name)
	if !dgSafeName.MatchString(name) {
		return nil, dg_api_error_code.ErrInvalidArguments
	}
	tenant := &dg_ability_dsh_model.DGTenant{TenantID: uuid.NewString(), Name: name, OwnerID: userID}
	member := &dg_ability_dsh_model.DGTenantMember{TenantID: tenant.TenantID, UserID: userID, Role: dg_ability_dsh_model.DGRoleOwner}
	db, err := dg_storage.GormDB(ctx)
	if err != nil {
		return nil, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if txErr := tx.Create(tenant).Error; txErr != nil {
			return txErr
		}
		return tx.Create(member).Error
	})
	return tenant, err
}

func (m *DGManager) dgCreateWorkspace(ctx context.Context, tenantID string, userID string, name string, relativePath string) (*dg_ability_dsh_model.DGWorkspace, error) {
	if _, err := m.dgRequireRole(ctx, tenantID, userID, dg_ability_dsh_model.DGRoleAdmin); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	relativePath = filepath.Clean(strings.TrimSpace(relativePath))
	if !dgSafeName.MatchString(name) || relativePath == "." || filepath.IsAbs(relativePath) || relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(filepath.Separator)) {
		return nil, dg_api_error_code.ErrInvalidArguments
	}
	rootPath := filepath.Join(m.workspaceRoot, tenantID, relativePath)
	if err := dgRequirePathBelow(m.workspaceRoot, rootPath); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(rootPath, 0750); err != nil {
		return nil, err
	}
	if err := dgRequireResolvedPathBelow(m.workspaceRoot, rootPath); err != nil {
		return nil, err
	}
	workspace := &dg_ability_dsh_model.DGWorkspace{
		WorkspaceID: uuid.NewString(),
		TenantID:    tenantID,
		Name:        name,
		RootPath:    rootPath,
		CreatedBy:   userID,
	}
	db, err := dg_storage.GormDB(ctx)
	if err != nil {
		return nil, err
	}
	if err = db.Create(workspace).Error; dg_storage.IsDuplicateKeyError(err) {
		return nil, dg_api_error_code.ErrInvalidArguments
	}
	return workspace, err
}

func (m *DGManager) dgAddMember(ctx context.Context, tenantID string, actorUserID string, userID string, role string) error {
	if _, err := m.dgRequireRole(ctx, tenantID, actorUserID, dg_ability_dsh_model.DGRoleAdmin); err != nil {
		return err
	}
	if role != dg_ability_dsh_model.DGRoleAdmin && role != dg_ability_dsh_model.DGRoleMember && role != dg_ability_dsh_model.DGRoleViewer {
		return dg_api_error_code.ErrInvalidArguments
	}
	db, err := dg_storage.GormDB(ctx)
	if err != nil {
		return err
	}
	tenant := &dg_ability_dsh_model.DGTenant{}
	if err = db.Where("tenant_id = ?", tenantID).Take(tenant).Error; err != nil {
		return err
	}
	if tenant.Personal {
		return dg_api_error_code.ErrPermissionDenied
	}
	if tenant.OwnerID == userID {
		return dg_api_error_code.ErrPermissionDenied
	}
	if err = db.Where("user_id = ?", userID).Take(&dg_ability_user_model.User{}).Error; err != nil {
		return dg_api_error_code.ErrInvalidArguments
	}
	member := &dg_ability_dsh_model.DGTenantMember{TenantID: tenantID, UserID: userID, Role: role}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "tenant_id"}, {Name: "user_id"}},
		DoUpdates: clause.Assignments(map[string]interface{}{"role": role}),
	}).Create(member).Error
}

func (m *DGManager) dgUserHasMemberRole(ctx context.Context, userID string) error {
	db, err := dg_storage.GormDB(ctx)
	if err != nil {
		return err
	}
	var members []dg_ability_dsh_model.DGTenantMember
	if err = db.Where("user_id = ?", userID).Find(&members).Error; err != nil {
		return err
	}
	for _, member := range members {
		if dgRoleRank(member.Role) >= dgRoleRank(dg_ability_dsh_model.DGRoleMember) {
			return nil
		}
	}
	return dg_api_error_code.ErrPermissionDenied
}

func (m *DGManager) dgRequireRole(ctx context.Context, tenantID string, userID string, minimum string) (*dg_ability_dsh_model.DGTenantMember, error) {
	db, err := dg_storage.GormDB(ctx)
	if err != nil {
		return nil, err
	}
	member := &dg_ability_dsh_model.DGTenantMember{}
	if err = db.Where("tenant_id = ? AND user_id = ?", tenantID, userID).Take(member).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, dg_api_error_code.ErrPermissionDenied
		}
		return nil, err
	}
	if dgRoleRank(member.Role) < dgRoleRank(minimum) {
		return nil, dg_api_error_code.ErrPermissionDenied
	}
	return member, nil
}

func dgRoleRank(role string) int {
	switch role {
	case dg_ability_dsh_model.DGRoleOwner:
		return 4
	case dg_ability_dsh_model.DGRoleAdmin:
		return 3
	case dg_ability_dsh_model.DGRoleMember:
		return 2
	case dg_ability_dsh_model.DGRoleViewer:
		return 1
	default:
		return 0
	}
}

func dgRequirePathBelow(root string, candidate string) error {
	relative, err := filepath.Rel(root, candidate)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return dg_api_error_code.ErrInvalidArguments
	}
	return nil
}

func dgRequireResolvedPathBelow(root string, candidate string) error {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	resolvedCandidate, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return err
	}
	return dgRequirePathBelow(resolvedRoot, resolvedCandidate)
}
