/******************************************************************************
 *  File: internal/services/client_auth_coverage_edge_test.go
 *  Description: Coverage tests for client auth service context and counters
 ******************************************************************************/

package services

import (
	"context"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestClientAuthServiceContextAndRegistrationCount(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	require.Same(t, service, service.WithContext(nil)) //nolint:staticcheck // verifies nil context preserves the base service

	derived := service.WithContext(context.Background())
	require.NotSame(t, service, derived)
	require.NotSame(t, service.db, derived.db)

	since := time.Date(2026, 8, 24, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.RegisterLog{
		{AppID: "registration-count-app", IP: "198.51.100.20", Status: "success", CreatedAt: since.Add(time.Minute)},
		{AppID: "registration-count-app", IP: "198.51.100.20", Status: "failed", CreatedAt: since.Add(2 * time.Minute)},
		{AppID: "registration-count-app", IP: "198.51.100.21", Status: "success", CreatedAt: since.Add(3 * time.Minute)},
		{AppID: "other-app", IP: "198.51.100.20", Status: "success", CreatedAt: since.Add(4 * time.Minute)},
		{AppID: "registration-count-app", IP: "198.51.100.20", Status: "success", CreatedAt: since.Add(-time.Minute)},
	}).Error)

	count, err := service.CountSuccessfulRegistrationsByIP("registration-count-app", "198.51.100.20", since)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
}
