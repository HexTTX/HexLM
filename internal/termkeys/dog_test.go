package termkeys

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"

	"github.com/stretchr/testify/require"
	"github.com/tjfoc/gmsm/sm2"
)

// testDog is one soft hardware key of each algorithm: its stored public key and a signer.
type testDog struct {
	keyVer    string
	publicKey string
	sign      func(message []byte) []byte
}

func fixedRS(r, s *big.Int) []byte {
	out := make([]byte, termcrypto.DogSignatureSize)
	r.FillBytes(out[:32])
	s.FillBytes(out[32:])
	return out
}

func compressPoint(x, y *big.Int) []byte {
	out := make([]byte, compressedPointSize)
	out[0] = 2 + byte(y.Bit(0))
	x.FillBytes(out[1:])
	return out
}

func newTestDogs(t *testing.T) []testDog {
	t.Helper()
	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	p256, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	sm2Key, err := sm2.GenerateKey(rand.Reader)
	require.NoError(t, err)
	return []testDog{
		{termcrypto.DogKeyEd25519, hex.EncodeToString(edPub), func(message []byte) []byte { return ed25519.Sign(edPriv, message) }},
		{termcrypto.DogKeyP256, hex.EncodeToString(compressPoint(p256.X, p256.Y)), func(message []byte) []byte {
			digest := sha256.Sum256(message)
			r, s, err := ecdsa.Sign(rand.Reader, p256, digest[:])
			require.NoError(t, err)
			return fixedRS(r, s)
		}},
		{termcrypto.DogKeySM2, hex.EncodeToString(compressPoint(sm2Key.X, sm2Key.Y)), func(message []byte) []byte {
			r, s, err := sm2.Sm2Sign(sm2Key, message, nil, rand.Reader)
			require.NoError(t, err)
			return fixedRS(r, s)
		}},
	}
}

func TestDogSignaturesVerifyForEveryAlgorithm(t *testing.T) {
	message := termcrypto.DogSignedMessage(make([]byte, 16), make([]byte, 32), 1_700_000_000_000)
	require.Len(t, message, termcrypto.DogMessageSize)
	dogs := newTestDogs(t)
	for _, dog := range dogs {
		t.Run(dog.keyVer, func(t *testing.T) {
			normalized, err := NormalizeDogKey(dog.keyVer, " "+upper(dog.publicKey)+" ")
			require.NoError(t, err)
			require.Equal(t, dog.publicKey, normalized, "keys are kept as lowercase hex")

			signature := dog.sign(message)
			require.True(t, VerifyDogSignature(dog.keyVer, dog.publicKey, message, signature))
			tampered := append([]byte(nil), message...)
			tampered[0] ^= 1
			require.False(t, VerifyDogSignature(dog.keyVer, dog.publicKey, tampered, signature), "another message")
			require.False(t, VerifyDogSignature(dog.keyVer, dog.publicKey, message, signature[:63]), "a short signature")
			for _, other := range dogs {
				if other.keyVer != dog.keyVer {
					require.False(t, VerifyDogSignature(other.keyVer, dog.publicKey, message, signature), "the key version picks the lock")
				}
			}
		})
	}
}

func TestDogKeysThatDoNotDecodeAreRefused(t *testing.T) {
	offCurve := make([]byte, compressedPointSize)
	offCurve[0] = 2
	for i := 1; i < len(offCurve); i++ {
		offCurve[i] = 0xff
	}
	for _, tc := range []struct{ keyVer, key string }{
		{termcrypto.DogKeyEd25519, "zz"},
		{termcrypto.DogKeyEd25519, hex.EncodeToString(make([]byte, 31))},
		{termcrypto.DogKeyP256, hex.EncodeToString(offCurve)},
		{termcrypto.DogKeySM2, hex.EncodeToString(offCurve)},
		{termcrypto.DogKeySM2, "04" + hex.EncodeToString(make([]byte, 32))},
		{"rsa", hex.EncodeToString(make([]byte, 32))},
	} {
		_, err := NormalizeDogKey(tc.keyVer, tc.key)
		require.ErrorIs(t, err, ErrDogKeyInvalid, "%s %s", tc.keyVer, tc.key)
		require.False(t, VerifyDogSignature(tc.keyVer, tc.key, []byte("m"), make([]byte, termcrypto.DogSignatureSize)))
	}
}

func upper(s string) string {
	out := []byte(s)
	for i, c := range out {
		if c >= 'a' && c <= 'f' {
			out[i] = c - 'a' + 'A'
		}
	}
	return string(out)
}
