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
// 这些函数在数据库初始化完成后、HTTP 服务启动前执行：
//   - 旧 AppVersion 补齐版本密钥
//
// 设计原则：函数应当幂等且零数据时尽快返回，避免在每次启动时引入显著开销。
package bootstrap

import (
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
)

// RunStartupMigrations 顺序执行所有启动期迁移
//
// 调用前提：数据库运行时已初始化。
func RunStartupMigrations() error {
	backfillAdminAccountAvatars()
	backfillAdminAccountMetadata()
	if err := migrateAppVersionKeys(); err != nil {
		return err
	}
	if err := scrubPlaintextVerifyCodes(); err != nil {
		return err
	}
	if err := migrateSensitiveCredentialStorage(time.Now()); err != nil {
		return err
	}
	return nil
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

// migrateAppVersionKeys 为现有版本生成版本密钥
func migrateAppVersionKeys() error {
	var versions []models.AppVersion
	if err := core.ActiveDB().Where("version_key IS NULL OR version_key = ''").Find(&versions).Error; err != nil {
		return err
	}
	if len(versions) == 0 {
		return nil
	}

	kit.SugaredLogger.Debugf("[迁移] 发现 %d 个版本需要生成版本密钥", len(versions))

	for _, version := range versions {
		versionKey, err := kit.GenerateRandomKey(32)
		if err != nil {
			return err
		}

		if err := core.ActiveDB().Model(&models.AppVersion{}).Where("id = ? AND (version_key IS NULL OR version_key = '')", version.ID).Update("version_key", versionKey).Error; err != nil {
			return err
		}
	}

	kit.SugaredLogger.Debug("[迁移] 版本密钥迁移完成")
	return nil
}

// scrubPlaintextVerifyCodes 清空历史明文验证码。
// 旧版本将验证码以明文写入 email_logs/sms_logs.verify_code；新版本改为加盐哈希后，
// 这些遗留记录既无法被新校验逻辑识别（缺少 salt），又会在数据库泄露时暴露验证码。
// 该迁移幂等：仅清空 verify_code_salt 为空且 verify_code 非空的遗留行。
func scrubPlaintextVerifyCodes() error {
	type tableSpec struct {
		name   string
		column string
		model  any
	}
	tables := []tableSpec{
		{name: "email_logs", column: "verify_code", model: &models.EmailLog{}},
		{name: "sms_logs", column: "verify_code", model: &models.SMSLog{}},
	}

	for _, tbl := range tables {
		migrator := core.ActiveDB().Migrator()
		if !migrator.HasTable(tbl.model) || !migrator.HasColumn(tbl.model, tbl.column) {
			continue
		}
		saltPredicate := ""
		if migrator.HasColumn(tbl.model, "verify_code_salt") {
			saltPredicate = " AND (verify_code_salt IS NULL OR verify_code_salt = '')"
		}
		var count int64
		result := core.ActiveDB().Raw(
			"SELECT COUNT(*) FROM " + tbl.name + " WHERE " + tbl.column + " IS NOT NULL AND " + tbl.column + " != ''" + saltPredicate,
		).Scan(&count)
		if result.Error != nil {
			return result.Error
		}
		if count == 0 {
			continue
		}

		result = core.ActiveDB().Exec(
			"UPDATE " + tbl.name + " SET " + tbl.column + " = '' WHERE " + tbl.column + " IS NOT NULL AND " + tbl.column + " != ''" + saltPredicate,
		)
		if result.Error != nil {
			return result.Error
		} else if result.RowsAffected > 0 {
			kit.SugaredLogger.Infof("[安全] 已清空 %d 条 %s 明文验证码遗留记录", result.RowsAffected, tbl.name)
		}
	}
	return nil
}
