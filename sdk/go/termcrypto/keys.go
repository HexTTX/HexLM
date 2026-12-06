// Package termcrypto derives and applies the keys of the terminal protocol that both ends share:
// session direction keys and IVs, the response MAC key, reissue sub-keys, the HPKE seals of
// bootstrap requests and responses, the version public key string, the check of the Ed25519
// signature on bootstrap responses and the message a hardware key signs. Every derivation is
// HKDF-SHA256 with an empty salt: all inputs are 32-byte random secrets. The server-only halves,
// version key derivation and signing, opening identities and checking hardware keys, live with
// the server.
package termcrypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

// HKDF info labels and HPKE info strings. Changing any of them breaks every client.
const (
	LabelKeyC2S      = "hexlm/key/c2s/v1"
	LabelKeyS2C      = "hexlm/key/s2c/v1"
	LabelIVC2S       = "hexlm/iv/c2s/v1"
	LabelIVS2C       = "hexlm/iv/s2c/v1"
	LabelRespMAC     = "hexlm/resp-mac/v1"
	LabelReissueReq  = "hexlm/reissue-req/v1"
	LabelReissueResp = "hexlm/reissue-resp/v1"
	LabelEd25519Seed = "hexlm/ed25519/v1"
	LabelX25519Seed  = "hexlm/x25519/v1"
	InfoBoot         = "hexlm/boot/v1"
	InfoEnvelope     = "hexlm/envelope/v1"
)

const (
	// SecretSize is the length of SessionKey, SignKey, ReissueKey and a version seed.
	SecretSize = 32
	// MACSize is the length of a request or response HMAC.
	MACSize = 32
	// SeqLimit is how many records each direction may seal under one session
	// key; sequence numbers run below it. The client reissues before reaching
	// it and the server invalidates the session.
	SeqLimit = 1 << 24

	// AEADKeySize is the length of a direction or reissue AES-128-GCM key.
	AEADKeySize = 16
	// IVSize is the length of a direction write IV and of every AES-GCM nonce.
	IVSize = 12
)

// Errors shared by the sealing and opening functions.
var (
	// ErrOpen is a ciphertext that does not authenticate. It never says why.
	ErrOpen = errors.New("termcrypto: ciphertext does not authenticate")
	// ErrSeqExhausted is a sequence number at or past SeqLimit.
	ErrSeqExhausted = errors.New("termcrypto: sequence number past the per-direction limit")
)

// Derive is HKDF-SHA256 of secret with an empty salt and label as info, n bytes long.
func Derive(secret []byte, label string, n int) []byte {
	out, err := hkdf.Key(sha256.New, secret, nil, label, n)
	if err != nil {
		// Only an output longer than 255 hash blocks fails; callers ask for at most 32 bytes.
		panic("termcrypto: hkdf: " + err.Error())
	}
	return out
}

func checkSecret(name string, key []byte) error {
	if len(key) != SecretSize {
		return fmt.Errorf("termcrypto: %s must be %d bytes, got %d", name, SecretSize, len(key))
	}
	return nil
}

func newGCM(key []byte) cipher.AEAD {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic("termcrypto: aes: " + err.Error())
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		panic("termcrypto: gcm: " + err.Error())
	}
	return gcm
}

// SequenceIV builds a per-record IV: the write IV XOR the big-endian sequence
// number left-padded to 12 bytes.
func SequenceIV(writeIV [IVSize]byte, seq uint64) [IVSize]byte {
	var iv [IVSize]byte
	binary.BigEndian.PutUint64(iv[IVSize-8:], seq)
	for i := range iv {
		iv[i] ^= writeIV[i]
	}
	return iv
}

// Session holds the keys derived from one SessionKey: an AES-128-GCM key and
// a write IV per direction, and the response MAC key.
//
// Concurrency: Safe for concurrent use; it holds no mutable state.
type Session struct {
	c2s, s2c     cipher.AEAD
	c2sIV, s2cIV [IVSize]byte
	respMAC      []byte
}

// NewSession derives the session keys. It fails only on a SessionKey that is not 32 bytes.
func NewSession(sessionKey []byte) (*Session, error) {
	if err := checkSecret("session key", sessionKey); err != nil {
		return nil, err
	}
	s := &Session{
		c2s:     newGCM(Derive(sessionKey, LabelKeyC2S, AEADKeySize)),
		s2c:     newGCM(Derive(sessionKey, LabelKeyS2C, AEADKeySize)),
		respMAC: Derive(sessionKey, LabelRespMAC, MACSize),
	}
	copy(s.c2sIV[:], Derive(sessionKey, LabelIVC2S, IVSize))
	copy(s.s2cIV[:], Derive(sessionKey, LabelIVS2C, IVSize))
	return s, nil
}

// SealRequest encrypts a client-to-server plaintext at the client's sequence number.
func (s *Session) SealRequest(seq uint64, aad, plaintext []byte) ([]byte, error) {
	return seal(s.c2s, s.c2sIV, seq, aad, plaintext)
}

// OpenRequest decrypts a client-to-server ciphertext at the sequence number in its header.
func (s *Session) OpenRequest(seq uint64, aad, ciphertext []byte) ([]byte, error) {
	return open(s.c2s, s.c2sIV, seq, aad, ciphertext)
}

// SealResponse encrypts a server-to-client plaintext at the server's own sequence number.
func (s *Session) SealResponse(seq uint64, aad, plaintext []byte) ([]byte, error) {
	return seal(s.s2c, s.s2cIV, seq, aad, plaintext)
}

// OpenResponse decrypts a server-to-client ciphertext at the sequence number in its header.
func (s *Session) OpenResponse(seq uint64, aad, ciphertext []byte) ([]byte, error) {
	return open(s.s2c, s.s2cIV, seq, aad, ciphertext)
}

func seal(aead cipher.AEAD, writeIV [IVSize]byte, seq uint64, aad, plaintext []byte) ([]byte, error) {
	if seq >= SeqLimit {
		return nil, ErrSeqExhausted
	}
	iv := SequenceIV(writeIV, seq)
	return aead.Seal(nil, iv[:], plaintext, aad), nil
}

func open(aead cipher.AEAD, writeIV [IVSize]byte, seq uint64, aad, ciphertext []byte) ([]byte, error) {
	if seq >= SeqLimit {
		return nil, ErrSeqExhausted
	}
	iv := SequenceIV(writeIV, seq)
	out, err := aead.Open(nil, iv[:], ciphertext, aad)
	if err != nil {
		return nil, ErrOpen
	}
	return out, nil
}

// ResponseMAC returns the HMAC-SHA256 under the response MAC key over the parts in order.
func (s *Session) ResponseMAC(parts ...[]byte) [MACSize]byte {
	return mac(s.respMAC, parts...)
}

// ResponseMACForKey derives only the response MAC subkey from sessionKey and returns its
// HMAC-SHA256, avoiding the direction AEAD and IV derivations when no encryption is needed.
func ResponseMACForKey(sessionKey []byte, parts ...[]byte) ([MACSize]byte, error) {
	if err := checkSecret("session key", sessionKey); err != nil {
		return [MACSize]byte{}, err
	}
	return mac(Derive(sessionKey, LabelRespMAC, MACSize), parts...), nil
}

// RequestMAC returns the HMAC-SHA256 under the SignKey over the parts in order.
func RequestMAC(signKey []byte, parts ...[]byte) [MACSize]byte {
	return mac(signKey, parts...)
}

// EqualMAC compares two MACs in constant time.
func EqualMAC(a, b [MACSize]byte) bool {
	return hmac.Equal(a[:], b[:])
}

func mac(key []byte, parts ...[]byte) [MACSize]byte {
	h := hmac.New(sha256.New, key)
	for _, p := range parts {
		h.Write(p)
	}
	var out [MACSize]byte
	copy(out[:], h.Sum(nil))
	return out
}

// Reissue response envelopes are sealed once per old reissue key, so they use a zero IV.
var zeroIV [IVSize]byte

const reissueReqIVPrefix = "hexlm/reissue-req-iv/v1\x00"

// reissueReqIV derives a per-request 12-byte GCM IV from aad and nonce so retrying a reissue
// frame under the same reissue key never reuses an IV.
func reissueReqIV(aad, nonce []byte) [IVSize]byte {
	h := sha256.New()
	h.Write([]byte(reissueReqIVPrefix))
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(aad))) // #nosec G115 -- boot AAD fits well within uint32
	h.Write(lenBuf[:])
	h.Write(aad)
	h.Write(nonce)
	sum := h.Sum(nil)
	var iv [IVSize]byte
	copy(iv[:], sum[:IVSize])
	return iv
}

// SealReissueNonce encrypts the inner nonce of a reissue request under the reissue request key
// with a per-request IV derived from aad and nonce, prepending the 12-byte IV to the ciphertext.
func SealReissueNonce(reissueKey, aad, nonce []byte) ([]byte, error) {
	if err := checkSecret("reissue key", reissueKey); err != nil {
		return nil, err
	}
	iv := reissueReqIV(aad, nonce)
	aead := newGCM(Derive(reissueKey, LabelReissueReq, AEADKeySize))
	out := make([]byte, IVSize, IVSize+len(nonce)+aead.Overhead())
	copy(out, iv[:])
	return aead.Seal(out, iv[:], nonce, aad), nil
}

// OpenReissueNonce decrypts a reissue nonce ciphertext; success proves the sender holds the
// reissue key. It accepts both iv||ciphertext frames and legacy zero-IV ciphertexts.
func OpenReissueNonce(reissueKey, aad, ciphertext []byte) ([]byte, error) {
	nonce, _, err := OpenReissueNonceWithMode(reissueKey, aad, ciphertext, true)
	return nonce, err
}

// OpenReissueNonceStrict decrypts a reissue nonce ciphertext using only per-request
// iv||ciphertext frames, rejecting legacy zero-IV ciphertexts with ErrOpen.
func OpenReissueNonceStrict(reissueKey, aad, ciphertext []byte) ([]byte, error) {
	nonce, _, err := OpenReissueNonceWithMode(reissueKey, aad, ciphertext, false)
	return nonce, err
}

// OpenReissueNonceWithMode decrypts a reissue nonce ciphertext and reports whether the legacy
// zero-IV fallback was used. When allowLegacyZeroIV is false, only per-request iv||ciphertext
// frames are accepted.
func OpenReissueNonceWithMode(reissueKey, aad, ciphertext []byte, allowLegacyZeroIV bool) (nonce []byte, legacy bool, err error) {
	if err := checkSecret("reissue key", reissueKey); err != nil {
		return nil, false, err
	}
	aead := newGCM(Derive(reissueKey, LabelReissueReq, AEADKeySize))
	if len(ciphertext) >= IVSize+aead.Overhead() {
		if out, err := aead.Open(nil, ciphertext[:IVSize], ciphertext[IVSize:], aad); err == nil {
			return out, false, nil
		}
	}
	if !allowLegacyZeroIV {
		return nil, false, ErrOpen
	}
	out, err := aead.Open(nil, zeroIV[:], ciphertext, aad)
	if err != nil {
		return nil, false, ErrOpen
	}
	return out, true, nil
}

// SealReissueEnvelope encrypts new session material under the key encryption
// key of the old reissue key. Each old key must seal exactly one envelope.
func SealReissueEnvelope(oldReissueKey, aad, plaintext []byte) ([]byte, error) {
	if err := checkSecret("reissue key", oldReissueKey); err != nil {
		return nil, err
	}
	// #nosec G407 -- each old reissue key seals exactly one envelope, so the zero IV never repeats under a key.
	return newGCM(Derive(oldReissueKey, LabelReissueResp, AEADKeySize)).Seal(nil, zeroIV[:], plaintext, aad), nil
}

// OpenReissueEnvelope decrypts a reissue response envelope with the old reissue key.
func OpenReissueEnvelope(oldReissueKey, aad, ciphertext []byte) ([]byte, error) {
	return openZeroIV(oldReissueKey, LabelReissueResp, aad, ciphertext)
}

func openZeroIV(reissueKey []byte, label string, aad, ciphertext []byte) ([]byte, error) {
	if err := checkSecret("reissue key", reissueKey); err != nil {
		return nil, err
	}
	out, err := newGCM(Derive(reissueKey, label, AEADKeySize)).Open(nil, zeroIV[:], ciphertext, aad)
	if err != nil {
		return nil, ErrOpen
	}
	return out, nil
}
