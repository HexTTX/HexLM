/******************************************************************************
 *  File: internal/services/session_concurrency_edge_coverage_test.go
 *  Description: Behavioral coverage for transactional session concurrency policy edges
 ******************************************************************************/

package services

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newSessionCreationContext() *gin.Context {
	ctx := gin.CreateTestContextOnly(httptest.NewRecorder(), gin.New())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/client/login", nil)
	return ctx
}

func TestSessionServiceCreateSessionEnforcesSingleSignOn(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := &models.App{
		AppID:              "app-session-single-sign-on",
		AllowMultiInstance: false,
		AllowMultiDevice:   false,
		HeartbeatInterval:  60,
	}
	user := &models.LicenseUser{UserID: "user-session-single-sign-on", AppID: app.AppID, Username: "single_sign_on"}
	oldSession := &models.Session{
		SessionID:       "session-single-sign-on-old",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-single-sign-on-old",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-old",
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(oldSession).Error)

	newSession, err := service.CreateSession(user, app, newSessionCreationContext(), "device-new", "Windows")
	require.NoError(t, err)
	require.NotNil(t, newSession)

	var storedOld models.Session
	require.NoError(t, db.Where("session_id = ?", oldSession.SessionID).First(&storedOld).Error)
	require.Equal(t, models.SessionStatusOffline, storedOld.Status)
	var storedNew models.Session
	require.NoError(t, db.Where("session_id = ?", newSession.SessionID).First(&storedNew).Error)
	require.Equal(t, models.SessionStatusOnline, storedNew.Status)
}

func TestSessionServiceCreateSessionEvictsOldestDevice(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := &models.App{
		AppID:              "app-session-device-limit",
		AllowMultiInstance: true,
		AllowMultiDevice:   true,
		MaxInstances:       2,
		MaxDevices:         1,
		HeartbeatInterval:  60,
	}
	user := &models.LicenseUser{UserID: "user-session-device-limit", AppID: app.AppID, Username: "device_limit"}
	oldSession := &models.Session{
		SessionID:       "session-device-limit-old",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-device-limit-old",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-old",
		LastHeartbeatAt: time.Now().Add(-time.Minute),
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(oldSession).Error)

	newSession, err := service.CreateSession(user, app, newSessionCreationContext(), "device-new", "Linux")
	require.NoError(t, err)
	require.NotNil(t, newSession)

	var storedOld models.Session
	require.NoError(t, db.Where("session_id = ?", oldSession.SessionID).First(&storedOld).Error)
	require.Equal(t, models.SessionStatusOffline, storedOld.Status)
}

func TestSessionServiceCreateSessionEvictsOldestInstance(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := &models.App{
		AppID:              "app-session-instance-limit",
		AllowMultiInstance: true,
		AllowMultiDevice:   true,
		MaxInstances:       1,
		MaxDevices:         2,
		HeartbeatInterval:  60,
	}
	user := &models.LicenseUser{UserID: "user-session-instance-limit", AppID: app.AppID, Username: "instance_limit"}
	oldSession := &models.Session{
		SessionID:       "session-instance-limit-old",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-instance-limit-old",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-old",
		LastHeartbeatAt: time.Now().Add(-time.Minute),
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(oldSession).Error)

	newSession, err := service.CreateSession(user, app, newSessionCreationContext(), "device-new", "Linux")
	require.NoError(t, err)
	require.NotNil(t, newSession)

	var storedOld models.Session
	require.NoError(t, db.Where("session_id = ?", oldSession.SessionID).First(&storedOld).Error)
	require.Equal(t, models.SessionStatusOffline, storedOld.Status)
}

func TestSessionServiceCreateSessionRollsBackPolicyWhenInsertFails(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app := &models.App{
		AppID:              "app-session-create-rollback",
		AllowMultiInstance: false,
		AllowMultiDevice:   false,
		HeartbeatInterval:  60,
	}
	user := &models.LicenseUser{UserID: "user-session-create-rollback", AppID: app.AppID, Username: "create_rollback"}
	oldSession := &models.Session{
		SessionID:       "session-create-rollback-old",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-create-rollback-old",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-old",
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(oldSession).Error)

	insertErr := errors.New("session insert failed")
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("test:session_create_failure", func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "sessions" {
			_ = tx.AddError(insertErr)
		}
	}))

	created, err := service.CreateSession(user, app, newSessionCreationContext(), "device-new", "Linux")
	require.ErrorIs(t, err, insertErr)
	require.Nil(t, created)

	var storedOld models.Session
	require.NoError(t, db.Where("session_id = ?", oldSession.SessionID).First(&storedOld).Error)
	require.Equal(t, models.SessionStatusOnline, storedOld.Status)
	var sessionCount int64
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).Count(&sessionCount).Error)
	require.Equal(t, int64(1), sessionCount)
}
