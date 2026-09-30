package termcrypto

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"

	"github.com/tjfoc/gmsm/sm2"
)

// Dog key versions name the algorithm a hardware key signs with.
const (
	DogKeyEd25519 = "ed25519"
	DogKeyP256    = "p256"
	DogKeySM2     = "sm2"
)

const (
	// DogSignatureSize is the length of a dog's signature in every algorithm: the raw Ed25519
	// signature, or r||s of 32 bytes each for P-256 and SM2.
	DogSignatureSize = 64
	// dogMessageSize is the inner nonce, the reply key and the 8-byte timestamp.
	dogMessageSize = 16 + 32 + 8
	// compressedPointSize is a P-256 or SM2 public key as a compressed point.
	compressedPointSize = 33
)

// ErrDogKeyInvalid is a public key that does not decode for its algorithm, or an unknown algorithm.
var ErrDogKeyInvalid = errors.New("hardware key public key is not valid for its key version")

// NormalizeDogKey checks a dog's public key against its key version and returns the key's canonical
// form, lowercase hex: 32 raw bytes for ed25519, a 33-byte compressed point for p256 and sm2.
func NormalizeDogKey(keyVer, publicKey string) (string, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(publicKey))
	if err != nil {
		return "", ErrDogKeyInvalid
	}
	if _, err := dogVerifier(keyVer, raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

// DogSignedMessage is what a dog signs for one first authentication: the inner nonce, the reply
// key and the frame header's timestamp, big-endian. A signature caught on the wire is bound to a
// reply key the thief cannot open envelopes for.
func DogSignedMessage(innerNonce, replyPub []byte, timestamp uint64) []byte {
	message := make([]byte, 0, dogMessageSize)
	message = append(message, innerNonce...)
	message = append(message, replyPub...)
	return binary.BigEndian.AppendUint64(message, timestamp)
}

// VerifyDogSignature reports whether signature is the dog's signature over message. The key is the
// stored canonical hex; a key that does not decode never verifies.
func VerifyDogSignature(keyVer, publicKey string, message, signature []byte) bool {
	raw, err := hex.DecodeString(publicKey)
	if err != nil || len(signature) != DogSignatureSize {
		return false
	}
	verify, err := dogVerifier(keyVer, raw)
	if err != nil {
		return false
	}
	return verify(message, signature)
}

// dogVerifier decodes a raw public key for its key version and returns the check of a signature.
func dogVerifier(keyVer string, raw []byte) (func(message, signature []byte) bool, error) {
	switch keyVer {
	case DogKeyEd25519:
		if len(raw) != ed25519.PublicKeySize {
			return nil, ErrDogKeyInvalid
		}
		key := ed25519.PublicKey(raw)
		return func(message, signature []byte) bool { return ed25519.Verify(key, message, signature) }, nil
	case DogKeyP256:
		if len(raw) != compressedPointSize {
			return nil, ErrDogKeyInvalid
		}
		x, y := elliptic.UnmarshalCompressed(elliptic.P256(), raw)
		if x == nil {
			return nil, ErrDogKeyInvalid
		}
		uncompressed := make([]byte, 1+2*32)
		uncompressed[0] = 4
		x.FillBytes(uncompressed[1:33])
		y.FillBytes(uncompressed[33:])
		key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), uncompressed)
		if err != nil {
			return nil, ErrDogKeyInvalid
		}
		return func(message, signature []byte) bool {
			digest := sha256.Sum256(message)
			r, s := splitSignature(signature)
			return ecdsa.Verify(key, digest[:], r, s)
		}, nil
	case DogKeySM2:
		key, err := decompressSM2(raw)
		if err != nil {
			return nil, err
		}
		return func(message, signature []byte) bool {
			r, s := splitSignature(signature)
			// A nil user ID selects the standard default, 1234567812345678.
			return sm2.Sm2Verify(key, message, nil, r, s)
		}, nil
	}
	return nil, ErrDogKeyInvalid
}

// decompressSM2 turns a standard compressed SM2 point (02 or 03, then x) into a key, refusing
// points off the curve.
func decompressSM2(raw []byte) (key *sm2.PublicKey, err error) {
	if len(raw) != compressedPointSize || (raw[0] != 2 && raw[0] != 3) {
		return nil, ErrDogKeyInvalid
	}
	if new(big.Int).SetBytes(raw[1:]).Cmp(sm2.P256Sm2().Params().P) >= 0 {
		return nil, ErrDogKeyInvalid
	}
	// The library marks the parity of y with 0 or 1 instead of 02 or 03, and fails on an x that
	// has no point, so its input is rewritten and a failure caught.
	defer func() {
		if recover() != nil {
			key, err = nil, ErrDogKeyInvalid
		}
	}()
	key = sm2.Decompress(append([]byte{raw[0] - 2}, raw[1:]...))
	if key == nil || key.Y == nil || !onSM2Curve(key.X, key.Y) {
		return nil, ErrDogKeyInvalid
	}
	return key, nil
}

// onSM2Curve checks y^2 = x^3 - 3x + b mod p; the SM2 curve's a is p - 3.
func onSM2Curve(x, y *big.Int) bool {
	params := sm2.P256Sm2().Params()
	p := params.P
	left := new(big.Int).Mul(y, y)
	left.Mod(left, p)
	right := new(big.Int).Mul(x, x)
	right.Mul(right, x)
	right.Sub(right, new(big.Int).Mul(big.NewInt(3), x))
	right.Add(right, params.B)
	right.Mod(right, p)
	return left.Cmp(right) == 0
}

func splitSignature(signature []byte) (*big.Int, *big.Int) {
	half := DogSignatureSize / 2
	return new(big.Int).SetBytes(signature[:half]), new(big.Int).SetBytes(signature[half:])
}
