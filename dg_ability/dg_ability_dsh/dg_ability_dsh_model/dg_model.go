package dg_ability_dsh_model

import "gorm.io/gorm"

const (
	DGRoleOwner  = "owner"
	DGRoleAdmin  = "admin"
	DGRoleMember = "member"
	DGRoleViewer = "viewer"
)

type DGTenant struct {
	gorm.Model `json:"-"`
	TenantID   string `gorm:"size:64;not null;uniqueIndex:uk_dg_tenants_tenant_id" json:"tenant_id"`
	Name       string `gorm:"size:512;not null;serializer:dg_encryption" json:"name"`
	OwnerID    string `gorm:"type:char(36);not null;index" json:"owner_user_id"`
	Personal   bool   `gorm:"not null;default:false" json:"personal"`
}

type DGTenantMember struct {
	gorm.Model `json:"-"`
	TenantID   string `gorm:"size:64;not null;uniqueIndex:uk_dg_tenant_members,priority:1" json:"tenant_id"`
	UserID     string `gorm:"type:char(36);not null;uniqueIndex:uk_dg_tenant_members,priority:2;index" json:"user_id"`
	Role       string `gorm:"size:16;not null" json:"role"`
}

type DGWorkspace struct {
	gorm.Model  `json:"-"`
	WorkspaceID string `gorm:"type:char(36);not null;uniqueIndex:uk_dg_workspaces_workspace_id" json:"workspace_id"`
	TenantID    string `gorm:"size:64;not null;index;uniqueIndex:uk_dg_workspaces_tenant_name,priority:1" json:"tenant_id"`
	Name        string `gorm:"size:512;not null;uniqueIndex:uk_dg_workspaces_tenant_name,priority:2;serializer:dg_encryption" json:"name"`
	RootPath    string `gorm:"type:text;not null;serializer:dg_encryption" json:"root_path"`
	CreatedBy   string `gorm:"type:char(36);not null" json:"created_by"`
}
