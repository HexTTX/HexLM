package termclient

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"time"

	"hexlm/internal/termcrypto"
	"hexlm/internal/termwire"
	termv1 "hexlm/proto/hexlm/term/v1"

	"google.golang.org/protobuf/proto"
)

// Version is what a terminal build embeds about itself: its line and version IDs and the version
// public key.
type Version struct {
	SoftwareID string
	VersionID  string
	PublicKey  string
}

// WireID is an ID as the protocol carries it: the stored form without its hyphens.
func WireID(stored string) string {
	return strings.ReplaceAll(stored, "-", "")
}

// FirstAuth is a first authentication request, kept with the one-time reply key its response is
// sealed to.
type FirstAuth struct {
	Request
	replyKey *ecdh.PrivateKey
	signPub  ed25519.PublicKey
}

// Bootstrap is the session material a successful bootstrap delivers.
type Bootstrap struct {
	Session      *Session
	ReissueKeyID string
	ReissueKey   []byte
	Rights       *termv1.RightsSnapshot
	PromoOptOut  bool
}

// NewFirstAuth builds a first authentication frame stamped with now. identity names the mode and
// its fields; the inner nonce and the reply key are filled in here.
func NewFirstAuth(version Version, identity *termv1.IdentityPlain, now time.Time) (*FirstAuth, error) {
	signPub, exchangePub, err := termcrypto.ParsePublicKey(version.PublicKey)
	if err != nil {
		return nil, err
	}
	replyKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	header := termwire.RequestHeader{Flag: termwire.FlagBoot, Timestamp: unixMilli(now), Nonce: NewNonce()}
	plain := proto.CloneOf(identity)
	plain.InnerNonce = header.Nonce[:]
	plain.ReplyPub = replyKey.PublicKey().Bytes()
	raw, err := proto.Marshal(plain)
	if err != nil {
		return nil, err
	}
	aad, err := termwire.BootAAD(header.SignedBytes(), version.SoftwareID, version.VersionID)
	if err != nil {
		return nil, err
	}
	cipher, err := termcrypto.SealIdentity(exchangePub, aad, raw)
	if err != nil {
		return nil, err
	}
	payload, err := proto.Marshal(&termv1.FirstAuthReq{SoftwareId: version.SoftwareID, VersionId: version.VersionID, IdentityCipher: cipher})
	if err != nil {
		return nil, err
	}
	return &FirstAuth{
		Request:  Request{Frame: termwire.EncodeRequest(&header, payload), Header: header},
		replyKey: replyKey,
		signPub:  signPub,
	}, nil
}

// Read checks the response to a first authentication. A success must carry the version key's
// signature over the header and payload; only then is the key envelope opened.
func (f *FirstAuth) Read(frame []byte) (*Result, *Bootstrap, error) {
	resp, result, err := read(&f.Request, frame)
	if err != nil || result.Status != termv1.Status_STATUS_SUCCESS {
		return result, nil, err
	}
	signedHeader := resp.Header.SignedBytes()
	if err := termcrypto.VerifyBootResp(f.signPub, signedHeader, resp.Payload); err != nil {
		return nil, nil, err
	}
	var body termv1.FirstAuthResp
	if err := proto.Unmarshal(resp.Payload, &body); err != nil {
		return nil, nil, err
	}
	raw, err := termcrypto.OpenEnvelope(f.replyKey, signedHeader, body.GetKeyEnvelope())
	if err != nil {
		return nil, nil, err
	}
	var plain termv1.KeyEnvelopePlain
	if err := proto.Unmarshal(raw, &plain); err != nil {
		return nil, nil, err
	}
	session, err := NewSession(plain.GetSessionId(), plain.GetSessionKey(), plain.GetSignKey())
	if err != nil {
		return nil, nil, err
	}
	return result, &Bootstrap{
		Session:      session,
		ReissueKeyID: plain.GetNewReissueKeyId(),
		ReissueKey:   plain.GetNewReissueKey(),
		Rights:       plain.GetRightsSnapshot(),
		PromoOptOut:  plain.GetPromoOptOut(),
	}, nil
}
