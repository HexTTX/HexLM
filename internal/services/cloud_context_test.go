/******************************************************************************
 *  File: internal/services/cloud_context_test.go
 *  Description: Unit tests for cloud_context module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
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
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupCloudContextTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.CloudFunction{}))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestCloudServicesWithContextHonorCancellationWithoutMutatingSource(t *testing.T) {
	db := setupCloudContextTestDB(t)

	tests := []struct {
		name           string
		setup          func()
		withContext    func(context.Context) func() error
		verifyCanceled func()
		without        func() error
	}{
		{
			name:  "cloud management",
			setup: func() {},
			withContext: func(ctx context.Context) func() error {
				service := NewCloudManagementService(db)
				derived := service.WithContext(ctx)
				require.NotSame(t, service, derived)
				return func() error {
					return derived.CreateCloudFunction(&models.CloudFunction{ID: "derived-function", AppID: "app", UserID: "owner", Name: "derived"})
				}
			},
			verifyCanceled: func() {
				var count int64
				require.NoError(t, db.Model(&models.CloudFunction{}).Where("id = ?", "derived-function").Count(&count).Error)
				require.Zero(t, count)
			},
			without: func() error {
				return NewCloudManagementService(db).CreateCloudFunction(&models.CloudFunction{ID: "source-function", AppID: "app", UserID: "owner", Name: "source"})
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.setup()
			ctx, cancel := context.WithCancel(context.Background())
			derivedCall := test.withContext(ctx)
			cancel()

			require.ErrorIs(t, derivedCall(), context.Canceled)
			test.verifyCanceled()
			require.NoError(t, test.without())
		})
	}
}
