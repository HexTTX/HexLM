package services

import (
	"fmt"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestAuthServiceCreateAdminSessionSupersedesSameBrowserAndKeepsOtherDevices(t *testing.T) {
	db := setupAuthServiceTestDB(t)
	service := NewAuthService(db)
	now := time.Now()

	require.NoError(t, db.Create(&[]models.Session{
		{
			SessionID: "sess-old-cookie", AppID: models.AdminConsoleAppID, UserID: "admin-1",
			SessionToken: "tok-old-cookie", Status: models.SessionStatusOnline,
			IP: "10.0.0.1", UserAgent: "Chrome/120", LastHeartbeatAt: now,
		},
		{
			SessionID: "sess-same-ua", AppID: models.AdminConsoleAppID, UserID: "admin-1",
			SessionToken: "tok-same-ua", Status: models.SessionStatusOnline,
			IP: "10.0.0.2", UserAgent: "Chrome/130", LastHeartbeatAt: now,
		},
		{
			SessionID: "sess-other-device", AppID: models.AdminConsoleAppID, UserID: "admin-1",
			SessionToken: "tok-other-device", Status: models.SessionStatusOnline,
			IP: "10.0.0.99", UserAgent: "Firefox/130", LastHeartbeatAt: now,
		},
		{
			SessionID: "sess-client", AppID: "app-1", UserID: "admin-1",
			SessionToken: "tok-client", Status: models.SessionStatusOnline,
			IP: "10.0.0.2", UserAgent: "Chrome/130", LastHeartbeatAt: now,
		},
	}).Error)

	err := service.CreateAdminSessionWithSupersede("admin-1", "tok-new", "tok-old-cookie", "10.0.0.2", "Chrome/130")
	require.NoError(t, err)

	var adminSessions []models.Session
	require.NoError(t, db.Where("app_id = ? AND user_id = ?", models.AdminConsoleAppID, "admin-1").Find(&adminSessions).Error)
	tokens := make([]string, 0, len(adminSessions))
	for _, s := range adminSessions {
		tokens = append(tokens, s.SessionToken)
	}
	require.ElementsMatch(t, []string{"tok-new", "tok-other-device"}, tokens,
		"re-login should remove superseded cookie and duplicate IP+UA session while keeping other devices online")

	var clientCount int64
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ? AND session_token = ?", "app-1", "tok-client").Count(&clientCount).Error)
	require.Equal(t, int64(1), clientCount)
}

func TestCleanupAdminSessionsExpiresStaleAndPrunesOfflineHistory(t *testing.T) {
	db := setupAuthServiceTestDB(t)
	now := time.Now().UTC().Truncate(time.Second)

	// One active online session, one stale online session (>7d), one offline older than retention (>7d),
	// and 12 recent offline sessions (so 2 oldest should be pruned by the per-user cap of 10).
	rows := []models.Session{
		{
			SessionID: "online-fresh", AppID: models.AdminConsoleAppID, UserID: "admin-clean",
			SessionToken: "tok-online-fresh", Status: models.SessionStatusOnline,
			LastHeartbeatAt: now.Add(-time.Hour), CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour),
		},
		{
			SessionID: "online-stale", AppID: models.AdminConsoleAppID, UserID: "admin-clean",
			SessionToken: "tok-online-stale", Status: models.SessionStatusOnline,
			LastHeartbeatAt: now.Add(-8 * 24 * time.Hour), CreatedAt: now.Add(-8 * 24 * time.Hour), UpdatedAt: now.Add(-8 * 24 * time.Hour),
		},
		{
			SessionID: "offline-ancient", AppID: models.AdminConsoleAppID, UserID: "admin-clean",
			SessionToken: "tok-offline-ancient", Status: models.SessionStatusOffline,
			LastHeartbeatAt: now.Add(-9 * 24 * time.Hour), CreatedAt: now.Add(-9 * 24 * time.Hour), UpdatedAt: now.Add(-9 * 24 * time.Hour),
		},
		{
			SessionID: "client-old", AppID: "app-1", UserID: "admin-clean",
			SessionToken: "tok-client-old", Status: models.SessionStatusOnline,
			LastHeartbeatAt: now.Add(-30 * 24 * time.Hour), CreatedAt: now.Add(-30 * 24 * time.Hour), UpdatedAt: now.Add(-30 * 24 * time.Hour),
		},
	}
	for i := 1; i <= 12; i++ {
		ts := now.Add(-time.Duration(i) * time.Hour)
		rows = append(rows, models.Session{
			SessionID: fmt.Sprintf("offline-%02d", i), AppID: models.AdminConsoleAppID, UserID: "admin-clean",
			SessionToken: fmt.Sprintf("tok-offline-%02d", i), Status: models.SessionStatusOffline,
			LastHeartbeatAt: ts, CreatedAt: ts, UpdatedAt: ts,
		})
	}
	require.NoError(t, db.Create(&rows).Error)

	result, err := CleanupAdminSessions(db, now)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Expired)
	// 1 ancient offline + (1 expired now + 12 recent offline - 10 cap = 3) = 4 pruned.
	require.Equal(t, int64(4), result.Pruned)

	var online []models.Session
	require.NoError(t, db.Where("app_id = ? AND user_id = ? AND status = ?", models.AdminConsoleAppID, "admin-clean", models.SessionStatusOnline).Find(&online).Error)
	require.Len(t, online, 1)
	require.Equal(t, "online-fresh", online[0].SessionID)

	var offline []models.Session
	require.NoError(t, db.Where("app_id = ? AND user_id = ? AND status = ?", models.AdminConsoleAppID, "admin-clean", models.SessionStatusOffline).Order("updated_at DESC").Find(&offline).Error)
	require.Len(t, offline, AdminSessionOfflineMaxPerUser)
	// The newly expired session has updated_at = now, followed by offline-01..offline-09.
	require.Equal(t, "online-stale", offline[0].SessionID)

	var clientCount int64
	require.NoError(t, db.Model(&models.Session{}).Where("session_id = ?", "client-old").Count(&clientCount).Error)
	require.Equal(t, int64(1), clientCount)
}

func TestRevokeAllAdminConsoleSessionsMarksOnlyAdminOnlineSessionsOffline(t *testing.T) {
	db := setupAuthServiceTestDB(t)
	now := time.Now()
	require.NoError(t, db.Create(&[]models.Session{
		{SessionID: "adm-1", AppID: models.AdminConsoleAppID, UserID: "u1", SessionToken: "t1", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "adm-2", AppID: models.AdminConsoleAppID, UserID: "u2", SessionToken: "t2", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "cli-1", AppID: "app-1", UserID: "u1", SessionToken: "t3", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
	}).Error)

	revoked, err := RevokeAllAdminConsoleSessions(db)
	require.NoError(t, err)
	require.Equal(t, int64(2), revoked)

	var adminOnline, clientOnline int64
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ? AND status = ?", models.AdminConsoleAppID, models.SessionStatusOnline).Count(&adminOnline).Error)
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ? AND status = ?", "app-1", models.SessionStatusOnline).Count(&clientOnline).Error)
	require.Zero(t, adminOnline)
	require.Equal(t, int64(1), clientOnline)
}
