// Package termclient speaks the terminal protocol from the client side: it builds request
// frames and checks the responses, one frame at a time. It backs the end-to-end tests of the
// server; the SDK's session runtime is built on it.
package termclient

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"

	"google.golang.org/protobuf/proto"
)

// ContentType is the media type of request and response bodies on POST /term.
const ContentType = "application/x-hexlm-frame"

// maxFrameRespBytes caps a single terminal frame response read from POST /term.
const maxFrameRespBytes = 4 << 20

// Errors from checking a response.
var (
	// ErrNonceEcho is a response that does not echo the nonce of the request it answers: an old
	// response or one meant for another request.
	ErrNonceEcho = errors.New("termclient: response does not echo the request nonce")
	// ErrResponseMAC is a successful response whose MAC does not verify.
	ErrResponseMAC = errors.New("termclient: response MAC does not verify")
	// ErrResponseTooLarge is returned when POST /term sends more than maxFrameRespBytes.
	ErrResponseTooLarge = errors.New("termclient: response frame exceeds maximum size")
)

// Session is a terminal session as the client holds it after a bootstrap.
//
// Concurrency: Safe for concurrent use; sequence numbers are allocated atomically.
type Session struct {
	ID      string
	mu      sync.RWMutex
	signKey []byte
	keys    *termcrypto.Session
	seq     atomic.Uint64 // last client-to-server sequence number handed out
}

// NewSession wraps the session material a bootstrap response delivers.
func NewSession(id string, sessionKey, signKey []byte) (*Session, error) {
	keys, err := termcrypto.NewSession(sessionKey)
	if err != nil {
		return nil, err
	}
	return &Session{ID: id, signKey: bytes.Clone(signKey), keys: keys}, nil
}

// Wipe zeroes the signing key this session holds. The direction keys live inside the AES-GCM
// state, which Go offers no way to clear; dropping the session lets them be collected.
func (s *Session) Wipe() {
	s.mu.Lock()
	clear(s.signKey)
	s.mu.Unlock()
}

// Request is a frame the client built, kept to check its response against.
type Request struct {
	Frame  []byte
	Header termwire.RequestHeader
}

// Result is a response that passed its checks.
type Result struct {
	Status  termv1.Status
	SrvTime time.Time
	Seq     uint64
	// Reject is the plaintext payload of a response with a non-zero status.
	Reject *termv1.RejectPayload
	// HintFlag is the hint of a successful heartbeat response.
	HintFlag uint32
	// Plaintext is the opened result of a successful daily response.
	Plaintext []byte
}

// NewNonce returns 16 random bytes for a header nonce.
func NewNonce() [termwire.NonceSize]byte {
	var nonce [termwire.NonceSize]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		panic("termclient: crypto/rand: " + err.Error())
	}
	return nonce
}

func unixMilli(t time.Time) uint64 {
	ms := t.UnixMilli()
	if ms < 0 {
		return 0
	}
	return uint64(ms) // #nosec G115 -- non-negative above
}

func (s *Session) sign(header *termwire.RequestHeader, payload []byte) *Request {
	s.mu.RLock()
	header.Signature = termcrypto.RequestMAC(s.signKey, header.SignedBytes(), payload)
	s.mu.RUnlock()
	return &Request{Frame: termwire.EncodeRequest(header, payload), Header: *header}
}

// Heartbeat builds a signed heartbeat frame stamped with now.
func (s *Session) Heartbeat(now time.Time) (*Request, error) {
	payload, err := proto.Marshal(&termv1.HeartbeatReq{SessionId: s.ID})
	if err != nil {
		return nil, err
	}
	header := termwire.RequestHeader{Flag: termwire.FlagPing, Timestamp: unixMilli(now), Nonce: NewNonce()}
	return s.sign(&header, payload), nil
}

// Daily seals plaintext at the next sequence number with a fresh nonce; compress deflates the
// plaintext before sealing.
func (s *Session) Daily(now time.Time, plaintext []byte, compress bool) (*Request, error) {
	return s.DailyAt(now, s.seq.Add(1), NewNonce(), plaintext, compress)
}

// DailyAt seals plaintext at a chosen sequence number and nonce, which replay tests need.
func (s *Session) DailyAt(now time.Time, seq uint64, nonce [termwire.NonceSize]byte, plaintext []byte, compress bool) (*Request, error) {
	header := termwire.RequestHeader{Timestamp: unixMilli(now), Nonce: nonce, Seq: seq}
	if compress {
		header.Flag |= termwire.FlagComp
		plaintext = termwire.Deflate(plaintext)
	}
	cipher, err := s.keys.SealRequest(seq, header.SignedBytes(), plaintext)
	if err != nil {
		return nil, err
	}
	payload, err := proto.Marshal(&termv1.DailyReq{SessionId: s.ID, Cipher: cipher})
	if err != nil {
		return nil, err
	}
	return s.sign(&header, payload), nil
}

// Act seals one daily action at the next sequence number.
func (s *Session) Act(now time.Time, plain *termv1.DailyPlain) (*Request, error) {
	raw, err := proto.Marshal(plain)
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	return s.Daily(now, raw, false)
}

// ReadAct checks the response to an action and decodes its result on success.
func (s *Session) ReadAct(req *Request, frame []byte) (*Result, *termv1.DailyResult, error) {
	result, err := s.ReadDaily(req, frame)
	if err != nil || result.Status != termv1.Status_STATUS_SUCCESS {
		return result, nil, err
	}
	var body termv1.DailyResult
	if err := proto.Unmarshal(result.Plaintext, &body); err != nil {
		return nil, nil, err
	}
	return result, &body, nil
}

// read parses a response and checks what every response must pass: the frame format and the
// nonce echo. A rejection's payload is read here, since it carries no MAC.
func read(req *Request, frame []byte) (*termwire.Response, *Result, error) {
	resp, err := termwire.ParseResponse(frame)
	if err != nil {
		return nil, nil, err
	}
	if resp.Header.NonceEcho != req.Header.Nonce {
		return nil, nil, ErrNonceEcho
	}
	result := &Result{
		Status:  resp.Header.Status,
		SrvTime: time.UnixMilli(int64(resp.Header.SrvTime)), // #nosec G115 -- a server clock fits
		Seq:     resp.Header.Seq,
	}
	if result.Status != termv1.Status_STATUS_SUCCESS {
		result.Reject = &termv1.RejectPayload{}
		if err := proto.Unmarshal(resp.Payload, result.Reject); err != nil {
			return nil, nil, fmt.Errorf("termclient: reject payload: %w", err)
		}
	}
	return resp, result, nil
}

func (s *Session) verify(resp *termwire.Response) error {
	want := s.keys.ResponseMAC(resp.Header.SignedBytes(), resp.Payload)
	if !termcrypto.EqualMAC(want, resp.Header.Signature) {
		return ErrResponseMAC
	}
	return nil
}

// ReadHeartbeat checks the response to a heartbeat and returns its hint on success.
func (s *Session) ReadHeartbeat(req *Request, frame []byte) (*Result, error) {
	resp, result, err := read(req, frame)
	if err != nil || result.Status != termv1.Status_STATUS_SUCCESS {
		return result, err
	}
	if err := s.verify(resp); err != nil {
		return nil, err
	}
	var body termv1.HeartbeatResp
	if err := proto.Unmarshal(resp.Payload, &body); err != nil {
		return nil, err
	}
	result.HintFlag = body.GetHintFlag()
	return result, nil
}

// ReadDaily checks the response to a daily request and opens its result on success.
func (s *Session) ReadDaily(req *Request, frame []byte) (*Result, error) {
	resp, result, err := read(req, frame)
	if err != nil || result.Status != termv1.Status_STATUS_SUCCESS {
		return result, err
	}
	if err := s.verify(resp); err != nil {
		return nil, err
	}
	var body termv1.DailyResp
	if err := proto.Unmarshal(resp.Payload, &body); err != nil {
		return nil, err
	}
	plaintext, err := s.keys.OpenResponse(resp.Header.Seq, resp.Header.SignedBytes(), body.GetCipher())
	if err != nil {
		return nil, err
	}
	result.Plaintext = plaintext
	return result, nil
}

// ReadReject reads a response that carries no session MAC to check, such as the answer to a
// frame the server could not even place in a session.
func ReadReject(req *Request, frame []byte) (*Result, error) {
	_, result, err := read(req, frame)
	return result, err
}

// Post sends a frame to POST /term under baseURL and returns the HTTP status and body.
func Post(ctx context.Context, client *http.Client, baseURL string, frame []byte) (int, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/term", bytes.NewReader(frame))
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Content-Type", ContentType)
	response, err := client.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxFrameRespBytes+1))
	if err != nil {
		return response.StatusCode, nil, err
	}
	if int64(len(body)) > maxFrameRespBytes {
		return response.StatusCode, nil, fmt.Errorf("%w (%d bytes)", ErrResponseTooLarge, maxFrameRespBytes)
	}
	return response.StatusCode, body, nil
}
