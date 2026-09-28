/******************************************************************************
 *  File: internal/services/client_auth_service_test.go
 *  Description: Unit tests for client_auth_service module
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
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const sec016MySQLDSNEnv = "HEXLM_SEC016_MYSQL_DSN"

type sec016MySQLTestDBs struct {
	first  *gorm.DB
	second *gorm.DB
}

type sec016SQLCaptureLogger struct {
	logger.Interface
	sql string
}

func (l *sec016SQLCaptureLogger) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	l.sql, _ = fc()
}

func setupSEC016MySQLTestDBs(t *testing.T) sec016MySQLTestDBs {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv(sec016MySQLDSNEnv))
	if dsn == "" {
		t.Skipf("%s is required for MySQL concurrency coverage", sec016MySQLDSNEnv)
	}

	open := func() *gorm.DB {
		db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
		require.NoError(t, err)
		return db
	}
	first := open()
	second := open()
	require.NoError(t, first.AutoMigrate(&models.LicenseUser{}, &models.Session{}))

	for _, db := range []*gorm.DB{first, second} {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		t.Cleanup(func() {
			_ = sqlDB.Close()
		})
	}

	return sec016MySQLTestDBs{first: first, second: second}
}

func mustEncodeCredentialVerifier(t *testing.T, kind, credential string) string {
	t.Helper()

	encoded, err := kit.EncodeCredentialVerifier(kind, credential)
	require.NoError(t, err)
	return encoded
}

func mustCreateCredentialVerifier(t *testing.T, credential string) (string, string) {
	t.Helper()

	salt, verifier, err := kit.NewCredentialVerifier(credential)
	require.NoError(t, err)
	return salt, verifier
}

type blockingSetCache struct {
	recordingCache
	started     chan struct{}
	release     chan struct{}
	startedOnce sync.Once
	releaseOnce sync.Once
}

func (c *blockingSetCache) Set(key string, value string, expiration time.Duration) error {
	c.startedOnce.Do(func() { close(c.started) })
	<-c.release
	return c.recordingCache.Set(key, value, expiration)
}

func TestSEC016MySQLBatchCleanupLocksUsersInStableOrder(t *testing.T) {
	dbs := setupSEC016MySQLTestDBs(t)
	firstUser := &models.LicenseUser{UserID: "user-sec016-order-a", AppID: "app-sec016-order", Username: "sec016_order_a", Status: models.UserStatusActive}
	secondUser := &models.LicenseUser{UserID: "user-sec016-order-b", AppID: firstUser.AppID, Username: "sec016_order_b", Status: models.UserStatusActive}
	for _, user := range []*models.LicenseUser{firstUser, secondUser} {
		require.NoError(t, dbs.first.Unscoped().Where("user_id = ?", user.UserID).Delete(&models.LicenseUser{}).Error)
		require.NoError(t, dbs.first.Create(user).Error)
	}
	t.Cleanup(func() {
		for _, user := range []*models.LicenseUser{firstUser, secondUser} {
			require.NoError(t, dbs.first.Unscoped().Where("user_id = ?", user.UserID).Delete(&models.LicenseUser{}).Error)
		}
	})

	capture := &sec016SQLCaptureLogger{Interface: logger.Default}
	require.NoError(t, dbs.first.Session(&gorm.Session{Logger: capture}).Transaction(func(tx *gorm.DB) error {
		return lockLicenseUsersBeforeSessionMutation(tx, "user_id IN ?", []string{secondUser.UserID, firstUser.UserID})
	}))
	sql := strings.ToUpper(capture.sql)
	require.Contains(t, sql, "ORDER BY USER_ID ASC")
	require.Contains(t, sql, "FOR UPDATE")
}
