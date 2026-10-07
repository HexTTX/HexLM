package termcrypto

import (
	"bytes"
	"crypto/ecdh"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The shared vectors are written by the server, which alone can derive a version's private keys;
// this test checks everything a client computes against them.
type vectors struct {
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

func loadVectors(t *testing.T) vectors {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "vectors", "crypto_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func equalHex(t *testing.T, name string, got []byte, want string) {
	t.Helper()
	if !bytes.Equal(got, unhex(t, want)) {
		t.Errorf("%s: got %x, want %s", name, got, want)
	}
}

func TestClientMatchesSharedVectors(t *testing.T) {
	v := loadVectors(t)

	sessionKey := unhex(t, v.Session.SessionKey)
	equalHex(t, "key_c2s", Derive(sessionKey, LabelKeyC2S, AEADKeySize), v.Session.KeyC2S)
	equalHex(t, "key_s2c", Derive(sessionKey, LabelKeyS2C, AEADKeySize), v.Session.KeyS2C)
	equalHex(t, "iv_c2s", Derive(sessionKey, LabelIVC2S, IVSize), v.Session.IVC2S)
	equalHex(t, "iv_s2c", Derive(sessionKey, LabelIVS2C, IVSize), v.Session.IVS2C)
	equalHex(t, "resp_mac_key", Derive(sessionKey, LabelRespMAC, MACSize), v.Session.RespMACKey)
	s, err := NewSession(sessionKey)
	if err != nil {
		t.Fatal(err)
	}
	req := v.Session.Request
	sealed, err := s.SealRequest(req.Seq, unhex(t, req.AAD), unhex(t, req.Plaintext))
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "request seal", sealed, req.Ciphertext)
	resp := v.Session.Response
	opened, err := s.OpenResponse(resp.Seq, unhex(t, resp.AAD), unhex(t, resp.Ciphertext))
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "response open", opened, resp.Plaintext)
	input := unhex(t, v.Session.MACInput)
	reqMAC, respMAC := RequestMAC(unhex(t, v.Session.SignKey), input), s.ResponseMAC(input)
	equalHex(t, "request mac", reqMAC[:], v.Session.RequestMAC)
	equalHex(t, "response mac", respMAC[:], v.Session.ResponseMAC)

	reissueKey := unhex(t, v.Reissue.ReissueKey)
	equalHex(t, "reissue key_req", Derive(reissueKey, LabelReissueReq, AEADKeySize), v.Reissue.KeyReq)
	equalHex(t, "reissue key_resp", Derive(reissueKey, LabelReissueResp, AEADKeySize), v.Reissue.KeyResp)
	nonceCipher, err := SealReissueNonce(reissueKey, unhex(t, v.Reissue.NonceAAD), unhex(t, v.Reissue.Nonce))
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "nonce cipher", nonceCipher, v.Reissue.NonceCipher)
	envelope, err := OpenReissueEnvelope(reissueKey, unhex(t, v.Reissue.EnvelopeAAD), unhex(t, v.Reissue.Envelope))
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "reissue envelope", envelope, v.Reissue.EnvelopePlain)

	signPub, exchangePub, err := ParsePublicKey(v.Version.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "ed25519 public", signPub, v.Version.Ed25519Public)
	equalHex(t, "x25519 public", exchangePub.Bytes(), v.Version.X25519Public)
	header, signed := unhex(t, v.Version.SignedHeader), unhex(t, v.Version.Signed)
	if err := VerifyBootResp(signPub, header, signed); err != nil {
		t.Fatalf("signed payload does not verify: %v", err)
	}
	rest, _, err := CutSig(signed)
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "payload without sig", rest, v.Version.Unsigned)

	// The identity vector is opened with the version's X25519 private key the vector carries, the
	// envelope with the one-time reply key.
	for _, e := range []hpkeEntry{v.Identity, v.Envelope} {
		key, err := ecdh.X25519().NewPrivateKey(unhex(t, e.PrivateKey))
		if err != nil {
			t.Fatal(err)
		}
		pt, err := HPKEOpen(key, e.Info, unhex(t, e.AAD), unhex(t, e.Ciphertext))
		if err != nil || !bytes.Equal(pt, unhex(t, e.Plaintext)) {
			t.Fatalf("%s vector does not open: %v", e.Info, err)
		}
	}
}
