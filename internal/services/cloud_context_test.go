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
	require.NoError(t, db.AutoMigrate(&models.CloudConfig{}, &models.CloudFunction{}, &models.CloudPush{}, &models.CloudPushReceipt{}))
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
					return derived.CreateCloudConfig(&models.CloudConfig{ID: "derived-config", AppID: "app", UserID: "owner", Key: "derived"})
				}
			},
			verifyCanceled: func() {
				var count int64
				require.NoError(t, db.Model(&models.CloudConfig{}).Where("id = ?", "derived-config").Count(&count).Error)
				require.Zero(t, count)
			},
			without: func() error {
				return NewCloudManagementService(db).CreateCloudConfig(&models.CloudConfig{ID: "source-config", AppID: "app", UserID: "owner", Key: "source"})
			},
		},
		{
			name: "cloud push dispatch",
			setup: func() {
				require.NoError(t, db.Create(&models.CloudPush{ID: "dispatch-push", AppID: "app", UserID: "owner", Title: "push", TargetType: "user", TargetValue: "user", Status: models.CloudPushStatusPending}).Error)
			},
			withContext: func(ctx context.Context) func() error {
				service := NewCloudPushDispatchService(db)
				derived := service.WithContext(ctx)
				require.NotSame(t, service, derived)
				return func() error {
					_, err := derived.DispatchCloudPushByID("dispatch-push")
					return err
				}
			},
			verifyCanceled: func() {
				var push models.CloudPush
				require.NoError(t, db.First(&push, "id = ?", "dispatch-push").Error)
				require.Equal(t, models.CloudPushStatusPending, push.Status)
			},
			without: func() error {
				_, err := NewCloudPushDispatchService(db).DispatchCloudPushByID("dispatch-push")
				return err
			},
		},
		{
			name: "client cloud push",
			setup: func() {
				require.NoError(t, db.Create(&models.CloudPush{ID: "client-push", AppID: "app", UserID: "owner", Title: "push", TargetType: "all", Status: models.CloudPushStatusSent}).Error)
			},
			withContext: func(ctx context.Context) func() error {
				service := NewClientCloudPushService(db)
				derived := service.WithContext(ctx)
				require.NotSame(t, service, derived)
				return func() error {
					_, err := derived.MarkRead(ClientCloudPushReadInput{AppID: "app", UserID: "user", PushID: "client-push"})
					return err
				}
			},
			verifyCanceled: func() {
				var count int64
				require.NoError(t, db.Model(&models.CloudPushReceipt{}).Where("push_id = ?", "client-push").Count(&count).Error)
				require.Zero(t, count)
			},
			without: func() error {
				_, err := NewClientCloudPushService(db).MarkRead(ClientCloudPushReadInput{AppID: "app", UserID: "user", PushID: "client-push"})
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
