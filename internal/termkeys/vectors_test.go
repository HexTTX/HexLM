package termkeys

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"

	"google.golang.org/protobuf/proto"
)

var update = flag.Bool("update", false, "rewrite the shared SDK vectors from the current code")

// vectorsPath is the crypto vector file every SDK checks itself against. The server writes it,
// since only the server can derive a version's private keys and sign with them.
var vectorsPath = filepath.Join("..", "..", "sdk", "vectors", "crypto_vectors.json")

// cryptoVectors pins every derivation and seal for the SDKs; byte strings are hex.
// Deterministic entries are recomputed and compared. The two HPKE entries are
// random when generated and are checked by opening them.
type cryptoVectors struct {
	Session struct {
		SessionKey  string    `json:"session_key"`
		KeyC2S      string    `json:"key_c2s"`
		KeyS2C      string    `json:"key_s2c"`
		IVC2S       string    `json:"iv_c2s"`
		IVS2C       string    `json:"iv_s2c"`
		RespMACKey  string    `json:"resp_mac_key"`
		Request     sealEntry `json:"request"`
		Response    sealEntry `json:"response"`
		SignKey     string    `json:"sign_key"`
		MACInput    string    `json:"mac_input"`
		RequestMAC  string    `json:"request_mac"`
		ResponseMAC string    `json:"response_mac"`
	} `json:"session"`
	Reissue struct {
		ReissueKey    string `json:"reissue_key"`
		KeyReq        string `json:"key_req"`
		KeyResp       string `json:"key_resp"`
		NonceAAD      string `json:"nonce_aad"`
		Nonce         string `json:"nonce"`
		NonceCipher   string `json:"nonce_cipher"`
		EnvelopeAAD   string `json:"envelope_aad"`
		EnvelopePlain string `json:"envelope_plain"`
		Envelope      string `json:"envelope"`
	} `json:"reissue"`
	Version struct {
		Seed          string `json:"seed"`
		Ed25519Seed   string `json:"ed25519_seed"`
		Ed25519Public string `json:"ed25519_public"`
		X25519Private string `json:"x25519_private"`
		X25519Public  string `json:"x25519_public"`
		PublicKey     string `json:"public_key"`
		SignedHeader  string `json:"signed_header"`
		Unsigned      string `json:"unsigned_payload"`
		Signed        string `json:"signed_payload"`
	} `json:"version"`
	Identity hpkeEntry `json:"identity"`
	Envelope hpkeEntry `json:"envelope"`
}

type sealEntry struct {
	Seq        uint64 `json:"seq"`
	AAD        string `json:"aad"`
	Plaintext  string `json:"plaintext"`
	Ciphertext string `json:"ciphertext"`
}

type hpkeEntry struct {
	Info       string `json:"info"`
	PrivateKey string `json:"private_key"`
	AAD        string `json:"aad"`
	Plaintext  string `json:"plaintext"`
	Ciphertext string `json:"ciphertext"`
}

func h(b []byte) string { return hex.EncodeToString(b) }

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCryptoVectors(t *testing.T) {
	var want cryptoVectors
	if !*update {
		raw, err := os.ReadFile(vectorsPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
	}
	got := buildDeterministic(t)

	// A regenerated file keeps the random HPKE entries only when -update runs.
	if *update {
		got.Identity, got.Envelope = sealHPKEVectors(t, got)
		out, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(vectorsPath, append(out, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	got.Identity, got.Envelope = want.Identity, want.Envelope
	if got != want {
		gotJSON, _ := json.MarshalIndent(got, "", "  ")
		t.Fatalf("deterministic vectors drifted; got\n%s", gotJSON)
	}
	checkHPKE(t, want.Identity, OpenIdentity)
	checkHPKE(t, want.Envelope, termcrypto.OpenEnvelope)
}

func buildDeterministic(t *testing.T) cryptoVectors {
	t.Helper()
	var v cryptoVectors

	sessionKey := pattern(0x00, termcrypto.SecretSize)
	s, err := termcrypto.NewSession(sessionKey)
	if err != nil {
		t.Fatal(err)
	}
	v.Session.SessionKey = h(sessionKey)
	v.Session.KeyC2S = h(termcrypto.Derive(sessionKey, termcrypto.LabelKeyC2S, termcrypto.AEADKeySize))
	v.Session.KeyS2C = h(termcrypto.Derive(sessionKey, termcrypto.LabelKeyS2C, termcrypto.AEADKeySize))
	v.Session.IVC2S = h(termcrypto.Derive(sessionKey, termcrypto.LabelIVC2S, termcrypto.IVSize))
	v.Session.IVS2C = h(termcrypto.Derive(sessionKey, termcrypto.LabelIVS2C, termcrypto.IVSize))
	v.Session.RespMACKey = h(termcrypto.Derive(sessionKey, termcrypto.LabelRespMAC, termcrypto.MACSize))
	v.Session.Request = sealVector(t, s.SealRequest, 5, []byte("request aad"), []byte("request plaintext"))
	v.Session.Response = sealVector(t, s.SealResponse, 9, []byte("response aad"), []byte("response plaintext"))
	signKey := pattern(0x20, termcrypto.SecretSize)
	macInput := []byte("header and payload")
	reqMAC, respMAC := termcrypto.RequestMAC(signKey, macInput), s.ResponseMAC(macInput)
	v.Session.SignKey, v.Session.MACInput = h(signKey), h(macInput)
	v.Session.RequestMAC, v.Session.ResponseMAC = h(reqMAC[:]), h(respMAC[:])

	reissueKey := pattern(0x40, termcrypto.SecretSize)
	nonce := pattern(0xA0, termwire.NonceSize)
	nonceAAD, envAAD, envPlain := []byte("boot aad"), pattern(0x10, termwire.SignedHeaderSize), []byte("key envelope plain")
	nonceCipher, err := termcrypto.SealReissueNonce(reissueKey, nonceAAD, nonce)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := termcrypto.SealReissueEnvelope(reissueKey, envAAD, envPlain)
	if err != nil {
		t.Fatal(err)
	}
	v.Reissue.ReissueKey = h(reissueKey)
	v.Reissue.KeyReq = h(termcrypto.Derive(reissueKey, termcrypto.LabelReissueReq, termcrypto.AEADKeySize))
	v.Reissue.KeyResp = h(termcrypto.Derive(reissueKey, termcrypto.LabelReissueResp, termcrypto.AEADKeySize))
	v.Reissue.NonceAAD, v.Reissue.Nonce, v.Reissue.NonceCipher = h(nonceAAD), h(nonce), h(nonceCipher)
	v.Reissue.EnvelopeAAD, v.Reissue.EnvelopePlain, v.Reissue.Envelope = h(envAAD), h(envPlain), h(envelope)

	seed := pattern(0x60, termcrypto.SecretSize)
	keys, err := DeriveVersionKeys(seed)
	if err != nil {
		t.Fatal(err)
	}
	unsigned, err := proto.Marshal(&termv1.FirstAuthResp{KeyEnvelope: []byte("key envelope"), LatestVersionId: "vr3Nd8FgTq1WbKs6Jc"})
	if err != nil {
		t.Fatal(err)
	}
	header := (&termwire.ResponseHeader{SrvTime: 1759132800456}).SignedBytes()
	signed, err := SignBootResp(keys.Sign, header, unsigned)
	if err != nil {
		t.Fatal(err)
	}
	v.Version.Seed = h(seed)
	v.Version.Ed25519Seed = h(keys.Sign.Seed())
	v.Version.Ed25519Public = h(keys.Sign.Public().(ed25519.PublicKey))
	v.Version.X25519Private = h(keys.Exchange.Bytes())
	v.Version.X25519Public = h(keys.Exchange.PublicKey().Bytes())
	v.Version.PublicKey = keys.PublicKey()
	v.Version.SignedHeader, v.Version.Unsigned, v.Version.Signed = h(header), h(unsigned), h(signed)
	return v
}

func sealVector(t *testing.T, seal func(uint64, []byte, []byte) ([]byte, error), seq uint64, aad, pt []byte) sealEntry {
	t.Helper()
	ct, err := seal(seq, aad, pt)
	if err != nil {
		t.Fatal(err)
	}
	return sealEntry{Seq: seq, AAD: h(aad), Plaintext: h(pt), Ciphertext: h(ct)}
}

// sealHPKEVectors seals a realistic identity to the version key and an
// envelope to the reply key inside that identity.
func sealHPKEVectors(t *testing.T, v cryptoVectors) (hpkeEntry, hpkeEntry) {
	t.Helper()
	keys, err := DeriveVersionKeys(pattern(0x60, termcrypto.SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	reply, err := ecdh.X25519().NewPrivateKey(pattern(0x80, termcrypto.SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	req := termwire.RequestHeader{Flag: termwire.FlagBoot, Timestamp: 1759132800123}
	copy(req.Nonce[:], pattern(0xA0, termwire.NonceSize))
	bootAAD, err := termwire.BootAAD(req.SignedBytes(), "sw7Hx2kQm9RtLp4VzY", "vr3Nd8FgTq1WbKs6Jc")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := proto.Marshal(&termv1.IdentityPlain{
		Mode: &termv1.IdentityPlain_Account{Account: &termv1.AccountIdentity{
			UserName: "user@example.com", UserPass: "correct horse", DeviceId: "device-1"}},
		InnerNonce: req.Nonce[:],
		ReplyPub:   reply.PublicKey().Bytes(),
	})
	if err != nil {
		t.Fatal(err)
	}
	identityCipher, err := termcrypto.SealIdentity(keys.Exchange.PublicKey(), bootAAD, identity)
	if err != nil {
		t.Fatal(err)
	}
	respAAD := (&termwire.ResponseHeader{NonceEcho: req.Nonce, SrvTime: 1759132800456}).SignedBytes()
	envPlain, err := proto.Marshal(&termv1.KeyEnvelopePlain{
		SignKey: pattern(0x20, termcrypto.SecretSize), SessionKey: pattern(0x00, termcrypto.SecretSize), SessionId: "session-1",
		NewReissueKeyId: "reissue-1", NewReissueKey: pattern(0x40, termcrypto.SecretSize)})
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := SealEnvelope(reply.PublicKey().Bytes(), respAAD, envPlain)
	if err != nil {
		t.Fatal(err)
	}
	return hpkeEntry{Info: termcrypto.InfoBoot, PrivateKey: v.Version.X25519Private, AAD: h(bootAAD), Plaintext: h(identity), Ciphertext: h(identityCipher)},
		hpkeEntry{Info: termcrypto.InfoEnvelope, PrivateKey: h(reply.Bytes()), AAD: h(respAAD), Plaintext: h(envPlain), Ciphertext: h(envelope)}
}

func checkHPKE(t *testing.T, e hpkeEntry, open func(*ecdh.PrivateKey, []byte, []byte) ([]byte, error)) {
	t.Helper()
	key, err := ecdh.X25519().NewPrivateKey(unhex(t, e.PrivateKey))
	if err != nil {
		t.Fatal(err)
	}
	pt, err := open(key, unhex(t, e.AAD), unhex(t, e.Ciphertext))
	if err != nil || !bytes.Equal(pt, unhex(t, e.Plaintext)) {
		t.Fatalf("%s vector does not open: %v", e.Info, err)
	}
}
