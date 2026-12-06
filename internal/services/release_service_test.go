package services

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const releaseLine = "Hex-Rl5e-Line"

type releaseFixture struct {
	t       *testing.T
	service *VersionService
	db      *gorm.DB
	private ed25519.PrivateKey
}

// newReleaseFixture makes a line with a registered code signing key.
func newReleaseFixture(t *testing.T) *releaseFixture {
	t.Helper()
	service, db := setupVersionServiceTest(t)
	require.NoError(t, db.Create(&models.App{AppID: releaseLine, UserID: "owner", Name: "Line", Status: models.AppStatusActive}).Error)
	f := &releaseFixture{t: t, service: service, db: db}
	f.rotate()
	return f
}

func (f *releaseFixture) rotate() string {
	f.t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(f.t, err)
	f.private = private
	_, current, err := f.service.SetCodeSignKey(releaseLine, codesign.EncodePublicKey(public))
	require.NoError(f.t, err)
	return current
}

func (f *releaseFixture) publish(number string, code int64, platform string) *models.Version {
	f.t.Helper()
	version, err := f.service.PublishVersion(releaseLine, PublishVersionInput{VersionNumber: number, VersionCode: code, Platform: platform}, time.Now())
	require.NoError(f.t, err)
	return version
}

func (f *releaseFixture) manifestFor(version *models.Version, minCode int64) []byte {
	f.t.Helper()
	raw, err := codesign.Encode(&codesign.Manifest{
		Format: codesign.Format, SoftwareID: strings.ReplaceAll(releaseLine, "-", ""), VersionID: version.VersionID,
		VersionNumber: version.VersionNumber, VersionCode: version.VersionCode, Platform: version.Platform,
		DownloadURL: "https://cdn.example.com/" + version.VersionNumber + ".exe", SizeBytes: 2048,
		SHA256: strings.Repeat("0f", 32), MinVersionCode: minCode,
	})
	require.NoError(f.t, err)
	return raw
}

// release publishes a version and hands in its manifest.
func (f *releaseFixture) release(number string, code int64, platform string, minCode int64) *models.Version {
	f.t.Helper()
	version := f.publish(number, code, platform)
	raw := f.manifestFor(version, minCode)
	stored, err := f.service.SubmitManifest(version.VersionID, raw, codesign.Sign(f.private, raw))
	require.NoError(f.t, err)
	return stored
}

func (f *releaseFixture) pick(current *models.Version) string {
	f.t.Helper()
	target, err := f.service.PickRelease(current)
	require.NoError(f.t, err)
	if target == nil {
		return ""
	}
	return target.VersionNumber
}

func TestPublishingRecordsTheKeyTheBuildEmbeds(t *testing.T) {
	f := newReleaseFixture(t)
	first := f.publish("1.0.0", 1, "")
	require.Len(t, first.CodeSignFP, 32)

	keyless, db := setupVersionServiceTest(t)
	require.NoError(t, db.Create(&models.App{AppID: "line-2", UserID: "owner", Name: "Other"}).Error)
	version, err := keyless.PublishVersion("line-2", PublishVersionInput{VersionNumber: "1.0.0", VersionCode: 1}, time.Now())
	require.NoError(t, err)
	require.Empty(t, version.CodeSignFP, "a line without a key publishes builds that are never offered")
}

func TestVersionNumbersAndCodesCountPerPlatform(t *testing.T) {
	f := newReleaseFixture(t)
	f.publish("1.2.0", 120, "windows")
	f.publish("1.2.0", 120, "macos")
	_, err := f.service.PublishVersion(releaseLine, PublishVersionInput{VersionNumber: "1.2.0", VersionCode: 130, Platform: "windows"}, time.Now())
	require.ErrorIs(t, err, ErrVersionNumberTaken)
	_, err = f.service.PublishVersion(releaseLine, PublishVersionInput{VersionNumber: "1.2.0", VersionCode: 200, Platform: "all"}, time.Now())
	require.ErrorIs(t, err, ErrVersionNumberTaken, "a build for all platforms takes the number everywhere")
	_, err = f.service.PublishVersion(releaseLine, PublishVersionInput{VersionNumber: "1.3.0", VersionCode: 120, Platform: "all"}, time.Now())
	var inputErr *VersionInputError
	require.True(t, errors.As(err, &inputErr), "a build for all platforms needs a code above every platform")
	f.publish("1.3.0", 121, "all")
	_, err = f.service.PublishVersion(releaseLine, PublishVersionInput{VersionNumber: "1.3.1", VersionCode: 121, Platform: "linux"}, time.Now())
	require.True(t, errors.As(err, &inputErr), "the build for all platforms counts on linux")
	f.publish("1.3.1", 122, "linux")
}

func TestPickReleaseOffersTheNewestInstallableBuild(t *testing.T) {
	f := newReleaseFixture(t)
	old := f.publish("1.0.0", 100, "windows")
	f.release("1.1.0", 110, "windows", 0)
	f.release("1.2.0", 120, "windows", 0)
	current := f.publish("1.9.0", 190, "windows")
	f.release("2.0.0", 200, "windows", 110)
	require.Equal(t, "1.2.0", f.pick(old), "2.0.0 does not install over code 100")
	require.Equal(t, "2.0.0", f.pick(current))

	f.publish("2.1.0", 210, "windows")
	require.Equal(t, "2.0.0", f.pick(current), "a build without a manifest is never offered")

	mac := f.publish("1.0.0", 100, "macos")
	require.Empty(t, f.pick(mac), "builds of another platform are not offered")
	f.release("2.2.0", 220, "all", 0)
	require.Equal(t, "2.2.0", f.pick(mac), "builds for all platforms are")

	_, _, err := f.service.RevokeVersion(f.publish("2.3.0", 230, "macos").VersionID, time.Now())
	require.NoError(t, err)
	require.Equal(t, "2.2.0", f.pick(mac), "revoked builds are not offered")
}

func TestPickReleaseOnAPlatformlessBuildLooksAtBuildsForAllOnly(t *testing.T) {
	f := newReleaseFixture(t)
	all := f.publish("1.0.0", 100, "all")
	f.release("1.1.0", 110, "windows", 0)
	require.Empty(t, f.pick(all))
	f.release("1.2.0", 120, "all", 0)
	require.Equal(t, "1.2.0", f.pick(all))
}

func TestARotatedKeyStopsOffersToEarlierBuilds(t *testing.T) {
	f := newReleaseFixture(t)
	old := f.publish("1.0.0", 100, "windows")
	f.release("1.1.0", 110, "windows", 0)
	f.rotate()
	f.release("1.2.0", 120, "windows", 0)
	require.Equal(t, "1.1.0", f.pick(old), "only builds signed with the key the old build embeds")

	_, err := f.service.SubmitManifest(old.VersionID, f.manifestFor(old, 0), codesign.Sign(f.private, f.manifestFor(old, 0)))
	var inputErr *VersionInputError
	require.True(t, errors.As(err, &inputErr))
	require.Contains(t, inputErr.Message, "换钥之前")
}

func TestSubmitManifestChecksEverything(t *testing.T) {
	f := newReleaseFixture(t)
	version := f.publish("1.2.0", 120, "windows")
	raw := f.manifestFor(version, 0)
	refused := func(raw, sig []byte, message string) {
		t.Helper()
		_, err := f.service.SubmitManifest(version.VersionID, raw, sig)
		var inputErr *VersionInputError
		require.True(t, errors.As(err, &inputErr), "%v", err)
		require.Contains(t, inputErr.Message, message)
	}
	_, otherKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	refused(raw, codesign.Sign(otherKey, raw), "签名验不过")
	refused(raw, codesign.Sign(f.private, raw)[:32], "签名验不过")

	for field, change := range map[string]func(*codesign.Manifest){
		"软件线":   func(m *codesign.Manifest) { m.SoftwareID = "Hex-Othr-Line" },
		"版本 ID": func(m *codesign.Manifest) { m.VersionID = "vr-0000-0000" },
		"版本号":   func(m *codesign.Manifest) { m.VersionNumber = "1.2.1" },
		"版本码":   func(m *codesign.Manifest) { m.VersionCode = 121 },
		"平台":    func(m *codesign.Manifest) { m.Platform = "macos" },
	} {
		manifest, err := codesign.Parse(raw)
		require.NoError(t, err)
		change(manifest)
		changed, err := codesign.Encode(manifest)
		require.NoError(t, err)
		refused(changed, codesign.Sign(f.private, changed), field)
	}
	refused([]byte("not a manifest"), codesign.Sign(f.private, []byte("not a manifest")), "清单格式不对")

	stored, err := f.service.SubmitManifest(version.VersionID, raw, codesign.Sign(f.private, raw))
	require.NoError(t, err)
	require.Equal(t, "https://cdn.example.com/1.2.0.exe", stored.DownloadURL)
	require.EqualValues(t, 2048, stored.SizeBytes)

	moved := f.manifestFor(version, 100)
	_, err = f.service.SubmitManifest(version.VersionID, moved, codesign.Sign(f.private, moved))
	require.NoError(t, err, "a later manifest replaces the earlier one")
	reloaded, err := f.service.GetVersion(version.VersionID)
	require.NoError(t, err)
	require.EqualValues(t, 100, reloaded.MinVersionCode)
	require.Equal(t, moved, reloaded.Manifest, "kept exactly as received")

	_, _, err = f.service.RevokeVersion(version.VersionID, time.Now())
	require.NoError(t, err)
	_, err = f.service.SubmitManifest(version.VersionID, raw, codesign.Sign(f.private, raw))
	require.ErrorIs(t, err, ErrVersionRevoked)
}

func TestSetCodeSignKeyTakesEd25519KeysOnly(t *testing.T) {
	f := newReleaseFixture(t)
	_, _, err := f.service.SetCodeSignKey(releaseLine, "not a key")
	require.ErrorIs(t, err, ErrCodeSignKeyInvalid)
	var app models.App
	require.NoError(t, f.db.Take(&app, "app_id = ?", releaseLine).Error)
	_, _, err = f.service.SetCodeSignKey(releaseLine, app.CodeSignKey)
	require.ErrorIs(t, err, ErrCodeSignKeySame)

	before := app.CodeSignKey
	key, err := codesign.ParsePublicKey(before)
	require.NoError(t, err)
	public, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	previous, current, err := f.service.SetCodeSignKey(releaseLine, codesign.EncodePublicKey(public))
	require.NoError(t, err)
	require.Equal(t, codesign.Fingerprint(key), previous)
	require.Equal(t, codesign.Fingerprint(public), current)

	keyless := f.publish("1.0.0", 1, "")
	require.NoError(t, f.db.Model(&models.Version{}).Where("version_id = ?", keyless.VersionID).Update("code_sign_fp", "").Error)
	raw := f.manifestFor(keyless, 0)
	_, err = f.service.SubmitManifest(keyless.VersionID, raw, raw)
	var inputErr *VersionInputError
	require.True(t, errors.As(err, &inputErr))
	require.Contains(t, inputErr.Message, "发布时还没登记")
}

func TestSubmitManifestSupportsV2AndRejectsExpiredOrInvalidV2(t *testing.T) {
	f := newReleaseFixture(t)
	version := f.publish("2.0.0", 200, "windows")
	now := time.Now().UTC()

	encodeV2 := func(mutate func(*codesign.Manifest)) []byte {
		t.Helper()
		m := &codesign.Manifest{
			Format: codesign.FormatV2, SoftwareID: strings.ReplaceAll(releaseLine, "-", ""),
			VersionID: version.VersionID, VersionNumber: version.VersionNumber,
			VersionCode: version.VersionCode, Platform: version.Platform,
			DownloadURL: "https://cdn.example.com/2.0.0.exe", SizeBytes: 4096,
			SHA256: strings.Repeat("ab", 32), MinVersionCode: 100,
			IssuedAt: now.Add(-time.Minute).UnixMilli(), ExpiresAt: now.Add(24 * time.Hour).UnixMilli(),
			MinEpoch: 2,
		}
		if mutate != nil {
			mutate(m)
		}
		raw, err := codesign.Encode(m)
		require.NoError(t, err)
		return raw
	}

	// Valid fresh v2 manifest succeeds.
	rawFresh := encodeV2(nil)
	stored, err := f.service.SubmitManifest(version.VersionID, rawFresh, codesign.Sign(f.private, rawFresh))
	require.NoError(t, err)
	require.Equal(t, rawFresh, stored.Manifest)
	require.Equal(t, "https://cdn.example.com/2.0.0.exe", stored.DownloadURL)

	// Cross-version signature (v1 prefix on v2 raw) must be rejected.
	_, err = f.service.SubmitManifest(version.VersionID, rawFresh, codesign.SignFor(f.private, codesign.Format, rawFresh))
	var inputErr *VersionInputError
	require.ErrorAs(t, err, &inputErr)
	require.Contains(t, inputErr.Message, "签名验不过")

	// Expired v2 manifest must be rejected on SubmitManifest and CheckManifest.
	rawExpired := encodeV2(func(m *codesign.Manifest) {
		m.IssuedAt = now.Add(-2 * time.Hour).UnixMilli()
		m.ExpiresAt = now.Add(-time.Second).UnixMilli()
	})
	_, err = f.service.SubmitManifest(version.VersionID, rawExpired, codesign.Sign(f.private, rawExpired))
	require.ErrorAs(t, err, &inputErr)
	require.Contains(t, inputErr.Message, "过期")

	// Future-dated v2 manifest (> 24h ahead) must be rejected.
	rawFuture := encodeV2(func(m *codesign.Manifest) {
		m.IssuedAt = now.Add(25 * time.Hour).UnixMilli()
		m.ExpiresAt = now.Add(48 * time.Hour).UnixMilli()
	})
	_, err = f.service.SubmitManifest(version.VersionID, rawFuture, codesign.Sign(f.private, rawFuture))
	require.ErrorAs(t, err, &inputErr)
	require.Contains(t, inputErr.Message, "签发时间")

	// Non-HTTPS download URL in a v2 manifest must be rejected even if signed with the right key.
	rawHTTP := []byte(strings.Replace(string(rawFresh), "https://", "http://", 1))
	_, err = f.service.SubmitManifest(version.VersionID, rawHTTP, codesign.Sign(f.private, rawHTTP))
	require.ErrorAs(t, err, &inputErr)
	require.Contains(t, inputErr.Message, "https")
}
