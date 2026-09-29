package termcrypto

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
)

// VersionKeys are the two key pairs of one software version, derived from a
// single 32-byte seed into separate domains so that a leak on the encryption
// side does not expose the signing identity.
type VersionKeys struct {
	// Sign signs bootstrap responses.
	Sign ed25519.PrivateKey
	// Exchange opens first authentication identity ciphers.
	Exchange *ecdh.PrivateKey
}

// DeriveVersionKeys derives the Ed25519 and X25519 keys of a version seed. It
// fails only on a seed that is not 32 bytes.
func DeriveVersionKeys(seed []byte) (*VersionKeys, error) {
	if err := checkSecret("version seed", seed); err != nil {
		return nil, err
	}
	exchange, err := ecdh.X25519().NewPrivateKey(derive(seed, LabelX25519Seed, SecretSize))
	if err != nil {
		return nil, err
	}
	return &VersionKeys{
		Sign:     ed25519.NewKeyFromSeed(derive(seed, LabelEd25519Seed, ed25519.SeedSize)),
		Exchange: exchange,
	}, nil
}

// PublicKeyPrefix marks the format of a version public key string.
const PublicKeyPrefix = "hlmv1:"

// ErrBadPublicKey reports a version public key string that does not parse.
var ErrBadPublicKey = errors.New("termcrypto: malformed version public key")

// PublicKey returns the public key string SDK builds embed: the prefix, then
// standard base64 of the Ed25519 public key followed by the X25519 public key.
func (k *VersionKeys) PublicKey() string {
	raw := make([]byte, 0, ed25519.PublicKeySize+SecretSize)
	raw = append(raw, k.Sign.Public().(ed25519.PublicKey)...)
	raw = append(raw, k.Exchange.PublicKey().Bytes()...)
	return PublicKeyPrefix + base64.StdEncoding.EncodeToString(raw)
}

// ParsePublicKey splits a version public key string into its signing and
// exchange public keys.
func ParsePublicKey(s string) (ed25519.PublicKey, *ecdh.PublicKey, error) {
	body, ok := strings.CutPrefix(s, PublicKeyPrefix)
	if !ok {
		return nil, nil, ErrBadPublicKey
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(body)
	if err != nil || len(raw) != ed25519.PublicKeySize+SecretSize {
		return nil, nil, ErrBadPublicKey
	}
	exchange, err := ecdh.X25519().NewPublicKey(raw[ed25519.PublicKeySize:])
	if err != nil {
		return nil, nil, ErrBadPublicKey
	}
	return ed25519.PublicKey(raw[:ed25519.PublicKeySize]), exchange, nil
}

// SigField is the field number of FirstAuthResp.sig. Verifiers cut this
// field out of the received payload, so it can never be renumbered.
const SigField protowire.Number = 1

// ErrBadSignature is a bootstrap response whose signature is missing,
// duplicated, malformed or wrong.
var ErrBadSignature = errors.New("termcrypto: bootstrap response signature does not verify")

// SignBootResp signs a marshaled bootstrap response that has no sig field yet
// and returns the payload to send: the sig field followed by the original
// bytes. The signature covers signedHeader (the response header without its
// Signature) and then the payload without the sig field, the same input as
// the response HMAC.
func SignBootResp(key ed25519.PrivateKey, signedHeader, payload []byte) ([]byte, error) {
	if _, _, err := cutSig(payload); !errors.Is(err, errNoSig) {
		return nil, errors.New("termcrypto: payload to sign already has a sig field or is malformed")
	}
	sig := ed25519.Sign(key, append(append(make([]byte, 0, len(signedHeader)+len(payload)), signedHeader...), payload...))
	out := protowire.AppendTag(make([]byte, 0, 2+len(sig)+len(payload)), SigField, protowire.BytesType)
	out = protowire.AppendBytes(out, sig)
	return append(out, payload...), nil
}

// VerifyBootResp checks the signature of a received bootstrap response
// payload. It verifies the bytes as received, without re-marshaling, and
// requires exactly one 64-byte sig field. It returns ErrBadSignature on any failure.
func VerifyBootResp(pub ed25519.PublicKey, signedHeader, payload []byte) error {
	rest, sig, err := cutSig(payload)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return ErrBadSignature
	}
	msg := append(append(make([]byte, 0, len(signedHeader)+len(rest)), signedHeader...), rest...)
	if !ed25519.Verify(pub, msg, sig) {
		return ErrBadSignature
	}
	return nil
}

var errNoSig = errors.New("termcrypto: no sig field")

// cutSig splits a wire payload into its bytes without the sig field and the
// sig value. It fails on malformed wire data, on a sig field that is not
// length-delimited, on a second sig field, and with errNoSig when there is none.
func cutSig(payload []byte) (rest, sig []byte, err error) {
	rest = make([]byte, 0, len(payload))
	found := false
	for b := payload; len(b) > 0; {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, nil, protowire.ParseError(n)
		}
		m := protowire.ConsumeFieldValue(num, typ, b[n:])
		if m < 0 {
			return nil, nil, protowire.ParseError(m)
		}
		field := b[:n+m]
		b = b[n+m:]
		if num != SigField {
			rest = append(rest, field...)
			continue
		}
		if found || typ != protowire.BytesType {
			return nil, nil, ErrBadSignature
		}
		value, k := protowire.ConsumeBytes(field[n:])
		if k < 0 {
			return nil, nil, protowire.ParseError(k)
		}
		sig, found = value, true
	}
	if !found {
		return rest, nil, errNoSig
	}
	return rest, sig, nil
}
