package services

import (
	"crypto/ed25519"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"hexlm/database/models"
	"hexlm/internal/termsession"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupVersionServiceTest(t *testing.T) (*VersionService, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Version{}))
	return NewVersionService(db), db
}

func publishTestVersion(t *testing.T, service *VersionService, appID, number string, code int64) *models.Version {
	t.Helper()
	version, err := service.PublishVersion(appID, PublishVersionInput{VersionNumber: number, VersionCode: code}, time.Now())
	require.NoError(t, err)
	return version
}

func TestPublishVersionSealsAFreshKeySeed(t *testing.T) {
	service, db := setupVersionServiceTest(t)
	now := time.Now().UTC().Truncate(time.Second)
	version, err := service.PublishVersion("line-1", PublishVersionInput{
		VersionNumber: " 1.2.0-beta.1 ", VersionCode: 120, Platform: "windows", Title: " First ", Notes: "notes\n",
	}, now)
	require.NoError(t, err)
	require.Regexp(t, `^vr-[1-9A-HJ-NP-Za-km-z]{4}-[1-9A-HJ-NP-Za-km-z]{4}$`, version.VersionID)
	require.Equal(t, "1.2.0-beta.1", version.VersionNumber)
	require.Equal(t, models.VersionStatusActive, version.Status)
	require.Equal(t, "First", version.Title)
	require.Equal(t, "notes", version.Notes)

	var stored models.Version
	require.NoError(t, db.Take(&stored, "version_id = ?", version.VersionID).Error)
	require.NotContains(t, stored.PrivateKey, "=", "the seed is sealed, not stored as plain base64")
	keys, err := OpenVersionKeys(&stored)
	require.NoError(t, err)
	require.Equal(t, keys.PublicKey(), stored.PublicKey, "the public key string matches the sealed seed")
	sign, _, err := termcrypto.ParsePublicKey(stored.PublicKey)
	require.NoError(t, err)
	require.True(t, sign.Equal(keys.Sign.Public().(ed25519.PublicKey)))

	other := publishTestVersion(t, service, "line-1", "1.3.0", 130)
	require.NotEqual(t, stored.PublicKey, other.PublicKey, "every version gets its own keys")

	defaulted := publishTestVersion(t, service, "line-2", "1.0.0", 1)
	require.Equal(t, "all", defaulted.Platform)
}

func TestPublishVersionValidatesTheRequest(t *testing.T) {
	service, _ := setupVersionServiceTest(t)
	publishTestVersion(t, service, "line-1", "1.0.0", 100)

	cases := map[string]PublishVersionInput{
		"not semantic":     {VersionNumber: "1.0", VersionCode: 200},
		"leading zero":     {VersionNumber: "01.0.0", VersionCode: 200},
		"zero code":        {VersionNumber: "2.0.0", VersionCode: 0},
		"code too large":   {VersionNumber: "2.0.0", VersionCode: 1 << 31},
		"unknown platform": {VersionNumber: "2.0.0", VersionCode: 200, Platform: "beos"},
		"long title":       {VersionNumber: "2.0.0", VersionCode: 200, Title: string(make([]rune, 201))},
		"code not newer":   {VersionNumber: "2.0.0", VersionCode: 100},
	}
	for name, input := range cases {
		_, err := service.PublishVersion("line-1", input, time.Now())
		var inputErr *VersionInputError
		require.ErrorAs(t, err, &inputErr, name)
	}

	_, err := service.PublishVersion("line-1", PublishVersionInput{VersionNumber: "1.0.0", VersionCode: 200}, time.Now())
	require.ErrorIs(t, err, ErrVersionNumberTaken)
	_, err = service.PublishVersion("line-2", PublishVersionInput{VersionNumber: "1.0.0", VersionCode: 50}, time.Now())
	require.NoError(t, err, "numbers and codes are per line")
}

func TestPublishVersionCountsRevokedCodes(t *testing.T) {
	service, _ := setupVersionServiceTest(t)
	useSessionStore(t)
	revoked := publishTestVersion(t, service, "line-1", "2.0.0", 200)
	_, _, err := service.RevokeVersion(revoked.VersionID, time.Now())
	require.NoError(t, err)

	_, err = service.PublishVersion("line-1", PublishVersionInput{VersionNumber: "2.0.1", VersionCode: 200}, time.Now())
	var inputErr *VersionInputError
	require.ErrorAs(t, err, &inputErr)
	require.Contains(t, inputErr.Message, "200")
}

func TestListVersionsNewestCodeFirst(t *testing.T) {
	service, _ := setupVersionServiceTest(t)
	publishTestVersion(t, service, "line-1", "1.0.0", 1)
	publishTestVersion(t, service, "line-1", "1.1.0", 5)
	publishTestVersion(t, service, "line-2", "9.0.0", 9)

	versions, err := service.ListVersions("line-1")
	require.NoError(t, err)
	require.Len(t, versions, 2)
	require.Equal(t, "1.1.0", versions[0].VersionNumber)
	require.Equal(t, "1.0.0", versions[1].VersionNumber)
}

func TestRevokeVersionEndsItsSessionsForGood(t *testing.T) {
	service, _ := setupVersionServiceTest(t)
	store := useSessionStore(t)
	now := time.Now()
	version := publishTestVersion(t, service, "line-1", "1.0.0", 1)
	kept := publishTestVersion(t, service, "line-1", "1.1.0", 2)
	for id, versionID := range map[string]string{"s1": version.VersionID, "s2": version.VersionID, "s3": kept.VersionID} {
		_, err := store.Create(termsession.Session{SessionID: id, AppID: "line-1", EndUserID: "user-" + id, ChainID: "chain-" + id,
			VersionID: versionID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour), HardExpiresAt: now.Add(time.Hour)}, 0, now)
		require.NoError(t, err)
	}

	revoked, ended, err := service.RevokeVersion(version.VersionID, now)
	require.NoError(t, err)
	require.Equal(t, models.VersionStatusRevoked, revoked.Status)
	require.Equal(t, 2, ended)
	_, err = store.Get("s1", now)
	var endedErr *termsession.EndedError
	require.ErrorAs(t, err, &endedErr)
	require.Equal(t, termsession.EndRevoked, endedErr.Reason)
	_, err = store.Get("s3", now)
	require.NoError(t, err, "another version keeps its sessions")

	_, _, err = service.RevokeVersion(version.VersionID, now)
	require.ErrorIs(t, err, ErrVersionRevoked, "revocation cannot be repeated or undone")
	_, _, err = service.RevokeVersion("vr-none-none", now)
	require.ErrorIs(t, err, ErrVersionNotFound)
}

func TestDeleteVersionOnlyAfterRevocation(t *testing.T) {
	service, db := setupVersionServiceTest(t)
	useSessionStore(t)
	version := publishTestVersion(t, service, "line-1", "1.0.0", 1)

	_, err := service.DeleteVersion(version.VersionID)
	require.ErrorIs(t, err, ErrVersionNotRevoked)
	_, _, err = service.RevokeVersion(version.VersionID, time.Now())
	require.NoError(t, err)
	deleted, err := service.DeleteVersion(version.VersionID)
	require.NoError(t, err)
	require.Equal(t, "1.0.0", deleted.VersionNumber)

	var count int64
	require.NoError(t, db.Model(&models.Version{}).Count(&count).Error)
	require.Zero(t, count)
	_, err = service.DeleteVersion(version.VersionID)
	require.ErrorIs(t, err, ErrVersionNotFound)
}

func TestOpenVersionKeysRejectsACorruptSeed(t *testing.T) {
	_, err := OpenVersionKeys(&models.Version{PrivateKey: "not sealed"})
	require.Error(t, err)
}
