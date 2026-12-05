package services

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/kittest"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupMFAServiceTest(t *testing.T) (*gorm.DB, *MFAService, models.User, MFAPrincipal) {
	t.Helper()
	kittest.IsolateServerSecrets(t)

	backend := kit.NewSharedBackend(kit.SharedOptions{})
	oldShared := kit.Shared()
	oldCache := kit.GlobalCacheManager()
	kit.SetShared(backend)
	kit.InitSharedCache(backend)
	t.Cleanup(func() {
		kit.SetGlobalCacheManager(oldCache)
		kit.SetShared(oldShared)
		backend.Close()
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Agent{}, &models.ConsoleTOTPCredential{}, &models.ConsolePasskey{}))

	user := models.User{
		UserID:       "mfa-user-1",
		Username:     "mfa_admin",
		Email:        "mfa@example.test",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}
	require.NoError(t, db.Create(&user).Error)

	svc := NewMFAService(db)
	principal := MFAPrincipal{
		Type:        models.ConsoleMFAPrincipalUser,
		ID:          user.UserID,
		Username:    user.Username,
		DisplayName: user.Username,
	}
	return db, svc, user, principal
}

func TestCompleteMFALoginPreservesTTLAndEnforcesAtomicAttemptLimit(t *testing.T) {
	_, svc, user, principal := setupMFAServiceTest(t)

	base := time.Now().UTC().Truncate(time.Second)
	currentTime := base
	svc.now = func() time.Time { return currentTime }

	setup, svcErr := svc.BeginTOTPSetup(principal)
	require.Nil(t, svcErr)
	initCode, err := kit.GenerateTOTPCode(setup.Secret, currentTime)
	require.NoError(t, err)
	_, svcErr = svc.ConfirmTOTPSetup(principal, initCode)
	require.Nil(t, svcErr)

	loginResult := &LoginResult{
		UserID:   user.UserID,
		Username: user.Username,
		Email:    user.Email,
		Role:     user.Role,
	}
	token, err := svc.IssueMFALoginChallenge(loginResult)
	require.NoError(t, err)

	// Advance 4m30s and submit a wrong guess; TTL must NOT reset for another 5 minutes.
	currentTime = base.Add(4*time.Minute + 30*time.Second)
	_, svcErr = svc.CompleteMFALogin(token, "000000")
	require.NotNil(t, svcErr)
	require.Equal(t, 401, svcErr.Code)

	// Past the original 5m deadline, even a valid TOTP code must be rejected as expired.
	currentTime = base.Add(5*time.Minute + time.Second)
	validLaterCode, err := kit.GenerateTOTPCode(setup.Secret, currentTime)
	require.NoError(t, err)
	_, svcErr = svc.CompleteMFALogin(token, validLaterCode)
	require.NotNil(t, svcErr)
	require.Equal(t, 401, svcErr.Code)

	// Concurrent bad guesses must atomically exhaust mfaMaxLoginAttempts and burn the challenge.
	currentTime = base.Add(10 * time.Minute)
	token2, err := svc.IssueMFALoginChallenge(loginResult)
	require.NoError(t, err)

	var wg sync.WaitGroup
	for range mfaMaxLoginAttempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = svc.CompleteMFALogin(token2, "000000")
		}()
	}
	wg.Wait()

	var pending cachedMFALoginChallenge
	require.Error(t, core.CacheGet(mfaCachePrefixLogin+token2, &pending), "challenge must be deleted after reaching max failed attempts")
}

func TestVerifyTOTPAndRecoveryCodeRejectConcurrentReplay(t *testing.T) {
	_, svc, _, principal := setupMFAServiceTest(t)

	base := time.Now().UTC().Truncate(time.Second)
	currentTime := base
	svc.now = func() time.Time { return currentTime }

	setup, svcErr := svc.BeginTOTPSetup(principal)
	require.Nil(t, svcErr)
	initCode, err := kit.GenerateTOTPCode(setup.Secret, currentTime)
	require.NoError(t, err)
	recoveryCodes, svcErr := svc.ConfirmTOTPSetup(principal, initCode)
	require.Nil(t, svcErr)
	require.NotEmpty(t, recoveryCodes)

	// Move to next TOTP window and fire concurrent verifications for the exact same code.
	currentTime = base.Add(2 * time.Minute)
	nextCode, err := kit.GenerateTOTPCode(setup.Secret, currentTime)
	require.NoError(t, err)

	var totpWins atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, verifyErr := svc.VerifyTOTPOrRecoveryCode(principal, nextCode)
			if verifyErr == nil && ok {
				totpWins.Add(1)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), totpWins.Load(), "same TOTP step must succeed at most once under concurrency")

	// Fire concurrent verifications for the exact same one-time recovery code.
	var recoveryWins atomic.Int32
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, verifyErr := svc.VerifyTOTPOrRecoveryCode(principal, recoveryCodes[0])
			if verifyErr == nil && ok {
				recoveryWins.Add(1)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), recoveryWins.Load(), "one-time recovery code must succeed at most once under concurrency")
}

func TestPasskeyLoginRequiresUVAndAtomicallyConsumesChallenge(t *testing.T) {
	db, svc, _, principal := setupMFAServiceTest(t)

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	rawPub, err := priv.PublicKey.Bytes()
	require.NoError(t, err)
	coseKey := buildServiceES256COSEKey(rawPub[1:33], rawPub[33:65])
	credID := base64.RawURLEncoding.EncodeToString([]byte("svc-passkey-cred-1"))
	require.NoError(t, db.Create(&models.ConsolePasskey{
		ID:            "pk-1",
		PrincipalType: principal.Type,
		PrincipalID:   principal.ID,
		Name:          "Security Key",
		CredentialID:  credID,
		PublicKeyCOSE: base64.RawURLEncoding.EncodeToString(coseKey),
		Algorithm:     kit.COSEAlgES256,
		SignCount:     5,
	}).Error)

	challengeID, options, svcErr := svc.BeginPasskeyLogin(principal.Username, "panel.example.com")
	require.Nil(t, svcErr)
	require.Equal(t, "required", options["userVerification"])
	challenge, _ := options["challenge"].(string)

	origin := "https://panel.example.com"
	clientData, err := json.Marshal(map[string]any{
		"type":      "webauthn.get",
		"challenge": challenge,
		"origin":    origin,
	})
	require.NoError(t, err)
	rpHash := sha256.Sum256([]byte("panel.example.com"))
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(0x05) // UP | UV
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], 6)
	authData.Write(sc[:])
	clientHash := sha256.Sum256(clientData)
	signed := append(append([]byte(nil), authData.Bytes()...), clientHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	require.NoError(t, err)

	payload := MFAPasskeyAssertionPayload{
		ChallengeID:       challengeID,
		CredentialID:      credID,
		ClientDataJSON:    base64.RawURLEncoding.EncodeToString(clientData),
		AuthenticatorData: base64.RawURLEncoding.EncodeToString(authData.Bytes()),
		Signature:         base64.RawURLEncoding.EncodeToString(sig),
	}

	// Concurrent replay of the same passkey login challenge must allow at most one login.
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, finishErr := svc.FinishPasskeyLogin([]string{origin}, payload)
			if finishErr == nil && res != nil {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), wins.Load(), "passkey login challenge must be consumed atomically")
}

func buildServiceES256COSEKey(x, y []byte) []byte {
	encodeUint := func(major byte, n uint64) []byte {
		prefix := major << 5
		if n < 24 {
			return []byte{prefix | byte(n)}
		}
		return []byte{prefix | 24, byte(n)}
	}
	encodeInt := func(n int64) []byte {
		if n >= 0 {
			return encodeUint(0, uint64(n))
		}
		return encodeUint(1, uint64(-1-n))
	}
	var buf bytes.Buffer
	buf.Write(encodeUint(5, 5))
	buf.Write(encodeInt(1))
	buf.Write(encodeInt(2))
	buf.Write(encodeInt(3))
	buf.Write(encodeInt(kit.COSEAlgES256))
	buf.Write(encodeInt(-1))
	buf.Write(encodeInt(1))
	buf.Write(encodeInt(-2))
	buf.Write(append(encodeUint(2, uint64(len(x))), x...))
	buf.Write(encodeInt(-3))
	buf.Write(append(encodeUint(2, uint64(len(y))), y...))
	return buf.Bytes()
}
