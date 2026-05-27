package services

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSystemHealthServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	return db
}

func TestSystemHealthServiceNilDB(t *testing.T) {
	service := NewSystemHealthService(nil)

	require.Equal(t, SystemHealthStatusOutage, service.GetDatabaseStatus())
	latency, healthy := service.MeasureDBLatency()
	require.Equal(t, SystemHealthFailedLatency, latency)
	require.False(t, healthy)
}

func TestSystemHealthServicePingSuccess(t *testing.T) {
	db := setupSystemHealthServiceTestDB(t)
	service := NewSystemHealthService(db)

	require.Equal(t, SystemHealthStatusOperational, service.GetDatabaseStatus())
	latency, healthy := service.MeasureDBLatency()
	require.True(t, healthy)
	require.GreaterOrEqual(t, latency, 1)
}

func TestSystemHealthServicePingFailure(t *testing.T) {
	db := setupSystemHealthServiceTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	service := NewSystemHealthService(db)

	require.Equal(t, SystemHealthStatusDegraded, service.GetDatabaseStatus())
	latency, healthy := service.MeasureDBLatency()
	require.Equal(t, SystemHealthFailedLatency, latency)
	require.False(t, healthy)
}
