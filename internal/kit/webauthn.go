package kit

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"hexlm/config"
)

const (
	COSEAlgES256 = -7
	COSEAlgRS256 = -257
	COSEAlgEdDSA = -8

	webAuthnFlagUP = 1 << 0
	webAuthnFlagUV = 1 << 2
	webAuthnFlagBE = 1 << 3
	webAuthnFlagBS = 1 << 4
	webAuthnFlagAT = 1 << 6
)

type webAuthnClientData struct {
	Type        string `json:"type"`
	Challenge   string `json:"challenge"`
	Origin      string `json:"origin"`
	CrossOrigin bool   `json:"crossOrigin"`
}

// ParsedPasskeyCredential holds the verified credential attributes extracted from WebAuthn registration.
type ParsedPasskeyCredential struct {
	CredentialID   string
	PublicKeyCOSE  []byte
	Algorithm      int
	SignCount      uint32
	AAGUID         string
	BackupEligible bool
	BackupState    bool
}

// IsRequestFromTrustedProxy reports whether r arrived from a configured reverse proxy
// in nginx or caddy mode. Any invalid trusted-proxy entry fails closed.
func IsRequestFromTrustedProxy(r *http.Request) bool {
	if r == nil {
		return false
	}
	mode := config.GetServerProxyMode()
	if mode != "nginx" && mode != "caddy" {
		return false
	}

	remoteHost := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(remoteHost); err == nil {
		remoteHost = host
	}
	remoteAddr, err := netip.ParseAddr(strings.Trim(remoteHost, "[]"))
	if err != nil {
		return false
	}
	remoteAddr = remoteAddr.Unmap()

	trustedProxyMatched := false
	for _, rawProxy := range config.GetServerTrustedProxies() {
		contains, valid := trustedProxyContainsAddr(rawProxy, remoteAddr)
		if !valid {
			return false
		}
		trustedProxyMatched = trustedProxyMatched || contains
	}
	return trustedProxyMatched
}

// IsTrustedForwardedHTTPS reports whether r arrived over HTTPS through a configured trusted reverse proxy.
func IsTrustedForwardedHTTPS(r *http.Request) bool {
	if !IsRequestFromTrustedProxy(r) {
		return false
	}
	return strings.EqualFold(firstCSVHeaderValue(r.Header.Get("X-Forwarded-Proto")), "https")
}

func trustedProxyContainsAddr(rawProxy string, remoteAddress netip.Addr) (contains bool, valid bool) {
	if prefix, err := netip.ParsePrefix(rawProxy); err == nil {
		return prefix.Contains(remoteAddress), true
	}
	proxyAddress, err := netip.ParseAddr(rawProxy)
	if err != nil {
		return false, false
	}
	return proxyAddress.Unmap() == remoteAddress, true
}

func firstCSVHeaderValue(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if first, _, ok := strings.Cut(trimmed, ","); ok {
		return strings.TrimSpace(first)
	}
	return trimmed
}

// ResolveWebAuthnOriginAndRPID derives the RP ID and allowed origins for WebAuthn ceremonies.
// When app.public_base_url is configured it is authoritative; otherwise it only trusts forwarded
// proxy headers from configured trusted proxies and restricts *.localhost overrides to non-production.
func ResolveWebAuthnOriginAndRPID(r *http.Request) (rpID string, allowedOrigins []string) {
	if publicBase := config.GetAppPublicBaseURL(); publicBase != "" {
		if parsed, err := url.Parse(publicBase); err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") {
			if pubHost := hostWithoutPort(parsed.Host); pubHost != "" {
				return strings.ToLower(pubHost), []string{parsed.Scheme + "://" + parsed.Host}
			}
		}
	}

	trustedProxy := IsRequestFromTrustedProxy(r)
	reqHost := hostWithoutPort(r.Host)
	hostWithPort := strings.TrimSpace(r.Host)
	if trustedProxy {
		if xfHost := firstCSVHeaderValue(r.Header.Get("X-Forwarded-Host")); xfHost != "" {
			if h := hostWithoutPort(xfHost); h != "" {
				reqHost = h
				hostWithPort = xfHost
			}
		}
	}

	scheme := "http"
	if r.TLS != nil || IsTrustedForwardedHTTPS(r) {
		scheme = "https"
	}

	allowLocalHost := !strings.EqualFold(config.GetAppEnvironment(), "production")
	originHeader := strings.TrimSpace(r.Header.Get("Origin"))
	if originHeader != "" {
		if parsed, err := url.Parse(originHeader); err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") {
			originHost := hostWithoutPort(parsed.Host)
			if originHost != "" {
				sameHostAndScheme := strings.EqualFold(originHost, reqHost) && strings.EqualFold(parsed.Scheme, scheme)
				localDevOrigin := allowLocalHost && isLocalWebAuthnHost(originHost)
				if sameHostAndScheme || localDevOrigin {
					rpID = strings.ToLower(originHost)
					allowedOrigins = append(allowedOrigins, parsed.Scheme+"://"+parsed.Host)
				}
			}
		}
	}

	if rpID == "" {
		rpID = strings.ToLower(reqHost)
	}
	if rpID == "" && allowLocalHost {
		rpID = "localhost"
	}

	if hostWithPort != "" {
		fallbackOrigin := scheme + "://" + hostWithPort
		if !containsStringFold(allowedOrigins, fallbackOrigin) {
			allowedOrigins = append(allowedOrigins, fallbackOrigin)
		}
	}
	return rpID, allowedOrigins
}

func hostWithoutPort(hostport string) string {
	trimmed := strings.TrimSpace(hostport)
	if trimmed == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(trimmed); err == nil {
		return strings.Trim(h, "[]")
	}
	return strings.Trim(trimmed, "[]")
}

func isLocalWebAuthnHost(host string) bool {
	lower := strings.ToLower(strings.TrimSpace(host))
	return lower == "localhost" || strings.HasSuffix(lower, ".localhost")
}

func containsStringFold(items []string, target string) bool {
	for _, item := range items {
		if strings.EqualFold(item, target) {
			return true
		}
	}
	return false
}

// VerifyWebAuthnRegistration validates a WebAuthn registration ceremony response and extracts the
// credential ID and COSE public key.
func VerifyWebAuthnRegistration(
	expectedChallenge string,
	expectedRPID string,
	allowedOrigins []string,
	clientDataJSONBytes []byte,
	attestationObjectBytes []byte,
) (*ParsedPasskeyCredential, error) {
	if err := verifyWebAuthnClientData(clientDataJSONBytes, "webauthn.create", expectedChallenge, allowedOrigins); err != nil {
		return nil, err
	}

	attVal, _, err := decodeCBORValue(attestationObjectBytes, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("decode attestationObject: %w", err)
	}
	attMap, ok := attVal.(map[any]any)
	if !ok {
		return nil, errors.New("attestationObject must be a CBOR map")
	}
	authData, ok := attMap["authData"].([]byte)
	if !ok {
		return nil, errors.New("attestationObject missing authData")
	}

	if err := verifyRPIDHash(authData, expectedRPID); err != nil {
		return nil, err
	}
	flags := authData[32]
	if flags&webAuthnFlagUP == 0 {
		return nil, errors.New("user presence flag not set")
	}
	if flags&webAuthnFlagAT == 0 {
		return nil, errors.New("attested credential data flag not set")
	}
	if len(authData) < 55 {
		return nil, errors.New("authData too short for attested credential data")
	}

	signCount := binary.BigEndian.Uint32(authData[33:37])
	aaguid := hex.EncodeToString(authData[37:53])
	credIDLen := int(binary.BigEndian.Uint16(authData[53:55]))
	if credIDLen <= 0 || len(authData) < 55+credIDLen {
		return nil, errors.New("invalid credential ID length in authData")
	}

	credIDBytes := authData[55 : 55+credIDLen]
	coseStart := 55 + credIDLen
	if coseStart >= len(authData) {
		return nil, errors.New("authData missing COSE public key")
	}
	_, coseEnd, err := decodeCBORValue(authData, coseStart, 0)
	if err != nil {
		return nil, fmt.Errorf("parse COSE public key bytes: %w", err)
	}
	coseBytes := append([]byte(nil), authData[coseStart:coseEnd]...)
	_, alg, err := parseCOSEPublicKey(coseBytes)
	if err != nil {
		return nil, fmt.Errorf("unsupported COSE public key: %w", err)
	}

	return &ParsedPasskeyCredential{
		CredentialID:   base64.RawURLEncoding.EncodeToString(credIDBytes),
		PublicKeyCOSE:  coseBytes,
		Algorithm:      alg,
		SignCount:      signCount,
		AAGUID:         aaguid,
		BackupEligible: flags&webAuthnFlagBE != 0,
		BackupState:    flags&webAuthnFlagBS != 0,
	}, nil
}

// VerifyWebAuthnAssertion verifies a WebAuthn authentication assertion against a stored COSE public key.
func VerifyWebAuthnAssertion(
	expectedChallenge string,
	expectedRPID string,
	allowedOrigins []string,
	storedCOSEKey []byte,
	storedSignCount uint32,
	clientDataJSONBytes []byte,
	authenticatorDataBytes []byte,
	signatureBytes []byte,
) (newSignCount uint32, backupState bool, err error) {
	if err := verifyWebAuthnClientData(clientDataJSONBytes, "webauthn.get", expectedChallenge, allowedOrigins); err != nil {
		return 0, false, err
	}
	if err := verifyRPIDHash(authenticatorDataBytes, expectedRPID); err != nil {
		return 0, false, err
	}
	flags := authenticatorDataBytes[32]
	if flags&webAuthnFlagUP == 0 {
		return 0, false, errors.New("user presence flag not set")
	}
	if flags&webAuthnFlagUV == 0 {
		return 0, false, errors.New("user verification flag not set")
	}

	pubKey, alg, err := parseCOSEPublicKey(storedCOSEKey)
	if err != nil {
		return 0, false, fmt.Errorf("parse stored public key: %w", err)
	}

	clientHash := sha256.Sum256(clientDataJSONBytes)
	signedData := make([]byte, len(authenticatorDataBytes)+len(clientHash))
	copy(signedData, authenticatorDataBytes)
	copy(signedData[len(authenticatorDataBytes):], clientHash[:])

	if err := verifyCOSESignature(pubKey, alg, signedData, signatureBytes); err != nil {
		return 0, false, err
	}

	signCount := binary.BigEndian.Uint32(authenticatorDataBytes[33:37])
	// Synced passkeys may leave signCount at 0 on every use, but once a counter is non-zero any
	// non-advancing value (including a rollback to 0) signals a cloned authenticator.
	if (storedSignCount > 0 || signCount > 0) && signCount <= storedSignCount {
		return 0, false, errors.New("passkey sign counter did not advance")
	}
	return signCount, flags&webAuthnFlagBS != 0, nil
}

func verifyWebAuthnClientData(raw []byte, expectedType, expectedChallenge string, allowedOrigins []string) error {
	var data webAuthnClientData
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("invalid clientDataJSON: %w", err)
	}
	if data.Type != expectedType {
		return fmt.Errorf("unexpected clientData type %q", data.Type)
	}
	if subtle.ConstantTimeCompare([]byte(data.Challenge), []byte(expectedChallenge)) != 1 {
		return errors.New("challenge mismatch")
	}
	if len(allowedOrigins) > 0 && !containsStringFold(allowedOrigins, data.Origin) {
		return fmt.Errorf("origin %q is not allowed", data.Origin)
	}
	return nil
}

func verifyRPIDHash(authData []byte, expectedRPID string) error {
	if len(authData) < 37 {
		return errors.New("authenticatorData too short")
	}
	wantHash := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(expectedRPID))))
	if !bytes.Equal(authData[:32], wantHash[:]) {
		return errors.New("rpIdHash mismatch")
	}
	return nil
}

func parseCOSEPublicKey(coseBytes []byte) (crypto.PublicKey, int, error) {
	val, _, err := decodeCBORValue(coseBytes, 0, 0)
	if err != nil {
		return nil, 0, err
	}
	m, ok := val.(map[any]any)
	if !ok {
		return nil, 0, errors.New("COSE key is not a map")
	}
	kty, ok := cborInt(m[int64(1)])
	if !ok {
		return nil, 0, errors.New("COSE key missing kty")
	}
	alg64, ok := cborInt(m[int64(3)])
	if !ok {
		return nil, 0, errors.New("COSE key missing alg")
	}
	alg := int(alg64)

	switch kty {
	case 2: // EC2
		if alg != COSEAlgES256 {
			return nil, 0, fmt.Errorf("unsupported EC2 algorithm %d", alg)
		}
		crv, ok := cborInt(m[int64(-1)])
		if !ok || crv != 1 { // P-256
			return nil, 0, fmt.Errorf("unsupported EC2 curve %d", crv)
		}
		xBytes, okX := m[int64(-2)].([]byte)
		yBytes, okY := m[int64(-3)].([]byte)
		if !okX || !okY || len(xBytes) != 32 || len(yBytes) != 32 {
			return nil, 0, errors.New("invalid P-256 coordinates")
		}
		point := make([]byte, 1+len(xBytes)+len(yBytes))
		point[0] = 0x04
		copy(point[1:], xBytes)
		copy(point[1+len(xBytes):], yBytes)
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
		if err != nil {
			return nil, 0, errors.New("P-256 point is not on curve")
		}
		return pub, alg, nil

	case 3: // RSA
		if alg != COSEAlgRS256 {
			return nil, 0, fmt.Errorf("unsupported RSA algorithm %d", alg)
		}
		nBytes, okN := m[int64(-1)].([]byte)
		eBytes, okE := m[int64(-2)].([]byte)
		if !okN || !okE || len(nBytes) < 128 || len(eBytes) == 0 || len(eBytes) > 8 {
			return nil, 0, errors.New("invalid RSA key parameters")
		}
		e := int(new(big.Int).SetBytes(eBytes).Int64())
		if e < 3 {
			return nil, 0, errors.New("invalid RSA exponent")
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: e}, alg, nil

	case 1: // OKP
		if alg != COSEAlgEdDSA {
			return nil, 0, fmt.Errorf("unsupported OKP algorithm %d", alg)
		}
		crv, ok := cborInt(m[int64(-1)])
		if !ok || crv != 6 { // Ed25519
			return nil, 0, fmt.Errorf("unsupported OKP curve %d", crv)
		}
		xBytes, okX := m[int64(-2)].([]byte)
		if !okX || len(xBytes) != ed25519.PublicKeySize {
			return nil, 0, errors.New("invalid Ed25519 public key")
		}
		return ed25519.PublicKey(append([]byte(nil), xBytes...)), alg, nil

	default:
		return nil, 0, fmt.Errorf("unsupported COSE kty %d", kty)
	}
}

func verifyCOSESignature(pubKey crypto.PublicKey, alg int, signedData, signature []byte) error {
	switch alg {
	case COSEAlgES256:
		ecPub, ok := pubKey.(*ecdsa.PublicKey)
		if !ok {
			return errors.New("mismatched ECDSA public key")
		}
		digest := sha256.Sum256(signedData)
		if !ecdsa.VerifyASN1(ecPub, digest[:], signature) {
			return errors.New("invalid ES256 signature")
		}
		return nil

	case COSEAlgRS256:
		rsaPub, ok := pubKey.(*rsa.PublicKey)
		if !ok {
			return errors.New("mismatched RSA public key")
		}
		digest := sha256.Sum256(signedData)
		if err := rsa.VerifyPKCS1v15(rsaPub, crypto.SHA256, digest[:], signature); err != nil {
			return errors.New("invalid RS256 signature")
		}
		return nil

	case COSEAlgEdDSA:
		edPub, ok := pubKey.(ed25519.PublicKey)
		if !ok {
			return errors.New("mismatched Ed25519 public key")
		}
		if !ed25519.Verify(edPub, signedData, signature) {
			return errors.New("invalid EdDSA signature")
		}
		return nil

	default:
		return fmt.Errorf("unsupported signature algorithm %d", alg)
	}
}

func cborInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case uint64:
		if n <= 1<<63-1 {
			return int64(n), true
		}
		return 0, false
	default:
		return 0, false
	}
}

// Minimal RFC 8949 CBOR decoder covering the subset used by WebAuthn attestationObject and COSE keys.
const maxCBORDepth = 16

func decodeCBORValue(data []byte, offset int, depth int) (any, int, error) {
	if depth > maxCBORDepth {
		return nil, offset, errors.New("cbor nesting too deep")
	}
	if offset >= len(data) {
		return nil, offset, errors.New("unexpected end of cbor")
	}

	initial := data[offset]
	major := initial >> 5
	additional := initial & 0x1f
	offset++

	readUint := func() (uint64, error) {
		switch {
		case additional < 24:
			return uint64(additional), nil
		case additional == 24:
			if offset+1 > len(data) {
				return 0, errors.New("truncated cbor uint8")
			}
			v := uint64(data[offset])
			offset++
			return v, nil
		case additional == 25:
			if offset+2 > len(data) {
				return 0, errors.New("truncated cbor uint16")
			}
			v := uint64(binary.BigEndian.Uint16(data[offset : offset+2]))
			offset += 2
			return v, nil
		case additional == 26:
			if offset+4 > len(data) {
				return 0, errors.New("truncated cbor uint32")
			}
			v := uint64(binary.BigEndian.Uint32(data[offset : offset+4]))
			offset += 4
			return v, nil
		case additional == 27:
			if offset+8 > len(data) {
				return 0, errors.New("truncated cbor uint64")
			}
			v := binary.BigEndian.Uint64(data[offset : offset+8])
			offset += 8
			return v, nil
		default:
			return 0, fmt.Errorf("unsupported cbor additional info %d", additional)
		}
	}

	switch major {
	case 0: // unsigned int
		v, err := readUint()
		if err != nil {
			return nil, offset, err
		}
		if v <= 1<<63-1 {
			return int64(v), offset, nil
		}
		return v, offset, nil

	case 1: // negative int (-1 - n)
		v, err := readUint()
		if err != nil {
			return nil, offset, err
		}
		if v > 1<<63-1 {
			return nil, offset, errors.New("cbor negative int overflow")
		}
		return -1 - int64(v), offset, nil

	case 2: // byte string
		n, err := readUint()
		if err != nil {
			return nil, offset, err
		}
		if n > uint64(len(data)-offset) {
			return nil, offset, errors.New("truncated cbor byte string")
		}
		out := append([]byte(nil), data[offset:offset+int(n)]...)
		offset += int(n)
		return out, offset, nil

	case 3: // text string
		n, err := readUint()
		if err != nil {
			return nil, offset, err
		}
		if n > uint64(len(data)-offset) {
			return nil, offset, errors.New("truncated cbor text string")
		}
		out := string(data[offset : offset+int(n)])
		offset += int(n)
		return out, offset, nil

	case 4: // array
		n, err := readUint()
		if err != nil {
			return nil, offset, err
		}
		if n > uint64(len(data)-offset) {
			return nil, offset, errors.New("truncated cbor array")
		}
		arr := make([]any, 0, int(n))
		for i := uint64(0); i < n; i++ {
			elem, next, err := decodeCBORValue(data, offset, depth+1)
			if err != nil {
				return nil, next, err
			}
			arr = append(arr, elem)
			offset = next
		}
		return arr, offset, nil

	case 5: // map
		n, err := readUint()
		if err != nil {
			return nil, offset, err
		}
		if n > uint64(len(data)-offset) {
			return nil, offset, errors.New("truncated cbor map")
		}
		m := make(map[any]any, int(n))
		for i := uint64(0); i < n; i++ {
			k, next, err := decodeCBORValue(data, offset, depth+1)
			if err != nil {
				return nil, next, err
			}
			v, next, err := decodeCBORValue(data, next, depth+1)
			if err != nil {
				return nil, next, err
			}
			// Only keep comparable map keys; non-comparable CBOR keys are ignored safely.
			switch k.(type) {
			case string, int64, uint64, bool:
				m[k] = v
			}
			offset = next
		}
		return m, offset, nil

	case 6: // tag: skip tag number and decode tagged item
		if _, err := readUint(); err != nil {
			return nil, offset, err
		}
		return decodeCBORValue(data, offset, depth+1)

	case 7: // simple / float
		switch additional {
		case 20:
			return false, offset, nil
		case 21:
			return true, offset, nil
		case 22, 23:
			return nil, offset, nil
		case 24:
			if offset+1 > len(data) {
				return nil, offset, errors.New("truncated cbor simple value")
			}
			offset++
			return nil, offset, nil
		case 25:
			if offset+2 > len(data) {
				return nil, offset, errors.New("truncated cbor float16")
			}
			offset += 2
			return nil, offset, nil
		case 26:
			if offset+4 > len(data) {
				return nil, offset, errors.New("truncated cbor float32")
			}
			offset += 4
			return nil, offset, nil
		case 27:
			if offset+8 > len(data) {
				return nil, offset, errors.New("truncated cbor float64")
			}
			offset += 8
			return nil, offset, nil
		default:
			return nil, offset, fmt.Errorf("unsupported cbor simple value %d", additional)
		}
	}
	return nil, offset, errors.New("invalid cbor major type")
}
