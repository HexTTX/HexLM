package termwire

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
)

var update = flag.Bool("update", false, "rewrite the shared SDK vectors from the current code")

func TestFlagKind(t *testing.T) {
	legal := map[Flag]Kind{
		0:                   KindDaily,
		FlagComp:            KindDaily,
		FlagBoot:            KindFirstAuth,
		FlagBoot | FlagReis: KindReissue,
		FlagPing:            KindHeartbeat,
		FlagPing | FlagComp: KindHeartbeat,
	}
	for b := range 256 {
		f := Flag(b)
		kind, ok := f.Kind()
		want, wantOK := legal[f]
		if ok != wantOK || kind != want {
			t.Errorf("flag %#02x: got (%d, %v), want (%d, %v)", b, kind, ok, want, wantOK)
		}
	}
}

func TestParseRequestRoundTrip(t *testing.T) {
	h := RequestHeader{Flag: FlagComp, Timestamp: 1759132800123, Seq: 42}
	copy(h.Nonce[:], "0123456789abcdef")
	copy(h.Signature[:], bytes.Repeat([]byte{0xAB}, SignatureSize))
	frame := EncodeRequest(&h, []byte("payload"))
	if len(frame) != HeaderSize+len("payload") {
		t.Fatalf("frame length %d", len(frame))
	}
	req, err := ParseRequest(frame)
	if err != nil {
		t.Fatal(err)
	}
	if req.Header != h || req.Kind != KindDaily || string(req.Payload) != "payload" {
		t.Fatalf("parsed %+v", req)
	}
	if !bytes.Equal(frame[:SignedHeaderSize], h.SignedBytes()) {
		t.Fatal("signed bytes are not the frame prefix")
	}
}

func TestParseRequestRejects(t *testing.T) {
	good := EncodeRequest(&RequestHeader{Flag: FlagBoot}, nil)
	cases := []struct {
		name  string
		frame []byte
		want  error
	}{
		{"empty", nil, ErrNotFrame},
		{"short magic", []byte("HLM"), ErrNotFrame},
		{"wrong magic", append([]byte("HLMY"), good[4:]...), ErrNotFrame},
		{"one byte short", good[:HeaderSize-1], ErrNotFrame},
		{"version", withByte(good, 4, 2), ErrVersion},
		{"reserved bit", withByte(good, 5, byte(FlagBoot|0x10)), ErrFlag},
		{"compressed bootstrap", withByte(good, 5, byte(FlagBoot|FlagComp)), ErrFlag},
	}
	for _, tc := range cases {
		if _, err := ParseRequest(tc.frame); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
}

func withByte(frame []byte, at int, v byte) []byte {
	out := bytes.Clone(frame)
	out[at] = v
	return out
}

func TestResponseRoundTrip(t *testing.T) {
	h := ResponseHeader{Status: termv1.Status_STATUS_VERIFY_CODE_SENT, SrvTime: 1759132800456, Seq: 7}
	copy(h.NonceEcho[:], "fedcba9876543210")
	frame := EncodeResponse(&h, []byte{1, 2, 3})
	resp, err := ParseResponse(frame)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Header != h || !bytes.Equal(resp.Payload, []byte{1, 2, 3}) {
		t.Fatalf("parsed %+v", resp)
	}
	if _, err := ParseResponse(frame[:HeaderSize-1]); !errors.Is(err, ErrNotFrame) {
		t.Fatalf("short response: %v", err)
	}
}

func TestResponseStatusOutOfByteRange(t *testing.T) {
	for _, s := range []termv1.Status{-1, 256, 1000} {
		h := ResponseHeader{Status: s}
		if got := h.SignedBytes()[5]; got != 255 {
			t.Errorf("status %d written as %d", s, got)
		}
	}
}

func TestBootAADPrefixesLengths(t *testing.T) {
	header := bytes.Repeat([]byte{7}, SignedHeaderSize)
	a, err := BootAAD(header, "ab", "c")
	if err != nil {
		t.Fatal(err)
	}
	b, err := BootAAD(header, "a", "bc")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a, b) {
		t.Fatal("different ID splits produced the same associated data")
	}
	want := append(bytes.Clone(header), 0, 2, 'a', 'b', 0, 1, 'c')
	if !bytes.Equal(a, want) {
		t.Fatalf("got %x, want %x", a, want)
	}
	if _, err := BootAAD(header, strings.Repeat("x", 0x10000), "v"); !errors.Is(err, ErrIDTooLong) {
		t.Fatalf("long ID: %v", err)
	}
}

func TestReadFrameCap(t *testing.T) {
	if data, err := ReadFrame(bytes.NewReader(make([]byte, 100)), 100); err != nil || len(data) != 100 {
		t.Fatalf("at the cap: %d bytes, %v", len(data), err)
	}
	if _, err := ReadFrame(bytes.NewReader(make([]byte, 101)), 100); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over the cap: %v", err)
	}
}

func TestInflateCap(t *testing.T) {
	plain := bytes.Repeat([]byte("hexlm "), 1000)
	packed := Deflate(plain)
	got, err := Inflate(packed, len(plain))
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("round trip: %v", err)
	}
	bomb := Deflate(make([]byte, 8<<20))
	if _, err := Inflate(bomb, 64<<10); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("bomb: %v", err)
	}
	if _, err := Inflate([]byte("not zlib"), 1024); err == nil {
		t.Fatal("garbage inflated")
	}
}

// frameVectors pins header encodings for the SDKs; every byte string is hex.
type frameVectors struct {
	Request struct {
		Flag      uint8  `json:"flag"`
		Timestamp uint64 `json:"timestamp"`
		Nonce     string `json:"nonce"`
		Seq       uint64 `json:"seq"`
		Signature string `json:"signature"`
		Payload   string `json:"payload"`
		Frame     string `json:"frame"`
	} `json:"request"`
	Response struct {
		Status    int32  `json:"status"`
		NonceEcho string `json:"nonce_echo"`
		SrvTime   uint64 `json:"srv_time"`
		Seq       uint64 `json:"seq"`
		Signature string `json:"signature"`
		Payload   string `json:"payload"`
		Frame     string `json:"frame"`
	} `json:"response"`
	BootAAD struct {
		SignedHeader string `json:"signed_header"`
		SoftwareID   string `json:"software_id"`
		VersionID    string `json:"version_id"`
		AAD          string `json:"aad"`
	} `json:"boot_aad"`
}

func TestFrameVectors(t *testing.T) {
	path := filepath.Join("..", "..", "vectors", "frame_vectors.json")
	var v frameVectors
	if *update {
		v.Request.Flag = uint8(FlagBoot | FlagReis)
		v.Request.Timestamp = 1759132800123
		v.Request.Nonce = hex.EncodeToString([]byte("0123456789abcdef"))
		v.Request.Seq = 0
		v.Request.Signature = hex.EncodeToString(make([]byte, SignatureSize))
		v.Request.Payload = hex.EncodeToString([]byte("reissue payload"))
		v.Response.Status = int32(termv1.Status_STATUS_SESSION_EXPIRED)
		v.Response.NonceEcho = v.Request.Nonce
		v.Response.SrvTime = 1759132800456
		v.Response.Seq = 3
		v.Response.Signature = hex.EncodeToString(bytes.Repeat([]byte{0x5A}, SignatureSize))
		v.Response.Payload = hex.EncodeToString([]byte{0x08, 0x01})
		v.BootAAD.SoftwareID = "sw7Hx2kQm9RtLp4VzY"
		v.BootAAD.VersionID = "vr3Nd8FgTq1WbKs6Jc"
	} else {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
	}

	req := RequestHeader{Flag: Flag(v.Request.Flag), Timestamp: v.Request.Timestamp, Seq: v.Request.Seq}
	copy(req.Nonce[:], mustHex(t, v.Request.Nonce))
	copy(req.Signature[:], mustHex(t, v.Request.Signature))
	reqFrame := hex.EncodeToString(EncodeRequest(&req, mustHex(t, v.Request.Payload)))

	resp := ResponseHeader{Status: termv1.Status(v.Response.Status), SrvTime: v.Response.SrvTime, Seq: v.Response.Seq}
	copy(resp.NonceEcho[:], mustHex(t, v.Response.NonceEcho))
	copy(resp.Signature[:], mustHex(t, v.Response.Signature))
	respFrame := hex.EncodeToString(EncodeResponse(&resp, mustHex(t, v.Response.Payload)))

	signed := req.SignedBytes()
	aad, err := BootAAD(signed, v.BootAAD.SoftwareID, v.BootAAD.VersionID)
	if err != nil {
		t.Fatal(err)
	}

	if *update {
		v.Request.Frame, v.Response.Frame = reqFrame, respFrame
		v.BootAAD.SignedHeader, v.BootAAD.AAD = hex.EncodeToString(signed), hex.EncodeToString(aad)
		out, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(out, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if reqFrame != v.Request.Frame {
		t.Errorf("request frame\n got %s\nwant %s", reqFrame, v.Request.Frame)
	}
	if respFrame != v.Response.Frame {
		t.Errorf("response frame\n got %s\nwant %s", respFrame, v.Response.Frame)
	}
	if hex.EncodeToString(signed) != v.BootAAD.SignedHeader || hex.EncodeToString(aad) != v.BootAAD.AAD {
		t.Errorf("boot AAD\n got %x\nwant %s", aad, v.BootAAD.AAD)
	}
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
