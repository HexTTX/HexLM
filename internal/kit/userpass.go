package kit

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"hexlm/config"

	"golang.org/x/crypto/argon2"
)

// End-user passwords (Credential.UserPass) are the only human-chosen secrets and the only ones
// that pay for a slow hash. Stored form is the PHC string
//
//	$argon2id$v=19$m=<KiB>,t=<passes>,p=1$<salt>$<hash>
//
// with unpadded standard base64. The password is first run through HMAC-SHA256 keyed with the
// server pepper, so a stolen database alone cannot be attacked offline. Parallelism stays at 1:
// more lanes only shorten wall time on idle cores, they do not raise the attacker's cost.
const (
	userPassAlgorithm   = "argon2id"
	userPassParallelism = 1
	userPassSaltLength  = 16
	userPassKeyLength   = 32
)

// ErrUserPassHashMalformed marks a stored hash that is not a valid argon2id PHC string.
var ErrUserPassHashMalformed = errors.New("malformed user password hash")

type userPassParams struct {
	memory uint32
	time   uint32
}

// HashUserPass hashes an end-user password with the configured Argon2id parameters.
func HashUserPass(password string) (string, error) {
	pepper, err := passwordPepper()
	if err != nil {
		return "", err
	}
	defer zeroBytes(pepper)
	salt := make([]byte, userPassSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	params := userPassParams{memory: config.GetPasswordKdfMemoryKiB(), time: config.GetPasswordKdfTime()}
	key := deriveUserPassKey(pepper, password, salt, params)
	return fmt.Sprintf("$%s$v=%d$m=%d,t=%d,p=%d$%s$%s",
		userPassAlgorithm, argon2.Version, params.memory, params.time, userPassParallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyUserPass checks password against a stored hash. needsRehash is set on a match whose
// parameters differ from the configured ones, so the caller can store a fresh hash while it
// still holds the plaintext. A malformed hash is an error, not a mismatch.
func VerifyUserPass(encoded, password string) (ok bool, needsRehash bool, err error) {
	params, salt, want, err := parseUserPassHash(encoded)
	if err != nil {
		return false, false, err
	}
	pepper, err := passwordPepper()
	if err != nil {
		return false, false, err
	}
	defer zeroBytes(pepper)
	got := deriveUserPassKey(pepper, password, salt, params)
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return false, false, nil
	}
	current := userPassParams{memory: config.GetPasswordKdfMemoryKiB(), time: config.GetPasswordKdfTime()}
	return true, params != current || len(want) != userPassKeyLength, nil
}

func deriveUserPassKey(pepper []byte, password string, salt []byte, params userPassParams) []byte {
	mac := hmac.New(sha256.New, pepper)
	_, _ = mac.Write([]byte(password))
	peppered := mac.Sum(nil)
	defer zeroBytes(peppered)
	return argon2.IDKey(peppered, salt, params.time, params.memory, userPassParallelism, userPassKeyLength)
}

func parseUserPassHash(encoded string) (userPassParams, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	// A leading "$" leaves an empty first element: "", algorithm, version, params, salt, hash.
	if len(parts) != 6 || parts[0] != "" || parts[1] != userPassAlgorithm {
		return userPassParams{}, nil, nil, ErrUserPassHashMalformed
	}
	if parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return userPassParams{}, nil, nil, fmt.Errorf("%w: unsupported version %q", ErrUserPassHashMalformed, parts[2])
	}
	params, err := parseUserPassParams(parts[3])
	if err != nil {
		return userPassParams{}, nil, nil, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return userPassParams{}, nil, nil, fmt.Errorf("%w: bad salt", ErrUserPassHashMalformed)
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) < 16 {
		return userPassParams{}, nil, nil, fmt.Errorf("%w: bad hash", ErrUserPassHashMalformed)
	}
	return params, salt, key, nil
}

func parseUserPassParams(raw string) (userPassParams, error) {
	var params userPassParams
	seen := map[string]bool{}
	for _, field := range strings.Split(raw, ",") {
		name, value, found := strings.Cut(field, "=")
		if !found || seen[name] {
			return userPassParams{}, fmt.Errorf("%w: bad parameters %q", ErrUserPassHashMalformed, raw)
		}
		seen[name] = true
		number, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return userPassParams{}, fmt.Errorf("%w: bad parameter %q", ErrUserPassHashMalformed, field)
		}
		switch name {
		case "m":
			params.memory = uint32(number)
		case "t":
			params.time = uint32(number)
		case "p":
			if number != userPassParallelism {
				return userPassParams{}, fmt.Errorf("%w: parallelism must be %d", ErrUserPassHashMalformed, userPassParallelism)
			}
		default:
			return userPassParams{}, fmt.Errorf("%w: unknown parameter %q", ErrUserPassHashMalformed, name)
		}
	}
	if !seen["m"] || !seen["t"] || !seen["p"] {
		return userPassParams{}, fmt.Errorf("%w: missing parameters in %q", ErrUserPassHashMalformed, raw)
	}
	// Bound what a stored row can demand, so a corrupted hash cannot exhaust memory or CPU.
	if params.memory < 8*1024 || params.memory > config.MaxPasswordKdfMemoryKiB() || params.time < 1 || params.time > config.MaxPasswordKdfTime() {
		return userPassParams{}, fmt.Errorf("%w: parameters out of range in %q", ErrUserPassHashMalformed, raw)
	}
	return params, nil
}
