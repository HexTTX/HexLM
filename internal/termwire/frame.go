// Package termwire encodes and checks the fixed headers of terminal frames and
// sorts response status codes into their ranges. Payloads are Protobuf
// messages from proto/hexlm/term/v1; cryptography lives in internal/termcrypto.
package termwire

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"

	termv1 "hexlm/proto/hexlm/term/v1"
)

// Frame layout sizes shared by request and response headers.
const (
	// HeaderSize is the length of a request or response header; a frame is never shorter.
	HeaderSize = 70
	// SignedHeaderSize is the header without its trailing Signature. These
	// bytes enter every MAC, signature and associated data.
	SignedHeaderSize = 38
	// NonceSize is the length of the header nonce and of the inner nonce.
	NonceSize = 16
	// SignatureSize is the length of the header Signature.
	SignatureSize = 32
	// Version is the only frame format this code speaks.
	Version = 1
)

// Magic opens every frame. It is compared as bytes, not read as an integer.
var Magic = [4]byte{'H', 'L', 'M', 'X'}

// Flag is the control byte of a request header; bit 0 is the lowest bit.
type Flag uint8

// Flag bits.
const (
	FlagBoot     Flag = 1 << 0
	FlagComp     Flag = 1 << 1
	FlagReis     Flag = 1 << 2
	FlagPing     Flag = 1 << 3
	flagReserved Flag = 0xF0
)

// Kind is the request path a legal flag byte selects.
type Kind uint8

// Request kinds.
const (
	KindFirstAuth Kind = iota + 1
	KindReissue
	KindHeartbeat
	KindDaily
)

// Kind returns the request path of the flag byte, and false when the byte is
// malformed: a reserved bit set, BOOT with PING, REIS without BOOT, or COMP on
// a bootstrap frame. COMP on a heartbeat is legal and means nothing, because a
// heartbeat carries no plaintext to compress.
func (f Flag) Kind() (Kind, bool) {
	if f&flagReserved != 0 {
		return 0, false
	}
	boot, reis, ping := f&FlagBoot != 0, f&FlagReis != 0, f&FlagPing != 0
	switch {
	case boot && ping, !boot && reis, boot && f&FlagComp != 0:
		return 0, false
	case boot && reis:
		return KindReissue, true
	case boot:
		return KindFirstAuth, true
	case ping:
		return KindHeartbeat, true
	default:
		return KindDaily, true
	}
}

// Compressed reports whether the plaintext of a daily request was zlib-compressed before sealing.
func (f Flag) Compressed() bool { return f&FlagComp != 0 }

// RequestHeader is the fixed header of a request frame.
type RequestHeader struct {
	Flag      Flag
	Timestamp uint64 // Unix milliseconds
	Nonce     [NonceSize]byte
	Seq       uint64
	Signature [SignatureSize]byte
}

// SignedBytes returns the 38 header bytes before the Signature.
func (h *RequestHeader) SignedBytes() []byte {
	b := make([]byte, 0, HeaderSize)
	b = append(b, Magic[:]...)
	b = append(b, Version, byte(h.Flag))
	b = binary.BigEndian.AppendUint64(b, h.Timestamp)
	b = append(b, h.Nonce[:]...)
	return binary.BigEndian.AppendUint64(b, h.Seq)
}

// EncodeRequest joins a request header and its payload into one frame.
func EncodeRequest(h *RequestHeader, payload []byte) []byte {
	b := append(h.SignedBytes(), h.Signature[:]...)
	return append(b, payload...)
}

// Errors from parsing a request frame.
var (
	// ErrNotFrame is a body shorter than a header or without the magic. The
	// transport answers it with HTTP 400 and an empty body.
	ErrNotFrame = errors.New("termwire: not a frame")
	// ErrVersion is a frame whose Ver this code does not speak.
	ErrVersion = errors.New("termwire: unsupported frame version")
	// ErrFlag is a malformed flag byte; see Flag.Kind.
	ErrFlag = errors.New("termwire: malformed flag byte")
)

// Request is a request frame whose header passed the frame checks.
type Request struct {
	Header  RequestHeader
	Kind    Kind
	Payload []byte
}

// ParseRequest runs the frame checks in pipeline order (magic, length,
// version, flag byte) before anything reads the payload. It returns
// ErrNotFrame, ErrVersion or ErrFlag and no request when a check fails. The
// payload aliases frame.
func ParseRequest(frame []byte) (*Request, error) {
	if len(frame) < len(Magic) || !bytes.Equal(frame[:len(Magic)], Magic[:]) || len(frame) < HeaderSize {
		return nil, ErrNotFrame
	}
	if frame[4] != Version {
		return nil, ErrVersion
	}
	flag := Flag(frame[5])
	kind, ok := flag.Kind()
	if !ok {
		return nil, ErrFlag
	}
	req := &Request{Kind: kind, Payload: frame[HeaderSize:]}
	req.Header.Flag = flag
	req.Header.Timestamp = binary.BigEndian.Uint64(frame[6:14])
	copy(req.Header.Nonce[:], frame[14:30])
	req.Header.Seq = binary.BigEndian.Uint64(frame[30:38])
	copy(req.Header.Signature[:], frame[38:70])
	return req, nil
}

// ResponseHeader is the fixed header of a response frame.
type ResponseHeader struct {
	Status    termv1.Status
	NonceEcho [NonceSize]byte
	SrvTime   uint64 // Unix milliseconds
	Seq       uint64
	Signature [SignatureSize]byte
}

// SignedBytes returns the 38 header bytes before the Signature. A status
// outside 0-255 is written as 255, the internal error.
func (h *ResponseHeader) SignedBytes() []byte {
	status := byte(termv1.Status_STATUS_INTERNAL_ERROR)
	if h.Status >= 0 && h.Status <= 255 {
		status = byte(h.Status)
	}
	b := make([]byte, 0, HeaderSize)
	b = append(b, Magic[:]...)
	b = append(b, Version, status)
	b = append(b, h.NonceEcho[:]...)
	b = binary.BigEndian.AppendUint64(b, h.SrvTime)
	return binary.BigEndian.AppendUint64(b, h.Seq)
}

// EncodeResponse joins a response header and its payload into one frame.
func EncodeResponse(h *ResponseHeader, payload []byte) []byte {
	b := append(h.SignedBytes(), h.Signature[:]...)
	return append(b, payload...)
}

// Response is a parsed response frame.
type Response struct {
	Header  ResponseHeader
	Payload []byte
}

// ParseResponse reads a response frame on the client side, before any
// signature check. It returns ErrNotFrame or ErrVersion when the frame cannot
// be read. The payload aliases frame.
func ParseResponse(frame []byte) (*Response, error) {
	if len(frame) < HeaderSize || !bytes.Equal(frame[:len(Magic)], Magic[:]) {
		return nil, ErrNotFrame
	}
	if frame[4] != Version {
		return nil, ErrVersion
	}
	resp := &Response{Payload: frame[HeaderSize:]}
	resp.Header.Status = termv1.Status(frame[5])
	copy(resp.Header.NonceEcho[:], frame[6:22])
	resp.Header.SrvTime = binary.BigEndian.Uint64(frame[22:30])
	resp.Header.Seq = binary.BigEndian.Uint64(frame[30:38])
	copy(resp.Header.Signature[:], frame[38:70])
	return resp, nil
}

// ErrIDTooLong is a software or version ID longer than a 2-byte length prefix can carry.
var ErrIDTooLong = errors.New("termwire: identifier longer than 65535 bytes")

// BootAAD returns the associated data of both bootstrap paths: the 38 signed
// request header bytes, then SoftwareID and VersionID, each preceded by its
// byte length as 2 bytes big-endian. Without the prefixes "ab"+"c" and
// "a"+"bc" would authenticate as the same bytes.
func BootAAD(signedHeader []byte, softwareID, versionID string) ([]byte, error) {
	if len(softwareID) > 0xFFFF || len(versionID) > 0xFFFF {
		return nil, ErrIDTooLong
	}
	b := make([]byte, 0, len(signedHeader)+4+len(softwareID)+len(versionID))
	b = append(b, signedHeader...)
	b = binary.BigEndian.AppendUint16(b, uint16(len(softwareID))) // #nosec G115 -- bounded above
	b = append(b, softwareID...)
	b = binary.BigEndian.AppendUint16(b, uint16(len(versionID))) // #nosec G115 -- bounded above
	return append(b, versionID...), nil
}

// ErrTooLarge is a request body or an inflated plaintext over its cap.
var ErrTooLarge = errors.New("termwire: frame exceeds its size cap")

// ReadFrame reads a request body of at most limit bytes (SizeCap) and fails
// as soon as it is longer, without buffering the excess.
func ReadFrame(r io.Reader, limit int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, ErrTooLarge
	}
	return data, nil
}

// Inflate decompresses a zlib plaintext, counting output as it goes and
// stopping once it would exceed limit bytes (UnzipCap), so a small bomb
// cannot expand in memory. Only decrypted daily plaintext reaches it.
func Inflate(data []byte, limit int) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer func() { _ = zr.Close() }()
	var out bytes.Buffer
	n, err := io.Copy(&out, io.LimitReader(zr, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if n > int64(limit) {
		return nil, ErrTooLarge
	}
	return out.Bytes(), nil
}

// Deflate zlib-compresses a plaintext before it is sealed.
func Deflate(data []byte) []byte {
	var out bytes.Buffer
	zw := zlib.NewWriter(&out)
	// Writes into a bytes.Buffer cannot fail.
	_, _ = zw.Write(data)
	_ = zw.Close()
	return out.Bytes()
}
