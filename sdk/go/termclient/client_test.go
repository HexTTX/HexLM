package termclient

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func testVersionKeys(t *testing.T) (Version, ed25519.PrivateKey, *ecdh.PrivateKey) {
	t.Helper()
	seed := bytes.Repeat([]byte{0x42}, termcrypto.SecretSize)
	signPriv := ed25519.NewKeyFromSeed(termcrypto.Derive(seed, termcrypto.LabelEd25519Seed, ed25519.SeedSize))
	exchPriv, err := ecdh.X25519().NewPrivateKey(termcrypto.Derive(seed, termcrypto.LabelX25519Seed, termcrypto.SecretSize))
	if err != nil {
		t.Fatal(err)
	}
	rawPub := append(append([]byte(nil), signPriv.Public().(ed25519.PublicKey)...), exchPriv.PublicKey().Bytes()...)
	ver := Version{
		SoftwareID: "Hex1a2b3c4d",
		VersionID:  "vr11223344",
		PublicKey:  termcrypto.PublicKeyPrefix + base64.StdEncoding.EncodeToString(rawPub),
	}
	return ver, signPriv, exchPriv
}

func TestHardKeyAuthSignsV2ByDefaultAndSupportsV1(t *testing.T) {
	ver, _, exchPriv := testVersionKeys(t)
	dog, err := NewSoftDog(termcrypto.DogKeyEd25519)
	if err != nil {
		t.Fatal(err)
	}
	now := time.UnixMilli(1_790_000_000_000)

	var signedV2 []byte
	reqV2, err := NewHardKeyAuth(ver, dog.Identity(), now, func(msg []byte) ([]byte, error) {
		signedV2 = bytes.Clone(msg)
		return dog.Sign(msg)
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := termwire.ParseRequest(reqV2.Frame)
	if err != nil {
		t.Fatal(err)
	}
	var body termv1.FirstAuthReq
	if err := proto.Unmarshal(parsed.Payload, &body); err != nil {
		t.Fatal(err)
	}
	aad, err := termwire.BootAAD(parsed.Header.SignedBytes(), ver.SoftwareID, ver.VersionID)
	if err != nil {
		t.Fatal(err)
	}
	plainRaw, err := termcrypto.HPKEOpen(exchPriv, termcrypto.InfoBoot, aad, body.GetIdentityCipher())
	if err != nil {
		t.Fatal(err)
	}
	var plain termv1.IdentityPlain
	if err := proto.Unmarshal(plainRaw, &plain); err != nil {
		t.Fatal(err)
	}
	if plain.GetHardKey().GetSigVersion() != 2 {
		t.Fatalf("default SigVersion = %d, want 2", plain.GetHardKey().GetSigVersion())
	}
	wantV2 := termcrypto.DogSignedMessageV2(ver.SoftwareID, ver.VersionID, plain.GetInnerNonce(), plain.GetReplyPub(), parsed.Header.Timestamp)
	if !bytes.Equal(signedV2, wantV2) {
		t.Fatal("NewHardKeyAuth did not sign DogSignedMessageV2")
	}

	// Explicit SigVersion=1 uses the legacy transcript.
	legacyID := dog.Identity()
	legacyID.GetHardKey().SigVersion = 1
	var signedV1 []byte
	reqV1, err := NewHardKeyAuth(ver, legacyID, now, func(msg []byte) ([]byte, error) {
		signedV1 = bytes.Clone(msg)
		return dog.Sign(msg)
	})
	if err != nil {
		t.Fatal(err)
	}
	parsedV1, err := termwire.ParseRequest(reqV1.Frame)
	if err != nil {
		t.Fatal(err)
	}
	var bodyV1 termv1.FirstAuthReq
	if err := proto.Unmarshal(parsedV1.Payload, &bodyV1); err != nil {
		t.Fatal(err)
	}
	aadV1, err := termwire.BootAAD(parsedV1.Header.SignedBytes(), ver.SoftwareID, ver.VersionID)
	if err != nil {
		t.Fatal(err)
	}
	plainRawV1, err := termcrypto.HPKEOpen(exchPriv, termcrypto.InfoBoot, aadV1, bodyV1.GetIdentityCipher())
	if err != nil {
		t.Fatal(err)
	}
	var plainV1 termv1.IdentityPlain
	if err := proto.Unmarshal(plainRawV1, &plainV1); err != nil {
		t.Fatal(err)
	}
	if plainV1.GetHardKey().GetSigVersion() != 1 {
		t.Fatalf("legacy SigVersion = %d, want 1", plainV1.GetHardKey().GetSigVersion())
	}
	wantV1 := termcrypto.DogSignedMessage(plainV1.GetInnerNonce(), plainV1.GetReplyPub(), parsedV1.Header.Timestamp)
	if !bytes.Equal(signedV1, wantV1) {
		t.Fatal("legacy NewHardKeyAuth did not sign DogSignedMessage")
	}
}

func TestNewReissueWithDeviceAndNonce(t *testing.T) {
	ver, _, _ := testVersionKeys(t)
	reissueKey := bytes.Repeat([]byte{0x11}, termcrypto.SecretSize)
	now := time.UnixMilli(1_790_000_000_000)
	var chosen [termwire.NonceSize]byte
	copy(chosen[:], bytes.Repeat([]byte{0xAB}, termwire.NonceSize))

	req, err := NewReissueWithDeviceAndNonce(ver, "rk-1", "machine-42", reissueKey, now, chosen)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := termwire.ParseRequest(req.Frame)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Header.Nonce != chosen {
		t.Fatalf("header nonce mismatch: got %x, want %x", parsed.Header.Nonce, chosen)
	}
	var body termv1.ReissueReq
	if err := proto.Unmarshal(parsed.Payload, &body); err != nil {
		t.Fatal(err)
	}
	if body.GetDeviceId() != "machine-42" || body.GetReissueKeyId() != "rk-1" {
		t.Fatalf("unexpected ReissueReq: %+v", &body)
	}
}

func TestAuthenticatedRejectAndHeartbeatGraceVerification(t *testing.T) {
	ver, signPriv, _ := testVersionKeys(t)
	signPub := signPriv.Public().(ed25519.PublicKey)
	now := time.UnixMilli(1_790_000_000_000)

	// Bootstrap rejection verification: unsigned, signed, and tampered.
	authReq, err := NewFirstAuth(ver, &termv1.IdentityPlain{
		Mode: &termv1.IdentityPlain_Account{Account: &termv1.AccountIdentity{UserName: "alice", UserPass: "pw", DeviceId: "pc-1"}},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	bodyNoSig, _ := proto.Marshal(&termv1.RejectPayload{RetryAfter: 1_790_000_030_000})
	hdr := termwire.ResponseHeader{Status: termv1.Status_STATUS_AUTH_THROTTLED, NonceEcho: authReq.Header.Nonce, SrvTime: uint64(now.UnixMilli())}

	unsignedFrame := termwire.EncodeResponse(&hdr, bodyNoSig)
	res, _, err := authReq.Read(unsignedFrame)
	if err != nil || res.Authenticated || res.Status != termv1.Status_STATUS_AUTH_THROTTLED {
		t.Fatalf("unsigned boot reject: res=%+v err=%v", res, err)
	}

	sig := termcrypto.SignReject(signPriv, hdr.SignedBytes(), bodyNoSig)
	signedBody := protowire.AppendBytes(protowire.AppendTag(bytes.Clone(bodyNoSig), termcrypto.RejectSigField, protowire.BytesType), sig)
	signedFrame := termwire.EncodeResponse(&hdr, signedBody)
	res, _, err = authReq.Read(signedFrame)
	if err != nil || !res.Authenticated || res.Reject.GetRetryAfter() != 1_790_000_030_000 {
		t.Fatalf("signed boot reject: res=%+v err=%v", res, err)
	}

	tamperedBoot := bytes.Clone(signedFrame)
	tamperedBoot[len(tamperedBoot)-1] ^= 1
	if _, _, err := authReq.Read(tamperedBoot); !errors.Is(err, ErrVerify) {
		t.Fatalf("tampered boot reject: got %v, want ErrVerify", err)
	}

	// Session rejection verification: MAC'd in-session rejection and Ed25519-signed ended rejection.
	sessKey := bytes.Repeat([]byte{0x22}, termcrypto.SecretSize)
	signKey := bytes.Repeat([]byte{0x33}, termcrypto.SecretSize)
	session, err := NewSession("sess-1", sessKey, signKey)
	if err != nil {
		t.Fatal(err)
	}
	session.SetVersionSignPub(signPub)
	cryptoSess, err := termcrypto.NewSession(sessKey)
	if err != nil {
		t.Fatal(err)
	}

	dailyReq, err := session.Daily(now, []byte("hello"), false)
	if err != nil {
		t.Fatal(err)
	}
	macHdr := termwire.ResponseHeader{Status: termv1.Status_STATUS_COIN_NOT_ENOUGH, NonceEcho: dailyReq.Header.Nonce, SrvTime: uint64(now.UnixMilli())}
	macHdr.Signature = cryptoSess.ResponseMAC(macHdr.SignedBytes(), nil)
	macFrame := termwire.EncodeResponse(&macHdr, nil)
	res, err = session.ReadDaily(dailyReq, macFrame)
	if err != nil || !res.Authenticated || res.Status != termv1.Status_STATUS_COIN_NOT_ENOUGH {
		t.Fatalf("MAC reject: res=%+v err=%v", res, err)
	}
	badMACFrame := bytes.Clone(macFrame)
	badMACFrame[termwire.SignedHeaderSize] ^= 1
	if _, err := session.ReadDaily(dailyReq, badMACFrame); !errors.Is(err, ErrResponseMAC) {
		t.Fatalf("tampered MAC reject: got %v, want ErrResponseMAC", err)
	}

	hbReq, err := session.Heartbeat(now)
	if err != nil {
		t.Fatal(err)
	}
	endedHdr := termwire.ResponseHeader{Status: termv1.Status_STATUS_SESSION_KICKED, NonceEcho: hbReq.Header.Nonce, SrvTime: uint64(now.UnixMilli())}
	endedSig := termcrypto.SignReject(signPriv, endedHdr.SignedBytes(), nil)
	endedBody := protowire.AppendBytes(protowire.AppendTag(nil, termcrypto.RejectSigField, protowire.BytesType), endedSig)
	endedFrame := termwire.EncodeResponse(&endedHdr, endedBody)
	res, err = session.ReadHeartbeat(hbReq, endedFrame)
	if err != nil || !res.Authenticated || res.Status != termv1.Status_STATUS_SESSION_KICKED {
		t.Fatalf("ended reject: res=%+v err=%v", res, err)
	}
	tamperedEnded := bytes.Clone(endedFrame)
	tamperedEnded[len(tamperedEnded)-2] ^= 1
	if _, err := session.ReadHeartbeat(hbReq, tamperedEnded); !errors.Is(err, ErrVerify) {
		t.Fatalf("tampered ended reject: got %v, want ErrVerify", err)
	}

	// Heartbeat success carries GraceGrant and GraceGrantSig.
	hbRespBody, _ := proto.Marshal(&termv1.HeartbeatResp{
		HintFlag:      1,
		GraceGrant:    []byte("grant-bytes"),
		GraceGrantSig: bytes.Repeat([]byte{0x55}, 64),
	})
	hbOkHdr := termwire.ResponseHeader{Status: termv1.Status_STATUS_SUCCESS, NonceEcho: hbReq.Header.Nonce, SrvTime: uint64(now.UnixMilli())}
	hbOkHdr.Signature = cryptoSess.ResponseMAC(hbOkHdr.SignedBytes(), hbRespBody)
	res, err = session.ReadHeartbeat(hbReq, termwire.EncodeResponse(&hbOkHdr, hbRespBody))
	if err != nil || !res.Authenticated || res.HintFlag != 1 || string(res.GraceGrant) != "grant-bytes" || len(res.GraceGrantSig) != 64 {
		t.Fatalf("heartbeat grace grant: res=%+v err=%v", res, err)
	}
}
