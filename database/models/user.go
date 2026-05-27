package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// User 管理员用户模型
type User struct {
	UserID       string         `gorm:"primaryKey;type:varchar(36);column:user_id" json:"id"`
	Username     string         `gorm:"uniqueIndex;size:50;not null;column:username" json:"username"`
	Email        string         `gorm:"size:100;column:email" json:"email"`
	PasswordHash string         `gorm:"not null;size:255;column:password_hash" json:"-"`
	Role         string         `gorm:"size:20;default:'admin';column:role" json:"role"`
	LastLoginAt  *time.Time     `gorm:"column:last_login_at" json:"last_login_at"`
	CreatedAt    time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`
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
	return
}

// UserRole 用户角色枚举
const (
	UserRoleAdmin = "admin" // 管理员
	UserRoleAgent = "agent" // 代理商
)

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

// HasPermission 检查角色是否有指定权限
func HasPermission(role, permission string) bool {
	permissions, exists := RolePermissions[role]
	if !exists {
		return false
	}

	for _, p := range permissions {
		if p == permission {
			return true
		}
	}
	return false
}

// HasAnyPermission 检查角色是否有任意一个指定权限
func HasAnyPermission(role string, permissions []string) bool {
	for _, permission := range permissions {
		if HasPermission(role, permission) {
			return true
		}
	}
	return false
}

// HasAllPermissions 检查角色是否有所有指定权限
func HasAllPermissions(role string, permissions []string) bool {
	for _, permission := range permissions {
		if !HasPermission(role, permission) {
			return false
		}
	}
	return true
}
