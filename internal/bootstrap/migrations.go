/******************************************************************************
 *  File: internal/bootstrap/migrations.go
 *  Description: Startup bootstrap for migrations, exposing RunStartupMigrations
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

// Package bootstrap 提供启动期一次性数据迁移
//
// 这些函数在数据库初始化完成后、HTTP 服务启动前执行。
//
// 设计原则：函数应当幂等且零数据时尽快返回，避免在每次启动时引入显著开销。
package bootstrap

import (
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
)

// RunStartupMigrations 顺序执行所有启动期迁移
//
// 调用前提：数据库运行时已初始化。
func RunStartupMigrations() error {
	ensureBootstrapSuperAdmin()
	backfillAdminAccountAvatars()
	backfillAdminAccountMetadata()
	backfillOwnerStoreLinks()
	if err := migrateSensitiveCredentialStorage(time.Now()); err != nil {
		return err
	}
	return nil
}

// ensureBootstrapSuperAdmin promotes the initial legacy admin account to super_admin when a
// deployment upgrades with no super_admin row yet, preventing lockouts after fine-grained RBAC.
func ensureBootstrapSuperAdmin() {
	db := core.ActiveDB()
	if db == nil {
		return
	}
	var superCount int64
	if err := db.Model(&models.User{}).Where("role = ?", models.UserRoleSuperAdmin).Count(&superCount).Error; err != nil {
		kit.SugaredLogger.Warnf("[迁移] 检查超级管理员账号失败: %v", err)
		return
	}
	if superCount > 0 {
		return
	}
	var candidate models.User
	err := db.Where("username = ? AND role = ?", "admin", models.UserRoleAdmin).First(&candidate).Error
	if err != nil {
		err = db.Where("role = ? AND (status = '' OR status = ?)", models.UserRoleAdmin, models.AdminAccountStatusEnabled).
			Order("created_at ASC, user_id ASC").
			First(&candidate).Error
	}
	if err != nil {
		return
	}
	if err := db.Model(&models.User{}).Where("user_id = ?", candidate.UserID).Update("role", models.UserRoleSuperAdmin).Error; err != nil {
		kit.SugaredLogger.Warnf("[迁移] 升级初始管理员 %s 为超级管理员失败: %v", candidate.Username, err)
		return
	}
	kit.SugaredLogger.Infof("[迁移] 已将存量初始管理员 %s 升级为 super_admin", candidate.Username)
}

// backfillOwnerStoreLinks gives every line made before store links existed its owner link, so an
// agent's retired link always has the owner's to move to.
func backfillOwnerStoreLinks() {
	opened, err := services.NewStoreLinkService(core.ActiveDB()).EnsureOwnerLinks(time.Now())
	if err != nil {
		kit.SugaredLogger.Warnf("[迁移] 补开会长的专属链接失败: %v", err)
		return
	}
	if opened > 0 {
		kit.SugaredLogger.Infof("[迁移] 已给 %d 条软件线补开会长的专属链接", opened)
	}
}

// backfillAdminAccountAvatars 为旧后台账户补齐稳定头像元数据。
func backfillAdminAccountAvatars() {
	var users []models.User
	if err := core.ActiveDB().
		Where("avatar_seed IS NULL OR avatar_seed = '' OR avatar_color IS NULL OR avatar_color = '' OR avatar_initials IS NULL OR avatar_initials = ''").
		Find(&users).Error; err != nil {
		kit.SugaredLogger.Warnf("[迁移] 查询需要补齐头像的后台账户失败: %v", err)
		return
	}
	if len(users) == 0 {
		return
	}

	for _, user := range users {
		before := user
		user.EnsureAvatarMetadata()

		updates := map[string]interface{}{}
		if before.AvatarSeed != user.AvatarSeed {
			updates["avatar_seed"] = user.AvatarSeed
		}
		if before.AvatarColor != user.AvatarColor {
			updates["avatar_color"] = user.AvatarColor
		}
		if before.AvatarInitials != user.AvatarInitials {
			updates["avatar_initials"] = user.AvatarInitials
		}
		if len(updates) == 0 {
			continue
		}

		if err := core.ActiveDB().Model(&models.User{}).Where("user_id = ?", user.UserID).Updates(updates).Error; err != nil {
			kit.SugaredLogger.Warnf("[迁移] 后台账户 %s 补齐头像失败: %v", user.UserID, err)
		}
	}
}

// backfillAdminAccountMetadata 为旧后台账户补齐账户管理所需元数据。
func backfillAdminAccountMetadata() {
	var users []models.User
	if err := core.ActiveDB().
		Where("display_name IS NULL OR display_name = '' OR status IS NULL OR status = '' OR email_state IS NULL OR email_state = '' OR locked_reason IS NULL OR locked_reason = ''").
		Find(&users).Error; err != nil {
		kit.SugaredLogger.Warnf("[迁移] 查询需要补齐账户管理元数据的后台账户失败: %v", err)
		return
	}
	if len(users) == 0 {
		return
	}

	for _, user := range users {
		before := user
		user.EnsureAccountManagementMetadata()

		updates := map[string]interface{}{}
		if before.DisplayName != user.DisplayName {
			updates["display_name"] = user.DisplayName
		}
		if before.Status != user.Status {
			updates["status"] = user.Status
		}
		if before.EmailState != user.EmailState {
			updates["email_state"] = user.EmailState
		}
		if before.LockedReason != user.LockedReason {
			updates["locked_reason"] = user.LockedReason
		}
		if len(updates) == 0 {
			continue
		}

		if err := core.ActiveDB().Model(&models.User{}).Where("user_id = ?", user.UserID).Updates(updates).Error; err != nil {
			kit.SugaredLogger.Warnf("[迁移] 后台账户 %s 补齐账户管理元数据失败: %v", user.UserID, err)
		}
	}
}
