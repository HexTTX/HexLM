package termkeys

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func TestDeriveVersionKeysSeparatesDomains(t *testing.T) {
	seed := pattern(0x60, termcrypto.SecretSize)
	keys, err := DeriveVersionKeys(seed)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(keys.Sign.Seed(), keys.Exchange.Bytes()) {
		t.Fatal("signing and exchange keys share a seed")
	}
	if bytes.Equal(keys.Sign.Seed(), seed) || bytes.Equal(keys.Exchange.Bytes(), seed) {
		t.Fatal("a key uses the version seed directly")
	}
	again, err := DeriveVersionKeys(seed)
	if err != nil || !keys.Sign.Equal(again.Sign) || !keys.Exchange.Equal(again.Exchange) {
		t.Fatal("derivation is not deterministic")
	}
}

// signedBootResp returns the version's public signing key, a response header
// without its Signature, the unsigned payload and the signed payload.
func signedBootResp(t *testing.T) (ed25519.PublicKey, []byte, []byte, []byte) {
	t.Helper()
	keys, err := DeriveVersionKeys(pattern(0x60, termcrypto.SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	unsigned, err := proto.Marshal(&termv1.FirstAuthResp{KeyEnvelope: []byte("envelope"), LatestVersionId: "vr1"})
	if err != nil {
		t.Fatal(err)
	}
	header := pattern(0x10, 38)
	payload, err := SignBootResp(keys.Sign, header, unsigned)
	if err != nil {
		t.Fatal(err)
	}
	return keys.Sign.Public().(ed25519.PublicKey), header, unsigned, payload
}

func TestBootRespSignature(t *testing.T) {
	pub, header, unsigned, payload := signedBootResp(t)
	var resp termv1.FirstAuthResp
	if err := proto.Unmarshal(payload, &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Sig) != ed25519.SignatureSize || string(resp.KeyEnvelope) != "envelope" || resp.LatestVersionId != "vr1" {
		t.Fatalf("decoded %v", &resp)
	}
	if err := termcrypto.VerifyBootResp(pub, header, payload); err != nil {
		t.Fatalf("verify: %v", err)
	}
	// The sig field may sit anywhere; verification cuts it out of the received bytes.
	moved := append(bytes.Clone(unsigned), payload[:len(payload)-len(unsigned)]...)
	if err := termcrypto.VerifyBootResp(pub, header, moved); err != nil {
		t.Fatalf("sig at the end: %v", err)
	}
}

func TestBootRespRejects(t *testing.T) {
	pub, header, unsigned, payload := signedBootResp(t)
	sigField := payload[:len(payload)-len(unsigned)]
	otherHeader := bytes.Clone(header)
	otherHeader[5] ^= 1
	extra := protowire.AppendBytes(protowire.AppendTag(bytes.Clone(payload), 9, protowire.BytesType), []byte("x"))
	varintSig := protowire.AppendVarint(protowire.AppendTag(bytes.Clone(unsigned), termcrypto.SigField, protowire.VarintType), 1)
	cases := map[string]struct {
		header, payload []byte
	}{
		"changed header":  {otherHeader, payload},
		"appended field":  {header, extra},
		"no sig":          {header, unsigned},
		"two sigs":        {header, append(bytes.Clone(payload), sigField...)},
		"varint sig":      {header, varintSig},
		"truncated field": {header, payload[:len(payload)-1]},
	}
	for name, tc := range cases {
		if err := termcrypto.VerifyBootResp(pub, tc.header, tc.payload); !errors.Is(err, termcrypto.ErrBadSignature) {
			t.Errorf("%s: got %v, want termcrypto.ErrBadSignature", name, err)
		}
	}
	keys, err := DeriveVersionKeys(pattern(0x60, termcrypto.SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SignBootResp(keys.Sign, header, payload); err == nil {
		t.Error("signed a payload that already has a sig field")
	}
}

func TestVersionPublicKeyRoundTrip(t *testing.T) {
	keys, err := DeriveVersionKeys(pattern(0x60, termcrypto.SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	s := keys.PublicKey()
	if !strings.HasPrefix(s, termcrypto.PublicKeyPrefix) || len(s) != len(termcrypto.PublicKeyPrefix)+88 {
		t.Fatalf("public key string %q", s)
	}
	sign, exchange, err := termcrypto.ParsePublicKey(s)
	if err != nil {
		t.Fatal(err)
	}
	if !sign.Equal(keys.Sign.Public()) || !exchange.Equal(keys.Exchange.PublicKey()) {
		t.Fatal("parsed keys differ from the derived ones")
	}
	for name, bad := range map[string]string{
		"no prefix":   strings.TrimPrefix(s, termcrypto.PublicKeyPrefix),
		"other tag":   "hlmv2:" + strings.TrimPrefix(s, termcrypto.PublicKeyPrefix),
		"short":       s[:len(s)-4],
		"not base64":  s[:len(s)-2] + "!!",
		"url base64":  termcrypto.PublicKeyPrefix + strings.NewReplacer("+", "-", "/", "_").Replace(strings.TrimPrefix(s, termcrypto.PublicKeyPrefix)) + "x",
		"empty":       "",
		"only prefix": termcrypto.PublicKeyPrefix,
	} {
		if _, _, err := termcrypto.ParsePublicKey(bad); !errors.Is(err, termcrypto.ErrBadPublicKey) {
			t.Errorf("%s: got %v, want termcrypto.ErrBadPublicKey", name, err)
		}
	}
}
