package services

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termkeys"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var identityTestNow = time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)

var identityTestModels = []any{
	&models.EndUser{}, &models.Credential{}, &models.OAuthBinding{}, &models.Entitlement{}, &models.EnforcementRecord{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.RedeemCode{}, &models.CoinSpend{}, &models.TimeSpend{},
	&models.Device{}, &models.ReissueCredential{}, &models.PushMessage{}, &models.PushSend{}, &models.RiskSignal{}, &models.Purchase{},
	&models.Organization{}, &models.SeatGrant{}, &models.OrgProvider{}, &models.SeatLog{},
	&models.CloudVarEntry{}, &models.LinkHostEntry{}, &models.CredHostEntry{}, &models.DataHostObject{}, &models.AppFileCleanupTask{}, &models.TelemetryEvent{},
	&models.TierFeatureMap{}, &models.Pricing{}, &models.Coupon{}, &models.PriceSale{},
}

// testDogKey is the Ed25519 public key of the test dog with serial, as hex.
func testDogKey(serial string) string {
	sum := sha256.Sum256([]byte("test dog " + serial))
	public, _ := ed25519.NewKeyFromSeed(sum[:]).Public().(ed25519.PublicKey)
	return hex.EncodeToString(public)
}

// dogInput is a hardkey identity for the test dog with serial, on no line yet.
func dogInput(serial string) CreateEndUserInput {
	return CreateEndUserInput{Mode: models.EndUserModeHardKey, DogSerial: serial, DogID: testDogKey(serial), DogKeyVer: termcrypto.DogKeyEd25519}
}

func onLine(input CreateEndUserInput, appID string) CreateEndUserInput {
	input.AppID = appID
	return input
}

func withSerial(input CreateEndUserInput, serial string) CreateEndUserInput {
	input.DogSerial = serial
	return input
}

func withKeyVer(input CreateEndUserInput, keyVer string) CreateEndUserInput {
	input.DogKeyVer = keyVer
	return input
}

func setupIdentityServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(identityTestModels...))
	return db
}

// openConcurrentIdentityTestDB uses a WAL file database, so concurrent writers wait on each
// other the way they do in production instead of failing on a shared-cache table lock.
func openConcurrentIdentityTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "identity.db") + "?_pragma=busy_timeout=10000&_pragma=journal_mode=WAL"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(8)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(identityTestModels...))
	return db
}

// useFastIdentityKdf keeps Argon2id cheap in tests while running the same code path.
func useFastIdentityKdf(t *testing.T, memoryMiB int) {
	t.Helper()
	previous := config.ConfigData
	cfg := config.DefaultConfig()
	cfg.Password.KdfMemory = memoryMiB
	cfg.Password.KdfTime = 1
	config.ConfigData = cfg
	t.Cleanup(func() { config.ConfigData = previous })
}

// newOAuthIdentity creates an identity without credential material, which skips the slow hash.
func newOAuthIdentity(t *testing.T, db *gorm.DB, appID string) *Identity {
	t.Helper()
	identity, err := NewIdentityService(db).CreateEndUser(CreateEndUserInput{AppID: appID, Mode: models.EndUserModeOAuthID, Now: identityTestNow})
	require.NoError(t, err)
	return identity
}

func testCardCode(t *testing.T, seed string) string {
	t.Helper()
	code, err := kit.DeriveCardCode(seed)
	require.NoError(t, err)
	return code
}

func TestCreateEndUserStoresNoPlaintextCredentials(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db := setupIdentityServiceTestDB(t)
	identity, err := NewIdentityService(db).CreateEndUser(CreateEndUserInput{
		AppID: "line-1", Mode: models.EndUserModeAccount, UserName: " alice ", Password: "Correct-Horse-9",
		Email: "Alice@Example.COM", Phone: "+86 138 0000 0000", OrganizationID: "org-7", Now: identityTestNow,
	})
	require.NoError(t, err)
	require.Equal(t, models.EndUserModeAccount, identity.EndUser.Mode)
	require.Equal(t, identity.EndUser.EndUserID, identity.Credential.EndUserID)
	require.Equal(t, identity.EndUser.EndUserID, identity.Entitlement.EndUserID)

	var stored models.Credential
	require.NoError(t, db.Where("end_user_id = ?", identity.EndUser.EndUserID).Take(&stored).Error)
	require.Equal(t, "alice", *stored.UserName)
	require.True(t, strings.HasPrefix(*stored.PasswordHash, "$argon2id$"), *stored.PasswordHash)
	require.NotContains(t, *stored.Email, "example")
	require.NotContains(t, *stored.Phone, "138")
	email, err := kit.OpenContact(*stored.Email)
	require.NoError(t, err)
	require.Equal(t, "alice@example.com", email)
	require.NotEmpty(t, *stored.EmailDigest)
	require.NotEmpty(t, *stored.PhoneDigest)
	require.Equal(t, "org-7", *stored.OrganizationID)
	require.Nil(t, stored.CardNumber)
	require.Nil(t, stored.DogID)

	var entitlement models.Entitlement
	require.NoError(t, db.Where("end_user_id = ?", identity.EndUser.EndUserID).Take(&entitlement).Error)
	require.Nil(t, entitlement.ExpiresAt)
	require.Zero(t, entitlement.CoinBalance)
	require.Empty(t, entitlement.ActiveTier)
}

func TestCreateEndUserHashesTheCardNumber(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	code := testCardCode(t, "card-seed")
	identity, err := NewIdentityService(db).CreateEndUser(CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeOneCard, CardCode: code, Now: identityTestNow})
	require.NoError(t, err)
	hash, err := kit.HashCardCode(code)
	require.NoError(t, err)
	require.Equal(t, hash, *identity.Credential.CardNumber)
	require.NotContains(t, *identity.Credential.CardNumber, strings.ReplaceAll(code, "-", ""))
}

func TestCreateEndUserEnforcesWhatEachModeTakes(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db := setupIdentityServiceTestDB(t)
	service := NewIdentityService(db)
	card := testCardCode(t, "mode-card")
	cases := []struct {
		name  string
		input CreateEndUserInput
		want  error
	}{
		{"no line", CreateEndUserInput{Mode: models.EndUserModeOAuthID}, ErrCredentialIncomplete},
		{"unknown mode", CreateEndUserInput{AppID: "line-1", Mode: "guest"}, ErrIdentityModeInvalid},
		{"account without password", CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeAccount, UserName: "bob"}, ErrCredentialIncomplete},
		{"account without login name", CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeAccount, Password: "Correct-Horse-9"}, ErrCredentialIncomplete},
		{"account with card", CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeAccount, UserName: "bob", Password: "Correct-Horse-9", CardCode: card}, ErrCredentialIncomplete},
		{"onecard with password", CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeOneCard, CardCode: card, Password: "Correct-Horse-9"}, ErrCredentialIncomplete},
		{"onecard with email", CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeOneCard, CardCode: card, Email: "a@b.co"}, ErrCredentialIncomplete},
		{"hardkey with blank dog", CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeHardKey, DogID: "  "}, ErrCredentialIncomplete},
		{"hardkey without serial", onLine(CreateEndUserInput{Mode: models.EndUserModeHardKey, DogID: testDogKey("x"), DogKeyVer: "ed25519"}, "line-1"), ErrCredentialIncomplete},
		{"hardkey with a key of another algorithm", onLine(withKeyVer(dogInput("HK-1"), "p256"), "line-1"), termkeys.ErrDogKeyInvalid},
		{"hardkey with an unknown algorithm", onLine(withKeyVer(dogInput("HK-1"), "rsa"), "line-1"), termkeys.ErrDogKeyInvalid},
		{"hardkey with a spaced serial", onLine(dogInput("HK 1"), "line-1"), ErrDogSerialInvalid},
		{"account with a dog serial", CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeAccount, UserName: "bob", Password: "Correct-Horse-9", DogSerial: "HK-1"}, ErrCredentialIncomplete},
		{"oauthid with user name", CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeOAuthID, UserName: "bob"}, ErrCredentialIncomplete},
		{"user name with a space", CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeAccount, UserName: "bo b", Password: "Correct-Horse-9"}, ErrUserNameInvalid},
		{"overlong user name", CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeAccount, UserName: strings.Repeat("x", 65), Password: "Correct-Horse-9"}, ErrUserNameInvalid},
	}
	for _, tc := range cases {
		_, err := service.CreateEndUser(tc.input)
		require.ErrorIs(t, err, tc.want, tc.name)
	}
	_, err := service.CreateEndUser(CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeAccount, UserName: "bob", Password: "weak"})
	require.Error(t, err, "the account password policy applies")

	var count int64
	require.NoError(t, db.Model(&models.EndUser{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestCreateEndUserReportsWhichLoginIsTaken(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db := setupIdentityServiceTestDB(t)
	service := NewIdentityService(db)
	card := testCardCode(t, "taken-card")
	first := []CreateEndUserInput{
		{AppID: "line-1", Mode: models.EndUserModeAccount, UserName: "carol", Password: "Correct-Horse-9"},
		{AppID: "line-1", Mode: models.EndUserModeAccount, Email: "carol@example.com", Password: "Correct-Horse-9"},
		{AppID: "line-1", Mode: models.EndUserModeAccount, Phone: "13800000000", Password: "Correct-Horse-9"},
		{AppID: "line-1", Mode: models.EndUserModeOneCard, CardCode: card},
		onLine(dogInput("HK-1"), "line-1"),
	}
	for _, input := range first {
		_, err := service.CreateEndUser(input)
		require.NoError(t, err)
	}
	cases := []struct {
		input CreateEndUserInput
		want  error
	}{
		{CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeAccount, UserName: "carol", Password: "Correct-Horse-9"}, ErrUserNameTaken},
		{CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeAccount, Email: "CAROL@example.com", Password: "Correct-Horse-9"}, ErrEmailTaken},
		{CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeAccount, Phone: "138-0000-0000", Password: "Correct-Horse-9"}, ErrPhoneTaken},
		{CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeOneCard, CardCode: strings.ToLower(card)}, ErrCardNumberTaken},
		// The same dog under another serial, and another dog under the same serial.
		{onLine(withSerial(dogInput("HK-1"), "HK-2"), "line-1"), ErrDogIDTaken},
		{onLine(withSerial(dogInput("HK-3"), "hk-1"), "line-1"), ErrDogSerialTaken},
	}
	for _, tc := range cases {
		_, err := service.CreateEndUser(tc.input)
		require.ErrorIs(t, err, tc.want)
	}
	var count int64
	require.NoError(t, db.Model(&models.EndUser{}).Count(&count).Error)
	require.EqualValues(t, len(first), count, "a rejected credential leaves no identity behind")

	for _, tc := range cases {
		input := tc.input
		input.AppID = "line-2"
		_, err := service.CreateEndUser(input)
		require.NoError(t, err, "another line has its own namespace")
	}
}

func TestIdentityLookupsFindTheRightIdentity(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db := setupIdentityServiceTestDB(t)
	service := NewIdentityService(db)
	card := testCardCode(t, "lookup-card")
	account, err := service.CreateEndUser(CreateEndUserInput{
		AppID: "line-1", Mode: models.EndUserModeAccount, UserName: "dave", Email: "dave@example.com", Phone: "+8613900000000", Password: "Correct-Horse-9",
	})
	require.NoError(t, err)
	onecard, err := service.CreateEndUser(CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeOneCard, CardCode: card})
	require.NoError(t, err)
	hardkey, err := service.CreateEndUser(onLine(dogInput("hk-9"), "line-1"))
	require.NoError(t, err)
	require.Equal(t, "HK-9", *hardkey.Credential.DogSerial, "serials are kept upper-cased")

	found, err := service.FindByUserName("line-1", " dave ")
	require.NoError(t, err)
	require.Equal(t, account.EndUser.EndUserID, found.EndUser.EndUserID)
	require.Equal(t, account.Entitlement.EntitlementID, found.Entitlement.EntitlementID)

	found, err = service.FindByContact("line-1", kit.ContactEmail, "DAVE@Example.com")
	require.NoError(t, err)
	require.Equal(t, account.EndUser.EndUserID, found.EndUser.EndUserID)
	found, err = service.FindByContact("line-1", kit.ContactPhone, "+86 139 0000 0000")
	require.NoError(t, err)
	require.Equal(t, account.EndUser.EndUserID, found.EndUser.EndUserID)

	// Card numbers are read back tolerantly: case, separators and O/I look-alikes do not matter.
	typed := strings.NewReplacer("-", "", "0", "o", "1", "l").Replace(strings.ToLower(card))
	found, err = service.FindByCardCode("line-1", typed)
	require.NoError(t, err)
	require.Equal(t, onecard.EndUser.EndUserID, found.EndUser.EndUserID)

	found, err = service.FindByDogID("line-1", strings.ToUpper(testDogKey("hk-9")))
	require.NoError(t, err)
	require.Equal(t, hardkey.EndUser.EndUserID, found.EndUser.EndUserID)
	found, err = service.FindByDogSerial("line-1", " hk-9 ")
	require.NoError(t, err)
	require.Equal(t, hardkey.EndUser.EndUserID, found.EndUser.EndUserID)

	found, err = service.Get("line-1", hardkey.EndUser.EndUserID)
	require.NoError(t, err)
	require.Equal(t, models.EndUserModeHardKey, found.EndUser.Mode)

	misses := []func() (*Identity, error){
		func() (*Identity, error) { return service.FindByUserName("line-2", "dave") },
		func() (*Identity, error) { return service.FindByUserName("line-1", "Dave") },
		func() (*Identity, error) { return service.FindByUserName("line-1", " ") },
		func() (*Identity, error) { return service.FindByContact("line-1", kit.ContactEmail, "not-an-email") },
		func() (*Identity, error) { return service.FindByCardCode("line-1", "garbage") },
		func() (*Identity, error) { return service.FindByCardCode("line-2", card) },
		func() (*Identity, error) { return service.FindByDogID("line-1", "") },
		func() (*Identity, error) { return service.FindByDogSerial("line-1", "HK-10") },
		func() (*Identity, error) { return service.Get("line-2", hardkey.EndUser.EndUserID) },
	}
	for i, miss := range misses {
		_, err := miss()
		require.ErrorIs(t, err, ErrEndUserNotFound, "miss %d", i)
	}
}

func TestVerifyPasswordRehashesOutdatedParameters(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db := setupIdentityServiceTestDB(t)
	service := NewIdentityService(db)
	identity, err := service.CreateEndUser(CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeAccount, UserName: "erin", Password: "Correct-Horse-9"})
	require.NoError(t, err)
	original := *identity.Credential.PasswordHash

	ok, err := service.VerifyPassword(identity, "Wrong-Horse-9")
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = service.VerifyPassword(identity, "Correct-Horse-9")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, original, *identity.Credential.PasswordHash, "current parameters need no rehash")

	useFastIdentityKdf(t, 16)
	ok, err = service.VerifyPassword(identity, "Correct-Horse-9")
	require.NoError(t, err)
	require.True(t, ok)
	require.Contains(t, *identity.Credential.PasswordHash, "m=16384")
	var stored models.Credential
	require.NoError(t, db.Where("credential_id = ?", identity.Credential.CredentialID).Take(&stored).Error)
	require.Equal(t, *identity.Credential.PasswordHash, *stored.PasswordHash)

	// A stale copy must not overwrite a password changed in between.
	stale := &Identity{Credential: models.Credential{CredentialID: identity.Credential.CredentialID, PasswordHash: &original}}
	useFastIdentityKdf(t, 24)
	ok, err = service.VerifyPassword(stale, "Correct-Horse-9")
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, db.Where("credential_id = ?", identity.Credential.CredentialID).Take(&stored).Error)
	require.Contains(t, *stored.PasswordHash, "m=16384")

	oauth := newOAuthIdentity(t, db, "line-1")
	ok, err = service.VerifyPassword(oauth, "Correct-Horse-9")
	require.NoError(t, err)
	require.False(t, ok, "an identity without a password never matches")
}

func TestTouchLastSeenRecordsTheTime(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewIdentityService(db)
	identity := newOAuthIdentity(t, db, "line-1")
	seen := identityTestNow.Add(time.Hour)
	require.NoError(t, service.TouchLastSeen("line-1", identity.EndUser.EndUserID, seen))
	found, err := service.Get("line-1", identity.EndUser.EndUserID)
	require.NoError(t, err)
	require.NotNil(t, found.EndUser.LastSeenAt)
	require.True(t, seen.Equal(*found.EndUser.LastSeenAt))
	require.ErrorIs(t, service.TouchLastSeen("line-2", identity.EndUser.EndUserID, seen), ErrEndUserNotFound)
}
