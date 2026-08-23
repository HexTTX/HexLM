/******************************************************************************
 *  File: internal/services/user_service.go
 *  Description: Business service for user / service, providing UserService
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

package services

import (
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// UserService 用户服务
type UserService struct {
	db *gorm.DB
}

const userMaintenanceBatchSize = 100

// NewUserService 创建用户服务实例。允许注入 DB，便于测试；无参时兼容使用全局默认 DB。
func NewUserService(db ...*gorm.DB) *UserService {
	return &UserService{db: selectServiceDB(db...)}
}

// CheckUserStatus 检查并更新所有授权用户状态
// 这个函数应该被定时任务调用
func (s *UserService) CheckUserStatus() int {
	now := time.Now()
	totalUpdated := 0

	// 1. 检查并更新余额耗尽的活跃用户
	totalUpdated += s.checkExhaustedUsers()

	// 2. 检查并解锁锁定时间已到的用户
	totalUpdated += s.unlockExpiredFrozenUsers(now)

	// 3. 清理过期的验证码
	totalUpdated += s.clearExpiredVerifyCodes(now)

	// 4. 清理过期的重置锁定
	totalUpdated += s.clearExpiredResetLocks(now)

	// 5. 重置每日换绑次数
	totalUpdated += s.resetDailyUnbindCount(now)

	// 6. 统计各状态用户数量
	s.logUserStatusCounts(totalUpdated)

	return totalUpdated
}

// checkExhaustedUsers 检查并更新余额耗尽的活跃用户
func (s *UserService) checkExhaustedUsers() int {
	var exhaustedUsers []models.LicenseUser
	result := s.db.Model(&models.LicenseUser{}).
		Joins("JOIN apps ON apps.app_id = license_users.app_id").
		Where("license_users.status = ? AND ((apps.billing_mode = ? AND license_users.is_unlimited_points = ? AND license_users.balance_points <= 0) OR (apps.billing_mode <> ? AND license_users.is_permanent = ? AND license_users.balance_time <= 0))",
			models.UserStatusActive, "points", false, "points", false).
		Find(&exhaustedUsers)

	if result.Error != nil {
		kit.Logger.Error("检查余额耗尽用户失败", zap.Error(result.Error))
		return 0
	}

	if len(exhaustedUsers) == 0 {
		return 0
	}

	userIDs := make([]string, len(exhaustedUsers))
	for i, user := range exhaustedUsers {
		userIDs[i] = user.UserID
	}

	updateResult := s.db.Model(&models.LicenseUser{}).
		Where("user_id IN ?", userIDs).
		Update("status", models.UserStatusExpired)

	if updateResult.Error != nil {
		kit.Logger.Error("更新余额耗尽用户状态失败",
			zap.Int("count", len(exhaustedUsers)),
			zap.Error(updateResult.Error))
		return 0
	}

	kit.Logger.Info("已更新余额耗尽用户状态",
		zap.Int("count", len(exhaustedUsers)),
		zap.Int64("affected_rows", updateResult.RowsAffected))
	invalidateSessionAuthUserCaches(exhaustedUsers)
	invalidateClientQueryAccountCaches(exhaustedUsers)
	return int(updateResult.RowsAffected)
}

// unlockExpiredFrozenUsers 解锁锁定时间已到的用户
func (s *UserService) unlockExpiredFrozenUsers(now time.Time) int {
	return s.processExpiredUserBatches(
		"检查锁定用户失败",
		"status = ? AND locked_until IS NOT NULL AND locked_until < ?",
		[]interface{}{models.UserStatusFrozen, now},
		func(lockedUsers []models.LicenseUser) int {
			count := 0
			for _, user := range lockedUsers {
				// 根据应用计费模式和余额决定恢复的状态
				newStatus := s.effectiveUserStatus(user)

				updateResult := s.db.Model(&user).
					Updates(map[string]interface{}{
						"status":           newStatus,
						"locked_until":     nil,
						"login_fail_count": 0,
					})

				if updateResult.Error != nil {
					kit.Logger.Error("解锁用户失败",
						zap.String("user_id", user.UserID),
						zap.Error(updateResult.Error))
				} else {
					refreshSessionAuthUserCache(s.db, user.AppID, user.UserID)
					invalidateClientQueryAccountCache(user.AppID, user.Username)
					kit.Logger.Info("已解锁用户",
						zap.String("user_id", user.UserID),
						zap.String("username", user.Username),
						zap.String("new_status", newStatus))
					count++
				}
			}
			return count
		},
	)
}

// clearExpiredVerifyCodes 清理过期的验证码
func (s *UserService) clearExpiredVerifyCodes(now time.Time) int {
	return s.processExpiredUserBatches(
		"检查过期验证码失败",
		"pending_verify_expires IS NOT NULL AND pending_verify_expires < ?",
		[]interface{}{now},
		func(expiredVerifyUsers []models.LicenseUser) int {
			userIDs := licenseUserIDs(expiredVerifyUsers)
			updateResult := s.db.Model(&models.LicenseUser{}).
				Where("user_id IN ?", userIDs).
				Updates(map[string]interface{}{
					"pending_verify_code":    nil,
					"pending_verify_expires": nil,
					"reset_fail_count":       0,
				})

			if updateResult.Error != nil {
				kit.Logger.Error("清理过期验证码失败",
					zap.Int("count", len(expiredVerifyUsers)),
					zap.Error(updateResult.Error))
				return 0
			}

			kit.Logger.Info("已清理过期验证码",
				zap.Int("count", len(expiredVerifyUsers)),
				zap.Int64("affected_rows", updateResult.RowsAffected))
			return int(updateResult.RowsAffected)
		},
	)
}

// clearExpiredResetLocks 清理过期的重置锁定
func (s *UserService) clearExpiredResetLocks(now time.Time) int {
	return s.processExpiredUserBatches(
		"检查过期重置锁定失败",
		"reset_locked_until IS NOT NULL AND reset_locked_until < ?",
		[]interface{}{now},
		func(expiredResetLockUsers []models.LicenseUser) int {
			userIDs := licenseUserIDs(expiredResetLockUsers)
			updateResult := s.db.Model(&models.LicenseUser{}).
				Where("user_id IN ?", userIDs).
				Updates(map[string]interface{}{
					"reset_locked_until": nil,
					"reset_fail_count":   0,
				})

			if updateResult.Error != nil {
				kit.Logger.Error("清理过期重置锁定失败",
					zap.Int("count", len(expiredResetLockUsers)),
					zap.Error(updateResult.Error))
				return 0
			}

			kit.Logger.Info("已清理过期重置锁定",
				zap.Int("count", len(expiredResetLockUsers)),
				zap.Int64("affected_rows", updateResult.RowsAffected))
			return int(updateResult.RowsAffected)
		},
	)
}

// resetDailyUnbindCount 重置每日换绑次数
func (s *UserService) resetDailyUnbindCount(now time.Time) int {
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return s.processExpiredUserBatches(
		"检查需要重置换绑次数的用户失败",
		"last_unbind_at IS NOT NULL AND last_unbind_at < ?",
		[]interface{}{todayStart},
		func(resetUnbindUsers []models.LicenseUser) int {
			userIDs := licenseUserIDs(resetUnbindUsers)
			updateResult := s.db.Model(&models.LicenseUser{}).
				Where("user_id IN ?", userIDs).
				Update("unbind_count_today", 0)

			if updateResult.Error != nil {
				kit.Logger.Error("重置换绑次数失败",
					zap.Int("count", len(resetUnbindUsers)),
					zap.Error(updateResult.Error))
				return 0
			}

			kit.Logger.Info("已重置换绑次数",
				zap.Int("count", len(resetUnbindUsers)),
				zap.Int64("affected_rows", updateResult.RowsAffected))
			return int(updateResult.RowsAffected)
		},
	)
}

func (s *UserService) processExpiredUserBatches(errorMessage, condition string, args []interface{}, process func([]models.LicenseUser) int) int {
	cursor := ""
	total := 0
	for {
		var users []models.LicenseUser
		query := s.db.Where(condition, args...).Order("user_id ASC").Limit(userMaintenanceBatchSize)
		if cursor != "" {
			query = query.Where("user_id > ?", cursor)
		}
		if result := query.Find(&users); result.Error != nil {
			kit.Logger.Error(errorMessage, zap.Error(result.Error))
			return total
		}
		if len(users) == 0 {
			return total
		}

		total += process(users)
		cursor = users[len(users)-1].UserID
		if len(users) < userMaintenanceBatchSize {
			return total
		}
	}
}

func licenseUserIDs(users []models.LicenseUser) []string {
	userIDs := make([]string, len(users))
	for i, user := range users {
		userIDs[i] = user.UserID
	}
	return userIDs
}

// logUserStatusCounts 统计各状态用户数量
func (s *UserService) logUserStatusCounts(totalUpdated int) {
	// 使用 GROUP BY 一次查询所有状态统计
	type StatusCount struct {
		Status string
		Count  int64
	}
	var statusCounts []StatusCount
	s.db.Model(&models.LicenseUser{}).
		Select("status, COUNT(*) as count").
		Group("status").
		Scan(&statusCounts)

	// 构建 Map
	counts := make(map[string]int64)
	for _, sc := range statusCounts {
		counts[sc.Status] = sc.Count
	}

	kit.Logger.Info("授权用户状态检查完成",
		zap.Int("total_updated", totalUpdated),
		zap.Int64("active", counts[models.UserStatusActive]),
		zap.Int64("expired", counts[models.UserStatusExpired]),
		zap.Int64("banned", counts[models.UserStatusBanned]),
		zap.Int64("frozen", counts[models.UserStatusFrozen]))
}

// FreezeUser 冻结用户
func (s *UserService) FreezeUser(userID string, duration time.Duration, reason string) error {
	lockedUntil := time.Now().Add(duration)
	var user models.LicenseUser
	if err := s.db.Select("user_id", "app_id", "username").Where("user_id = ?", userID).First(&user).Error; err != nil {
		return err
	}
	if err := s.db.Model(&models.LicenseUser{}).
		Where("user_id = ?", userID).
		Updates(map[string]interface{}{
			"status":       models.UserStatusFrozen,
			"locked_until": &lockedUntil,
		}).Error; err != nil {
		return err
	}
	refreshSessionAuthUserCache(s.db, user.AppID, user.UserID)
	invalidateClientQueryAccountCache(user.AppID, user.Username)
	return nil
}

// UnfreezeUser 解冻用户
func (s *UserService) UnfreezeUser(userID string) error {
	// 查询用户余额决定恢复状态
	var user models.LicenseUser
	if err := s.db.Where("user_id = ?", userID).First(&user).Error; err != nil {
		return err
	}

	newStatus := s.effectiveUserStatus(user)

	if err := s.db.Model(&user).
		Updates(map[string]interface{}{
			"status":           newStatus,
			"locked_until":     nil,
			"login_fail_count": 0,
		}).Error; err != nil {
		return err
	}
	refreshSessionAuthUserCache(s.db, user.AppID, user.UserID)
	invalidateClientQueryAccountCache(user.AppID, user.Username)
	return nil
}

func (s *UserService) effectiveUserStatus(user models.LicenseUser) string {
	var app models.App
	if err := s.db.Select("billing_mode").Where("app_id = ?", user.AppID).First(&app).Error; err != nil {
		kit.Logger.Error("加载应用计费模式失败",
			zap.String("app_id", user.AppID),
			zap.String("user_id", user.UserID),
			zap.Error(err))
		return models.UserStatusActive
	}
	if user.Status == models.UserStatusExpired &&
		(app.BillingMode != "points" || !user.IsUnlimitedPoints) &&
		(app.BillingMode == "points" || !user.IsPermanent) {
		return models.UserStatusExpired
	}
	if user.Status != models.UserStatusActive && user.Status != models.UserStatusFrozen && user.Status != models.UserStatusExpired {
		return user.Status
	}
	if app.BillingMode == "points" && !user.IsUnlimitedPoints && user.BalancePoints <= 0 {
		return models.UserStatusExpired
	}
	if app.BillingMode != "points" && !user.IsPermanent && user.BalanceTime <= 0 {
		return models.UserStatusExpired
	}
	return models.UserStatusActive
}

// GetUserByID 根据ID获取用户
func (s *UserService) GetUserByID(userID string) (*models.LicenseUser, error) {
	var user models.LicenseUser
	if err := s.db.Where("user_id = ?", userID).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// GetUserByUsername 根据用户名获取用户
func (s *UserService) GetUserByUsername(appID, username string) (*models.LicenseUser, error) {
	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND username = ?", appID, username).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// UpdateUserBalance 更新用户余额
func (s *UserService) UpdateUserBalance(userID string, timeDelta, pointsDelta int) error {
	var user models.LicenseUser
	if err := s.db.Select("user_id", "app_id", "username").Where("user_id = ?", userID).First(&user).Error; err != nil {
		return err
	}
	if err := s.db.Model(&models.LicenseUser{}).
		Where("user_id = ?", userID).
		Updates(map[string]interface{}{
			"balance_time":   gorm.Expr("balance_time + ?", timeDelta),
			"balance_points": gorm.Expr("balance_points + ?", pointsDelta),
		}).Error; err != nil {
		return err
	}
	refreshSessionAuthUserCache(s.db, user.AppID, user.UserID)
	invalidateClientQueryAccountCache(user.AppID, user.Username)
	return nil
}

// DeductUserTime 扣减用户时间
func (s *UserService) DeductUserTime(userID string, seconds int) error {
	var user models.LicenseUser
	if err := s.db.Select("user_id", "app_id", "username").Where("user_id = ?", userID).First(&user).Error; err != nil {
		return err
	}
	if err := s.db.Model(&models.LicenseUser{}).
		Where("user_id = ? AND balance_time >= ?", userID, seconds).
		Update("balance_time", gorm.Expr("balance_time - ?", seconds)).Error; err != nil {
		return err
	}
	refreshSessionAuthUserCache(s.db, user.AppID, user.UserID)
	invalidateClientQueryAccountCache(user.AppID, user.Username)
	return nil
}

// DeductUserPoints 扣减用户点数
func (s *UserService) DeductUserPoints(userID string, points int) error {
	var user models.LicenseUser
	if err := s.db.Select("user_id", "app_id", "username").Where("user_id = ?", userID).First(&user).Error; err != nil {
		return err
	}
	if err := s.db.Model(&models.LicenseUser{}).
		Where("user_id = ? AND balance_points >= ?", userID, points).
		Update("balance_points", gorm.Expr("balance_points - ?", points)).Error; err != nil {
		return err
	}
	refreshSessionAuthUserCache(s.db, user.AppID, user.UserID)
	invalidateClientQueryAccountCache(user.AppID, user.Username)
	return nil
}
