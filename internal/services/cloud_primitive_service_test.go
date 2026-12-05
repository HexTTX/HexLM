package services

import (
	"fmt"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/stretchr/testify/require"
)

// useCloudLimits runs one test on the default configuration with change applied.
func useCloudLimits(t *testing.T, change func(cfg *config.Config)) {
	t.Helper()
	previous := config.ConfigData
	cfg := config.DefaultConfig()
	change(cfg)
	config.ConfigData = cfg
	t.Cleanup(func() { config.ConfigData = previous })
}

func TestAVaultEntryOpensOnlyForTheIdentityItWasSealedFor(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	cloud := NewCloudPrimitiveService(db)
	require.NoError(t, cloud.StoreCred("line-1", "alice", "webdav", map[string]string{"password": "dav-secret"}, identityTestNow))

	// A row moved to another identity, as a database edit would, must not hand its fields over.
	require.NoError(t, db.Model(&models.CredHostEntry{}).Where("end_user_id = ?", "alice").Update("end_user_id", "mallory").Error)
	_, err := cloud.FetchCred("line-1", "mallory", "webdav")
	require.Error(t, err)
	fields, err := cloud.FetchCred("line-1", "alice", "webdav")
	require.NoError(t, err)
	require.Nil(t, fields)
}

func TestTheVaultCapRefusesNewEntriesButNotRewrites(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	cloud := NewCloudPrimitiveService(db)
	useCloudLimits(t, func(cfg *config.Config) {
		cfg.CredHost.MaxEntries, cfg.CredHost.MaxFields, cfg.CredHost.MaxEntryBytes = 1, 2, 32
	})
	require.NoError(t, cloud.StoreCred("line-1", "alice", "a", map[string]string{"user": "u"}, identityTestNow))
	require.ErrorIs(t, cloud.StoreCred("line-1", "alice", "b", map[string]string{"user": "u"}, identityTestNow), ErrCloudQuotaFull)
	require.NoError(t, cloud.StoreCred("line-1", "alice", "a", map[string]string{"user": "v"}, identityTestNow))
	require.ErrorIs(t, cloud.StoreCred("line-1", "alice", "a", map[string]string{"a": "1", "b": "2", "c": "3"}, identityTestNow), ErrCloudDataTooLarge)
	require.ErrorIs(t, cloud.StoreCred("line-1", "alice", "a", map[string]string{"user": "a value far longer than thirty-two bytes"}, identityTestNow), ErrCloudDataTooLarge)
	require.ErrorIs(t, cloud.StoreCred("line-1", "alice", "a", map[string]string{"": "x"}, identityTestNow), ErrCloudKeyInvalid)
	require.ErrorIs(t, cloud.StoreCred("line-1", "alice", "bad\nkey", map[string]string{"user": "u"}, identityTestNow), ErrCloudKeyInvalid)
}

func TestTheEventTypeCapCountsTheLastThirtyDaysReadBackFromTheTable(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	now := identityTestNow
	require.NoError(t, db.Create(&[]models.TelemetryEvent{
		{EventID: "e-1", AppID: "line-1", EndUserID: "alice", EventType: "recent", Extra: "{}", OccurredAt: now, IngestedAt: now.Add(-29 * 24 * time.Hour)},
		{EventID: "e-2", AppID: "line-1", EndUserID: "alice", EventType: "stale", Extra: "{}", OccurredAt: now, IngestedAt: now.Add(-31 * 24 * time.Hour)},
	}).Error)

	types := &telemetryTypeSet{lines: map[string]map[string]time.Time{}}
	require.False(t, types.admit(db, "line-1", "new", 1, now), "the type used 29 days ago still counts")
	require.True(t, types.admit(db, "line-1", "recent", 1, now), "a type already counted is always taken")
	// Two days on, the recent type has left the window: its time was read back from the table.
	fresh := &telemetryTypeSet{lines: map[string]map[string]time.Time{}}
	require.True(t, fresh.admit(db, "line-1", "new", 1, now.Add(2*24*time.Hour)))
}

func TestTelemetryIsSweptByWhenItWasTakenIn(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	now := identityTestNow
	require.NoError(t, db.Create(&[]models.TelemetryEvent{
		{EventID: "old", AppID: "line-1", EndUserID: "alice", EventType: "start", Extra: "{}", OccurredAt: now, IngestedAt: now.Add(-91 * 24 * time.Hour)},
		{EventID: "kept", AppID: "line-1", EndUserID: "alice", EventType: "start", Extra: "{}", OccurredAt: now.Add(-200 * 24 * time.Hour), IngestedAt: now.Add(-89 * 24 * time.Hour)},
	}).Error)
	deleted, err := NewTelemetryService(db).SweepTelemetry(now)
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)
	var left []string
	require.NoError(t, db.Model(&models.TelemetryEvent{}).Pluck("event_id", &left).Error)
	require.Equal(t, []string{"kept"}, left)
}

func TestErasureTakesTheIdentitysCloudDataAndLeavesTheLines(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	identity := newOAuthIdentity(t, db, "line-1")
	id := identity.EndUser.EndUserID
	cloud := NewCloudPrimitiveService(db)
	require.NoError(t, db.Create(&models.CloudVarEntry{
		EntryID: "line-banner", AppID: "line-1", Scope: models.CloudVarScopeLine, Key: "banner", Value: "hello", CreatedAt: identityTestNow, UpdatedAt: identityTestNow,
	}).Error)
	require.NoError(t, cloud.StoreVar("line-1", id, "theme", "dark", identityTestNow))
	require.NoError(t, cloud.StoreCred("line-1", id, "webdav", map[string]string{"user": "u"}, identityTestNow))
	NewTelemetryService(db).Ingest("line-1", id, []TelemetryInput{{EventType: "start"}}, identityTestNow)

	require.NoError(t, NewIdentityService(db).Erase("line-1", id, identityTestNow))
	for name, model := range map[string]any{"cloud_var_entries": &models.CloudVarEntry{}, "cred_host_entries": &models.CredHostEntry{}, "telemetry_events": &models.TelemetryEvent{}} {
		var count int64
		require.NoError(t, db.Model(model).Where("end_user_id = ?", id).Count(&count).Error, name)
		require.Zero(t, count, name)
	}
	var lineKeys int64
	require.NoError(t, db.Model(&models.CloudVarEntry{}).Where("scope = ?", models.CloudVarScopeLine).Count(&lineKeys).Error)
	require.EqualValues(t, 1, lineKeys)
}

func TestCloudVarAndCredStoreLockIdentityRowAndHoldQuotaUnderConcurrency(t *testing.T) {
	db := openConcurrentIdentityTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	alice := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	cloud := NewCloudPrimitiveService(db)
	useCloudLimits(t, func(cfg *config.Config) {
		cfg.CloudVar.MaxUserKeys = 2
		cfg.CredHost.MaxEntries = 2
	})
	locks := recordUpdateLocks(t, db)

	varOutcomes := runConcurrently(5, func(i int) error {
		return cloud.StoreVar("line-1", alice, fmt.Sprintf("k-%d", i), "val", identityTestNow)
	})
	require.Equal(t, 2, varOutcomes[nil])
	require.Equal(t, 3, varOutcomes[ErrCloudQuotaFull])

	credOutcomes := runConcurrently(5, func(i int) error {
		return cloud.StoreCred("line-1", alice, fmt.Sprintf("c-%d", i), map[string]string{"u": "p"}, identityTestNow)
	})
	require.Equal(t, 2, credOutcomes[nil])
	require.Equal(t, 3, credOutcomes[ErrCloudQuotaFull])

	require.Contains(t, locks(), (models.EndUser{}).TableName())
}

func TestTelemetryQueriesHandleMixedTimezoneOffsetsOnSQLite(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewTelemetryService(db)
	bizLoc := biztime.GetBizLocation()

	// 2026-10-01 02:30+08:00 == 2026-09-30 18:30:00Z.
	// TelemetrySince(1, now) must return 2026-09-30 16:00:00Z (UTC) and include events stored
	// with either +00:00 or +08:00 offsets inside Beijing 00:00-08:00.
	nowBiz := time.Date(2026, 10, 1, 2, 30, 0, 0, bizLoc)
	since := TelemetrySince(1, nowBiz)
	require.NotNil(t, since)
	require.Equal(t, time.UTC, since.Location())
	require.Equal(t, time.Date(2026, 9, 30, 16, 0, 0, 0, time.UTC), *since)

	inWindowUTC := time.Date(2026, 9, 30, 17, 0, 0, 0, time.UTC)     // 2026-10-01 01:00+08:00 (newer)
	inWindowBiz := time.Date(2026, 10, 1, 0, 30, 0, 0, bizLoc)       // 2026-09-30 16:30:00Z   (older)
	beforeWindowBiz := time.Date(2026, 9, 30, 23, 30, 0, 0, bizLoc)  // 2026-09-30 15:30:00Z   (yesterday)
	retentionCutoff := nowBiz.Add(-config.GetTelemetryRetention())
	expiredBiz := retentionCutoff.Add(-time.Hour).In(bizLoc)
	expiredUTC := retentionCutoff.Add(-2 * time.Hour).UTC()

	require.NoError(t, db.Create(&[]models.TelemetryEvent{
		{EventID: "ev-utc-newer", AppID: "line-1", EndUserID: "alice", EventType: "open", Extra: "{}", OccurredAt: inWindowUTC, IngestedAt: inWindowUTC},
		{EventID: "ev-biz-older", AppID: "line-1", EndUserID: "bob", EventType: "open", Extra: "{}", OccurredAt: inWindowBiz, IngestedAt: inWindowBiz},
		{EventID: "ev-yesterday", AppID: "line-1", EndUserID: "alice", EventType: "yesterday", Extra: "{}", OccurredAt: beforeWindowBiz, IngestedAt: beforeWindowBiz},
		{EventID: "ev-expired-biz", AppID: "line-1", EndUserID: "alice", EventType: "ancient", Extra: "{}", OccurredAt: expiredBiz, IngestedAt: expiredBiz},
		{EventID: "ev-expired-utc", AppID: "line-1", EndUserID: "alice", EventType: "ancient2", Extra: "{}", OccurredAt: expiredUTC, IngestedAt: expiredUTC},
	}).Error)

	total, items, err := service.TelemetrySummary("line-1", since)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, items, 1)
	require.Equal(t, "open", items[0].EventType)
	require.EqualValues(t, 2, items[0].Events)
	require.EqualValues(t, 2, items[0].Users)

	// Paginate across the two mixed-offset events in chronological order (newest first).
	page1, cursor, err := service.TelemetryEvents(TelemetryEventFilter{AppID: "line-1", Since: since, Limit: 1})
	require.NoError(t, err)
	require.Len(t, page1, 1)
	require.Equal(t, "ev-utc-newer", page1[0].EventID)
	require.NotEmpty(t, cursor)

	page2, cursor2, err := service.TelemetryEvents(TelemetryEventFilter{AppID: "line-1", Since: since, Cursor: cursor, Limit: 1})
	require.NoError(t, err)
	require.Len(t, page2, 1)
	require.Equal(t, "ev-biz-older", page2[0].EventID)
	require.Empty(t, cursor2)

	// loadTelemetryTypes with a +08:00 now must still find both +00:00 and +08:00 recent types.
	types := loadTelemetryTypes(db, "line-1", nowBiz)
	require.Contains(t, types, "open")
	require.Contains(t, types, "yesterday")
	require.NotContains(t, types, "ancient")

	// SweepTelemetry with a +08:00 now must delete both expired +08:00 and +00:00 events only.
	deleted, err := service.SweepTelemetry(nowBiz)
	require.NoError(t, err)
	require.EqualValues(t, 2, deleted)
	var kept int64
	require.NoError(t, db.Model(&models.TelemetryEvent{}).Count(&kept).Error)
	require.EqualValues(t, 3, kept)
}
