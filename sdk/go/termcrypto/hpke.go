package termcrypto

import (
	"crypto/ecdh"
	"crypto/hpke"
)

// EncSize is the length of a DHKEM(X25519) encapsulated key. Every HPKE
// ciphertext on the wire is the enc followed by the AEAD ciphertext.
const EncSize = 32

// The suite is RFC 9180 base mode: DHKEM(X25519, HKDF-SHA256), HKDF-SHA256, AES-128-GCM.

// SealIdentity seals an IdentityPlain to the version's X25519 key. It is the
// client side of first authentication; aad is the bootstrap associated data.
func SealIdentity(versionPub *ecdh.PublicKey, aad, plaintext []byte) ([]byte, error) {
	return HPKESeal(versionPub, InfoBoot, aad, plaintext)
}

// OpenEnvelope opens a first authentication key envelope with the private
// half of the one-time reply key.
func OpenEnvelope(replyKey *ecdh.PrivateKey, aad, envelope []byte) ([]byte, error) {
	return HPKEOpen(replyKey, InfoEnvelope, aad, envelope)
}

// HPKESeal seals plaintext to an X25519 key with info and aad, returning the enc followed by the
// AEAD ciphertext.
func HPKESeal(to *ecdh.PublicKey, info string, aad, plaintext []byte) ([]byte, error) {
	pub, err := hpke.NewDHKEMPublicKey(to)
	if err != nil {
		return nil, err
	}
	enc, sender, err := hpke.NewSender(pub, hpke.HKDFSHA256(), hpke.AES128GCM(), []byte(info))
	if err != nil {
		return nil, err
	}
	sealed, err := sender.Seal(aad, plaintext)
	if err != nil {
		return nil, err
	}
	return append(enc, sealed...), nil
}

// HPKEOpen opens what HPKESeal sealed. Any failure is ErrOpen, except a key that is not a usable
// X25519 private key.
func HPKEOpen(key *ecdh.PrivateKey, info string, aad, ciphertext []byte) ([]byte, error) {
	if len(ciphertext) < EncSize {
		return nil, ErrOpen
	}
	priv, err := hpke.NewDHKEMPrivateKey(key)
	if err != nil {
		return nil, err
	}
	recipient, err := hpke.NewRecipient(ciphertext[:EncSize], priv, hpke.HKDFSHA256(), hpke.AES128GCM(), []byte(info))
	if err != nil {
		return nil, ErrOpen
	}
	out, err := recipient.Open(aad, ciphertext[EncSize:])
	if err != nil {
		return nil, ErrOpen
	}
	return out, nil
}
