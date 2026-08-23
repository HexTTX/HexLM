/******************************************************************************
 *  File: internal/services/admin_card_create_service_test.go
 *  Description: Unit tests for admin_card_create_service module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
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
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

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
	require.Regexp(t, `^M[0-9a-f]{31}$`, card.BatchNo)
	require.NotNil(t, card.ExpiresAt)
	require.Equal(t, time.Date(2026, 8, 20, 23, 59, 59, 0, biztime.GetBizLocation()), *card.ExpiresAt)

	var stored models.Card
	require.NoError(t, db.Where("card_id = ?", card.CardID).First(&stored).Error)
	require.Equal(t, card.Code, stored.Code)
	require.Equal(t, card.BatchNo, stored.BatchNo)
}

func TestAdminCardServiceCreateAdminCardBatchNumbersAreUniqueConcurrently(t *testing.T) {
	const count = 100

	batchNumbers := make(chan string, count)
	var waitGroup sync.WaitGroup
	waitGroup.Add(count)
	for range count {
		go func() {
			defer waitGroup.Done()
			batchNumbers <- newAdminCardBatchNo()
		}()
	}
	waitGroup.Wait()
	close(batchNumbers)

	seen := make(map[string]struct{}, count)
	for batchNo := range batchNumbers {
		require.Regexp(t, `^M[0-9a-f]{31}$`, batchNo)
		_, duplicate := seen[batchNo]
		require.False(t, duplicate, batchNo)
		seen[batchNo] = struct{}{}
	}
	require.Len(t, seen, count)
}

func TestAdminCardServiceGenerateCardBatchRejectsInvalidExpiry(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	service := NewAdminCardService(db)

	result, err := service.GenerateCardBatch(AdminCardBatchInput{
		AppID:         "app-batch",
		Type:          "month",
		Count:         1,
		ExpiresAt:     "2026-02-30",
		CodeGenerator: func(string) (string, error) { return "BATCH-CODE", nil },
	})
	require.Nil(t, result)
	require.ErrorIs(t, err, ErrAdminCardBatchInvalidExpiry)
	require.True(t, IsAdminCardBatchValidationError(err))

	var count int64
	require.NoError(t, db.Model(&models.Card{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestAdminCardServiceGenerateCardBatchRechecksActorOwnership(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	service := NewAdminCardService(db)
	require.NoError(t, db.Create(&models.App{AppID: "app-owned", UserID: "owner-a", Name: "Owned"}).Error)

	result, err := service.GenerateCardBatch(AdminCardBatchInput{
		ActorUserID: "owner-b",
		AppID:       "app-owned",
		Type:        "month",
		Count:       1,
		CodeGenerator: func(string) (string, error) {
			return "UNAUTHORIZED-CARD", nil
		},
	})
	require.Nil(t, result)
	require.ErrorIs(t, err, ErrAdminCardBatchUnauthorized)

	var count int64
	require.NoError(t, db.Model(&models.Card{}).Where("app_id = ?", "app-owned").Count(&count).Error)
	require.Zero(t, count)
}

func TestAdminCardServiceGenerateCardBatchStopsAfterRepeatedCodes(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	service := NewAdminCardService(db)
	attempts := 0

	result, err := service.GenerateCardBatch(AdminCardBatchInput{
		AppID: "app-batch", Type: "month", Count: 2,
		CodeGenerator: func(string) (string, error) {
			attempts++
			return "REPEATED-CODE", nil
		},
	})

	require.Nil(t, result)
	require.ErrorIs(t, err, ErrAdminCardBatchCodeGeneration)
	require.Equal(t, MaxAdminCardCodeGenerationAttempts+1, attempts)
}

func TestAdminCardServiceGenerateCardBatchHonorsContextCancellation(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	service := NewAdminCardService(db)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false

	result, err := service.GenerateCardBatch(AdminCardBatchInput{
		AppID: "app-batch", Type: "month", Count: 1, Context: ctx,
		CodeGenerator: func(string) (string, error) {
			called = true
			return "SHOULD-NOT-BE-GENERATED", nil
		},
	})

	require.Nil(t, result)
	require.ErrorIs(t, err, context.Canceled)
	require.False(t, called)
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
