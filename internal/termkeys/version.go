// Package termkeys holds the server-only halves of the terminal protocol's cryptography: deriving
// and using a version's private keys, opening first authentication identities, sealing key
// envelopes and checking hardware key signatures. Everything both ends share is in the SDK's
// termcrypto package.
package termkeys

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"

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
	if len(seed) != termcrypto.SecretSize {
		return nil, fmt.Errorf("termkeys: version seed must be %d bytes, got %d", termcrypto.SecretSize, len(seed))
	}
	exchange, err := ecdh.X25519().NewPrivateKey(termcrypto.Derive(seed, termcrypto.LabelX25519Seed, termcrypto.SecretSize))
	if err != nil {
		return nil, err
	}
	return &VersionKeys{
		Sign:     ed25519.NewKeyFromSeed(termcrypto.Derive(seed, termcrypto.LabelEd25519Seed, ed25519.SeedSize)),
		Exchange: exchange,
	}, nil
}

// PublicKey returns the public key string SDK builds embed: the prefix, then
// standard base64 of the Ed25519 public key followed by the X25519 public key.
func (k *VersionKeys) PublicKey() string {
	raw := make([]byte, 0, ed25519.PublicKeySize+termcrypto.SecretSize)
	raw = append(raw, k.Sign.Public().(ed25519.PublicKey)...)
	raw = append(raw, k.Exchange.PublicKey().Bytes()...)
	return termcrypto.PublicKeyPrefix + base64.StdEncoding.EncodeToString(raw)
}

// SignBootResp signs a marshaled bootstrap response that has no sig field yet
// and returns the payload to send: the sig field followed by the original
// bytes. The signature covers signedHeader (the response header without its
// Signature) and then the payload without the sig field, the same input as
// the response HMAC.
func SignBootResp(key ed25519.PrivateKey, signedHeader, payload []byte) ([]byte, error) {
	if _, _, err := termcrypto.CutSig(payload); !errors.Is(err, termcrypto.ErrNoSig) {
		return nil, errors.New("termkeys: payload to sign already has a sig field or is malformed")
	}
	sig := ed25519.Sign(key, append(append(make([]byte, 0, len(signedHeader)+len(payload)), signedHeader...), payload...))
	out := protowire.AppendTag(make([]byte, 0, 2+len(sig)+len(payload)), termcrypto.SigField, protowire.BytesType)
	out = protowire.AppendBytes(out, sig)
	return append(out, payload...), nil
}

// OpenIdentity opens a first authentication identity cipher with the version's X25519 key.
func OpenIdentity(versionKey *ecdh.PrivateKey, aad, identityCipher []byte) ([]byte, error) {
	return termcrypto.HPKEOpen(versionKey, termcrypto.InfoBoot, aad, identityCipher)
}

// SealEnvelope seals first authentication session material to the reply key
// the client put in its identity plaintext. aad is the response header
// without its Signature. A reply key that is not a usable X25519 point fails.
func SealEnvelope(replyPub, aad, plaintext []byte) ([]byte, error) {
	pub, err := ecdh.X25519().NewPublicKey(replyPub)
	if err != nil {
		return nil, err
	}
	return termcrypto.HPKESeal(pub, termcrypto.InfoEnvelope, aad, plaintext)
}
