/******************************************************************************
 *  File: internal/services/cloud_push_test.go
 *  Description: Unit tests for cloud_push module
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
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type cloudPushAlertCapture struct {
	mu       sync.Mutex
	payloads []alert.Payload
}

func (c *cloudPushAlertCapture) Send(payload alert.Payload) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.payloads = append(c.payloads, payload)
	return nil
}

func setupCloudPushTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	previousBaseLogger := kit.Logger
	previousLogger := kit.SugaredLogger
	nopLogger := zap.NewNop()
	kit.Logger = nopLogger
	kit.SugaredLogger = nopLogger.Sugar()
	t.Cleanup(func() {
		if previousBaseLogger != nil {
			kit.Logger = previousBaseLogger
		}
		if previousLogger != nil {
			kit.SugaredLogger = previousLogger
		}
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.CloudPush{},
		&models.EndUser{},
		&models.EnforcementRecord{},
		&models.Session{},
		&models.Device{},
		&models.ReissueCredential{},
	))

	return db
}

func TestCloudPushDispatchServiceDispatchCloudPushByID(t *testing.T) {
	db := setupCloudPushTestDB(t)
	service := NewCloudPushDispatchService(db)

	now := time.Now()
	require.NoError(t, db.Create(&[]models.EndUser{
		{EndUserID: "user-1", AppID: "app-1", Mode: models.EndUserModeAccount, CreatedAt: now},
		{EndUserID: "user-held", AppID: "app-1", Mode: models.EndUserModeAccount, CreatedAt: now},
	}).Error)
	_, err := NewEnforcementService(db).Hold("app-1", "user-held", now)
	require.NoError(t, err)

	push := models.CloudPush{
		ID:         "push-1",
		AppID:      "app-1",
		UserID:     "admin-1",
		Title:      "hello",
		TargetType: "all",
		Status:     models.CloudPushStatusPending,
	}
	require.NoError(t, db.Create(&push).Error)

	targetCount, err := service.DispatchCloudPushByID(push.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, targetCount)

	var updated models.CloudPush
	require.NoError(t, db.First(&updated, "id = ?", push.ID).Error)
	require.Equal(t, models.CloudPushStatusSent, updated.Status)
	require.Equal(t, 1, updated.TotalCount)
	require.Equal(t, 1, updated.SuccessCount)
	require.NotNil(t, updated.SentAt)
}

func TestCloudPushDispatchServiceKeepsPendingWhenTargetCountQueryFails(t *testing.T) {
	for _, test := range []struct {
		name        string
		targetType  string
		targetValue string
		table       string
	}{
		{name: "all users", targetType: CloudPushTargetAll, table: (&models.EndUser{}).TableName()},
		{name: "devices", targetType: CloudPushTargetDevice, targetValue: "device-1", table: (&models.ReissueCredential{}).TableName()},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := setupCloudPushTestDB(t)
			service := NewCloudPushDispatchService(db)
			push := &models.CloudPush{
				ID:          "push-target-count-error",
				AppID:       "app-1",
				UserID:      "admin-1",
				Title:       "target count error",
				TargetType:  test.targetType,
				TargetValue: test.targetValue,
				Status:      models.CloudPushStatusPending,
			}
			require.NoError(t, db.Create(push).Error)

			injectedErr := errors.New("target count query failed")
			callbackName := "test:cloud-push-target-count-" + test.targetType
			require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
				if tx.Statement.Table == test.table {
					_ = tx.AddError(injectedErr)
				}
			}))

			_, err := service.DispatchCloudPushByID(push.ID)

			require.NoError(t, db.Callback().Query().Remove(callbackName))
			require.ErrorIs(t, err, injectedErr)
			var stored models.CloudPush
			require.NoError(t, db.First(&stored, "id = ?", push.ID).Error)
			require.Equal(t, models.CloudPushStatusPending, stored.Status)
			require.Zero(t, stored.TotalCount)
			require.Zero(t, stored.SuccessCount)
			require.Nil(t, stored.SentAt)
		})
	}
}

func TestCloudPushDispatchServiceRejectsUnsupportedTargetWithoutSending(t *testing.T) {
	db := setupCloudPushTestDB(t)
	service := NewCloudPushDispatchService(db)
	push := &models.CloudPush{
		ID:          "push-unsupported-target",
		AppID:       "app-1",
		UserID:      "admin-1",
		Title:       "unsupported target",
		TargetType:  "tag",
		TargetValue: "vip",
		Status:      models.CloudPushStatusPending,
	}
	require.NoError(t, db.Create(push).Error)

	_, err := service.DispatchCloudPushByID(push.ID)

	require.ErrorIs(t, err, ErrCloudPushTargetUnsupported)
	var stored models.CloudPush
	require.NoError(t, db.First(&stored, "id = ?", push.ID).Error)
	require.Equal(t, models.CloudPushStatusFailed, stored.Status)
	require.Equal(t, CloudPushFailureReasonUnsupportedTargetType, stored.FailureReason)
	require.Zero(t, stored.TotalCount)
	require.Zero(t, stored.SuccessCount)
	require.Nil(t, stored.SentAt)
}

func TestValidateCloudPushTargetRejectsDelimiterOnlyIdentifiers(t *testing.T) {
	for _, targetType := range []string{CloudPushTargetUser, CloudPushTargetDevice} {
		t.Run(targetType, func(t *testing.T) {
			err := ValidateCloudPushTarget(&models.CloudPush{
				TargetType:  targetType,
				TargetValue: " , \t , ",
			})

			require.ErrorIs(t, err, ErrCloudPushTargetInvalid)
		})
	}
}

func TestCloudPushDispatchServiceProcessDueCloudPushes(t *testing.T) {
	db := setupCloudPushTestDB(t)
	service := NewCloudPushDispatchService(db)

	past := time.Now().Add(-time.Minute)
	future := time.Now().Add(time.Hour)

	require.NoError(t, db.Create(&models.CloudPush{
		ID:          "push-due",
		AppID:       "app-1",
		UserID:      "admin-1",
		Title:       "due",
		TargetType:  "user",
		TargetValue: "user-1,user-2",
		Status:      models.CloudPushStatusPending,
		ScheduledAt: &past,
	}).Error)

	require.NoError(t, db.Create(&models.CloudPush{
		ID:          "push-future",
		AppID:       "app-1",
		UserID:      "admin-1",
		Title:       "future",
		TargetType:  "user",
		TargetValue: "user-3",
		Status:      models.CloudPushStatusPending,
		ScheduledAt: &future,
	}).Error)

	require.NoError(t, service.ProcessDueCloudPushes())

	var due models.CloudPush
	require.NoError(t, db.First(&due, "id = ?", "push-due").Error)
	require.Equal(t, models.CloudPushStatusSent, due.Status)
	require.Equal(t, 2, due.TotalCount)
	require.Equal(t, 2, due.SuccessCount)

	var scheduled models.CloudPush
	require.NoError(t, db.First(&scheduled, "id = ?", "push-future").Error)
	require.Equal(t, models.CloudPushStatusPending, scheduled.Status)
	require.Nil(t, scheduled.SentAt)
}

func TestCloudPushDispatchServiceProcessDueCloudPushesReturnsDispatchErrors(t *testing.T) {
	db := setupCloudPushTestDB(t)
	service := NewCloudPushDispatchService(db)
	past := time.Now().Add(-time.Minute)
	require.NoError(t, db.Create(&models.CloudPush{
		ID: "push-due-count-error", AppID: "app-1", UserID: "admin-1", Title: "due error",
		TargetType: CloudPushTargetAll, Status: models.CloudPushStatusPending, ScheduledAt: &past,
	}).Error)
	injectedErr := errors.New("scheduled target count failed")
	callbackName := "test:cloud-push-process-due-error"
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table == (&models.EndUser{}).TableName() {
			_ = tx.AddError(injectedErr)
		}
	}))
	t.Cleanup(func() { _ = db.Callback().Query().Remove(callbackName) })

	require.ErrorIs(t, service.ProcessDueCloudPushes(), injectedErr)
}

func TestCloudPushDispatchServiceDeduplicatesUserTargets(t *testing.T) {
	db := setupCloudPushTestDB(t)
	service := NewCloudPushDispatchService(db)
	push := &models.CloudPush{
		ID: "push-duplicate-users", AppID: "app-1", UserID: "admin-1", Title: "duplicate users",
		TargetType: CloudPushTargetUser, TargetValue: "user-1, user-1,user-2", Status: models.CloudPushStatusPending,
	}
	require.NoError(t, db.Create(push).Error)

	targetCount, err := service.DispatchCloudPushByID(push.ID)
	require.NoError(t, err)
	require.EqualValues(t, 2, targetCount)
	var stored models.CloudPush
	require.NoError(t, db.First(&stored, "id = ?", push.ID).Error)
	require.Equal(t, 2, stored.TotalCount)
}

func TestCloudPushDispatchServiceDispatchCloudPushByIDInvalidStatus(t *testing.T) {
	db := setupCloudPushTestDB(t)
	service := NewCloudPushDispatchService(db)
	push := models.CloudPush{
		ID:         "push-sent",
		AppID:      "app-1",
		UserID:     "admin-1",
		Title:      "sent",
		TargetType: "user",
		Status:     models.CloudPushStatusSent,
	}
	require.NoError(t, db.Create(&push).Error)

	_, err := service.DispatchCloudPushByID(push.ID)
	require.True(t, errors.Is(err, ErrCloudPushStatusInvalid))
}

func TestCloudPushDispatchServiceDispatchCloudPushByIDNotFound(t *testing.T) {
	db := setupCloudPushTestDB(t)
	service := NewCloudPushDispatchService(db)

	_, err := service.DispatchCloudPushByID("missing-push")
	require.True(t, errors.Is(err, ErrCloudPushNotFound))
}

func TestCloudPushSchedulerHandlePanicSendsAlert(t *testing.T) {
	capture := &cloudPushAlertCapture{}
	restore := alert.SetSenderForTest(capture)
	t.Cleanup(func() {
		restore()
		alert.ResetForTest()
	})

	(&CloudPushScheduler{}).handlePanic("boom")

	require.Eventually(t, func() bool {
		capture.mu.Lock()
		defer capture.mu.Unlock()
		return len(capture.payloads) == 1 && capture.payloads[0].Title == "cloud push scheduler panic"
	}, time.Second, 2*time.Millisecond)
}

func TestCloudPushSchedulerCancelsOwnedContextOnStop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ticker := time.NewTicker(time.Hour)
	scheduler := &CloudPushScheduler{
		ticker:   ticker,
		stopChan: make(chan struct{}),
		ctx:      ctx,
		cancel:   cancel,
	}

	done := make(chan struct{})
	go func() {
		scheduler.run()
		close(done)
	}()

	close(scheduler.stopChan)
	require.Eventually(t, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	}, time.Second, time.Millisecond)
	require.ErrorIs(t, ctx.Err(), context.Canceled)
}
