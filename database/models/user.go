/******************************************************************************
 *  File: database/models/user.go
 *  Description: Data models for user, providing User
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import (
	"hash/fnv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// User 管理员用户模型
type User struct {
	UserID              string     `gorm:"primaryKey;type:varchar(36);column:user_id" json:"id"`
	Username            string     `gorm:"uniqueIndex;size:50;not null;column:username" json:"username"`
	Email               string     `gorm:"size:100;column:email" json:"email"`
	PasswordHash        string     `gorm:"not null;size:255;column:password_hash" json:"-"`
	Role                string     `gorm:"size:20;default:'admin';column:role" json:"role"`
	DisplayName         string     `gorm:"size:80;column:display_name" json:"display_name"`
	Status              string     `gorm:"size:20;default:'enabled';column:status" json:"status"`
	EmailState          string     `gorm:"size:20;default:'missing';column:email_state" json:"email_state"`
	Note                string     `gorm:"size:500;column:note" json:"note"`
	AvatarSeed          string     `gorm:"size:80;column:avatar_seed" json:"avatar_seed"`
	AvatarColor         string     `gorm:"size:20;column:avatar_color" json:"avatar_color"`
	AvatarInitials      string     `gorm:"size:8;column:avatar_initials" json:"avatar_initials"`
	LastLoginAt         *time.Time `gorm:"column:last_login_at" json:"last_login_at"`
	LastLoginIP         string     `gorm:"size:45;column:last_login_ip" json:"last_login_ip"`
	LastFailedLoginAt   *time.Time `gorm:"column:last_failed_login_at" json:"last_failed_login_at"`
	LastFailedLoginIP   string     `gorm:"size:45;column:last_failed_login_ip" json:"last_failed_login_ip"`
	PasswordChangedAt   *time.Time `gorm:"column:password_changed_at" json:"password_changed_at"`
	ForcePasswordChange bool       `gorm:"column:force_password_change" json:"force_password_change"`
	FailedLoginCount    int        `gorm:"column:failed_login_count" json:"failed_login_count"`
	LockedAt            *time.Time `gorm:"column:locked_at" json:"locked_at"`
	LockedReason        string     `gorm:"size:255;column:locked_reason" json:"locked_reason"`
	// OrganizationID is set only on enterprise admin accounts: the one organization they manage.
	OrganizationID *string        `gorm:"size:36;index:idx_users_organization;column:organization_id" json:"organization_id,omitempty"`
	CreatedAt      time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`
}

// TableName 指定表名
func (User) TableName() string {
	return "users"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (u *User) BeforeCreate(tx *gorm.DB) (err error) {
	if u.UserID == "" {
		u.UserID = uuid.New().String()
	}
	u.EnsureAccountManagementMetadata()
	u.EnsureAvatarMetadata()
	return
}

// EnsureAccountManagementMetadata fills missing account management metadata.
func (u *User) EnsureAccountManagementMetadata() {
	if strings.TrimSpace(u.DisplayName) == "" {
		u.DisplayName = GenerateAdminAccountDisplayName(u.Username, u.Role)
	}
	if strings.TrimSpace(u.Status) == "" {
		u.Status = AdminAccountStatusEnabled
	}
	if strings.TrimSpace(u.EmailState) == "" {
		u.EmailState = GenerateAdminAccountEmailState(u.Email)
	}
	if strings.TrimSpace(u.LockedReason) == "" {
		u.LockedReason = "无"
	}
}

// GenerateAdminAccountDisplayName returns the default display name for an admin account.
func GenerateAdminAccountDisplayName(username, role string) string {
	trimmed := strings.TrimSpace(username)
	if trimmed == "admin" && (role == "" || role == UserRoleAdmin || role == UserRoleSuperAdmin) {
		return "系统管理员"
	}
	if trimmed == "" {
		return "未命名账户"
	}
	return trimmed
}

// GenerateAdminAccountEmailState returns the default email state for an admin account.
func GenerateAdminAccountEmailState(email string) string {
	if strings.TrimSpace(email) == "" {
		return AdminAccountEmailStateMissing
	}
	return AdminAccountEmailStateVerified
}

// EmailStateAfterEmailChange returns the state allowed for an address that has
// not completed a verification challenge. Existing verified state must not be
// inferred from the address value alone.
func EmailStateAfterEmailChange(email string) string {
	if strings.TrimSpace(email) == "" {
		return AdminAccountEmailStateMissing
	}
	return AdminAccountEmailStatePending
}

// EnsureAvatarMetadata fills missing stable avatar metadata without overwriting existing values.
func (u *User) EnsureAvatarMetadata() {
	seed := strings.TrimSpace(u.AvatarSeed)
	if seed == "" {
		seed = strings.TrimSpace(u.UserID)
	}
	if seed == "" {
		seed = strings.TrimSpace(u.Username)
	}
	if seed == "" {
		seed = "admin-account"
	}

	if strings.TrimSpace(u.AvatarSeed) == "" {
		u.AvatarSeed = seed
	}
	if strings.TrimSpace(u.AvatarColor) == "" {
		u.AvatarColor = GenerateUserAvatarColor(seed)
	}
	if strings.TrimSpace(u.AvatarInitials) == "" {
		u.AvatarInitials = GenerateUserAvatarInitials(u.Username)
	}
}

// GenerateUserAvatarColor maps a stable seed to a curated multi-hue palette.
func GenerateUserAvatarColor(seed string) string {
	palette := []string{
		"#2563eb",
		"#059669",
		"#dc2626",
		"#7c3aed",
		"#0891b2",
		"#ca8a04",
		"#db2777",
		"#4f46e5",
	}
	normalized := strings.TrimSpace(seed)
	if normalized == "" {
		normalized = "admin-account"
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(normalized))
	return palette[int(hash.Sum32())%len(palette)]
}

// GenerateUserAvatarInitials returns the first visible username rune in uppercase.
func GenerateUserAvatarInitials(username string) string {
	trimmed := strings.TrimSpace(username)
	if trimmed == "" {
		return "?"
	}
	r, _ := utf8.DecodeRuneInString(trimmed)
	if r == utf8.RuneError {
		return "?"
	}
	return string(unicode.ToUpper(r))
}

// UserRole 用户角色枚举
const (
	UserRoleSuperAdmin  = "super_admin"  // 超级管理员
	UserRoleAdmin       = "admin"        // 管理员
	UserRoleAuditor     = "auditor"      // 审计员（账户管理元数据，暂不开放后台登录）
	UserRoleReadonlyOps = "readonly_ops" // 只读运维（账户管理元数据，暂不开放后台登录）
	UserRoleAgent       = "agent"        // 代理商
	// UserRoleOrgAdmin manages one organization's seats for the owner; OrganizationID names it.
	UserRoleOrgAdmin = "org_admin"
)

// Admin account status and email state values used by system account management.
const (
	AdminAccountStatusEnabled  = "enabled"
	AdminAccountStatusDisabled = "disabled"
	AdminAccountStatusLocked   = "locked"
	AdminAccountStatusPending  = "pending"

	AdminAccountEmailStateVerified = "verified"
	AdminAccountEmailStatePending  = "pending"
	AdminAccountEmailStateMissing  = "missing"
)

// IsValidAdminAccountRole reports whether role can be stored on an admin account.
func IsValidAdminAccountRole(role string) bool {
	switch role {
	case UserRoleSuperAdmin, UserRoleAdmin, UserRoleAuditor, UserRoleReadonlyOps:
		return true
	default:
		return false
	}
}

// IsLoginCapableAdminRole reports whether role is currently allowed through AdminAuthMiddleware.
func IsLoginCapableAdminRole(role string) bool {
	return role == UserRoleAdmin || role == UserRoleSuperAdmin
}

// Permission 权限枚举
const (
	// 应用管理
	PermissionAppView   = "app:view"
	PermissionAppCreate = "app:create"
	PermissionAppUpdate = "app:update"
	PermissionAppDelete = "app:delete"

	// 代理商管理
	PermissionAgentView   = "agent:view"
	PermissionAgentCreate = "agent:create"
	PermissionAgentUpdate = "agent:update"
	PermissionAgentDelete = "agent:delete"
	PermissionAgentLogin  = "agent:login"

	// 卡密管理
	PermissionCardView   = "card:view"
	PermissionCardCreate = "card:create"
	PermissionCardUpdate = "card:update"
	PermissionCardDelete = "card:delete"

	// 用户管理
	PermissionUserView   = "user:view"
	PermissionUserCreate = "user:create"
	PermissionUserUpdate = "user:update"
	PermissionUserDelete = "user:delete"

	// Enterprise authorization
	PermissionEnterpriseView   = "enterprise:view"
	PermissionEnterpriseUpdate = "enterprise:update"

	// 订单管理
	PermissionOrderView   = "order:view"
	PermissionOrderUpdate = "order:update"

	// 产品管理
	PermissionProductView   = "product:view"
	PermissionProductCreate = "product:create"
	PermissionProductUpdate = "product:update"
	PermissionProductDelete = "product:delete"

	// 促销管理
	PermissionPromotionView   = "promotion:view"
	PermissionPromotionCreate = "promotion:create"
	PermissionPromotionUpdate = "promotion:update"
	PermissionPromotionDelete = "promotion:delete"

	// 审计日志
	PermissionAuditView = "audit:view"

	// 系统配置
	PermissionSystemView   = "system:view"
	PermissionSystemUpdate = "system:update"
)

// RolePermissions 角色权限映射
var RolePermissions = map[string][]string{
	UserRoleAdmin: {
		// 管理员拥有所有权限
		PermissionAppView, PermissionAppCreate, PermissionAppUpdate, PermissionAppDelete,
		PermissionAgentView, PermissionAgentCreate, PermissionAgentUpdate, PermissionAgentDelete, PermissionAgentLogin,
		PermissionCardView, PermissionCardCreate, PermissionCardUpdate, PermissionCardDelete,
		PermissionUserView, PermissionUserCreate, PermissionUserUpdate, PermissionUserDelete,
		PermissionEnterpriseView, PermissionEnterpriseUpdate,
		PermissionOrderView, PermissionOrderUpdate,
		PermissionProductView, PermissionProductCreate, PermissionProductUpdate, PermissionProductDelete,
		PermissionPromotionView, PermissionPromotionCreate, PermissionPromotionUpdate, PermissionPromotionDelete,
		PermissionAuditView,
		PermissionSystemView, PermissionSystemUpdate,
	},
	UserRoleAgent: {
		// 代理商只能查看和管理自己相关的数据
		PermissionAppView,
		PermissionAgentView, PermissionAgentLogin,
		PermissionCardView, PermissionCardCreate,
		PermissionUserView, PermissionUserCreate, PermissionUserUpdate,
		PermissionOrderView,
		PermissionProductView,
		PermissionPromotionView,
	},
}
