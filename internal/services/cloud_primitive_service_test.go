package services

import (
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"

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
