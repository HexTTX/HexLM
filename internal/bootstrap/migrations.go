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
//   - 历史明文密钥的检测与清空
//   - 旧 App 补齐 X25519 密钥对
//   - 旧 AppVersion 补齐版本密钥
//
// 设计原则：函数应当幂等且零数据时尽快返回，避免在每次启动时引入显著开销。
package bootstrap

import (
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

// RunStartupMigrations 顺序执行所有启动期迁移
//
// 调用前提：数据库运行时已初始化、RSA 密钥对已就绪。
func RunStartupMigrations() error {
	checkPlaintextAppKeys()
	if err := clearPlaintextAppKeys(); err != nil {
		return err
	}
	backfillAdminAccountAvatars()
	backfillAdminAccountMetadata()
	if err := migrateAppX25519Keys(); err != nil {
		return err
	}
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

// checkPlaintextAppKeys 检查数据库中的明文密钥状态
func checkPlaintextAppKeys() {
	var countPlain, countEncrypted int

	if result := core.ActiveDB().Raw("SELECT COUNT(*) FROM apps WHERE secret_key IS NOT NULL AND secret_key != ''").Scan(&countPlain); result.Error != nil {
		kit.SugaredLogger.Warnf("[安全] 检查明文密钥失败: %v", result.Error)
		return
	}
	if result := core.ActiveDB().Raw("SELECT COUNT(*) FROM apps WHERE secret_key_encrypted IS NOT NULL AND secret_key_encrypted != ''").Scan(&countEncrypted); result.Error != nil {
		kit.SugaredLogger.Warnf("[安全] 检查加密密钥失败: %v", result.Error)
		return
	}

	if countPlain > 0 {
		kit.SugaredLogger.Warnf("[安全] 发现 %d 个应用包含明文密钥，将自动清空", countPlain)
	} else if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debugf("[安全] 数据库安全检查通过（%d 个应用使用加密密钥）", countEncrypted)
	}
}

// clearPlaintextAppKeys 清空数据库中遗留的明文密钥字段（安全加固）
func clearPlaintextAppKeys() error {
	// 先统计明文密钥数量，没有则跳过所有 UPDATE
	var countSecretKey, countObfuscationKey, countSignKey, countMLKEM, countEd, countX25519 int
	queries := []struct {
		name   string
		query  string
		target *int
	}{
		{name: "secret_key", query: "SELECT COUNT(*) FROM apps WHERE secret_key IS NOT NULL AND secret_key != ''", target: &countSecretKey},
		{name: "obfuscation_key", query: "SELECT COUNT(*) FROM apps WHERE obfuscation_key IS NOT NULL AND obfuscation_key != ''", target: &countObfuscationKey},
		{name: "sign_key", query: "SELECT COUNT(*) FROM apps WHERE sign_key IS NOT NULL AND sign_key != ''", target: &countSignKey},
		{name: "mlkem_private_key", query: "SELECT COUNT(*) FROM apps WHERE mlkem_private_key IS NOT NULL AND mlkem_private_key != ''", target: &countMLKEM},
		{name: "ed_private_key", query: "SELECT COUNT(*) FROM apps WHERE ed_private_key IS NOT NULL AND ed_private_key != ''", target: &countEd},
		{name: "x25519_private_key", query: "SELECT COUNT(*) FROM apps WHERE x25519_private_key IS NOT NULL AND x25519_private_key != ''", target: &countX25519},
	}
	for _, item := range queries {
		if result := core.ActiveDB().Raw(item.query).Scan(item.target); result.Error != nil {
			kit.SugaredLogger.Warnf("[安全] 检查 %s 失败: %v", item.name, result.Error)
			return result.Error
		}
	}

	if countSecretKey == 0 && countObfuscationKey == 0 && countSignKey == 0 && countMLKEM == 0 && countEd == 0 && countX25519 == 0 {
		return nil
	}

	result := core.ActiveDB().Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE apps SET
            secret_key = '',
            obfuscation_key = '',
            sign_key = '',
            mlkem_private_key = '',
            ed_private_key = '',
            x25519_private_key = ''
			WHERE (secret_key IS NOT NULL AND secret_key != '')
			   OR (obfuscation_key IS NOT NULL AND obfuscation_key != '')
			   OR (sign_key IS NOT NULL AND sign_key != '')
			   OR (mlkem_private_key IS NOT NULL AND mlkem_private_key != '')
			   OR (ed_private_key IS NOT NULL AND ed_private_key != '')
			   OR (x25519_private_key IS NOT NULL AND x25519_private_key != '')`)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			kit.SugaredLogger.Debugf("[安全] 已在事务中清空 %d 条 App 明文凭据记录", result.RowsAffected)
		}
		return nil
	})
	if result != nil {
		kit.SugaredLogger.Errorw("[安全] 清空 App 明文凭据事务失败", "error", result)
	}
	return result
}

// migrateAppX25519Keys 为现有 App 生成 X25519 密钥对
func migrateAppX25519Keys() error {
	var apps []models.App
	if err := core.ActiveDB().Where("x25519_public_key IS NULL OR x25519_public_key = '' OR x25519_private_key_encrypted IS NULL OR x25519_private_key_encrypted = '' OR encrypted_session_key IS NULL OR encrypted_session_key = ''").Find(&apps).Error; err != nil {
		return err
	}
	if len(apps) == 0 {
		return nil
	}

	kit.SugaredLogger.Debugf("[迁移] 发现 %d 个 App 需要生成 X25519 密钥", len(apps))

	for _, app := range apps {
		x25519Pub, x25519Priv, err := kit.GenerateX25519Keys()
		if err != nil {
			return err
		}

		// 加密私钥（使用 RSA 混合加密）
		encryptedSessionKey, encryptedPriv, err := kit.EncryptAppKey(x25519Priv)
		if err != nil {
			return err
		}

		if err := core.ActiveDB().Model(&models.App{}).Where("app_id = ? AND (x25519_public_key IS NULL OR x25519_public_key = '' OR x25519_private_key_encrypted IS NULL OR x25519_private_key_encrypted = '' OR encrypted_session_key IS NULL OR encrypted_session_key = '')", app.AppID).Updates(map[string]interface{}{
			"x25519_public_key":            x25519Pub,
			"x25519_private_key":           "",
			"x25519_private_key_encrypted": encryptedPriv,
			"encrypted_session_key":        encryptedSessionKey,
		}).Error; err != nil {
			return err
		}

		kit.SugaredLogger.Debugf("[迁移] App %s 已生成 X25519 密钥", app.AppID)
	}

	kit.SugaredLogger.Debug("[迁移] X25519 密钥迁移完成")
	return nil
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
