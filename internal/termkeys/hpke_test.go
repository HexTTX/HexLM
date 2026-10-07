package termkeys

import (
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
)

// pattern returns n bytes counting up from start, the filler the shared vectors use.
func pattern(start byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = start + byte(i)
	}
	return out
}

func TestIdentitySealOpen(t *testing.T) {
	keys, err := DeriveVersionKeys(pattern(0x60, termcrypto.SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	aad := []byte("boot aad")
	c, err := termcrypto.SealIdentity(keys.Exchange.PublicKey(), aad, []byte("identity"))
	if err != nil {
		t.Fatal(err)
	}
	if pt, err := OpenIdentity(keys.Exchange, aad, c); err != nil || string(pt) != "identity" {
		t.Fatalf("open: %q %v", pt, err)
	}
	if _, err := OpenIdentity(keys.Exchange, []byte("other aad"), c); !errors.Is(err, termcrypto.ErrOpen) {
		t.Errorf("other aad: %v", err)
	}
	if _, err := termcrypto.OpenEnvelope(keys.Exchange, aad, c); !errors.Is(err, termcrypto.ErrOpen) {
		t.Errorf("identity cipher opened with the envelope info: %v", err)
	}
	if _, err := OpenIdentity(keys.Exchange, aad, c[:termcrypto.EncSize-1]); !errors.Is(err, termcrypto.ErrOpen) {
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
	if pt, err := termcrypto.OpenEnvelope(reply, aad, env); err != nil || string(pt) != "session material" {
		t.Fatalf("open: %q %v", pt, err)
	}
	other, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := termcrypto.OpenEnvelope(other, aad, env); !errors.Is(err, termcrypto.ErrOpen) {
		t.Errorf("another reply key opened the envelope: %v", err)
	}
	if _, err := SealEnvelope(make([]byte, 32), aad, nil); err == nil {
		t.Error("sealed to the all-zero point")
	}
	if _, err := SealEnvelope(make([]byte, 31), aad, nil); err == nil {
		t.Error("sealed to a short reply key")
	}
}
