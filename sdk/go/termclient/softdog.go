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

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
)

// ErrSoftDogKeyVer is a key version NewSoftDog cannot make; SM2 dogs come through NewDog with a
// signer of their own.
var ErrSoftDogKeyVer = errors.New("termclient: soft dogs are ed25519 or p256")

// SoftDog is a hardware key in software, for tests: it holds a private key of its key version and
// signs the way a dog does.
type SoftDog struct {
	// KeyVer names the algorithm, one of termcrypto's dog key versions.
	KeyVer string
	// PublicKey is what the owner registers: the public key in the dog encoding, as hex.
	PublicKey string
	sign      func(message []byte) ([]byte, error)
}

// NewDog wraps a signer that already holds a dog's key: keyVer and the public key as the dog
// encodes it, and sign returning the 64-byte signature.
func NewDog(keyVer, publicKey string, sign func(message []byte) ([]byte, error)) *SoftDog {
	return &SoftDog{KeyVer: keyVer, PublicKey: publicKey, sign: sign}
}

// NewSoftDog makes a dog with a random key of keyVer, ed25519 or p256.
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
	}
	return nil, ErrSoftDogKeyVer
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
	return FixedRS(parsed.R, parsed.S), nil
}

// FixedRS writes r and s as 32 bytes each, the dog signature encoding for P-256 and SM2.
func FixedRS(r, s *big.Int) []byte {
	out := make([]byte, termcrypto.DogSignatureSize)
	r.FillBytes(out[:32])
	s.FillBytes(out[32:])
	return out
}
