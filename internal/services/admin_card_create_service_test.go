package services

import (
	"errors"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestAdminCardServiceCreateAdminCardNormalizesAndPersists(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	service := NewAdminCardService(db)

	card, err := service.CreateAdminCard(AdminCardCreateInput{
		AppID:     " app-manual ",
		Code:      " MANUAL-MONTH ",
		Type:      " month ",
		ExpiresAt: "2026-08-20",
	})
	require.NoError(t, err)
	require.Equal(t, "app-manual", card.AppID)
	require.Equal(t, "MANUAL-MONTH", card.Code)
	require.Equal(t, "month", card.Type)
	require.Equal(t, models.CardUsageLogin, card.UsageType)
	require.Equal(t, 43200, card.TimeValue)
	require.Equal(t, models.CardStatusUnused, card.Status)
	require.NotEmpty(t, card.CardID)
	require.Regexp(t, `^M\d{14}$`, card.BatchNo)
	require.NotNil(t, card.ExpiresAt)
	require.Equal(t, time.Date(2026, 8, 20, 23, 59, 59, 0, time.UTC), *card.ExpiresAt)

	var stored models.Card
	require.NoError(t, db.Where("card_id = ?", card.CardID).First(&stored).Error)
	require.Equal(t, card.Code, stored.Code)
	require.Equal(t, card.BatchNo, stored.BatchNo)
}

func TestAdminCardServiceCreateAdminCardRejectsClientErrors(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	service := NewAdminCardService(db)
	require.NoError(t, db.Create(&models.Card{
		AppID: "app-manual", Code: "DUPLICATE", Type: "month", Status: models.CardStatusUnused,
	}).Error)

	testCases := []struct {
		name   string
		input  AdminCardCreateInput
		target error
	}{
		{
			name:   "duplicate code",
			input:  AdminCardCreateInput{AppID: "app-manual", Code: "DUPLICATE", Type: "month"},
			target: ErrAdminCardCreateCodeExists,
		},
		{
			name:   "invalid expiry",
			input:  AdminCardCreateInput{AppID: "app-manual", Code: "INVALID-DATE", Type: "month", ExpiresAt: "2026-02-30"},
			target: ErrAdminCardCreateInvalidExpiry,
		},
		{
			name:   "negative entitlement",
			input:  AdminCardCreateInput{AppID: "app-manual", Code: "NEGATIVE", Type: "month", TimeValue: -1},
			target: ErrAdminCardCreateInvalidInput,
		},
		{
			name: "conflicting entitlement kinds",
			input: AdminCardCreateInput{
				AppID: "app-manual", Code: "CONFLICT", Type: models.ProductTypeCombo,
				IsPermanent: true, IsUnlimitedPoints: true,
			},
			target: ErrEntitlementKindsConflict,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			card, err := service.CreateAdminCard(testCase.input)
			require.Nil(t, card)
			require.True(t, errors.Is(err, testCase.target), err)
		})
	}

	var count int64
	require.NoError(t, db.Model(&models.Card{}).Count(&count).Error)
	require.Equal(t, int64(1), count)
}
