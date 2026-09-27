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

func TestCardServiceCheckCardStatusExpiresUnusedCards(t *testing.T) {
	db := setupCardServiceTestDB(t)
	service := NewCardService(db)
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

	require.Equal(t, 1, service.CheckCardStatus())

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
