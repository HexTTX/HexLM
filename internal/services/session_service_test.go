package services

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// recordingCache stands in for the shared cache and records the keys handlers delete.
type recordingCache struct {
	mu      sync.RWMutex
	deleted []string
	set     map[string]string
}

func (c *recordingCache) Get(key string) (string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.set != nil {
		if value, ok := c.set[key]; ok {
			return value, nil
		}
	}
	return "", errors.New("cache miss")
}

func (c *recordingCache) Set(key string, value string, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.set == nil {
		c.set = make(map[string]string)
	}
	c.set[key] = value
	return nil
}

func (c *recordingCache) Delete(key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.set != nil {
		delete(c.set, key)
	}
	c.deleted = append(c.deleted, key)
	return nil
}

func TestRecordingCacheSupportsConcurrentAccess(t *testing.T) {
	const workers = 8
	const iterations = 200

	cache := &recordingCache{}
	start := make(chan struct{})
	errs := make(chan error, workers)
	var workersWG sync.WaitGroup

	for worker := range workers {
		workersWG.Go(func() {
			<-start
			for iteration := range iterations {
				key := fmt.Sprintf("session-%d", iteration%4)
				if err := cache.Set(key, fmt.Sprintf("worker-%d", worker), time.Minute); err != nil {
					errs <- err
					return
				}
				_, _ = cache.Get(key)
				if err := cache.Delete(key); err != nil {
					errs <- err
					return
				}
			}
		})
	}

	close(start)
	workersWG.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	require.Len(t, cache.deleted, workers*iterations)
}

// useSessionStore gives the test an empty terminal session store.
func useSessionStore(t *testing.T) *termsession.MemoryStore {
	t.Helper()
	store := termsession.NewMemoryStore()
	t.Cleanup(termsession.SetDefault(store))
	return store
}

// addTestSession stores a session that last beat at lastSeen and is still alive at now.
func addTestSession(t *testing.T, store *termsession.MemoryStore, id, appID, endUserID string, lastSeen, now time.Time) {
	t.Helper()
	_, err := store.Create(termsession.Session{
		SessionID: id, AppID: appID, EndUserID: endUserID, ChainID: "chain-" + id, DeviceID: "device-" + id,
		IP: "10.0.0." + id[len(id)-1:], CreatedAt: lastSeen.Add(-time.Hour), LastSeenAt: lastSeen,
		ExpiresAt: now.Add(10 * time.Minute), HardExpiresAt: now.Add(24 * time.Hour),
	}, 0, lastSeen)
	require.NoError(t, err)
}

func setupSessionServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	oldDB, oldLogger := core.DB, kit.Logger
	t.Cleanup(func() {
		core.DB = oldDB
		kit.Logger = oldLogger
	})
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.EndUser{}, &models.Credential{}, &models.Version{}, &models.Device{}, &models.ReissueCredential{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.SeatGrant{}, &models.OrgProvider{}))
	core.DB = db
	kit.Logger = zap.NewNop()
	return db
}

func seedSessionIdentity(t *testing.T, db *gorm.DB, endUserID, appID, userName string) {
	t.Helper()
	require.NoError(t, db.Create(&models.EndUser{EndUserID: endUserID, AppID: appID, Mode: models.EndUserModeAccount, CreatedAt: time.Now()}).Error)
	credential := models.Credential{CredentialID: "cred-" + endUserID, EndUserID: endUserID, AppID: appID}
	if userName != "" {
		credential.UserName = &userName
	}
	require.NoError(t, db.Create(&credential).Error)
}

func TestSessionServiceListAdminSessionsFiltersAndPaginates(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	store := useSessionStore(t)
	now := time.Now()
	require.NoError(t, db.Create(&[]models.App{
		{AppID: "line-a", UserID: "owner", Name: "A", Status: "active"},
		{AppID: "line-b", UserID: "owner", Name: "B", Status: "active"},
		{AppID: "line-other", UserID: "someone-else", Name: "Other", Status: "active"},
	}).Error)
	require.NoError(t, db.Create(&models.Version{VersionID: "vr-aaaa-1111", AppID: "line-a", VersionNumber: "1.2.0",
		PublicKey: "hlmv1:x", PrivateKey: "sealed", VersionCode: 120, CreatedAt: now}).Error)
	seedSessionIdentity(t, db, "alice", "line-a", "alice")
	seedSessionIdentity(t, db, "bob", "line-b", "bob")
	seedSessionIdentity(t, db, "card-user", "line-a", "")
	seedSessionIdentity(t, db, "stranger", "line-other", "stranger")

	addTestSession(t, store, "s1", "line-a", "alice", now.Add(-time.Hour), now)
	addTestSession(t, store, "s2", "line-a", "alice", now.Add(-time.Minute), now)
	addTestSession(t, store, "s3", "line-b", "bob", now.Add(-30*time.Second), now)
	addTestSession(t, store, "s4", "line-a", "card-user", now.Add(-20*time.Minute), now)
	addTestSession(t, store, "s5", "line-other", "stranger", now, now)
	_, err := store.Create(termsession.Session{SessionID: "s6", AppID: "line-a", EndUserID: "alice", ChainID: "chain-s6",
		VersionID: "vr-aaaa-1111", IP: "192.0.2.6", CreatedAt: now.Add(-time.Hour), LastSeenAt: now.Add(-2 * time.Minute),
		ExpiresAt: now.Add(10 * time.Minute), HardExpiresAt: now.Add(24 * time.Hour)}, 0, now)
	require.NoError(t, err)

	service := NewSessionService(db)
	all, err := service.ListAdminSessions("owner", AdminSessionFilters{}, 1, 20, now)
	require.NoError(t, err)
	require.EqualValues(t, 5, all.Total, "one row per session, other owners' lines left out")
	require.Equal(t, []string{"s3", "s2", "s6", "s4", "s1"}, adminSessionIDs(all.Items))
	require.EqualValues(t, 2, all.OnlineUsers, "alice and bob have a live heartbeat; the card user lost contact")
	require.Equal(t, "alice", *all.Items[1].User.UserName)
	require.Equal(t, models.EndUserModeAccount, all.Items[1].User.Mode)
	require.Nil(t, all.Items[3].User.UserName, "a card identity has no user name")
	require.Equal(t, SessionStatusOnline, all.Items[0].Status)
	require.Equal(t, SessionStatusLost, all.Items[3].Status, "a stopped heartbeat reads as lost")
	require.Equal(t, "1.2.0", all.Items[2].VersionNumber)
	require.Equal(t, now.Add(10*time.Minute).Unix(), all.Items[3].ExpiresAt.Unix())

	byVersion, err := service.ListAdminSessions("owner", AdminSessionFilters{VersionID: "vr-aaaa-1111"}, 1, 20, now)
	require.NoError(t, err)
	require.Equal(t, []string{"s6"}, adminSessionIDs(byVersion.Items))

	byName, err := service.ListAdminSessions("owner", AdminSessionFilters{Keyword: "ALI"}, 1, 20, now)
	require.NoError(t, err)
	require.Equal(t, []string{"s2", "s6", "s1"}, adminSessionIDs(byName.Items))
	byIP, err := service.ListAdminSessions("owner", AdminSessionFilters{Keyword: "192.0.2.6"}, 1, 20, now)
	require.NoError(t, err)
	require.Equal(t, []string{"s6"}, adminSessionIDs(byIP.Items))

	lineB, err := service.ListAdminSessions("owner", AdminSessionFilters{AppID: "line-b"}, 1, 20, now)
	require.NoError(t, err)
	require.EqualValues(t, 1, lineB.Total)
	notMine, err := service.ListAdminSessions("owner", AdminSessionFilters{AppID: "line-other"}, 1, 20, now)
	require.NoError(t, err)
	require.Zero(t, notMine.Total)

	second, err := service.ListAdminSessions("owner", AdminSessionFilters{}, 2, 2, now)
	require.NoError(t, err)
	require.EqualValues(t, 5, second.Total)
	require.Equal(t, []string{"s6", "s4"}, adminSessionIDs(second.Items))
	beyond, err := service.ListAdminSessions("owner", AdminSessionFilters{}, 9, 2, now)
	require.NoError(t, err)
	require.Empty(t, beyond.Items)
}

func adminSessionIDs(rows []AdminSession) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}

func TestSessionServiceDisconnectsOneDevice(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	store := useSessionStore(t)
	now := time.Now()
	addTestSession(t, store, "s1", "line-a", "alice", now, now)
	addTestSession(t, store, "s2", "line-a", "alice", now, now)
	for _, id := range []string{"s1", "s2"} {
		require.NoError(t, db.Create(&models.ReissueCredential{ChainID: "chain-" + id, EndUserID: "alice", AppID: "line-a",
			DeviceID: "device-" + id, ReissueKeyID: "key-" + id, ReissueKey: "sealed", CreatedAt: now, ExpiresAt: now.Add(time.Hour)}).Error)
	}
	service := NewSessionService(db)

	session, err := service.GetSession("s1", now)
	require.NoError(t, err)
	require.Equal(t, "alice", session.EndUserID)
	disconnected, err := service.DisconnectSession("s1", now)
	require.NoError(t, err)
	require.Equal(t, "chain-s1", disconnected.ChainID)

	_, err = store.Get("s1", now)
	var ended *termsession.EndedError
	require.ErrorAs(t, err, &ended)
	require.Equal(t, termsession.EndDisconnected, ended.Reason)
	var chain models.ReissueCredential
	require.NoError(t, db.Take(&chain, "chain_id = ?", "chain-s1").Error)
	require.NotNil(t, chain.RevokedAt, "the device chain goes with the session, so it cannot be rebuilt")

	_, err = service.GetSession("s2", now)
	require.NoError(t, err, "the identity's other device keeps its session")
	var other models.ReissueCredential
	require.NoError(t, db.Take(&other, "chain_id = ?", "chain-s2").Error)
	require.Nil(t, other.RevokedAt)

	_, err = service.DisconnectSession("s1", now)
	require.ErrorIs(t, err, termsession.ErrNotFound, "an ended session cannot be disconnected again")

	count, err := service.EndIdentitySessions("alice", "line-a", termsession.EndHeld)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
}

func TestOnlineCountsReadTheSessionStore(t *testing.T) {
	store := useSessionStore(t)
	now := time.Now()
	addTestSession(t, store, "s1", "line-a", "alice", now, now)
	addTestSession(t, store, "s2", "line-a", "alice", now, now)
	addTestSession(t, store, "s3", "line-a", "bob", now.Add(-time.Hour), now)
	addTestSession(t, store, "s4", "line-b", "carol", now, now)

	require.Equal(t, map[string]int64{"line-a": 2, "line-b": 1}, CountOnlineSessions(nil, now))
	require.Equal(t, map[string]int64{"line-b": 1}, CountOnlineSessions([]string{"line-b"}, now))
	online := OnlineEndUsers([]string{"line-a", "line-b"}, now)
	require.Len(t, online["line-a"], 1, "an identity counts once however many sessions it has")
	require.Contains(t, online["line-b"], "carol")
	require.Len(t, EndUserSessions("line-a", "alice", now), 2)
}

// seedTerminalSessions puts sessions written in the shape of the admin sessions table into the
// terminal session store. Online ones keep their last heartbeat and stay alive for a day after
// it; offline ones were ended and are left out.
func seedTerminalSessions(t *testing.T, store *termsession.MemoryStore, sessions ...models.Session) {
	t.Helper()
	for _, s := range sessions {
		if s.Status == models.SessionStatusOffline {
			continue
		}
		created := s.CreatedAt
		if created.IsZero() {
			created = s.LastHeartbeatAt
		}
		_, err := store.Create(termsession.Session{
			SessionID: s.SessionID, AppID: s.AppID, EndUserID: s.UserID, ChainID: "chain-" + s.SessionID,
			DeviceID: s.DeviceID, DeviceInfo: s.DeviceInfo, IP: s.IP, CreatedAt: created, LastSeenAt: s.LastHeartbeatAt,
			ExpiresAt: s.LastHeartbeatAt.Add(24 * time.Hour), HardExpiresAt: s.LastHeartbeatAt.Add(48 * time.Hour),
		}, 0, s.LastHeartbeatAt)
		require.NoError(t, err)
	}
}
