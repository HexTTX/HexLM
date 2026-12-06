package services

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"github.com/alicebob/miniredis/v2"
	"github.com/glebarez/sqlite"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const dataHostTestLine = "line-data-host"

func seedDataHostUser(t *testing.T, db *gorm.DB, appID, endUserID string) {
	t.Helper()
	require.NoError(t, db.Create(&models.EndUser{
		EndUserID: endUserID,
		AppID:     appID,
		Mode:      models.EndUserModeAccount,
		CreatedAt: time.Now(),
	}).Error)
}

func setupDataHostTest(t *testing.T) (*gorm.DB, *DataHostService, string) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.DataHostCfg{}, &models.DataHostObject{}, &models.AppFileCleanupTask{}))
	require.NoError(t, db.AutoMigrate(identityTestModels...))
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: dataHostTestLine, UserID: "owner", Name: "Line", Status: "active", CloudEnabled: true,
	}).Error)
	seedDataHostUser(t, db, dataHostTestLine, "alice")
	seedDataHostUser(t, db, dataHostTestLine, "bob")
	root := filepath.Join(t.TempDir(), "hosted")
	return db, NewDataHostService(db).UseDataHostRoot(root), root
}

func tokenOf(t *testing.T, address *DataHostAddress) string {
	t.Helper()
	token, ok := strings.CutPrefix(address.URL, DataHostTransferPath)
	require.True(t, ok, address.URL)
	return token
}

func upload(t *testing.T, s *DataHostService, person, key string, content []byte, now time.Time) *models.DataHostObject {
	t.Helper()
	address, err := s.Presign(dataHostTestLine, person, key, true, int64(len(content)), now)
	require.NoError(t, err)
	object, err := s.Upload(tokenOf(t, address), int64(len(content)), bytes.NewReader(content), now)
	require.NoError(t, err)
	return object
}

func TestDataHostTakesUploadsOnlyOnceAQuotaIsSet(t *testing.T) {
	_, s, root := setupDataHostTest(t)
	now := time.Now()
	_, err := s.Presign(dataHostTestLine, "alice", "saves/slot1.dat", true, 5, now)
	require.ErrorIs(t, err, ErrDataHostOff)

	_, err = s.SaveQuota(dataHostTestLine, 0, "owner", now)
	require.ErrorIs(t, err, ErrDataHostQuotaInvalid)
	_, err = s.SaveQuota(dataHostTestLine, config.GetDataHostLimits().MaxUserBytes+1, "owner", now)
	require.ErrorIs(t, err, ErrDataHostQuotaInvalid)
	_, err = s.SaveQuota(dataHostTestLine, 1<<20, "owner", now)
	require.NoError(t, err)

	address, err := s.Presign(dataHostTestLine, "alice", "saves/slot1.dat", true, 5, now)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(address.URL, DataHostTransferPath))
	require.WithinDuration(t, now.Add(10*time.Minute), address.ExpiresAt, time.Second)
	object, err := s.Upload(tokenOf(t, address), 5, strings.NewReader("hello"), now)
	require.NoError(t, err)

	// The file is sealed on disk under the line and identity, named by the object.
	sealed, err := os.ReadFile(filepath.Join(root, dataHostTestLine, "alice", object.ObjectID))
	require.NoError(t, err)
	require.NotContains(t, string(sealed), "hello")

	download, err := s.Presign(dataHostTestLine, "alice", "saves/slot1.dat", false, 0, now)
	require.NoError(t, err)
	data, name, release, err := s.Download(tokenOf(t, download), now)
	require.NoError(t, err)
	release()
	require.Equal(t, "hello", string(data))
	require.Equal(t, "slot1.dat", name)

	// Someone else's key is no file of theirs.
	_, err = s.Presign(dataHostTestLine, "bob", "saves/slot1.dat", false, 0, now)
	require.ErrorIs(t, err, ErrDataHostNotFound)

	listing, err := s.List(dataHostTestLine, "alice")
	require.NoError(t, err)
	require.Len(t, listing.Objects, 1)
	require.EqualValues(t, 5, listing.UsedBytes)
	require.EqualValues(t, 1<<20, listing.QuotaBytes)

	// Turning it off stops uploads only.
	require.NoError(t, s.DisableQuota(dataHostTestLine))
	_, err = s.Presign(dataHostTestLine, "alice", "saves/slot2.dat", true, 5, now)
	require.ErrorIs(t, err, ErrDataHostOff)
	listing, err = s.List(dataHostTestLine, "alice")
	require.NoError(t, err)
	require.Len(t, listing.Objects, 1)
	require.Zero(t, listing.QuotaBytes)
	_, err = s.Presign(dataHostTestLine, "alice", "saves/slot1.dat", false, 0, now)
	require.NoError(t, err)
}

func TestDataHostAddressesBindMethodSizeAndTime(t *testing.T) {
	_, s, _ := setupDataHostTest(t)
	now := time.Now()
	_, err := s.SaveQuota(dataHostTestLine, 1<<20, "owner", now)
	require.NoError(t, err)
	address, err := s.Presign(dataHostTestLine, "alice", "a.bin", true, 4, now)
	require.NoError(t, err)
	token := tokenOf(t, address)

	_, err = s.Upload(token, 5, strings.NewReader("12345"), now)
	require.ErrorIs(t, err, ErrDataHostSizeMismatch, "Content-Length must be the signed size")
	shortAddr, err := s.Presign(dataHostTestLine, "alice", "short.bin", true, 4, now)
	require.NoError(t, err)
	_, err = s.Upload(tokenOf(t, shortAddr), 4, strings.NewReader("12"), now)
	require.ErrorIs(t, err, ErrDataHostSizeMismatch, "a short body is refused")
	_, err = s.Upload(token+"x", 4, strings.NewReader("1234"), now)
	require.ErrorIs(t, err, ErrDataHostLinkInvalid, "a tampered signature")
	payload, signature, _ := strings.Cut(token, ".")
	_, err = s.Upload(payload[:len(payload)-2]+"AA."+signature, 4, strings.NewReader("1234"), now)
	require.ErrorIs(t, err, ErrDataHostLinkInvalid, "a tampered claim")
	_, _, _, err = s.Download(token, now)
	require.ErrorIs(t, err, ErrDataHostLinkInvalid, "an upload address does not download")
	_, err = s.Upload(token, 4, strings.NewReader("1234"), now.Add(11*time.Minute))
	require.ErrorIs(t, err, ErrDataHostLinkInvalid, "expired")
	_, err = s.Upload(token, 4, strings.NewReader("1234"), now)
	require.NoError(t, err)
	_, err = s.Upload(token, 4, strings.NewReader("1234"), now)
	require.ErrorIs(t, err, ErrDataHostTokenInvalid, "a used upload address cannot be replayed")
}

func TestDataHostQuotasAndOverwrites(t *testing.T) {
	db, s, root := setupDataHostTest(t)
	now := time.Now()
	_, err := s.SaveQuota(dataHostTestLine, 10, "owner", now)
	require.NoError(t, err)

	_, err = s.Presign(dataHostTestLine, "alice", "bad key", true, 1, now)
	require.ErrorIs(t, err, ErrCloudKeyInvalid)
	_, err = s.Presign(dataHostTestLine, "alice", "a/../b", true, 1, now)
	require.ErrorIs(t, err, ErrCloudKeyInvalid)
	_, err = s.Presign(dataHostTestLine, "alice", "big", true, config.GetDataHostLimits().MaxFileBytes+1, now)
	require.ErrorIs(t, err, ErrCloudDataTooLarge)

	first := upload(t, s, "alice", "a", []byte("123456"), now)
	_, err = s.Presign(dataHostTestLine, "alice", "b", true, 5, now)
	require.ErrorIs(t, err, ErrCloudQuotaFull, "6 + 5 is past 10")
	// Overwriting counts what it replaces.
	second := upload(t, s, "alice", "a", []byte("1234567890"), now.Add(time.Second))
	require.NotEqual(t, first.ObjectID, second.ObjectID)
	require.NoFileExists(t, filepath.Join(root, dataHostTestLine, "alice", first.ObjectID), "the replaced file is cleaned up")
	var count int64
	require.NoError(t, db.Model(&models.DataHostObject{}).Count(&count).Error)
	require.EqualValues(t, 1, count)

	// Room is checked again when the bytes land: two addresses signed while there was room.
	_, err = s.SaveQuota(dataHostTestLine, 20, "owner", now)
	require.NoError(t, err)
	one, err := s.Presign(dataHostTestLine, "alice", "c", true, 6, now)
	require.NoError(t, err)
	two, err := s.Presign(dataHostTestLine, "alice", "d", true, 6, now)
	require.NoError(t, err)
	_, err = s.Upload(tokenOf(t, one), 6, strings.NewReader("123456"), now)
	require.NoError(t, err)
	_, err = s.Upload(tokenOf(t, two), 6, strings.NewReader("123456"), now)
	require.ErrorIs(t, err, ErrCloudQuotaFull)
	entries, err := os.ReadDir(filepath.Join(root, dataHostTestLine, "alice"))
	require.NoError(t, err)
	require.Len(t, entries, 2, "the refused upload leaves nothing behind")

	require.NoError(t, s.Delete(dataHostTestLine, "alice", "c"))
	require.ErrorIs(t, s.Delete(dataHostTestLine, "alice", "c"), ErrDataHostNotFound)
	entries, err = os.ReadDir(filepath.Join(root, dataHostTestLine, "alice"))
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestDataHostRefusesTransfersPastTheGateAndWhilePaused(t *testing.T) {
	db, s, _ := setupDataHostTest(t)
	now := time.Now()
	_, err := s.SaveQuota(dataHostTestLine, 1<<20, "owner", now)
	require.NoError(t, err)
	address, err := s.Presign(dataHostTestLine, "alice", "a", true, 1, now)
	require.NoError(t, err)

	var releases []func()
	t.Cleanup(func() {
		for _, release := range releases {
			release()
		}
	})
	for i := range config.GetPresignMaxTransfers() {
		release, ok := dataHostTransfers.acquire(fmt.Sprintf("busy-line-%d", i), fmt.Sprintf("busy-user-%d", i))
		require.True(t, ok)
		releases = append(releases, release)
	}
	_, err = s.Presign(dataHostTestLine, "alice", "b", true, 1, now)
	require.ErrorIs(t, err, ErrDataHostBusy)
	_, err = s.Upload(tokenOf(t, address), 1, strings.NewReader("x"), now)
	require.ErrorIs(t, err, ErrDataHostBusy)
	for _, release := range releases {
		release()
	}
	releases = nil

	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", dataHostTestLine).Update("cloud_enabled", false).Error)
	_, err = s.Upload(tokenOf(t, address), 1, strings.NewReader("x"), now)
	require.ErrorIs(t, err, ErrDataHostPaused)
}

func TestDataHostConsoleShowsUsageButNotContents(t *testing.T) {
	_, s, _ := setupDataHostTest(t)
	now := time.Now()
	view, err := s.SaveQuota(dataHostTestLine, 1<<20, "owner", now)
	require.NoError(t, err)
	require.EqualValues(t, 1<<20, view.PerUserBytes)
	upload(t, s, "alice", "a", []byte("12345"), now)
	upload(t, s, "alice", "b", []byte("123"), now.Add(time.Minute))
	upload(t, s, "bob", "a", []byte("1"), now)

	overview, err := s.Overview(dataHostTestLine, "", now)
	require.NoError(t, err)
	require.NotNil(t, overview.Config)
	require.EqualValues(t, 9, overview.UsedBytes)
	require.EqualValues(t, 3, overview.ObjectCount)
	require.EqualValues(t, 2, overview.UserCount)
	require.Len(t, overview.Users, 2)
	require.Equal(t, "alice", overview.Users[0].EndUserID, "most used first")
	require.EqualValues(t, 8, overview.Users[0].UsedBytes)
	require.WithinDuration(t, now.Add(time.Minute), overview.Users[0].LastUploadedAt, time.Second)

	objects, err := s.Objects(dataHostTestLine, "alice")
	require.NoError(t, err)
	require.Len(t, objects, 2)
	require.Equal(t, "b", objects[0].Key)
	require.NoError(t, s.RemoveObject(&objects[0]))
	objects, err = s.Objects(dataHostTestLine, "alice")
	require.NoError(t, err)
	require.Len(t, objects, 1)
}

func TestDataHostUploadLocksQuotaRowAndHoldsLimitUnderConcurrency(t *testing.T) {
	db, s, _ := setupDataHostTest(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	useCloudLimits(t, func(cfg *config.Config) {
		cfg.Presign.MaxTransfers = 16
		cfg.DataHost.MaxUserBytes = 1 << 20
		cfg.DataHost.MaxLineBytes = 1 << 20
	})

	now := time.Now()
	_, err = s.SaveQuota(dataHostTestLine, 1<<20, "owner", now)
	require.NoError(t, err)
	locks := recordUpdateLocks(t, db)

	const uploadSize = 600 << 10
	payload := bytes.Repeat([]byte("a"), uploadSize)
	tokens := make([]string, 4)
	for i := range tokens {
		userID := fmt.Sprintf("concurrent-user-%d", i)
		seedDataHostUser(t, db, dataHostTestLine, userID)
		addr, err := s.Presign(dataHostTestLine, userID, "file.bin", true, uploadSize, now)
		require.NoError(t, err)
		tokens[i] = tokenOf(t, addr)
	}
	outcomes := runConcurrently(len(tokens), func(i int) error {
		_, err := s.Upload(tokens[i], uploadSize, bytes.NewReader(payload), now)
		return err
	})
	require.Equal(t, 1, outcomes[nil])
	require.Equal(t, 3, outcomes[ErrCloudQuotaFull])
	require.Contains(t, locks(), (models.DataHostCfg{}).TableName())
}

type blockingReader struct {
	started chan struct{}
	release chan struct{}
	data    []byte
	offset  int
	once    bool
}

func (r *blockingReader) Read(p []byte) (int, error) {
	if !r.once {
		r.once = true
		close(r.started)
		<-r.release
	}
	if r.offset >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.offset:])
	r.offset += n
	return n, nil
}

type hookReader struct {
	data   []byte
	offset int
	hooked bool
	onRead func()
}

func (r *hookReader) Read(p []byte) (int, error) {
	if !r.hooked {
		r.hooked = true
		r.onRead()
	}
	if r.offset >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.offset:])
	r.offset += n
	return n, nil
}

func TestDataHostLayeredTransferConcurrencyGate(t *testing.T) {
	db, s, _ := setupDataHostTest(t)
	useCloudLimits(t, func(cfg *config.Config) {
		cfg.Presign.MaxTransfers = config.DefaultPresignMaxTransfers
	})
	require.Equal(t, 16, config.GetPresignMaxTransfers())

	const lineB = "line-data-host-b"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: lineB, UserID: "owner", Name: "Line B", Status: "active", CloudEnabled: true,
	}).Error)
	seedDataHostUser(t, db, lineB, "bob-b")
	now := time.Now()
	_, err := s.SaveQuota(dataHostTestLine, 1<<20, "owner", now)
	require.NoError(t, err)
	_, err = s.SaveQuota(lineB, 1<<20, "owner", now)
	require.NoError(t, err)

	firstAddr, err := s.Presign(dataHostTestLine, "alice", "slow.bin", true, 4, now)
	require.NoError(t, err)
	secondAddr, err := s.Presign(dataHostTestLine, "alice", "second.bin", true, 4, now)
	require.NoError(t, err)

	slow := &blockingReader{
		started: make(chan struct{}),
		release: make(chan struct{}),
		data:    []byte("slow"),
	}
	done := make(chan error, 1)
	go func() {
		_, uploadErr := s.Upload(tokenOf(t, firstAddr), 4, slow, now)
		done <- uploadErr
	}()
	t.Cleanup(func() {
		select {
		case <-slow.release:
		default:
			close(slow.release)
		}
	})
	<-slow.started

	// User 1's second concurrent transfer on Line A is blocked at both Presign and Upload.
	_, err = s.Presign(dataHostTestLine, "alice", "third.bin", true, 4, now)
	require.ErrorIs(t, err, ErrDataHostBusy)
	_, err = s.Upload(tokenOf(t, secondAddr), 4, strings.NewReader("1234"), now)
	require.ErrorIs(t, err, ErrDataHostBusy)

	// User 2 on Line B is NOT blocked by User 1's slow transfer on Line A.
	lineBAddr, err := s.Presign(lineB, "bob-b", "ok.bin", true, 2, now)
	require.NoError(t, err)
	_, err = s.Upload(tokenOf(t, lineBAddr), 2, strings.NewReader("ok"), now)
	require.NoError(t, err)

	// Fill remaining per-line slots on Line A (default maxGlobal=16 => maxLine=4; alice holds 1).
	var lineAReleases []func()
	t.Cleanup(func() {
		for _, release := range lineAReleases {
			release()
		}
	})
	for i := range 3 {
		release, ok := dataHostTransfers.acquire(dataHostTestLine, fmt.Sprintf("line-a-peer-%d", i))
		require.True(t, ok)
		lineAReleases = append(lineAReleases, release)
	}
	// A 5th distinct user on Line A hits the per-line cap, while Line B still has capacity.
	_, err = s.Presign(dataHostTestLine, "bob", "blocked.bin", true, 2, now)
	require.ErrorIs(t, err, ErrDataHostBusy)
	lineBAddr2, err := s.Presign(lineB, "bob-b", "still-ok.bin", true, 2, now)
	require.NoError(t, err)
	_, err = s.Upload(tokenOf(t, lineBAddr2), 2, strings.NewReader("ok"), now)
	require.NoError(t, err)

	// Fill remaining global slots across other lines (4 held on Line A + 12 more = 16).
	var globalReleases []func()
	t.Cleanup(func() {
		for _, release := range globalReleases {
			release()
		}
	})
	for i := range 12 {
		release, ok := dataHostTransfers.acquire(fmt.Sprintf("other-line-%d", i), fmt.Sprintf("u-%d", i))
		require.True(t, ok)
		globalReleases = append(globalReleases, release)
	}
	// Now Line B is also blocked by the global cap.
	_, err = s.Presign(lineB, "bob-b", "global-full.bin", true, 2, now)
	require.ErrorIs(t, err, ErrDataHostBusy)

	for _, release := range globalReleases {
		release()
	}
	globalReleases = nil
	for _, release := range lineAReleases {
		release()
	}
	lineAReleases = nil

	// Finish User 1's slow upload and confirm the slot releases cleanly so secondAddr succeeds once.
	close(slow.release)
	require.NoError(t, <-done)
	_, err = s.Upload(tokenOf(t, secondAddr), 4, strings.NewReader("1234"), now)
	require.NoError(t, err)

	// Verify small MaxTransfers configs preserve maxLine <= maxGlobal.
	for _, tc := range []struct {
		maxGlobal int
		wantLine  int
	}{
		{1, 1},
		{2, 1},
		{3, 1},
		{4, 2},
		{8, 2},
		{12, 3},
		{16, 4},
	} {
		useCloudLimits(t, func(cfg *config.Config) {
			cfg.Presign.MaxTransfers = tc.maxGlobal
		})
		gotGlobal, gotLine := transferLimits()
		require.Equal(t, tc.maxGlobal, gotGlobal)
		require.Equal(t, tc.wantLine, gotLine)
		require.LessOrEqual(t, gotLine, gotGlobal)
	}
}

func TestDataHostUploadTokenIsSingleUseAcrossMemoryAndSharedCache(t *testing.T) {
	_, s, _ := setupDataHostTest(t)
	now := time.Now()
	_, err := s.SaveQuota(dataHostTestLine, 1<<20, "owner", now)
	require.NoError(t, err)

	t.Run("in-memory fallback without GlobalCacheManager", func(t *testing.T) {
		prev := kit.GlobalCacheManager()
		kit.SetGlobalCacheManager(nil)
		t.Cleanup(func() { kit.SetGlobalCacheManager(prev) })

		addr, err := s.Presign(dataHostTestLine, "alice", "once-mem.bin", true, 4, now)
		require.NoError(t, err)
		token := tokenOf(t, addr)

		_, err = s.Upload(token, 4, strings.NewReader("abcd"), now)
		require.NoError(t, err)
		_, err = s.Upload(token, 4, strings.NewReader("efgh"), now)
		require.ErrorIs(t, err, ErrDataHostTokenInvalid)
	})

	t.Run("shared redis cache SetNX", func(t *testing.T) {
		server := miniredis.RunT(t)
		client := redis.NewClient(&redis.Options{Addr: server.Addr()})
		t.Cleanup(func() { _ = client.Close() })
		backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi"})
		t.Cleanup(backend.Close)

		prev := kit.GlobalCacheManager()
		kit.SetGlobalCacheManager(kit.NewSharedCacheManager(backend))
		t.Cleanup(func() { kit.SetGlobalCacheManager(prev) })

		addr, err := s.Presign(dataHostTestLine, "alice", "once-redis.bin", true, 4, now)
		require.NoError(t, err)
		token := tokenOf(t, addr)

		_, err = s.Upload(token, 4, strings.NewReader("1234"), now)
		require.NoError(t, err)
		_, err = s.Upload(token, 4, strings.NewReader("5678"), now)
		require.ErrorIs(t, err, ErrDataHostTokenInvalid)
	})
}

func TestDataHostSessionBoundTokenRevocation(t *testing.T) {
	_, s, _ := setupDataHostTest(t)
	store := termsession.NewMemoryStore()
	t.Cleanup(termsession.SetDefault(store))

	now := time.Now()
	_, err := s.SaveQuota(dataHostTestLine, 1<<20, "owner", now)
	require.NoError(t, err)

	createLiveSession := func(sessionID, endUserID string) {
		t.Helper()
		_, err := store.Create(termsession.Session{
			SessionID:     sessionID,
			AppID:         dataHostTestLine,
			EndUserID:     endUserID,
			ChainID:       "chain-" + sessionID,
			CreatedAt:     now,
			LastSeenAt:    now,
			ExpiresAt:     now.Add(time.Hour),
			HardExpiresAt: now.Add(24 * time.Hour),
		}, 0, now)
		require.NoError(t, err)
	}

	createLiveSession("sess-alice-1", "alice")
	uploadAddr, err := s.PresignForSession(dataHostTestLine, "alice", "sess-alice-1", "doc.bin", true, 5, now)
	require.NoError(t, err)
	_, err = s.Upload(tokenOf(t, uploadAddr), 5, strings.NewReader("hello"), now)
	require.NoError(t, err)

	downloadAddr, err := s.PresignForSession(dataHostTestLine, "alice", "sess-alice-1", "doc.bin", false, 0, now)
	require.NoError(t, err)
	data, _, release, err := s.Download(tokenOf(t, downloadAddr), now)
	require.NoError(t, err)
	release()
	require.Equal(t, "hello", string(data))

	// Mint another upload token on the same session, then revoke the session with EndOne.
	revokedUploadAddr, err := s.PresignForSession(dataHostTestLine, "alice", "sess-alice-1", "after-endone.bin", true, 3, now)
	require.NoError(t, err)
	require.True(t, store.EndOne("sess-alice-1", termsession.EndRevoked, now))

	_, err = s.Upload(tokenOf(t, revokedUploadAddr), 3, strings.NewReader("abc"), now)
	require.ErrorIs(t, err, ErrDataHostTokenInvalid)
	_, _, _, err = s.Download(tokenOf(t, downloadAddr), now)
	require.ErrorIs(t, err, ErrDataHostTokenInvalid)

	// Ending sessions via Match (e.g. manual hold or admin disconnect) also invalidates tokens.
	createLiveSession("sess-alice-2", "alice")
	heldUploadAddr, err := s.PresignForSession(dataHostTestLine, "alice", "sess-alice-2", "after-end.bin", true, 3, now)
	require.NoError(t, err)
	heldDownloadAddr, err := s.PresignForSession(dataHostTestLine, "alice", "sess-alice-2", "doc.bin", false, 0, now)
	require.NoError(t, err)
	require.Equal(t, 1, store.End(termsession.Match{AppIDs: []string{dataHostTestLine}, EndUserID: "alice"}, termsession.EndHeld, now))

	_, err = s.Upload(tokenOf(t, heldUploadAddr), 3, strings.NewReader("abc"), now)
	require.ErrorIs(t, err, ErrDataHostTokenInvalid)
	_, _, _, err = s.Download(tokenOf(t, heldDownloadAddr), now)
	require.ErrorIs(t, err, ErrDataHostTokenInvalid)

	// Unknown or mismatched-owner session IDs are rejected too.
	missingSessionAddr, err := s.PresignForSession(dataHostTestLine, "alice", "sess-missing", "missing.bin", true, 3, now)
	require.NoError(t, err)
	_, err = s.Upload(tokenOf(t, missingSessionAddr), 3, strings.NewReader("abc"), now)
	require.ErrorIs(t, err, ErrDataHostTokenInvalid)

	createLiveSession("sess-bob-1", "bob")
	mismatchedAddr, err := s.PresignForSession(dataHostTestLine, "alice", "sess-bob-1", "mismatch.bin", true, 3, now)
	require.NoError(t, err)
	_, err = s.Upload(tokenOf(t, mismatchedAddr), 3, strings.NewReader("abc"), now)
	require.ErrorIs(t, err, ErrDataHostTokenInvalid)
}

func TestDataHostRejectsHeldAndErasedUsersWithoutOrphans(t *testing.T) {
	db, s, root := setupDataHostTest(t)
	now := time.Now()
	_, err := s.SaveQuota(dataHostTestLine, 1<<20, "owner", now)
	require.NoError(t, err)

	upload(t, s, "alice", "existing.bin", []byte("saved"), now)
	upAddr, err := s.Presign(dataHostTestLine, "alice", "held.bin", true, 4, now)
	require.NoError(t, err)
	dlAddr, err := s.Presign(dataHostTestLine, "alice", "existing.bin", false, 0, now)
	require.NoError(t, err)

	// Placing an active manual hold rejects both uploads and downloads immediately.
	_, err = NewEnforcementService(db).Hold(dataHostTestLine, "alice", now)
	require.NoError(t, err)
	_, err = s.Upload(tokenOf(t, upAddr), 4, strings.NewReader("data"), now)
	require.ErrorIs(t, err, ErrDataHostTokenInvalid)
	_, _, _, err = s.Download(tokenOf(t, dlAddr), now)
	require.ErrorIs(t, err, ErrDataHostTokenInvalid)

	var count int64
	require.NoError(t, db.Model(&models.DataHostObject{}).Where("app_id = ? AND end_user_id = ? AND object_key = ?", dataHostTestLine, "alice", "held.bin").Count(&count).Error)
	require.Zero(t, count)

	// Releasing the hold restores access for new transfers.
	require.NoError(t, NewEnforcementService(db).Release(dataHostTestLine, "alice", now.Add(time.Second)))
	data, _, release, err := s.Download(tokenOf(t, dlAddr), now.Add(2*time.Second))
	require.NoError(t, err)
	release()
	require.Equal(t, "saved", string(data))

	// Erasing an EndUser rejects presigned uploads and leaves no orphan DB rows or files on disk.
	bobAddr, err := s.Presign(dataHostTestLine, "bob", "orphan.bin", true, 4, now)
	require.NoError(t, err)
	require.NoError(t, db.Where("app_id = ? AND end_user_id = ?", dataHostTestLine, "bob").Delete(&models.EndUser{}).Error)
	_, err = s.Upload(tokenOf(t, bobAddr), 4, strings.NewReader("body"), now)
	require.ErrorIs(t, err, ErrDataHostTokenInvalid)
	require.NoError(t, db.Model(&models.DataHostObject{}).Where("app_id = ? AND end_user_id = ?", dataHostTestLine, "bob").Count(&count).Error)
	require.Zero(t, count)
	_, statErr := os.Stat(filepath.Join(root, dataHostTestLine, "bob"))
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// Even when the user is erased mid-upload while streaming, the transaction rejects and deletes the file.
	seedDataHostUser(t, db, dataHostTestLine, "charlie")
	charlieAddr, err := s.Presign(dataHostTestLine, "charlie", "race.bin", true, 4, now)
	require.NoError(t, err)
	racingBody := &hookReader{
		data: []byte("race"),
		onRead: func() {
			require.NoError(t, db.Where("app_id = ? AND end_user_id = ?", dataHostTestLine, "charlie").Delete(&models.EndUser{}).Error)
		},
	}
	_, err = s.Upload(tokenOf(t, charlieAddr), 4, racingBody, now)
	require.ErrorIs(t, err, ErrDataHostTokenInvalid)
	require.NoError(t, db.Model(&models.DataHostObject{}).Where("app_id = ? AND end_user_id = ?", dataHostTestLine, "charlie").Count(&count).Error)
	require.Zero(t, count)
	entries, err := os.ReadDir(filepath.Join(root, dataHostTestLine, "charlie"))
	require.NoError(t, err)
	require.Empty(t, entries, "mid-upload erasure must leave no orphaned file on disk")
}
