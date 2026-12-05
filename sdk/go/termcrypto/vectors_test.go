package termcrypto

import (
	"bytes"
	"crypto/ecdh"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
)

// The shared vectors are written by the server, which alone can derive a version's private keys;
// this test checks everything a client computes against them. Every associated data is rebuilt
// with termwire from the header fields and IDs next to it, so a wrong layout fails here.
type vectors struct {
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

type requestSeal struct {
	Seq        uint64 `json:"seq"`
	Flag       uint8  `json:"flag"`
	Timestamp  uint64 `json:"timestamp"`
	Nonce      string `json:"nonce"`
	AAD        string `json:"aad"`
	Plaintext  string `json:"plaintext"`
	Ciphertext string `json:"ciphertext"`
}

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

// copyNonce fills a header nonce from hex, failing on any other length.
func copyNonce(t *testing.T, dst []byte, hexNonce string) {
	t.Helper()
	if n := copy(dst, unhex(t, hexNonce)); n != len(dst) || len(hexNonce) != 2*len(dst) {
		t.Fatalf("nonce %s is not %d bytes", hexNonce, len(dst))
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
	// Each daily seal's AAD is the 38 signed bytes of its own header.
	req := v.Session.Request
	reqHeader := termwire.RequestHeader{Flag: termwire.Flag(req.Flag), Timestamp: req.Timestamp, Seq: req.Seq}
	copyNonce(t, reqHeader.Nonce[:], req.Nonce)
	reqAAD := reqHeader.SignedBytes()
	equalHex(t, "request aad", reqAAD, req.AAD)
	sealed, err := s.SealRequest(req.Seq, reqAAD, unhex(t, req.Plaintext))
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "request seal", sealed, req.Ciphertext)
	resp := v.Session.Response
	respHeader := termwire.ResponseHeader{Status: termv1.Status(resp.Status), SrvTime: resp.SrvTime, Seq: resp.Seq}
	copyNonce(t, respHeader.NonceEcho[:], resp.NonceEcho)
	respAAD := respHeader.SignedBytes()
	equalHex(t, "response aad", respAAD, resp.AAD)
	opened, err := s.OpenResponse(resp.Seq, respAAD, unhex(t, resp.Ciphertext))
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "response open", opened, resp.Plaintext)
	input := unhex(t, v.Session.MACInput)
	reqMAC, respMAC := RequestMAC(unhex(t, v.Session.SignKey), input), s.ResponseMAC(input)
	equalHex(t, "request mac", reqMAC[:], v.Session.RequestMAC)
	equalHex(t, "response mac", respMAC[:], v.Session.ResponseMAC)

	// A reissue seals its request header nonce under the boot AAD of that header, and the
	// envelope is bound to the signed bytes of the response header echoing the nonce.
	ri := v.Reissue
	reissueKey := unhex(t, ri.ReissueKey)
	equalHex(t, "reissue key_req", Derive(reissueKey, LabelReissueReq, AEADKeySize), ri.KeyReq)
	equalHex(t, "reissue key_resp", Derive(reissueKey, LabelReissueResp, AEADKeySize), ri.KeyResp)
	reissueReq := termwire.RequestHeader{Flag: termwire.Flag(ri.Flag), Timestamp: ri.Timestamp}
	copyNonce(t, reissueReq.Nonce[:], ri.Nonce)
	nonceAAD, err := termwire.BootAAD(reissueReq.SignedBytes(), ri.SoftwareID, ri.VersionID)
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "reissue nonce aad", nonceAAD, ri.NonceAAD)
	nonceCipher, err := SealReissueNonce(reissueKey, nonceAAD, reissueReq.Nonce[:])
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "nonce cipher", nonceCipher, ri.NonceCipher)
	openedNonce, err := OpenReissueNonce(reissueKey, nonceAAD, nonceCipher)
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "opened reissue nonce", openedNonce, ri.Nonce)
	reissueResp := termwire.ResponseHeader{Status: termv1.Status(ri.Status), NonceEcho: reissueReq.Nonce, SrvTime: ri.SrvTime}
	envelopeAAD := reissueResp.SignedBytes()
	equalHex(t, "reissue envelope aad", envelopeAAD, ri.EnvelopeAAD)
	envelope, err := OpenReissueEnvelope(reissueKey, envelopeAAD, unhex(t, ri.Envelope))
	if err != nil {
		t.Fatal(err)
	}
	equalHex(t, "reissue envelope", envelope, ri.EnvelopePlain)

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
