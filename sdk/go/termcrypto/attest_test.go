package termcrypto

import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func testEd25519Key(seedByte byte) (ed25519.PublicKey, ed25519.PrivateKey) {
	priv := ed25519.NewKeyFromSeed(pattern(seedByte, ed25519.SeedSize))
	return priv.Public().(ed25519.PublicKey), priv
}

func appendBytesField(dst []byte, num protowire.Number, val []byte) []byte {
	dst = protowire.AppendTag(dst, num, protowire.BytesType)
	return protowire.AppendBytes(dst, val)
}

func TestCutField(t *testing.T) {
	f1 := protowire.AppendVarint(protowire.AppendTag(nil, 1, protowire.VarintType), 1790000000000)
	f2 := appendBytesField(nil, 2, []byte("vr12345678"))
	f17 := appendBytesField(nil, RejectSigField, pattern(0x10, 64))

	// Absent field returns original bytes unchanged and nil value without error.
	without := append(append([]byte(nil), f1...), f2...)
	rest, val, err := CutField(without, RejectSigField)
	if err != nil || val != nil || !bytes.Equal(rest, without) {
		t.Fatalf("absent field: rest=%x val=%x err=%v", rest, val, err)
	}

	// Empty payload succeeds with nil value.
	rest, val, err = CutField(nil, RejectSigField)
	if err != nil || val != nil || len(rest) != 0 {
		t.Fatalf("empty payload: rest=%x val=%x err=%v", rest, val, err)
	}

	// CutField finds field 17 at start, middle, and end while preserving all other wire bytes.
	cases := map[string][]byte{
		"start":  bytes.Join([][]byte{f17, f1, f2}, nil),
		"middle": bytes.Join([][]byte{f1, f17, f2}, nil),
		"end":    bytes.Join([][]byte{f1, f2, f17}, nil),
	}
	for name, raw := range cases {
		rest, val, err := CutField(raw, RejectSigField)
		if err != nil {
			t.Fatalf("%s: unexpected err %v", name, err)
		}
		if !bytes.Equal(rest, without) {
			t.Fatalf("%s: rest mismatch: got %x want %x", name, rest, without)
		}
		if !bytes.Equal(val, pattern(0x10, 64)) {
			t.Fatalf("%s: val mismatch", name)
		}
	}

	// Explicit zero-length field 17 returns non-nil empty slice (distinct from absent nil).
	emptyField := appendBytesField(bytes.Clone(f1), RejectSigField, []byte{})
	rest, val, err = CutField(emptyField, RejectSigField)
	if err != nil || val == nil || len(val) != 0 || !bytes.Equal(rest, f1) {
		t.Fatalf("zero-length field: rest=%x val=%#v err=%v", rest, val, err)
	}

	// Duplicate field 17 fails with ErrBadSignature.
	dup := bytes.Join([][]byte{f1, f17, f17}, nil)
	if _, _, err := CutField(dup, RejectSigField); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("duplicate field: got %v, want ErrBadSignature", err)
	}

	// Wrong wire type for field 17 fails with ErrBadSignature.
	wrongType := protowire.AppendVarint(protowire.AppendTag(nil, RejectSigField, protowire.VarintType), 42)
	if _, _, err := CutField(wrongType, RejectSigField); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("wrong type: got %v, want ErrBadSignature", err)
	}

	// Truncated wire bytes fail with parse error.
	if _, _, err := CutField(f17[:len(f17)-3], RejectSigField); err == nil {
		t.Fatal("truncated payload accepted")
	}

	// CutSig still returns ErrNoSig when field 1 is absent.
	if _, _, err := CutSig(f2); !errors.Is(err, ErrNoSig) {
		t.Fatalf("CutSig absent: got %v, want ErrNoSig", err)
	}
}

func TestSignedTokensAndDomainSeparation(t *testing.T) {
	pub, priv := testEd25519Key(0x21)
	otherPub, _ := testEd25519Key(0x99)
	payload := []byte("canonical-token-payload")

	leaseSig := SignLease(priv, payload)
	graceSig := SignGraceGrant(priv, payload)
	funcSig := SignFuncCallerToken(priv, payload)

	// Verify exact byte-for-byte domain transcripts expected by cross-language SDKs.
	if !ed25519.Verify(pub, append([]byte("hexlm/lease/v1\x00"), payload...), leaseSig) {
		t.Fatal("SignLease does not match canonical DomainLease transcript")
	}
	if !ed25519.Verify(pub, append([]byte("hexlm/grace/v1\x00"), payload...), graceSig) {
		t.Fatal("SignGraceGrant does not match canonical DomainGrace transcript")
	}
	if !ed25519.Verify(pub, append([]byte("hexlm/func-caller/v1\x00"), payload...), funcSig) {
		t.Fatal("SignFuncCallerToken does not match canonical DomainFuncCaller transcript")
	}

	if !VerifyLease(pub, payload, leaseSig) {
		t.Fatal("VerifyLease failed valid signature")
	}
	if !VerifyGraceGrant(pub, payload, graceSig) {
		t.Fatal("VerifyGraceGrant failed valid signature")
	}
	if !VerifyFuncCallerToken(pub, payload, funcSig) {
		t.Fatal("VerifyFuncCallerToken failed valid signature")
	}

	// Cross-domain reuse must always fail.
	if VerifyLease(pub, payload, graceSig) || VerifyLease(pub, payload, funcSig) {
		t.Fatal("VerifyLease accepted cross-domain signature")
	}
	if VerifyGraceGrant(pub, payload, leaseSig) || VerifyGraceGrant(pub, payload, funcSig) {
		t.Fatal("VerifyGraceGrant accepted cross-domain signature")
	}
	if VerifyFuncCallerToken(pub, payload, leaseSig) || VerifyFuncCallerToken(pub, payload, graceSig) {
		t.Fatal("VerifyFuncCallerToken accepted cross-domain signature")
	}

	// Wrong key, malformed key/sig length, or bit flip must fail cleanly without panicking.
	tampered := bytes.Clone(payload)
	tampered[0] ^= 1
	badSig := bytes.Clone(leaseSig)
	badSig[len(badSig)-1] ^= 1
	if VerifyLease(otherPub, payload, leaseSig) || VerifyLease([]byte("short"), payload, leaseSig) ||
		VerifyLease(pub, payload, leaseSig[:10]) || VerifyLease(pub, tampered, leaseSig) || VerifyLease(pub, payload, badSig) {
		t.Fatal("VerifyLease accepted invalid input")
	}
}

func TestSignAndVerifyReject(t *testing.T) {
	pub, priv := testEd25519Key(0x33)
	otherPub, _ := testEd25519Key(0x44)
	headerSigned := pattern(0x50, 38)

	// Empty body (status-only rejection) signs DomainReject || headerSigned.
	emptySig := SignReject(priv, headerSigned, nil)
	if !ed25519.Verify(pub, append([]byte("hexlm/reject/v1\x00"), headerSigned...), emptySig) {
		t.Fatal("SignReject does not match canonical DomainReject transcript")
	}
	emptyRaw := appendBytesField(nil, RejectSigField, emptySig)
	present, valid, err := VerifyReject(pub, headerSigned, emptyRaw)
	if err != nil || !present || !valid {
		t.Fatalf("empty reject verify: present=%v valid=%v err=%v", present, valid, err)
	}

	// Non-empty RejectPayload round-trips through protobuf unmarshal and VerifyReject.
	bodyWithoutSig, err := proto.Marshal(&termv1.RejectPayload{
		RetryAfter:      1790000060000,
		LatestVersionId: "vr00000002",
		DownloadUrl:     "https://example.com/app.zip",
	})
	if err != nil {
		t.Fatal(err)
	}
	sig := SignReject(priv, headerSigned, bodyWithoutSig)
	rawPayload := appendBytesField(bytes.Clone(bodyWithoutSig), RejectSigField, sig)

	var decoded termv1.RejectPayload
	if err := proto.Unmarshal(rawPayload, &decoded); err != nil {
		t.Fatalf("unmarshal signed RejectPayload: %v", err)
	}
	if !bytes.Equal(decoded.GetSig(), sig) || decoded.GetRetryAfter() != 1790000060000 {
		t.Fatalf("decoded RejectPayload mismatch: %+v", &decoded)
	}
	present, valid, err = VerifyReject(pub, headerSigned, rawPayload)
	if err != nil || !present || !valid {
		t.Fatalf("signed reject verify: present=%v valid=%v err=%v", present, valid, err)
	}

	// Unsigned rejection reports present=false without error.
	present, valid, err = VerifyReject(pub, headerSigned, bodyWithoutSig)
	if err != nil || present || valid {
		t.Fatalf("unsigned reject verify: present=%v valid=%v err=%v", present, valid, err)
	}

	// Tampered header, tampered body, tampered sig, wrong key, or short pubkey all fail.
	badHeader := bytes.Clone(headerSigned)
	badHeader[5] ^= 1
	if p, v, e := VerifyReject(pub, badHeader, rawPayload); e != nil || !p || v {
		t.Fatalf("tampered header: p=%v v=%v e=%v", p, v, e)
	}
	badBody := bytes.Clone(rawPayload)
	badBody[1] ^= 1
	if p, v, e := VerifyReject(pub, headerSigned, badBody); e != nil || !p || v {
		t.Fatalf("tampered body: p=%v v=%v e=%v", p, v, e)
	}
	if p, v, e := VerifyReject(otherPub, headerSigned, rawPayload); e != nil || !p || v {
		t.Fatalf("wrong pubkey: p=%v v=%v e=%v", p, v, e)
	}
	if p, v, e := VerifyReject([]byte("short"), headerSigned, rawPayload); e != nil || !p || v {
		t.Fatalf("short pubkey: p=%v v=%v e=%v", p, v, e)
	}

	// Zero-length field 17 is treated as present and invalid, never silently unsigned.
	zeroSig := appendBytesField(bytes.Clone(bodyWithoutSig), RejectSigField, []byte{})
	if p, v, e := VerifyReject(pub, headerSigned, zeroSig); e != nil || !p || v {
		t.Fatalf("zero-length sig: p=%v v=%v e=%v", p, v, e)
	}

	// Duplicate field 17 fails with error.
	dupSig := appendBytesField(bytes.Clone(rawPayload), RejectSigField, sig)
	if _, _, e := VerifyReject(pub, headerSigned, dupSig); !errors.Is(e, ErrBadSignature) {
		t.Fatalf("duplicate sig: got %v, want ErrBadSignature", e)
	}
}

func TestDogSignedMessageV2(t *testing.T) {
	nonce := pattern(0x10, 16)
	replyPub := pattern(0x30, 32)
	const ts uint64 = 0x0102030405060708

	got := DogSignedMessageV2("Hex1a2b3c4d", "vr11223344", nonce, replyPub, ts)
	var want []byte
	want = append(want, "hexlm/dog-auth/v2\x00"...)
	want = append(want, "Hex1a2b3c4d"...)
	want = append(want, 0)
	want = append(want, "vr11223344"...)
	want = append(want, 0)
	want = append(want, nonce...)
	want = append(want, replyPub...)
	want = binary.BigEndian.AppendUint64(want, ts)

	if !bytes.Equal(got, want) {
		t.Fatalf("DogSignedMessageV2 mismatch:\ngot:  %x\nwant: %x", got, want)
	}
	if bytes.Equal(got, DogSignedMessage(nonce, replyPub, ts)) {
		t.Fatal("v2 transcript must differ from legacy v1")
	}
	if bytes.Equal(DogSignedMessageV2("ab", "c", nonce, replyPub, ts), DogSignedMessageV2("a", "bc", nonce, replyPub, ts)) {
		t.Fatal("NUL separators must disambiguate softwareID and versionID boundaries")
	}
}
