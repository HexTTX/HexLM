package termkeys

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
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
// random when generated and are checked by opening them. Every associated data
// is stored next to the header fields and IDs it is built from, so an SDK checks
// its own builders against it rather than feeding the stored bytes back.
type cryptoVectors struct {
	Session struct {
		SessionKey  string       `json:"session_key"`
		KeyC2S      string       `json:"key_c2s"`
		KeyS2C      string       `json:"key_s2c"`
		IVC2S       string       `json:"iv_c2s"`
		IVS2C       string       `json:"iv_s2c"`
		RespMACKey  string       `json:"resp_mac_key"`
		Request     requestSeal  `json:"request"`
		Response    responseSeal `json:"response"`
		SignKey     string       `json:"sign_key"`
		MACInput    string       `json:"mac_input"`
		RequestMAC  string       `json:"request_mac"`
		ResponseMAC string       `json:"response_mac"`
	} `json:"session"`
	// Reissue holds one reissue exchange: the request header (Seq 0, Nonce is the inner
	// nonce it seals), the IDs its boot AAD carries, and the response header the envelope
	// is bound to (Seq 0, NonceEcho is Nonce).
	Reissue struct {
		ReissueKey    string `json:"reissue_key"`
		KeyReq        string `json:"key_req"`
		KeyResp       string `json:"key_resp"`
		Flag          uint8  `json:"flag"`
		Timestamp     uint64 `json:"timestamp"`
		Nonce         string `json:"nonce"`
		SoftwareID    string `json:"software_id"`
		VersionID     string `json:"version_id"`
		NonceAAD      string `json:"nonce_aad"`
		NonceCipher   string `json:"nonce_cipher"`
		Status        int32  `json:"status"`
		SrvTime       uint64 `json:"srv_time"`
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

// requestSeal is a daily request seal; its AAD is the signed header built from Flag,
// Timestamp, Nonce and Seq.
type requestSeal struct {
	Seq        uint64 `json:"seq"`
	Flag       uint8  `json:"flag"`
	Timestamp  uint64 `json:"timestamp"`
	Nonce      string `json:"nonce"`
	AAD        string `json:"aad"`
	Plaintext  string `json:"plaintext"`
	Ciphertext string `json:"ciphertext"`
}

// responseSeal is a daily response seal; its AAD is the signed header built from Status,
// NonceEcho, SrvTime and Seq.
type responseSeal struct {
	Seq        uint64 `json:"seq"`
	Status     int32  `json:"status"`
	NonceEcho  string `json:"nonce_echo"`
	SrvTime    uint64 `json:"srv_time"`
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
	raw, err := os.ReadFile(vectorsPath)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
	case !*update || !errors.Is(err, fs.ErrNotExist):
		t.Fatal(err)
	}
	got := buildDeterministic(t)

	// -update reseals the random HPKE entries only when the ones on file no longer open, so
	// regenerating the deterministic entries leaves them byte-identical.
	if *update {
		got.Identity, got.Envelope = want.Identity, want.Envelope
		if !opensHPKE(want.Identity, OpenIdentity) || !opensHPKE(want.Envelope, termcrypto.OpenEnvelope) {
			got.Identity, got.Envelope = sealHPKEVectors(t, got)
		}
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
	if !opensHPKE(want.Identity, OpenIdentity) {
		t.Fatalf("%s vector does not open", want.Identity.Info)
	}
	if !opensHPKE(want.Envelope, termcrypto.OpenEnvelope) {
		t.Fatalf("%s vector does not open", want.Envelope.Info)
	}
}

// The fixed request and response fields every header in the vectors uses.
const (
	vectorSoftwareID = "sw7Hx2kQm9RtLp4VzY"
	vectorVersionID  = "vr3Nd8FgTq1WbKs6Jc"
	vectorTimestamp  = 1759132800123
	vectorSrvTime    = 1759132800456
)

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
	// A daily request and its response are each sealed under the 38 signed bytes of their own header.
	dailyReq := termwire.RequestHeader{Timestamp: vectorTimestamp, Seq: 5}
	copy(dailyReq.Nonce[:], pattern(0xC0, termwire.NonceSize))
	reqPlain := []byte("request plaintext")
	reqCipher, err := s.SealRequest(dailyReq.Seq, dailyReq.SignedBytes(), reqPlain)
	if err != nil {
		t.Fatal(err)
	}
	v.Session.Request = requestSeal{Seq: dailyReq.Seq, Flag: uint8(dailyReq.Flag), Timestamp: dailyReq.Timestamp, Nonce: h(dailyReq.Nonce[:]),
		AAD: h(dailyReq.SignedBytes()), Plaintext: h(reqPlain), Ciphertext: h(reqCipher)}
	dailyResp := termwire.ResponseHeader{Status: termv1.Status_STATUS_SUCCESS, NonceEcho: dailyReq.Nonce, SrvTime: vectorSrvTime, Seq: 9}
	respPlain := []byte("response plaintext")
	respCipher, err := s.SealResponse(dailyResp.Seq, dailyResp.SignedBytes(), respPlain)
	if err != nil {
		t.Fatal(err)
	}
	v.Session.Response = responseSeal{Seq: dailyResp.Seq, Status: int32(dailyResp.Status), NonceEcho: h(dailyResp.NonceEcho[:]), SrvTime: dailyResp.SrvTime,
		AAD: h(dailyResp.SignedBytes()), Plaintext: h(respPlain), Ciphertext: h(respCipher)}
	signKey := pattern(0x20, termcrypto.SecretSize)
	macInput := []byte("header and payload")
	reqMAC, respMAC := termcrypto.RequestMAC(signKey, macInput), s.ResponseMAC(macInput)
	v.Session.SignKey, v.Session.MACInput = h(signKey), h(macInput)
	v.Session.RequestMAC, v.Session.ResponseMAC = h(reqMAC[:]), h(respMAC[:])

	// A reissue request seals its own header nonce under the boot AAD; the response envelope
	// is bound to the 38 signed bytes of the response header that echoes that nonce.
	reissueKey := pattern(0x40, termcrypto.SecretSize)
	reissueReq := termwire.RequestHeader{Flag: termwire.FlagBoot | termwire.FlagReis, Timestamp: vectorTimestamp}
	copy(reissueReq.Nonce[:], pattern(0xA0, termwire.NonceSize))
	nonceAAD, err := termwire.BootAAD(reissueReq.SignedBytes(), vectorSoftwareID, vectorVersionID)
	if err != nil {
		t.Fatal(err)
	}
	nonceCipher, err := termcrypto.SealReissueNonce(reissueKey, nonceAAD, reissueReq.Nonce[:])
	if err != nil {
		t.Fatal(err)
	}
	reissueResp := termwire.ResponseHeader{Status: termv1.Status_STATUS_SUCCESS, NonceEcho: reissueReq.Nonce, SrvTime: vectorSrvTime}
	envAAD, envPlain := reissueResp.SignedBytes(), []byte("key envelope plain")
	envelope, err := termcrypto.SealReissueEnvelope(reissueKey, envAAD, envPlain)
	if err != nil {
		t.Fatal(err)
	}
	v.Reissue.ReissueKey = h(reissueKey)
	v.Reissue.KeyReq = h(termcrypto.Derive(reissueKey, termcrypto.LabelReissueReq, termcrypto.AEADKeySize))
	v.Reissue.KeyResp = h(termcrypto.Derive(reissueKey, termcrypto.LabelReissueResp, termcrypto.AEADKeySize))
	v.Reissue.Flag, v.Reissue.Timestamp, v.Reissue.Nonce = uint8(reissueReq.Flag), reissueReq.Timestamp, h(reissueReq.Nonce[:])
	v.Reissue.SoftwareID, v.Reissue.VersionID = vectorSoftwareID, vectorVersionID
	v.Reissue.NonceAAD, v.Reissue.NonceCipher = h(nonceAAD), h(nonceCipher)
	v.Reissue.Status, v.Reissue.SrvTime = int32(reissueResp.Status), reissueResp.SrvTime
	v.Reissue.EnvelopeAAD, v.Reissue.EnvelopePlain, v.Reissue.Envelope = h(envAAD), h(envPlain), h(envelope)

	seed := pattern(0x60, termcrypto.SecretSize)
	keys, err := DeriveVersionKeys(seed)
	if err != nil {
		t.Fatal(err)
	}
	unsigned, err := proto.Marshal(&termv1.FirstAuthResp{KeyEnvelope: []byte("key envelope"), LatestVersionId: vectorVersionID})
	if err != nil {
		t.Fatal(err)
	}
	header := (&termwire.ResponseHeader{SrvTime: vectorSrvTime}).SignedBytes()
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
	req := termwire.RequestHeader{Flag: termwire.FlagBoot, Timestamp: vectorTimestamp}
	copy(req.Nonce[:], pattern(0xA0, termwire.NonceSize))
	bootAAD, err := termwire.BootAAD(req.SignedBytes(), vectorSoftwareID, vectorVersionID)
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
	respAAD := (&termwire.ResponseHeader{NonceEcho: req.Nonce, SrvTime: vectorSrvTime}).SignedBytes()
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

// opensHPKE reports whether an HPKE entry opens to its plaintext with its own private key.
func opensHPKE(e hpkeEntry, open func(*ecdh.PrivateKey, []byte, []byte) ([]byte, error)) bool {
	rawKey, keyErr := hex.DecodeString(e.PrivateKey)
	aad, aadErr := hex.DecodeString(e.AAD)
	cipher, cipherErr := hex.DecodeString(e.Ciphertext)
	plain, plainErr := hex.DecodeString(e.Plaintext)
	if keyErr != nil || aadErr != nil || cipherErr != nil || plainErr != nil {
		return false
	}
	key, err := ecdh.X25519().NewPrivateKey(rawKey)
	if err != nil {
		return false
	}
	pt, err := open(key, aad, cipher)
	return err == nil && bytes.Equal(pt, plain)
}
