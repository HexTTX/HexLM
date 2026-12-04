package kit

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- RFC 6238 TOTP defaults to HMAC-SHA1 for universal authenticator compatibility
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"
)

const (
	TOTPPeriodSeconds     = 30
	TOTPDigits            = 6
	TOTPSecretBytes       = 20
	TOTPDefaultSkewSteps  = 1
	RecoveryCodeCount     = 8
	recoveryCodeAlphabet  = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	recoveryCodeRawLength = 8
)

var totpBase32Encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret creates a 160-bit Base32 TOTP secret compatible with standard authenticator apps.
func GenerateTOTPSecret() (string, error) {
	raw := make([]byte, TOTPSecretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate totp secret: %w", err)
	}
	return totpBase32Encoding.EncodeToString(raw), nil
}

// BuildTOTPURI formats an otpauth://totp URI for QR code provisioning.
func BuildTOTPURI(issuer, accountName, secret string) string {
	cleanIssuer := strings.TrimSpace(issuer)
	if cleanIssuer == "" {
		cleanIssuer = "HexLM"
	}
	cleanAccount := strings.TrimSpace(accountName)
	label := url.PathEscape(cleanIssuer + ":" + cleanAccount)
	q := url.Values{}
	q.Set("secret", normalizeTOTPSecret(secret))
	q.Set("issuer", cleanIssuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// GenerateTOTPCode computes the 6-digit RFC 6238 TOTP code for the given timestamp.
func GenerateTOTPCode(secret string, at time.Time) (string, error) {
	step := at.UTC().Unix() / TOTPPeriodSeconds
	return generateTOTPCodeForStep(secret, step)
}

func generateTOTPCodeForStep(secret string, step int64) (string, error) {
	key, err := totpBase32Encoding.DecodeString(normalizeTOTPSecret(secret))
	if err != nil {
		return "", fmt.Errorf("decode totp secret: %w", err)
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step)) // #nosec G115 -- unix step is non-negative

	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(counter[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	truncated := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	code := truncated % 1000000
	return fmt.Sprintf("%06d", code), nil
}

// VerifyTOTPCode verifies a 6-digit TOTP code within [-skewSteps, +skewSteps] while blocking
// replay of any time step at or before lastUsedStep.
func VerifyTOTPCode(secret, code string, now time.Time, skewSteps int64, lastUsedStep int64) (int64, bool) {
	normalizedCode := normalizeTOTPCode(code)
	if len(normalizedCode) != TOTPDigits {
		return 0, false
	}
	if skewSteps < 0 {
		skewSteps = 0
	}
	currentStep := now.UTC().Unix() / TOTPPeriodSeconds
	for offset := -skewSteps; offset <= skewSteps; offset++ {
		candidateStep := currentStep + offset
		if candidateStep <= lastUsedStep {
			continue
		}
		expected, err := generateTOTPCodeForStep(secret, candidateStep)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(normalizedCode), []byte(expected)) == 1 {
			return candidateStep, true
		}
	}
	return 0, false
}

// GenerateRecoveryCodes generates count human-readable one-time recovery codes (XXXX-XXXX).
func GenerateRecoveryCodes(count int) ([]string, error) {
	if count <= 0 {
		count = RecoveryCodeCount
	}
	alphabetLen := big.NewInt(int64(len(recoveryCodeAlphabet)))
	codes := make([]string, 0, count)
	seen := make(map[string]struct{}, count)
	for len(codes) < count {
		var buf [recoveryCodeRawLength]byte
		for i := range buf {
			n, err := rand.Int(rand.Reader, alphabetLen)
			if err != nil {
				return nil, fmt.Errorf("generate recovery code: %w", err)
			}
			buf[i] = recoveryCodeAlphabet[n.Int64()]
		}
		formatted := string(buf[:4]) + "-" + string(buf[4:])
		if _, dup := seen[formatted]; dup {
			continue
		}
		seen[formatted] = struct{}{}
		codes = append(codes, formatted)
	}
	return codes, nil
}

// HashRecoveryCode normalizes a recovery code and returns its domain-separated SHA-256 hex digest.
func HashRecoveryCode(code string) string {
	normalized := NormalizeRecoveryCode(code)
	sum := sha256.Sum256([]byte("hexlm:mfa:recovery:" + normalized))
	return hex.EncodeToString(sum[:])
}

// NormalizeRecoveryCode strips whitespace and hyphens and uppercases the recovery code.
func NormalizeRecoveryCode(code string) string {
	cleaned := strings.ToUpper(strings.TrimSpace(code))
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	return cleaned
}

func normalizeTOTPSecret(secret string) string {
	cleaned := strings.ToUpper(strings.TrimSpace(secret))
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	cleaned = strings.TrimRight(cleaned, "=")
	return cleaned
}

func normalizeTOTPCode(code string) string {
	cleaned := strings.TrimSpace(code)
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	return cleaned
}
