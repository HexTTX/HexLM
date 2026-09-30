package termclient

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/hex"
	"errors"
	"math/big"

	"hexlm/internal/termcrypto"
	termv1 "hexlm/proto/hexlm/term/v1"

	"github.com/tjfoc/gmsm/sm2"
)

// SoftDog is a hardware key in software, for tests: it holds a private key of its key version and
// signs the way a dog does.
type SoftDog struct {
	// KeyVer names the algorithm, one of termcrypto's dog key versions.
	KeyVer string
	// PublicKey is what the owner registers: the public key in the dog encoding, as hex.
	PublicKey string
	sign      func(message []byte) ([]byte, error)
}

// NewSoftDog makes a dog with a random key of keyVer.
func NewSoftDog(keyVer string) (*SoftDog, error) {
	switch keyVer {
	case termcrypto.DogKeyEd25519:
		public, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		return edDog(public, private), nil
	case termcrypto.DogKeyP256:
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		point, err := key.PublicKey.Bytes()
		if err != nil {
			return nil, err
		}
		return &SoftDog{KeyVer: keyVer, PublicKey: hex.EncodeToString(compressUncompressed(point)), sign: func(message []byte) ([]byte, error) {
			digest := sha256.Sum256(message)
			der, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
			if err != nil {
				return nil, err
			}
			return fixedFromASN1(der)
		}}, nil
	case termcrypto.DogKeySM2:
		key, err := sm2.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		compressed := make([]byte, 33)
		compressed[0] = 2
		if key.Y.Bit(0) == 1 {
			compressed[0] = 3
		}
		key.X.FillBytes(compressed[1:])
		return &SoftDog{KeyVer: keyVer, PublicKey: hex.EncodeToString(compressed), sign: func(message []byte) ([]byte, error) {
			r, s, err := sm2.Sm2Sign(key, message, nil, rand.Reader)
			if err != nil {
				return nil, err
			}
			return fixedRS(r, s), nil
		}}, nil
	}
	return nil, termcrypto.ErrDogKeyInvalid
}

// NewSoftDogFromSeed makes the Ed25519 dog whose private key comes from seed, so a test or a seeded
// database and a client can agree on the same dog.
func NewSoftDogFromSeed(seed []byte) (*SoftDog, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, errors.New("a soft dog seed is 32 bytes")
	}
	private := ed25519.NewKeyFromSeed(seed)
	public, _ := private.Public().(ed25519.PublicKey)
	return edDog(public, private), nil
}

func edDog(public ed25519.PublicKey, private ed25519.PrivateKey) *SoftDog {
	return &SoftDog{KeyVer: termcrypto.DogKeyEd25519, PublicKey: hex.EncodeToString(public), sign: func(message []byte) ([]byte, error) {
		return ed25519.Sign(private, message), nil
	}}
}

// Sign signs message as the dog would.
func (d *SoftDog) Sign(message []byte) ([]byte, error) {
	return d.sign(message)
}

// Identity is the first authentication identity of this dog; the signature is added when the frame
// is built with NewHardKeyAuth and d.Sign.
func (d *SoftDog) Identity() *termv1.IdentityPlain {
	return &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_HardKey{HardKey: &termv1.HardKeyIdentity{DogId: d.PublicKey, DogKeyVer: d.KeyVer}}}
}

// compressUncompressed turns an uncompressed point (04, x, y) into its compressed form.
func compressUncompressed(point []byte) []byte {
	half := (len(point) - 1) / 2
	compressed := make([]byte, 1+half)
	compressed[0] = 2 + point[len(point)-1]&1
	copy(compressed[1:], point[1:1+half])
	return compressed
}

// fixedFromASN1 turns an ASN.1 ECDSA signature into r||s of 32 bytes each.
func fixedFromASN1(der []byte) ([]byte, error) {
	var parsed struct{ R, S *big.Int }
	if _, err := asn1.Unmarshal(der, &parsed); err != nil {
		return nil, err
	}
	return fixedRS(parsed.R, parsed.S), nil
}

func fixedRS(r, s *big.Int) []byte {
	out := make([]byte, termcrypto.DogSignatureSize)
	r.FillBytes(out[:32])
	s.FillBytes(out[32:])
	return out
}
