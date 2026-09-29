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
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.EndUser{}, &models.Credential{}))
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
	seedSessionIdentity(t, db, "alice", "line-a", "alice")
	seedSessionIdentity(t, db, "bob", "line-b", "bob")
	seedSessionIdentity(t, db, "card-user", "line-a", "")
	seedSessionIdentity(t, db, "stranger", "line-other", "stranger")

	addTestSession(t, store, "s1", "line-a", "alice", now.Add(-time.Hour), now)
	addTestSession(t, store, "s2", "line-a", "alice", now.Add(-time.Minute), now)
	addTestSession(t, store, "s3", "line-b", "bob", now.Add(-30*time.Second), now)
	addTestSession(t, store, "s4", "line-a", "card-user", now.Add(-20*time.Minute), now)
	addTestSession(t, store, "s5", "line-other", "stranger", now, now)

	service := NewSessionService(db)
	all, err := service.ListAdminSessions("owner", AdminSessionFilters{}, 1, 20, now)
	require.NoError(t, err)
	require.EqualValues(t, 3, all.Total, "one row per identity, other owners' lines left out")
	require.Equal(t, []string{"s3", "s2", "s4"}, []string{all.Items[0].ID, all.Items[1].ID, all.Items[2].ID})
	require.Equal(t, "alice", all.Items[1].Username)
	require.Empty(t, all.Items[2].Username, "a card identity has no user name")
	require.Equal(t, SessionStatusOnline, all.Items[0].Status)
	require.Equal(t, SessionStatusOffline, all.Items[2].Status, "a stopped heartbeat reads as offline")

	online, err := service.ListAdminSessions("owner", AdminSessionFilters{Status: SessionStatusOnline}, 1, 20, now)
	require.NoError(t, err)
	require.EqualValues(t, 2, online.Total)
	offline, err := service.ListAdminSessions("owner", AdminSessionFilters{Status: SessionStatusOffline}, 1, 20, now)
	require.NoError(t, err)
	require.EqualValues(t, 1, offline.Total)

	byName, err := service.ListAdminSessions("owner", AdminSessionFilters{Keyword: "ALI"}, 1, 20, now)
	require.NoError(t, err)
	require.Len(t, byName.Items, 1)
	require.Equal(t, "alice", byName.Items[0].UserID)

	lineB, err := service.ListAdminSessions("owner", AdminSessionFilters{AppID: "line-b"}, 1, 20, now)
	require.NoError(t, err)
	require.EqualValues(t, 1, lineB.Total)
	notMine, err := service.ListAdminSessions("owner", AdminSessionFilters{AppID: "line-other"}, 1, 20, now)
	require.NoError(t, err)
	require.Zero(t, notMine.Total)

	second, err := service.ListAdminSessions("owner", AdminSessionFilters{}, 2, 2, now)
	require.NoError(t, err)
	require.EqualValues(t, 3, second.Total)
	require.Len(t, second.Items, 1)
	require.Equal(t, "s4", second.Items[0].ID)
	beyond, err := service.ListAdminSessions("owner", AdminSessionFilters{}, 9, 2, now)
	require.NoError(t, err)
	require.Empty(t, beyond.Items)
}

func TestSessionServiceKicksSessionsAndTellsTheTerminal(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	store := useSessionStore(t)
	now := time.Now()
	addTestSession(t, store, "s1", "line-a", "alice", now, now)
	addTestSession(t, store, "s2", "line-a", "alice", now, now)
	addTestSession(t, store, "s3", "line-a", "bob", now, now)
	service := NewSessionService(db)

	session, err := service.GetSession("s1", now)
	require.NoError(t, err)
	require.Equal(t, "alice", session.EndUserID)
	require.True(t, service.KickSession("s1", now))
	require.False(t, service.KickSession("s1", now), "a kicked session cannot be kicked again")
	_, err = service.GetSession("s1", now)
	require.ErrorIs(t, err, termsession.ErrNotFound)
	_, err = store.Get("s1", now)
	var ended *termsession.EndedError
	require.ErrorAs(t, err, &ended)
	require.Equal(t, termsession.EndKicked, ended.Reason)

	count, err := service.KickUserSessions("alice", "line-a")
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	_, err = service.GetSession("s3", now)
	require.NoError(t, err, "another identity keeps its session")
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
