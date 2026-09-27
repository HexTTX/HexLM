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
	"sync"
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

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
