/******************************************************************************
 *  File: api/client_session_helpers.go
 *  Description: HTTP API handlers for client / session, with helper functions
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

package api

import (
	cryptoRand "crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"

	"go.uber.org/zap"
)

// ========== 辅助函数 ==========

// generateVerifyCode 生成6位数字验证码
func generateVerifyCode() string {
	bytes := make([]byte, 3)
	if _, err := cryptoRand.Read(bytes); err != nil {
		return ""
	}
	num := int(bytes[0])<<16 | int(bytes[1])<<8 | int(bytes[2])
	return fmt.Sprintf("%06d", num%1000000)
}

// generateResetToken 生成重置令牌
func generateResetToken() string {
	bytes := make([]byte, 16)
	if _, err := cryptoRand.Read(bytes); err != nil {
		return ""
	}
	return hex.EncodeToString(bytes)
}

func splitConfigList(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	seen := make(map[string]bool)
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		result = append(result, item)
	}
	return result
}

func stringListContains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func accountExpired(app *models.App, user *models.LicenseUser) bool {
	switch app.BillingMode {
	case "points":
		return (user.Status == models.UserStatusExpired && !user.IsUnlimitedPoints) || (!user.IsUnlimitedPoints && user.BalancePoints <= 0)
	default:
		return (user.Status == models.UserStatusExpired && !user.IsPermanent) || (!user.IsPermanent && user.BalanceTime <= 0)
	}
}

func resetDailyUnbindCount(user *models.LicenseUser) {
	resetDailyUnbindCountAt(user, time.Now())
}

func resetDailyUnbindCountAt(user *models.LicenseUser, now time.Time) {
	today := biztime.GetBizDayStart(now)
	if user.LastUnbindAt == nil || !user.LastUnbindAt.After(today) {
		user.UnbindCountToday = 0
	}
}

func deviceSwitchBalanceEnough(app *models.App, user *models.LicenseUser) bool {
	if app.BillingMode == "points" {
		return user.IsUnlimitedPoints || app.UnbindCost <= 0 || user.BalancePoints >= app.UnbindCost
	}
	return app.UnbindCostTime <= 0 || user.BalanceTime >= app.UnbindCostTime
}

func cardCheckReason(card *models.Card, expired bool, deviceBanned bool) (string, string) {
	switch {
	case deviceBanned:
		return "device_banned", "设备已被封禁"
	case expired || card.Status == models.CardStatusExpired:
		return "card_expired", "卡密已过期"
	case card.Status == models.CardStatusDisabled:
		return "card_disabled", "卡密已禁用"
	case card.Status == models.CardStatusRecharged:
		return "card_used", "卡密已使用"
	case card.Status == models.CardStatusBound:
		if card.UsageType == models.CardUsageLogin {
			return "", "已绑定登录卡，可用于二次登录"
		}
		return "card_used", "卡密已绑定"
	case card.Status == models.CardStatusUnused:
		switch card.UsageType {
		case models.CardUsageLogin:
			return "", "登录卡可用"
		case models.CardUsageRecharge:
			return "", "充值卡可用"
		case models.CardUsageUnbind:
			return "", "解绑卡可用"
		default:
			return "unsupported_usage_type", "卡密用途不支持"
		}
	default:
		return "invalid_status", "卡密状态异常"
	}
}

// maskEmail 脱敏邮箱
func maskEmail(email string) string {
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return "***"
	}
	name := parts[0]
	if len(name) <= 2 {
		return name[:1] + "***@" + parts[1]
	}
	return name[:2] + "***@" + parts[1]
}

// maskPhone 脱敏手机号
func maskPhone(phone string) string {
	if len(phone) < 7 {
		return "***"
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}

// handleVerifyFail 处理验证失败
func handleVerifyFail(app *models.App, user *models.LicenseUser) {
	if err := serviceProvider().ClientAuth().RecordResetVerifyFailure(app, user, time.Now()); err != nil {
		kit.Logger.Error("记录重置验证失败次数失败",
			zap.String("app_id", app.AppID),
			zap.String("user_id", user.UserID),
			zap.Error(err))
	}
}

// sendEmailCode sends a verification code through the email service of the app's owner.
func sendEmailCode(ownerID, to, code, appName string) error {
	subject := fmt.Sprintf("[%s] 密码重置验证码", appName)
	body := fmt.Sprintf("您的验证码是：%s\n\n验证码10分钟内有效，请勿泄露给他人。\n\n如非本人操作，请忽略此邮件。", code)
	configs := ownerDeliveryConfigs(ownerID, models.SenderChannelEmail)
	if len(configs) == 0 {
		return errEmailConfigIncomplete
	}
	return sendEmailMessage(configs, to, subject, body)
}

// sendSMSCode sends a verification code through the SMS service of the app's owner.
func sendSMSCode(ownerID, phone, code string) error {
	configs := ownerDeliveryConfigs(ownerID, models.SenderChannelSMS)
	if len(configs) == 0 {
		return errSMSConfigIncomplete
	}
	_, err := sendSMSWithMessageID(configs, phone, code)
	return err
}

// compareVersion 比较版本号 (a > b 返回1, a < b 返回-1, a == b 返回0)
func versionPart(parts []string, index int) int {
	if index >= len(parts) {
		return 0
	}
	value, err := strconv.Atoi(parts[index])
	if err != nil {
		return 0
	}
	return value
}

func compareVersion(a, b string) int {
	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")
	maxLen := maxInt(len(aParts), len(bParts))

	for i := 0; i < maxLen; i++ {
		aNum, bNum := versionPart(aParts, i), versionPart(bParts, i)

		if aNum > bNum {
			return 1
		}
		if aNum < bNum {
			return -1
		}
	}

	return 0
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
