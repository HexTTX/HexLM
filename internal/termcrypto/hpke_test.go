package termcrypto

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestRFC9180BaseVector opens the first encryption of RFC 9180 appendix A.1,
// which is exactly this suite in base mode.
func TestRFC9180BaseVector(t *testing.T) {
	key, err := ecdh.X25519().NewPrivateKey(unhex(t, "4612c550263fc8ad58375df3f557aac531d26850903e55a9f23f21d8534e8ac8"))
	if err != nil {
		t.Fatal(err)
	}
	enc := unhex(t, "37fda3567bdbd628e88668c3c8d7e97d1d1253b6d4ea6d44c150f741f1bf4431")
	ct := unhex(t, "f938558b5d72f1a23810b4be2ab4f84331acc02fc97babc53a52ae8218a355a96d8770ac83d07bea87e13c512a")
	info := string(unhex(t, "4f6465206f6e2061204772656369616e2055726e"))
	pt, err := hpkeOpen(key, info, []byte("Count-0"), append(enc, ct...))
	if err != nil || string(pt) != "Beauty is truth, truth beauty" {
		t.Fatalf("got %q, %v", pt, err)
	}
}

func TestIdentitySealOpen(t *testing.T) {
	keys, err := DeriveVersionKeys(pattern(0x60, SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	aad := []byte("boot aad")
	c, err := SealIdentity(keys.Exchange.PublicKey(), aad, []byte("identity"))
	if err != nil {
		t.Fatal(err)
	}
	if pt, err := OpenIdentity(keys.Exchange, aad, c); err != nil || string(pt) != "identity" {
		t.Fatalf("open: %q %v", pt, err)
	}
	if _, err := OpenIdentity(keys.Exchange, []byte("other aad"), c); !errors.Is(err, ErrOpen) {
		t.Errorf("other aad: %v", err)
	}
	if _, err := OpenEnvelope(keys.Exchange, aad, c); !errors.Is(err, ErrOpen) {
		t.Errorf("identity cipher opened with the envelope info: %v", err)
	}
	if _, err := OpenIdentity(keys.Exchange, aad, c[:EncSize-1]); !errors.Is(err, ErrOpen) {
		t.Errorf("short cipher: %v", err)
	}
}

func TestEnvelopeSealOpen(t *testing.T) {
	reply, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	aad := []byte("response header")
	env, err := SealEnvelope(reply.PublicKey().Bytes(), aad, []byte("session material"))
	if err != nil {
		t.Fatal(err)
	}
	if pt, err := OpenEnvelope(reply, aad, env); err != nil || string(pt) != "session material" {
		t.Fatalf("open: %q %v", pt, err)
	}
	other, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OpenEnvelope(other, aad, env); !errors.Is(err, ErrOpen) {
		t.Errorf("another reply key opened the envelope: %v", err)
	}
	if _, err := SealEnvelope(make([]byte, 32), aad, nil); err == nil {
		t.Error("sealed to the all-zero point")
	}
	if _, err := SealEnvelope(make([]byte, 31), aad, nil); err == nil {
		t.Error("sealed to a short reply key")
	}
}
