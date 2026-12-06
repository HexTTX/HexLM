package termcrypto

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
)

// PublicKeyPrefix marks the format of a version public key string.
const PublicKeyPrefix = "hlmv1:"

// ErrBadPublicKey reports a version public key string that does not parse.
var ErrBadPublicKey = errors.New("termcrypto: malformed version public key")

// ParsePublicKey splits a version public key string, the prefix followed by standard base64 of the
// Ed25519 public key and the X25519 public key, into its signing and exchange public keys.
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

var (
	// ErrBadSignature is a bootstrap response whose signature is missing,
	// duplicated, malformed or wrong.
	ErrBadSignature = errors.New("termcrypto: bootstrap response signature does not verify")
	// ErrNoSig is a payload without a sig field.
	ErrNoSig = errors.New("termcrypto: no sig field")
)

// VerifyBootResp checks the signature of a received bootstrap response
// payload. It verifies the bytes as received, without re-marshaling, and
// requires exactly one 64-byte sig field. It returns ErrBadSignature on any failure.
func VerifyBootResp(pub ed25519.PublicKey, signedHeader, payload []byte) error {
	rest, sig, err := CutSig(payload)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return ErrBadSignature
	}
	msg := append(append(make([]byte, 0, len(signedHeader)+len(rest)), signedHeader...), rest...)
	if !ed25519.Verify(pub, msg, sig) {
		return ErrBadSignature
	}
	return nil
}

// CutSig splits a wire payload into its bytes without the sig field and the
// sig value. It fails on malformed wire data, on a sig field that is not
// length-delimited, on a second sig field, and with ErrNoSig when there is none.
func CutSig(payload []byte) (rest, sig []byte, err error) {
	rest, sig, found, err := cutBytesField(payload, SigField)
	if err != nil {
		return nil, nil, err
	}
	if !found {
		return rest, nil, ErrNoSig
	}
	return rest, sig, nil
}

// CutField splits a protobuf wire payload into all fields other than fieldNum (concatenated in
// their original wire order) and the raw bytes value of fieldNum. If fieldNum is absent, value is
// nil and err is nil. It fails on malformed wire data, on a non-length-delimited fieldNum, or on
// a duplicated fieldNum.
func CutField(payload []byte, fieldNum protowire.Number) (rest, value []byte, err error) {
	rest, value, found, err := cutBytesField(payload, fieldNum)
	if err != nil {
		return nil, nil, err
	}
	if !found {
		return rest, nil, nil
	}
	return rest, value, nil
}

func cutBytesField(payload []byte, fieldNum protowire.Number) (rest, value []byte, found bool, err error) {
	rest = make([]byte, 0, len(payload))
	for b := payload; len(b) > 0; {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, nil, false, protowire.ParseError(n)
		}
		m := protowire.ConsumeFieldValue(num, typ, b[n:])
		if m < 0 {
			return nil, nil, false, protowire.ParseError(m)
		}
		field := b[:n+m]
		b = b[n+m:]
		if num != fieldNum {
			rest = append(rest, field...)
			continue
		}
		if found || typ != protowire.BytesType {
			return nil, nil, false, ErrBadSignature
		}
		v, k := protowire.ConsumeBytes(field[n:])
		if k < 0 {
			return nil, nil, false, protowire.ParseError(k)
		}
		value, found = v, true
	}
	return rest, value, found, nil
}
