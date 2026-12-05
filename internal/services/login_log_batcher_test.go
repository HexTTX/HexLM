package services

import (
	"context"
	"strconv"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestLoginLogBatcherFlushesAndDrainsOnStop(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.LoginLog{}))

	previousDB := core.ActiveDB()
	core.SetActiveDB(db)
	t.Cleanup(func() {
		StopLoginLogBatcher()
		_ = WaitLoginLogBatcher(context.Background())
		core.SetActiveDB(previousDB)
	})

	StartLoginLogBatcher()
	for i := range 40 {
		require.NoError(t, RecordLoginLog(db, models.LoginLog{
			AppID:       "app-batch",
			UserID:      "u-" + strconv.Itoa(i),
			LoginMethod: "account",
			Status:      "success",
		}))
	}

	StopLoginLogBatcher()
	require.NoError(t, WaitLoginLogBatcher(context.Background()))

	var count int64
	require.NoError(t, db.Model(&models.LoginLog{}).Where("app_id = ?", "app-batch").Count(&count).Error)
	require.EqualValues(t, 40, count)

	// Once stopped, RecordLoginLog falls back to synchronous insertion immediately.
	require.NoError(t, RecordLoginLog(db, models.LoginLog{
		AppID:       "app-batch",
		UserID:      "u-sync",
		LoginMethod: "account",
		Status:      "success",
	}))
	require.NoError(t, db.Model(&models.LoginLog{}).Where("app_id = ?", "app-batch").Count(&count).Error)
	require.EqualValues(t, 41, count)
}

func TestRecordTerminalPresenceUpdatesLastSeenAndActiveDayTogether(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.EndUser{}, &models.ActiveDay{}))

	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.EndUser{
		EndUserID: "user-presence",
		AppID:     "app-presence",
		Mode:      models.EndUserModeAccount,
		CreatedAt: now.Add(-time.Hour),
	}).Error)

	require.NoError(t, RecordTerminalPresence(context.Background(), db, "app-presence", "user-presence", now))

	var user models.EndUser
	require.NoError(t, db.Where("end_user_id = ?", "user-presence").Take(&user).Error)
	require.NotNil(t, user.LastSeenAt)
	require.True(t, user.LastSeenAt.Equal(now))

	var activeCount int64
	require.NoError(t, db.Model(&models.ActiveDay{}).Where("end_user_id = ?", "user-presence").Count(&activeCount).Error)
	require.EqualValues(t, 1, activeCount)

	// Second call same day updates last_seen_at without failing on duplicate active_days.
	later := now.Add(5 * time.Minute)
	require.NoError(t, RecordTerminalPresence(context.Background(), db, "app-presence", "user-presence", later))
	require.NoError(t, db.Where("end_user_id = ?", "user-presence").Take(&user).Error)
	require.True(t, user.LastSeenAt.Equal(later))
}
