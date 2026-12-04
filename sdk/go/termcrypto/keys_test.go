package termcrypto

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"testing"
)

func pattern(start byte, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = start + byte(i)
	}
	return b
}

func TestSequenceIV(t *testing.T) {
	var writeIV [IVSize]byte
	copy(writeIV[:], bytes.Repeat([]byte{0xFF}, IVSize))
	iv := SequenceIV(writeIV, 0x0102030405060708)
	want := []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFE, 0xFD, 0xFC, 0xFB, 0xFA, 0xF9, 0xF8, 0xF7}
	if !bytes.Equal(iv[:], want) {
		t.Fatalf("got %x, want %x", iv, want)
	}
	if SequenceIV(writeIV, 0) != writeIV {
		t.Fatal("sequence 0 must leave the write IV unchanged")
	}
}

func TestSessionSealOpen(t *testing.T) {
	s, err := NewSession(pattern(0, SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	aad := []byte("header")
	ct, err := s.SealRequest(5, aad, []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if pt, err := s.OpenRequest(5, aad, ct); err != nil || string(pt) != "hello" {
		t.Fatalf("open request: %q %v", pt, err)
	}
	failures := map[string]func() ([]byte, error){
		"other direction": func() ([]byte, error) { return s.OpenResponse(5, aad, ct) },
		"other sequence":  func() ([]byte, error) { return s.OpenRequest(6, aad, ct) },
		"other aad":       func() ([]byte, error) { return s.OpenRequest(5, []byte("headers"), ct) },
		"flipped bit": func() ([]byte, error) {
			bad := bytes.Clone(ct)
			bad[0] ^= 1
			return s.OpenRequest(5, aad, bad)
		},
	}
	for name, try := range failures {
		if _, err := try(); !errors.Is(err, ErrOpen) {
			t.Errorf("%s: got %v, want ErrOpen", name, err)
		}
	}
	rt, err := s.SealResponse(5, aad, []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(rt, ct) {
		t.Fatal("both directions produced the same ciphertext")
	}
	if pt, err := s.OpenResponse(5, aad, rt); err != nil || string(pt) != "hello" {
		t.Fatalf("open response: %q %v", pt, err)
	}
}

func TestSessionSeqLimit(t *testing.T) {
	s, err := NewSession(pattern(0, SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SealRequest(SeqLimit-1, nil, nil); err != nil {
		t.Fatalf("last sequence: %v", err)
	}
	if _, err := s.SealRequest(SeqLimit, nil, nil); !errors.Is(err, ErrSeqExhausted) {
		t.Fatalf("seal past the limit: %v", err)
	}
	if _, err := s.OpenResponse(SeqLimit, nil, make([]byte, 16)); !errors.Is(err, ErrSeqExhausted) {
		t.Fatalf("open past the limit: %v", err)
	}
}

func TestSecretSizes(t *testing.T) {
	short := pattern(0, SecretSize-1)
	if _, err := NewSession(short); err == nil {
		t.Error("short session key accepted")
	}
	if _, err := SealReissueNonce(short, nil, nil); err == nil {
		t.Error("short reissue key accepted")
	}
	if _, err := OpenReissueEnvelope(short, nil, nil); err == nil {
		t.Error("short old reissue key accepted")
	}
}

func TestMACs(t *testing.T) {
	key := pattern(0x20, SecretSize)
	got := RequestMAC(key, []byte("head"), []byte("payload"))
	h := hmac.New(sha256.New, key)
	h.Write([]byte("headpayload"))
	var want [MACSize]byte
	copy(want[:], h.Sum(nil))
	if !EqualMAC(got, want) {
		t.Fatal("request MAC is not HMAC-SHA256 over the concatenated parts")
	}
	s, err := NewSession(pattern(0, SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	if EqualMAC(s.ResponseMAC([]byte("x")), RequestMAC(pattern(0, SecretSize), []byte("x"))) {
		t.Fatal("response MAC must use the derived key, not the session key itself")
	}
	direct, err := ResponseMACForKey(pattern(0, SecretSize), []byte("head"), []byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	if !EqualMAC(direct, s.ResponseMAC([]byte("head"), []byte("payload"))) {
		t.Fatal("ResponseMACForKey must match Session.ResponseMAC")
	}
	if _, err := ResponseMACForKey([]byte("short"), []byte("x")); err == nil {
		t.Fatal("ResponseMACForKey accepted a short key")
	}
}

func TestReissue(t *testing.T) {
	key := pattern(0x40, SecretSize)
	aad := []byte("boot aad")
	nonce := pattern(0xA0, 16)
	nc, err := SealReissueNonce(key, aad, nonce)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := OpenReissueNonce(key, aad, nc); err != nil || !bytes.Equal(got, nonce) {
		t.Fatalf("nonce round trip: %v", err)
	}
	if _, err := OpenReissueEnvelope(key, aad, nc); !errors.Is(err, ErrOpen) {
		t.Fatal("a request ciphertext opened under the response key")
	}
	if _, err := OpenReissueNonce(pattern(0x41, SecretSize), aad, nc); !errors.Is(err, ErrOpen) {
		t.Fatal("another reissue key opened the nonce")
	}
	env, err := SealReissueEnvelope(key, []byte("resp header"), []byte("material"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := OpenReissueEnvelope(key, []byte("resp header"), env); err != nil || string(got) != "material" {
		t.Fatalf("envelope round trip: %v", err)
	}
}
