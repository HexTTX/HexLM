package api

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/kittest"
	"hexlm/internal/services"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func setupMFATestRouter(t *testing.T) (*authTestEnv, *gin.Engine) {
	t.Helper()
	env := setupAuthTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.ConsoleTOTPCredential{}, &models.ConsolePasskey{}))
	kittest.IsolateServerSecrets(t)

	r := gin.New()
	r.GET("/auth/captcha-config", GetLoginCaptchaConfig)
	r.POST("/auth/login", Login)
	r.POST("/auth/login/mfa", VerifyLoginMFA)
	r.POST("/auth/passkey/login/options", BeginPasskeyLogin)
	r.POST("/auth/passkey/login/verify", FinishPasskeyLogin)
	r.GET("/auth/me/mfa", GetProfileMFA)
	r.POST("/auth/me/mfa/totp/setup", SetupProfileTOTP)
	r.POST("/auth/me/mfa/totp/enable", EnableProfileTOTP)
	r.POST("/auth/me/mfa/totp/disable", DisableProfileTOTP)
	r.POST("/auth/me/mfa/totp/recovery-codes", RegenerateProfileRecoveryCodes)
	r.POST("/auth/me/mfa/passkeys/options", BeginProfilePasskeyRegistration)
	r.POST("/auth/me/mfa/passkeys/verify", FinishProfilePasskeyRegistration)
	r.DELETE("/auth/me/mfa/passkeys/:id", DeleteProfilePasskey)
	return env, r
}

func performAuthJSON(t *testing.T, r *gin.Engine, method, path, token string, body any, headers ...[2]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Host = "localhost:5173"
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for _, h := range headers {
		req.Header.Set(h[0], h[1])
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestProfileTOTPLifecycleAndLoginMFA(t *testing.T) {
	env, r := setupMFATestRouter(t)

	// 1. Setup TOTP
	w := performAuthJSON(t, r, http.MethodPost, "/auth/me/mfa/totp/setup", env.adminToken, nil)
	require.Equal(t, http.StatusOK, w.Code)
	var setupResp struct {
		Secret     string `json:"secret"`
		OTPAuthURI string `json:"otpauth_uri"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &setupResp))
	require.NotEmpty(t, setupResp.Secret)
	require.Contains(t, setupResp.OTPAuthURI, "otpauth://totp/")

	// 2. Confirm with valid TOTP code -> returns 8 recovery codes
	code, err := kit.GenerateTOTPCode(setupResp.Secret, time.Now().UTC())
	require.NoError(t, err)
	w = performAuthJSON(t, r, http.MethodPost, "/auth/me/mfa/totp/enable", env.adminToken, map[string]any{"code": code})
	require.Equal(t, http.StatusOK, w.Code)
	var enableResp struct {
		Enabled       bool     `json:"enabled"`
		RecoveryCodes []string `json:"recovery_codes"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &enableResp))
	require.True(t, enableResp.Enabled)
	require.Len(t, enableResp.RecoveryCodes, kit.RecoveryCodeCount)

	// 3. AdminAccountService reports TwoFactorEnabled = true
	accountDTO, err := services.NewAdminAccountService(env.db).GetAccount(env.admin.UserID)
	require.NoError(t, err)
	require.True(t, accountDTO.TwoFactorEnabled)

	// 4. Password login now asks for MFA
	w = performAuthJSON(t, r, http.MethodPost, "/auth/login", "", map[string]any{
		"username": "admin",
		"password": "Admin123",
	})
	require.Equal(t, http.StatusOK, w.Code)
	var loginChallenge struct {
		MFARequired bool     `json:"mfa_required"`
		MFAToken    string   `json:"mfa_token"`
		MFAMethods  []string `json:"mfa_methods"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &loginChallenge))
	require.True(t, loginChallenge.MFARequired)
	require.NotEmpty(t, loginChallenge.MFAToken)

	// 5. Replaying the exact same TOTP code used at enable time fails; recovery code succeeds
	w = performAuthJSON(t, r, http.MethodPost, "/auth/login/mfa", "", map[string]any{
		"mfa_token": loginChallenge.MFAToken,
		"code":      code,
	})
	require.Equal(t, http.StatusUnauthorized, w.Code)

	w = performAuthJSON(t, r, http.MethodPost, "/auth/login/mfa", "", map[string]any{
		"mfa_token": loginChallenge.MFAToken,
		"code":      enableResp.RecoveryCodes[0],
	})
	require.Equal(t, http.StatusOK, w.Code)
	var loginSuccess struct {
		AccessToken string `json:"access_token"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &loginSuccess))
	require.NotEmpty(t, loginSuccess.AccessToken)

	// 6. Recovery codes remaining dropped from 8 -> 7
	w = performAuthJSON(t, r, http.MethodGet, "/auth/me/mfa", env.adminToken, nil)
	require.Equal(t, http.StatusOK, w.Code)
	var statusResp services.MFASecurityStatusDTO
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &statusResp))
	require.True(t, statusResp.TOTPEnabled)
	require.Equal(t, 7, statusResp.RecoveryCodesRemaining)

	// 7. Disable TOTP with current password
	w = performAuthJSON(t, r, http.MethodPost, "/auth/me/mfa/totp/disable", env.adminToken, map[string]any{
		"password": "Admin123",
	})
	require.Equal(t, http.StatusOK, w.Code)

	accountDTO, err = services.NewAdminAccountService(env.db).GetAccount(env.admin.UserID)
	require.NoError(t, err)
	require.False(t, accountDTO.TwoFactorEnabled)
}

func TestPasskeyRegistrationConfigToggleAndPasswordlessLogin(t *testing.T) {
	env, r := setupMFATestRouter(t)
	origin := "http://localhost:5173"
	originHeader := [2]string{"Origin", origin}

	// Initially passkey_enabled is false
	w := performAuthJSON(t, r, http.MethodGet, "/auth/captcha-config", "", nil)
	require.Equal(t, http.StatusOK, w.Code)
	var cfg LoginCaptchaConfigResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &cfg))
	require.False(t, cfg.PasskeyEnabled)

	// 1. Begin Passkey registration
	w = performAuthJSON(t, r, http.MethodPost, "/auth/me/mfa/passkeys/options", env.adminToken, nil, originHeader)
	require.Equal(t, http.StatusOK, w.Code)
	var regOptResp struct {
		ChallengeID string         `json:"challenge_id"`
		PublicKey   map[string]any `json:"public_key"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &regOptResp))
	challenge, _ := regOptResp.PublicKey["challenge"].(string)
	require.NotEmpty(t, challenge)

	// Build a real ES256 credential attestation
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	credID := []byte("admin-passkey-cred-001")
	coseKey := buildAPIES256COSEKey(&priv.PublicKey)
	attObj := buildAPIAttestationObject("localhost", credID, coseKey, 1)
	regClientData, err := json.Marshal(map[string]any{
		"type":      "webauthn.create",
		"challenge": challenge,
		"origin":    origin,
	})
	require.NoError(t, err)

	// 2. Finish Passkey registration
	w = performAuthJSON(t, r, http.MethodPost, "/auth/me/mfa/passkeys/verify", env.adminToken, map[string]any{
		"challenge_id":       regOptResp.ChallengeID,
		"name":               "Windows Hello",
		"client_data_json":   base64.RawURLEncoding.EncodeToString(regClientData),
		"attestation_object": base64.RawURLEncoding.EncodeToString(attObj),
		"transports":         []string{"internal"},
	}, originHeader)
	require.Equal(t, http.StatusOK, w.Code)
	var regVerifyResp struct {
		Passkey services.MFAPasskeyDTO `json:"passkey"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &regVerifyResp))
	require.Equal(t, "Windows Hello", regVerifyResp.Passkey.Name)

	// Now /auth/captcha-config reports passkey_enabled = true
	w = performAuthJSON(t, r, http.MethodGet, "/auth/captcha-config", "", nil)
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &cfg))
	require.True(t, cfg.PasskeyEnabled)

	// 3. Passwordless Passkey login
	w = performAuthJSON(t, r, http.MethodPost, "/auth/passkey/login/options", "", map[string]any{}, originHeader)
	require.Equal(t, http.StatusOK, w.Code)
	var loginOptResp struct {
		ChallengeID string         `json:"challenge_id"`
		PublicKey   map[string]any `json:"public_key"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &loginOptResp))
	loginChallenge, _ := loginOptResp.PublicKey["challenge"].(string)
	require.NotEmpty(t, loginChallenge)
	require.Equal(t, "required", loginOptResp.PublicKey["userVerification"])

	loginClientData, err := json.Marshal(map[string]any{
		"type":      "webauthn.get",
		"challenge": loginChallenge,
		"origin":    origin,
	})
	require.NoError(t, err)
	rpHash := sha256.Sum256([]byte("localhost"))
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(0x05) // UP | UV
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], 2)
	authData.Write(sc[:])

	clientHash := sha256.Sum256(loginClientData)
	signed := append(append([]byte(nil), authData.Bytes()...), clientHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	require.NoError(t, err)

	w = performAuthJSON(t, r, http.MethodPost, "/auth/passkey/login/verify", "", map[string]any{
		"challenge_id":       loginOptResp.ChallengeID,
		"credential_id":      base64.RawURLEncoding.EncodeToString(credID),
		"client_data_json":   base64.RawURLEncoding.EncodeToString(loginClientData),
		"authenticator_data": base64.RawURLEncoding.EncodeToString(authData.Bytes()),
		"signature":          base64.RawURLEncoding.EncodeToString(sig),
	}, originHeader)
	require.Equal(t, http.StatusOK, w.Code)
	var passkeyLoginResp struct {
		AccessToken string `json:"access_token"`
		User        struct {
			Username string `json:"username"`
		} `json:"user"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &passkeyLoginResp))
	require.NotEmpty(t, passkeyLoginResp.AccessToken)
	require.Equal(t, "admin", passkeyLoginResp.User.Username)

	// 4. Delete passkey -> passkey_enabled returns to false
	w = performAuthJSON(t, r, http.MethodDelete, "/auth/me/mfa/passkeys/"+regVerifyResp.Passkey.ID, env.adminToken, nil)
	require.Equal(t, http.StatusOK, w.Code)

	w = performAuthJSON(t, r, http.MethodGet, "/auth/captcha-config", "", nil)
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &cfg))
	require.False(t, cfg.PasskeyEnabled)
}

func apiCBOREncodeUint(major byte, n uint64) []byte {
	prefix := major << 5
	switch {
	case n < 24:
		return []byte{prefix | byte(n)}
	case n <= 0xff:
		return []byte{prefix | 24, byte(n)}
	default:
		out := []byte{prefix | 25, 0, 0}
		binary.BigEndian.PutUint16(out[1:], uint16(n))
		return out
	}
}

func apiCBOREncodeInt(n int64) []byte {
	if n >= 0 {
		return apiCBOREncodeUint(0, uint64(n))
	}
	return apiCBOREncodeUint(1, uint64(-1-n))
}

func buildAPIES256COSEKey(pub *ecdsa.PublicKey) []byte {
	var buf bytes.Buffer
	buf.Write(apiCBOREncodeUint(5, 5))
	buf.Write(apiCBOREncodeInt(1))
	buf.Write(apiCBOREncodeInt(2))
	buf.Write(apiCBOREncodeInt(3))
	buf.Write(apiCBOREncodeInt(kit.COSEAlgES256))
	buf.Write(apiCBOREncodeInt(-1))
	buf.Write(apiCBOREncodeInt(1))
	raw, err := pub.Bytes()
	if err != nil || len(raw) != 65 || raw[0] != 0x04 {
		panic("unexpected P-256 public key encoding")
	}
	buf.Write(apiCBOREncodeInt(-2))
	buf.Write(append(apiCBOREncodeUint(2, 32), raw[1:33]...))
	buf.Write(apiCBOREncodeInt(-3))
	buf.Write(append(apiCBOREncodeUint(2, 32), raw[33:65]...))
	return buf.Bytes()
}

func buildAPIAttestationObject(rpID string, credID, coseKey []byte, signCount uint32) []byte {
	rpHash := sha256.Sum256([]byte(rpID))
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(0x45) // UP | UV | AT
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], signCount)
	authData.Write(sc[:])
	authData.Write(make([]byte, 16))
	var cidLen [2]byte
	binary.BigEndian.PutUint16(cidLen[:], uint16(len(credID)))
	authData.Write(cidLen[:])
	authData.Write(credID)
	authData.Write(coseKey)

	var att bytes.Buffer
	att.Write(apiCBOREncodeUint(5, 2))
	att.Write(append(apiCBOREncodeUint(3, 3), []byte("fmt")...))
	att.Write(append(apiCBOREncodeUint(3, 4), []byte("none")...))
	att.Write(append(apiCBOREncodeUint(3, 8), []byte("authData")...))
	att.Write(append(apiCBOREncodeUint(2, uint64(authData.Len())), authData.Bytes()...))
	return att.Bytes()
}
