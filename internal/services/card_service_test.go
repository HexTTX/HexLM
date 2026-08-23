/******************************************************************************
 *  File: internal/services/card_service_test.go
 *  Description: Unit tests for card_service module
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
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func setupCardServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	previousLogger := kit.Logger
	kit.Logger = zap.NewNop()
	t.Cleanup(func() {
		kit.Logger = previousLogger
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Card{}, &models.LicenseUser{}))
	require.NoError(t, db.Exec("ALTER TABLE cards ADD COLUMN bound_at datetime").Error)
	return db
}

type failingCardRandomReader struct{}

func (failingCardRandomReader) Read(_ []byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}

func TestCardServiceGenerateCardCodeReturnsErrorWhenRandomSourceFails(t *testing.T) {
	service := NewCardService(setupCardServiceTestDB(t))

	oldReader := cardRandomReader
	cardRandomReader = failingCardRandomReader{}
	t.Cleanup(func() {
		cardRandomReader = oldReader
	})

	code, err := service.GenerateCardCode("")
	require.Error(t, err)
	require.Empty(t, code)
}

func TestCardServiceValidateCardForLogin(t *testing.T) {
	db := setupCardServiceTestDB(t)
	service := NewCardService(db)
	userID := "user-card-login-bound"
	user := models.LicenseUser{
		UserID:   userID,
		AppID:    "app-card-login",
		Username: "bound_user",
		Status:   models.UserStatusActive,
	}
	boundCard := models.Card{
		CardID:    "card-login-bound",
		AppID:     user.AppID,
		Code:      "BOUNDLOGIN01",
		Type:      "week",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusBound,
		UsedBy:    &userID,
	}
	unusedCard := models.Card{
		CardID:    "card-login-unused",
		AppID:     user.AppID,
		Code:      "UNUSEDLOGIN",
		Type:      "week",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusUnused,
	}
	rechargeCard := models.Card{
		CardID:    "card-login-recharge",
		AppID:     user.AppID,
		Code:      "RECHARGE001",
		Type:      "points_100",
		UsageType: models.CardUsageRecharge,
		Status:    models.CardStatusUnused,
	}
	expiredAt := time.Now().Add(-time.Hour)
	expiredCard := models.Card{
		CardID:    "card-login-expired",
		AppID:     user.AppID,
		Code:      "EXPIRED001",
		Type:      "week",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusUnused,
		ExpiresAt: &expiredAt,
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&boundCard).Error)
	require.NoError(t, db.Create(&unusedCard).Error)
	require.NoError(t, db.Create(&rechargeCard).Error)
	require.NoError(t, db.Create(&expiredCard).Error)

	boundResult := service.ValidateCardForLogin(user.AppID, boundCard.Code)
	require.Empty(t, boundResult.ErrMessage)
	require.True(t, boundResult.IsBound)
	require.Equal(t, boundCard.CardID, boundResult.Card.CardID)
	require.NotNil(t, boundResult.User)
	require.Equal(t, userID, boundResult.User.UserID)

	unusedResult := service.ValidateCardForLogin(user.AppID, unusedCard.Code)
	require.Empty(t, unusedResult.ErrMessage)
	require.False(t, unusedResult.IsBound)
	require.Equal(t, unusedCard.CardID, unusedResult.Card.CardID)

	rechargeResult := service.ValidateCardForLogin(user.AppID, rechargeCard.Code)
	require.Equal(t, "此卡密不支持登录", rechargeResult.ErrMessage)

	expiredResult := service.ValidateCardForLogin(user.AppID, expiredCard.Code)
	require.Equal(t, "卡密已过期", expiredResult.ErrMessage)

	missingResult := service.ValidateCardForLogin(user.AppID, "MISSING")
	require.Equal(t, "卡密不存在", missingResult.ErrMessage)
}

func TestCardServiceMarkCardBound(t *testing.T) {
	db := setupCardServiceTestDB(t)
	service := NewCardService(db)
	card := models.Card{
		CardID:    "card-mark-bound",
		AppID:     "app-mark-bound",
		Code:      "MARKBOUND01",
		Type:      "week",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusUnused,
	}
	require.NoError(t, db.Create(&card).Error)

	require.NoError(t, service.MarkCardBound(&card, "user-mark-bound"))

	var storedCard models.Card
	require.NoError(t, db.Where("card_id = ?", card.CardID).First(&storedCard).Error)
	require.Equal(t, models.CardStatusBound, storedCard.Status)
	require.NotNil(t, storedCard.UsedBy)
	require.Equal(t, "user-mark-bound", *storedCard.UsedBy)
	require.NotNil(t, storedCard.UsedAt)

	var boundAt *time.Time
	require.NoError(t, db.Raw("SELECT bound_at FROM cards WHERE card_id = ?", card.CardID).Scan(&boundAt).Error)
	require.NotNil(t, boundAt)
}

func TestCardServiceRejectsExpiredCardClaims(t *testing.T) {
	db := setupCardServiceTestDB(t)
	service := NewCardService(db)
	expiredAt := time.Now().Add(-time.Minute)
	card := models.Card{CardID: "card-expired-claim", AppID: "app-expired-claim", Code: "EXPIREDCLAIM", Type: "month", UsageType: models.CardUsageLogin, Status: models.CardStatusUnused, ExpiresAt: &expiredAt, TimeValue: 10}
	user := models.LicenseUser{UserID: "user-expired-claim", AppID: card.AppID, Username: "expired-claim", Status: models.UserStatusActive}
	require.NoError(t, db.Create(&card).Error)
	require.NoError(t, db.Create(&user).Error)
	require.ErrorIs(t, service.MarkCardBound(&card, user.UserID), ErrRechargeCardAlreadyUsed)
	require.ErrorIs(t, service.RechargeCardToUser(&user, &card), ErrRechargeCardAlreadyUsed)

	var stored models.Card
	require.NoError(t, db.First(&stored, "card_id = ?", card.CardID).Error)
	require.Equal(t, models.CardStatusUnused, stored.Status)
	var storedUser models.LicenseUser
	require.NoError(t, db.First(&storedUser, "user_id = ?", user.UserID).Error)
	require.Zero(t, storedUser.BalanceTime)
}

func TestCardServiceRechargeCardToUser(t *testing.T) {
	db := setupCardServiceTestDB(t)
	service := NewCardService(db)
	user := models.LicenseUser{
		UserID:        "user-card-recharge",
		AppID:         "app-card-recharge",
		Username:      "recharge_user",
		Status:        models.UserStatusActive,
		BalanceTime:   10,
		BalancePoints: 2,
	}
	card := models.Card{
		CardID:      "card-recharge",
		AppID:       user.AppID,
		Code:        "RECHARGEUSER",
		Type:        "month",
		UsageType:   models.CardUsageRecharge,
		Status:      models.CardStatusUnused,
		TimeValue:   60,
		PointsValue: 5,
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&card).Error)

	require.NoError(t, service.RechargeCardToUser(&user, &card))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 70, storedUser.BalanceTime)
	require.Equal(t, 7, storedUser.BalancePoints)

	var storedCard models.Card
	require.NoError(t, db.Where("card_id = ?", card.CardID).First(&storedCard).Error)
	require.Equal(t, models.CardStatusRecharged, storedCard.Status)
	require.NotNil(t, storedCard.UsedBy)
	require.Equal(t, user.UserID, *storedCard.UsedBy)
	require.NotNil(t, storedCard.UsedAt)
}

func TestCardServiceCheckCardStatusExpiresUnusedCards(t *testing.T) {
	db := setupCardServiceTestDB(t)
	service := NewCardService(db)
	useClientQueryMemoryCache(t)
	expiredAt := time.Now().Add(-time.Hour)
	futureAt := time.Now().Add(time.Hour)
	expiredCard := models.Card{
		CardID:    "card-status-expired",
		AppID:     "app-card-status",
		Code:      "EXPIRESTAT",
		Type:      "week",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusUnused,
		ExpiresAt: &expiredAt,
	}
	activeCard := models.Card{
		CardID:    "card-status-active",
		AppID:     "app-card-status",
		Code:      "ACTIVESTAT",
		Type:      "week",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusUnused,
		ExpiresAt: &futureAt,
	}
	boundCard := models.Card{
		CardID:    "card-status-bound",
		AppID:     "app-card-status",
		Code:      "BOUNDSTAT",
		Type:      "week",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusBound,
		ExpiresAt: &expiredAt,
	}
	require.NoError(t, db.Create(&expiredCard).Error)
	require.NoError(t, db.Create(&activeCard).Error)
	require.NoError(t, db.Create(&boundCard).Error)
	seedClientQueryCache(t, "card:app-card-status:EXPIRESTAT", expiredCard)

	require.Equal(t, 1, service.CheckCardStatus())
	requireClientQueryCacheMissing(t, "card:app-card-status:EXPIRESTAT")

	var storedExpired models.Card
	require.NoError(t, db.Where("card_id = ?", expiredCard.CardID).First(&storedExpired).Error)
	require.Equal(t, models.CardStatusExpired, storedExpired.Status)

	var storedActive models.Card
	require.NoError(t, db.Where("card_id = ?", activeCard.CardID).First(&storedActive).Error)
	require.Equal(t, models.CardStatusUnused, storedActive.Status)

	var storedBound models.Card
	require.NoError(t, db.Where("card_id = ?", boundCard.CardID).First(&storedBound).Error)
	require.Equal(t, models.CardStatusBound, storedBound.Status)
}

func TestCardServiceFindOrCreateUserForCard(t *testing.T) {
	db := setupCardServiceTestDB(t)
	service := NewCardService(db)
	card := models.Card{
		CardID:      "card-find-create-user",
		AppID:       "app-find-create-user",
		Code:        "CREATE-USER-CARD",
		Type:        "week",
		UsageType:   models.CardUsageLogin,
		Status:      models.CardStatusUnused,
		TimeValue:   120,
		PointsValue: 9,
	}
	require.NoError(t, db.Create(&card).Error)

	user, created, err := service.FindOrCreateUserForCard(&card, "device-card-user")
	require.NoError(t, err)
	require.True(t, created)
	require.NotEmpty(t, user.UserID)
	require.Equal(t, card.AppID, user.AppID)
	require.Equal(t, "card_"+strings.ReplaceAll(card.Code, "-", "")[:8], user.Username)
	require.Equal(t, models.UserStatusActive, user.Status)
	require.Equal(t, 120, user.BalanceTime)
	require.Equal(t, 9, user.BalancePoints)
	require.Equal(t, "device-card-user", user.DeviceID)

	existing, created, err := service.FindOrCreateUserForCard(&card, "ignored-device")
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, user.UserID, existing.UserID)
	require.Equal(t, "device-card-user", existing.DeviceID)
}

func TestCardServiceFindOrCreateUserForCardRejectsShortCode(t *testing.T) {
	service := NewCardService(setupCardServiceTestDB(t))
	card := &models.Card{AppID: "app-short-card-code", Code: "A-1"}

	user, created, err := service.FindOrCreateUserForCard(card, "device-short-card-code")
	require.EqualError(t, err, "卡密格式无效")
	require.Nil(t, user)
	require.False(t, created)
}

func TestCardServiceFindOrCreateUserForCardConcurrent(t *testing.T) {
	db := setupCardServiceTestDB(t)
	service := NewCardService(db)
	card := models.Card{
		CardID:    "card-find-create-concurrent",
		AppID:     "app-find-create-concurrent",
		Code:      "CONCURRENT-CARD",
		Type:      "week",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusUnused,
	}
	require.NoError(t, db.Create(&card).Error)

	type result struct {
		user    *models.LicenseUser
		created bool
		err     error
	}
	results := make(chan result, 2)
	var start sync.WaitGroup
	start.Add(1)
	var workers sync.WaitGroup
	workers.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer workers.Done()
			start.Wait()
			user, created, err := service.FindOrCreateUserForCard(&card, "device-concurrent")
			results <- result{user: user, created: created, err: err}
		}()
	}
	start.Done()
	workers.Wait()
	close(results)

	var users []*models.LicenseUser
	var createdCount int
	for item := range results {
		require.NoError(t, item.err)
		require.NotNil(t, item.user)
		users = append(users, item.user)
		if item.created {
			createdCount++
		}
	}
	require.Equal(t, 1, createdCount)
	require.Equal(t, users[0].UserID, users[1].UserID)

	var count int64
	require.NoError(t, db.Model(&models.LicenseUser{}).
		Where("app_id = ? AND username = ?", card.AppID, "card_"+strings.ReplaceAll(card.Code, "-", "")[:8]).
		Count(&count).Error)
	require.Equal(t, int64(1), count)
}
