package kit

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func cborEncodeUint(major byte, n uint64) []byte {
	prefix := major << 5
	switch {
	case n < 24:
		return []byte{prefix | byte(n)}
	case n <= 0xff:
		return []byte{prefix | 24, byte(n)}
	case n <= 0xffff:
		out := []byte{prefix | 25, 0, 0}
		binary.BigEndian.PutUint16(out[1:], uint16(n))
		return out
	default:
		out := []byte{prefix | 26, 0, 0, 0, 0}
		binary.BigEndian.PutUint32(out[1:], uint32(n))
		return out
	}
}

func cborEncodeInt(n int64) []byte {
	if n >= 0 {
		return cborEncodeUint(0, uint64(n))
	}
	return cborEncodeUint(1, uint64(-1-n))
}

func cborEncodeBytes(b []byte) []byte {
	return append(cborEncodeUint(2, uint64(len(b))), b...)
}

func cborEncodeText(s string) []byte {
	return append(cborEncodeUint(3, uint64(len(s))), []byte(s)...)
}

func buildTestES256COSEKey(pub *ecdsa.PublicKey) []byte {
	var buf bytes.Buffer
	buf.Write(cborEncodeUint(5, 5))
	buf.Write(cborEncodeInt(1))
	buf.Write(cborEncodeInt(2)) // EC2
	buf.Write(cborEncodeInt(3))
	buf.Write(cborEncodeInt(COSEAlgES256))
	buf.Write(cborEncodeInt(-1))
	buf.Write(cborEncodeInt(1)) // P-256
	buf.Write(cborEncodeInt(-2))
	xBytes := make([]byte, 32)
	pub.X.FillBytes(xBytes)
	buf.Write(cborEncodeBytes(xBytes))
	buf.Write(cborEncodeInt(-3))
	yBytes := make([]byte, 32)
	pub.Y.FillBytes(yBytes)
	buf.Write(cborEncodeBytes(yBytes))
	return buf.Bytes()
}

func buildTestAttestationObject(rpID string, credID, coseKey []byte, signCount uint32) []byte {
	rpHash := sha256.Sum256([]byte(rpID))
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(webAuthnFlagUP | webAuthnFlagUV | webAuthnFlagAT | webAuthnFlagBE)
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], signCount)
	authData.Write(sc[:])
	authData.Write(make([]byte, 16)) // AAGUID
	var cidLen [2]byte
	binary.BigEndian.PutUint16(cidLen[:], uint16(len(credID)))
	authData.Write(cidLen[:])
	authData.Write(credID)
	authData.Write(coseKey)

	var att bytes.Buffer
	att.Write(cborEncodeUint(5, 3))
	att.Write(cborEncodeText("fmt"))
	att.Write(cborEncodeText("none"))
	att.Write(cborEncodeText("attStmt"))
	att.Write(cborEncodeUint(5, 0))
	att.Write(cborEncodeText("authData"))
	att.Write(cborEncodeBytes(authData.Bytes()))
	return att.Bytes()
}

func TestWebAuthnRegistrationAndAssertionES256(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	rpID := "localhost"
	origin := "http://localhost:5173"
	regChallenge := base64.RawURLEncoding.EncodeToString([]byte("reg-challenge-32-bytes-1234567890"))
	credID := []byte("credential-id-es256-001")
	coseKey := buildTestES256COSEKey(&priv.PublicKey)

	regClientData, err := json.Marshal(map[string]any{
		"type":      "webauthn.create",
		"challenge": regChallenge,
		"origin":    origin,
	})
	require.NoError(t, err)

	attObj := buildTestAttestationObject(rpID, credID, coseKey, 1)
	parsed, err := VerifyWebAuthnRegistration(regChallenge, rpID, []string{origin}, regClientData, attObj)
	require.NoError(t, err)
	require.Equal(t, base64.RawURLEncoding.EncodeToString(credID), parsed.CredentialID)
	require.Equal(t, COSEAlgES256, parsed.Algorithm)
	require.Equal(t, uint32(1), parsed.SignCount)
	require.True(t, parsed.BackupEligible)

	// Now build a valid assertion with signCount = 2.
	loginChallenge := base64.RawURLEncoding.EncodeToString([]byte("login-challenge-bytes-9876543210"))
	loginClientData, err := json.Marshal(map[string]any{
		"type":      "webauthn.get",
		"challenge": loginChallenge,
		"origin":    origin,
	})
	require.NoError(t, err)

	rpHash := sha256.Sum256([]byte(rpID))
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(webAuthnFlagUP | webAuthnFlagUV)
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], 2)
	authData.Write(sc[:])

	clientHash := sha256.Sum256(loginClientData)
	signed := append(append([]byte(nil), authData.Bytes()...), clientHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	require.NoError(t, err)

	newCount, _, err := VerifyWebAuthnAssertion(loginChallenge, rpID, []string{origin}, parsed.PublicKeyCOSE, parsed.SignCount, loginClientData, authData.Bytes(), sig)
	require.NoError(t, err)
	require.Equal(t, uint32(2), newCount)

	// Replaying with non-advancing signCount (2 <= 2) must fail.
	_, _, err = VerifyWebAuthnAssertion(loginChallenge, rpID, []string{origin}, parsed.PublicKeyCOSE, 2, loginClientData, authData.Bytes(), sig)
	require.Error(t, err)
}

func TestWebAuthnEd25519AndRSA(t *testing.T) {
	// Ed25519
	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	var edCOSE bytes.Buffer
	edCOSE.Write(cborEncodeUint(5, 4))
	edCOSE.Write(cborEncodeInt(1))
	edCOSE.Write(cborEncodeInt(1)) // OKP
	edCOSE.Write(cborEncodeInt(3))
	edCOSE.Write(cborEncodeInt(COSEAlgEdDSA))
	edCOSE.Write(cborEncodeInt(-1))
	edCOSE.Write(cborEncodeInt(6)) // Ed25519
	edCOSE.Write(cborEncodeInt(-2))
	edCOSE.Write(cborEncodeBytes(edPub))

	pub, alg, err := parseCOSEPublicKey(edCOSE.Bytes())
	require.NoError(t, err)
	require.Equal(t, COSEAlgEdDSA, alg)
	payload := []byte("signed-payload")
	require.NoError(t, verifyCOSESignature(pub, alg, payload, ed25519.Sign(edPriv, payload)))

	// RS256
	rsaPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	var rsaCOSE bytes.Buffer
	rsaCOSE.Write(cborEncodeUint(5, 4))
	rsaCOSE.Write(cborEncodeInt(1))
	rsaCOSE.Write(cborEncodeInt(3)) // RSA
	rsaCOSE.Write(cborEncodeInt(3))
	rsaCOSE.Write(cborEncodeInt(COSEAlgRS256))
	rsaCOSE.Write(cborEncodeInt(-1))
	rsaCOSE.Write(cborEncodeBytes(rsaPriv.PublicKey.N.Bytes()))
	rsaCOSE.Write(cborEncodeInt(-2))
	rsaCOSE.Write(cborEncodeBytes([]byte{0x01, 0x00, 0x01})) // 65537

	rPub, rAlg, err := parseCOSEPublicKey(rsaCOSE.Bytes())
	require.NoError(t, err)
	require.Equal(t, COSEAlgRS256, rAlg)
	digest := sha256.Sum256(payload)
	rSig, err := rsa.SignPKCS1v15(rand.Reader, rsaPriv, crypto.SHA256, digest[:])
	require.NoError(t, err)
	require.NoError(t, verifyCOSESignature(rPub, rAlg, payload, rSig))
}

func TestResolveWebAuthnOriginAndRPID(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/auth/passkey/login/options", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rpID, origins := ResolveWebAuthnOriginAndRPID(req)
	require.Equal(t, "localhost", rpID)
	require.Contains(t, origins, "http://localhost:5173")

	prodReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/auth/passkey/login/options", nil)
	prodReq.Host = "panel.example.com"
	prodReq.Header.Set("X-Forwarded-Proto", "https")
	prodReq.Header.Set("Origin", "https://panel.example.com")
	rpID, origins = ResolveWebAuthnOriginAndRPID(prodReq)
	require.Equal(t, "panel.example.com", rpID)
	require.Contains(t, origins, "https://panel.example.com")
}
