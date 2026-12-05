package services

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const dataHostTestLine = "line-data-host"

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
	_, err = s.Upload(token, 4, strings.NewReader("12"), now)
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
	for range config.GetPresignMaxTransfers() {
		release, ok := dataHostTransfers.acquire()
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
		cfg.Presign.MaxTransfers = 10
	})

	now := time.Now()
	_, err = s.SaveQuota(dataHostTestLine, 10, "owner", now)
	require.NoError(t, err)
	locks := recordUpdateLocks(t, db)

	tokens := make([]string, 4)
	for i := range tokens {
		addr, err := s.Presign(dataHostTestLine, "alice", "file-"+string(rune('a'+i))+".bin", true, 6, now)
		require.NoError(t, err)
		tokens[i] = tokenOf(t, addr)
	}
	outcomes := runConcurrently(len(tokens), func(i int) error {
		_, err := s.Upload(tokens[i], 6, strings.NewReader("123456"), now)
		return err
	})
	require.Equal(t, 1, outcomes[nil])
	require.Equal(t, 3, outcomes[ErrCloudQuotaFull])
	require.Contains(t, locks(), (models.DataHostCfg{}).TableName())
}
