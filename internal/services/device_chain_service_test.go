package services

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupDeviceChainTest(t *testing.T) (*DeviceChainService, *gorm.DB, *models.App) {
	t.Helper()
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Device{}, &models.ReissueCredential{}))
	core.InitMemoryCache()
	day := 24 * 3600
	return NewDeviceChainService(db), db, &models.App{AppID: "line-chain", ReissueTTLSeconds: &day}
}

func openTestChain(t *testing.T, service *DeviceChainService, app *models.App, endUserID, device string, now time.Time) *IssuedChain {
	t.Helper()
	issued, err := service.OpenChain(OpenChainInput{App: app, EndUserID: endUserID, DeviceID: device, Now: now})
	require.NoError(t, err)
	return issued
}

func TestOpenChainIssuesAKeyAndExpiresWithinTheJitteredLineTTL(t *testing.T) {
	service, db, app := setupDeviceChainTest(t)
	now := time.Now().UTC().Truncate(time.Second)

	issued := openTestChain(t, service, app, "user-1", "machine-a", now)
	require.Len(t, issued.ReissueKey, ReissueKeySize)
	require.EqualValues(t, 1, issued.Chain.Generation)
	ttl := issued.Chain.ExpiresAt.Sub(now)
	require.GreaterOrEqual(t, ttl, 24*time.Hour)
	require.LessOrEqual(t, ttl, 24*time.Hour+24*time.Hour*time.Duration(config.GetTerminalTTLJitterPercent())/100)

	var stored models.ReissueCredential
	require.NoError(t, db.Take(&stored, "chain_id = ?", issued.Chain.ChainID).Error)
	require.NotContains(t, stored.ReissueKey, string(issued.ReissueKey), "the key must be sealed at rest")
	var devices int64
	require.NoError(t, db.Model(&models.Device{}).Count(&devices).Error)
	require.EqualValues(t, 1, devices)
}

func TestOpenChainOnTheSameDeviceReplacesTheOldChain(t *testing.T) {
	service, db, app := setupDeviceChainTest(t)
	now := time.Now().UTC()

	first := openTestChain(t, service, app, "user-1", "machine-a", now)
	second := openTestChain(t, service, app, "user-1", " machine-a ", now.Add(time.Minute))
	require.Equal(t, first.Chain.DeviceID, second.Chain.DeviceID, "the same machine is the same device")
	count, err := service.CountLiveChains("user-1", now.Add(2*time.Minute))
	require.NoError(t, err)
	require.EqualValues(t, 1, count)

	var old models.ReissueCredential
	require.NoError(t, db.Take(&old, "chain_id = ?", first.Chain.ChainID).Error)
	require.NotNil(t, old.RevokedAt)

	openTestChain(t, service, app, "user-1", "machine-b", now.Add(3*time.Minute))
	openTestChain(t, service, app, "user-2", "machine-a", now.Add(3*time.Minute))
	count, err = service.CountLiveChains("user-1", now.Add(4*time.Minute))
	require.NoError(t, err)
	require.EqualValues(t, 2, count, "another machine takes another slot; another identity does not")
	chains, err := service.LiveChains("user-1", now.Add(4*time.Minute))
	require.NoError(t, err)
	require.Equal(t, second.Chain.ChainID, chains[0].ChainID, "oldest first")
}

func TestOpenChainRejectsAnEmptyDevice(t *testing.T) {
	service, _, app := setupDeviceChainTest(t)
	_, err := service.OpenChain(OpenChainInput{App: app, EndUserID: "user-1", DeviceID: "  ", Now: time.Now()})
	require.Error(t, err)
}

func TestRotateChainIsACompareAndSwapAndRemembersTheOldKey(t *testing.T) {
	service, _, app := setupDeviceChainTest(t)
	now := time.Now().UTC()
	issued := openTestChain(t, service, app, "user-1", "machine-a", now)

	rotated, err := service.RotateChain(issued.Chain.ChainID, 1, now.Add(time.Minute))
	require.NoError(t, err)
	require.EqualValues(t, 2, rotated.Chain.Generation)
	require.NotEqual(t, issued.Chain.ReissueKeyID, rotated.Chain.ReissueKeyID)
	require.False(t, bytes.Equal(issued.ReissueKey, rotated.ReissueKey))

	_, err = service.RotateChain(issued.Chain.ChainID, 1, now.Add(2*time.Minute))
	require.ErrorIs(t, err, ErrChainMoved, "a second rotation of the same generation loses")

	chain, key, err := service.FindByKeyID(rotated.Chain.ReissueKeyID, now.Add(3*time.Minute))
	require.NoError(t, err)
	require.Equal(t, issued.Chain.ChainID, chain.ChainID)
	require.Equal(t, rotated.ReissueKey, key)

	_, _, err = service.FindByKeyID(issued.Chain.ReissueKeyID, now.Add(3*time.Minute))
	var stale *StaleReissueKeyError
	require.ErrorAs(t, err, &stale)
	require.Equal(t, issued.Chain.ChainID, stale.ChainID)
	require.EqualValues(t, 1, stale.Generation)
	require.Equal(t, issued.ReissueKey, stale.Key, "the old key is kept so possession can be proven")

	_, _, err = service.FindByKeyID("made-up", now)
	require.ErrorIs(t, err, ErrReissueKeyUnknown)
}

func TestRevokedAndExpiredChainsCannotBeUsed(t *testing.T) {
	service, _, app := setupDeviceChainTest(t)
	now := time.Now().UTC()
	issued := openTestChain(t, service, app, "user-1", "machine-a", now)

	_, _, err := service.FindByKeyID(issued.Chain.ReissueKeyID, issued.Chain.ExpiresAt)
	require.ErrorIs(t, err, ErrChainGone, "a chain is gone at its expiry")
	_, err = service.RotateChain(issued.Chain.ChainID, 1, issued.Chain.ExpiresAt)
	require.ErrorIs(t, err, ErrChainGone)

	require.NoError(t, service.RevokeChain(issued.Chain.ChainID, now.Add(time.Minute)))
	_, _, err = service.FindByKeyID(issued.Chain.ReissueKeyID, now.Add(2*time.Minute))
	require.ErrorIs(t, err, ErrChainGone)
	_, err = service.RotateChain("missing", 1, now)
	require.ErrorIs(t, err, ErrChainGone)
}

func TestRevokeOldestAndAllChainsOfAnIdentity(t *testing.T) {
	service, _, app := setupDeviceChainTest(t)
	now := time.Now().UTC()
	first := openTestChain(t, service, app, "user-1", "machine-a", now)
	openTestChain(t, service, app, "user-1", "machine-b", now.Add(time.Minute))
	openTestChain(t, service, app, "user-1", "machine-c", now.Add(2*time.Minute))

	oldest, err := service.RevokeOldestChain("user-1", now.Add(3*time.Minute))
	require.NoError(t, err)
	require.Equal(t, first.Chain.ChainID, oldest.ChainID)
	count, err := service.CountLiveChains("user-1", now.Add(4*time.Minute))
	require.NoError(t, err)
	require.EqualValues(t, 2, count)

	ended, err := service.RevokeEndUserChains(app.AppID, "user-1", now.Add(5*time.Minute))
	require.NoError(t, err)
	require.EqualValues(t, 2, ended)
	_, err = service.RevokeOldestChain("user-1", now.Add(6*time.Minute))
	require.ErrorIs(t, err, ErrChainGone)
}

func TestReissueTTLForFallsBackToThePlatformDefault(t *testing.T) {
	require.Equal(t, config.GetTerminalReissueTTL(), ReissueTTLFor(&models.App{}))
	tooShort := 60
	require.Equal(t, config.GetTerminalReissueTTL(), ReissueTTLFor(&models.App{ReissueTTLSeconds: &tooShort}))
	week := 7 * 24 * 3600
	require.Equal(t, 7*24*time.Hour, ReissueTTLFor(&models.App{ReissueTTLSeconds: &week}))
}

func TestLostDogAndEraseEndTheChains(t *testing.T) {
	service, db, app := setupDeviceChainTest(t)
	identities := NewIdentityService(db)
	now := time.Now().UTC()
	dog, err := identities.CreateEndUser(CreateEndUserInput{AppID: app.AppID, Mode: models.EndUserModeHardKey, DogID: "dog-1", Now: now})
	require.NoError(t, err)
	openTestChain(t, service, app, dog.EndUser.EndUserID, "dog-1", now)

	require.NoError(t, identities.ReportLostDog(app.AppID, dog.EndUser.EndUserID, now.Add(time.Minute)))
	count, err := service.CountLiveChains(dog.EndUser.EndUserID, now.Add(2*time.Minute))
	require.NoError(t, err)
	require.Zero(t, count, "a lost dog cannot rebuild a session")

	require.NoError(t, db.AutoMigrate(&models.Session{}, &models.LoginLog{}))
	require.NoError(t, identities.Erase(app.AppID, dog.EndUser.EndUserID, now.Add(3*time.Minute)))
	var left int64
	require.NoError(t, db.Model(&models.ReissueCredential{}).Where("end_user_id = ?", dog.EndUser.EndUserID).Count(&left).Error)
	require.Zero(t, left)
	require.True(t, errors.Is(db.Take(&models.EndUser{}, "end_user_id = ?", dog.EndUser.EndUserID).Error, gorm.ErrRecordNotFound))
}

func TestCleanDeviceLabelKeepsOnlyWhatIsSafeToShow(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{"  \t\n ", ""},
		{"Windows 11 专业版 · HexClient 3.2", "Windows 11 专业版 · HexClient 3.2"},
		{"evil\u202egnp.exe", "evilgnp.exe"},
		{"bell\x07 and\x00 null", "bell and null"},
		{"bad\xffbytes", "badbytes"},
	} {
		require.Equal(t, tc.want, CleanDeviceLabel(tc.in), "%q", tc.in)
	}
	long := strings.Repeat("长", DeviceLabelMaxRunes) + "尾"
	require.Equal(t, strings.Repeat("长", DeviceLabelMaxRunes), CleanDeviceLabel(long))
}
