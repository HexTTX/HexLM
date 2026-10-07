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
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupCloudContextTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.FuncAccount{}, &models.FuncCredential{}))
	require.NoError(t, db.Create(&models.FuncAccount{AppID: "app", Provider: models.FuncProviderAliyun, KeyID: "LTAI5tContext", VendorKey: "sealed", RoleArn: "acs:ram::1234567890:role/hexlm", UpdatedAt: time.Now()}).Error)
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
			name:  "cloud functions",
			setup: func() {},
			withContext: func(ctx context.Context) func() error {
				service := NewFuncService(db)
				derived := service.WithContext(ctx)
				require.NotSame(t, service, derived)
				return func() error {
					_, err := derived.CreateFunction("app", FuncInput{FunctionID: "derived-function", Region: "cn-hangzhou", FunctionName: "derived"}, time.Now())
					return err
				}
			},
			verifyCanceled: func() {
				var count int64
				require.NoError(t, db.Model(&models.FuncCredential{}).Where("function_id = ?", "derived-function").Count(&count).Error)
				require.Zero(t, count)
			},
			without: func() error {
				_, err := NewFuncService(db).CreateFunction("app", FuncInput{FunctionID: "source-function", Region: "cn-hangzhou", FunctionName: "source"}, time.Now())
				return err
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
