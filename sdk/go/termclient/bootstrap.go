package termclient

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"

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
	Session *Session
	// SessionKey and SignKey are the raw session material, for a runtime that shares one session
	// between processes; they never belong on disk.
	SessionKey   []byte
	SignKey      []byte
	ReissueKeyID string
	ReissueKey   []byte
	Rights       *termv1.RightsSnapshot
	PromoOptOut  bool
	// GraceWindowMs is how long the terminal may work offline; zero allows no offline use.
	GraceWindowMs uint64
	// HeartbeatInterval is how often to send a heartbeat and SessionTTL how long the session lives
	// without one, as the server set them; DefaultHeartbeatInterval and DefaultSessionTTL when the
	// envelope leaves them out.
	HeartbeatInterval time.Duration
	SessionTTL        time.Duration
	// Release is the newest build the terminal can install over its own, as the version key signed
	// it; nil when there is none.
	Release *termv1.ReleaseOffer
	// Lease and LeaseSig carry the server-signed EntitlementLease delivered with the bootstrap.
	Lease    []byte
	LeaseSig []byte
	// GraceGrant and GraceGrantSig carry the server-signed offline grace token on hardware-key
	// chains with a nonzero grace window.
	GraceGrant    []byte
	GraceGrantSig []byte
}

// The pace a terminal keeps when the server does not send one.
const (
	DefaultHeartbeatInterval = 120 * time.Second
	DefaultSessionTTL        = 360 * time.Second
)

// orDefault turns milliseconds from the envelope into a duration, or def when they are zero.
func orDefault(ms uint64, def time.Duration) time.Duration {
	if ms == 0 {
		return def
	}
	return time.Duration(ms) * time.Millisecond
}

// NewFirstAuth builds a first authentication frame stamped with now. identity names the mode and
// its fields; the inner nonce and the reply key are filled in here.
func NewFirstAuth(version Version, identity *termv1.IdentityPlain, now time.Time) (*FirstAuth, error) {
	return NewHardKeyAuth(version, identity, now, nil)
}

// NewHardKeyAuth builds a first authentication frame whose hardware key signs through signDog,
// which is handed the message a dog signs: this frame's inner nonce, reply key and timestamp. A nil
// signDog leaves the identity as given.
func NewHardKeyAuth(version Version, identity *termv1.IdentityPlain, now time.Time, signDog func(message []byte) ([]byte, error)) (*FirstAuth, error) {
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
	if dog := plain.GetHardKey(); dog != nil && signDog != nil {
		var message []byte
		if dog.GetSigVersion() == 1 {
			message = termcrypto.DogSignedMessage(plain.InnerNonce, plain.ReplyPub, header.Timestamp)
		} else {
			if dog.GetSigVersion() == 0 {
				dog.SigVersion = 2
			}
			message = termcrypto.DogSignedMessageV2(version.SoftwareID, version.VersionID, plain.InnerNonce, plain.ReplyPub, header.Timestamp)
		}
		signature, err := signDog(message)
		if err != nil {
			return nil, err
		}
		dog.DogSig = signature
	}
	raw, err := proto.Marshal(plain)
	if err != nil {
		return nil, err
	}
	defer clear(raw)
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

// Reissue is a session rebuild request, kept with the key it proves, which also opens its
// response.
type Reissue struct {
	Request
	key     []byte
	signPub ed25519.PublicKey
}

// NewReissue builds a session rebuild frame stamped with now that proves the reissue key: it
// seals the frame nonce under the key's request sub-key.
func NewReissue(version Version, keyID string, key []byte, now time.Time) (*Reissue, error) {
	return NewReissueWithDeviceAndNonce(version, keyID, "", key, now, NewNonce())
}

// NewReissueWithDevice builds a session rebuild frame bound to deviceID so the server can reject
// chains copied onto another machine.
func NewReissueWithDevice(version Version, keyID, deviceID string, key []byte, now time.Time) (*Reissue, error) {
	return NewReissueWithDeviceAndNonce(version, keyID, deviceID, key, now, NewNonce())
}

// NewReissueWithNonce builds a session rebuild frame with a chosen nonce, which replay tests need.
func NewReissueWithNonce(version Version, keyID string, key []byte, now time.Time, nonce [termwire.NonceSize]byte) (*Reissue, error) {
	return NewReissueWithDeviceAndNonce(version, keyID, "", key, now, nonce)
}

// NewReissueWithDeviceAndNonce builds a session rebuild frame bound to deviceID with a caller-chosen
// nonce, allowing a client to retry a lost response idempotently using its persisted pending nonce.
func NewReissueWithDeviceAndNonce(version Version, keyID, deviceID string, key []byte, now time.Time, nonce [termwire.NonceSize]byte) (*Reissue, error) {
	signPub, _, err := termcrypto.ParsePublicKey(version.PublicKey)
	if err != nil {
		return nil, err
	}
	header := termwire.RequestHeader{Flag: termwire.FlagBoot | termwire.FlagReis, Timestamp: unixMilli(now), Nonce: nonce}
	aad, err := termwire.BootAAD(header.SignedBytes(), version.SoftwareID, version.VersionID)
	if err != nil {
		return nil, err
	}
	cipher, err := termcrypto.SealReissueNonce(key, aad, header.Nonce[:])
	if err != nil {
		return nil, err
	}
	payload, err := proto.Marshal(&termv1.ReissueReq{
		SoftwareId:   version.SoftwareID,
		VersionId:    version.VersionID,
		ReissueKeyId: keyID,
		NonceCipher:  cipher,
		DeviceId:     deviceID,
	})
	if err != nil {
		return nil, err
	}
	return &Reissue{
		Request: Request{Frame: termwire.EncodeRequest(&header, payload), Header: header},
		key:     key,
		signPub: signPub,
	}, nil
}

// Read checks the response to a session rebuild: the version key's signature first, then the
// envelope, which is sealed under the key the request proved.
func (r *Reissue) Read(frame []byte) (*Result, *Bootstrap, error) {
	return readBoot(&r.Request, r.signPub, frame, func(signedHeader, envelope []byte) ([]byte, error) {
		return termcrypto.OpenReissueEnvelope(r.key, signedHeader, envelope)
	})
}

// Read checks the response to a first authentication. A success must carry the version key's
// signature over the header and payload; only then is the key envelope opened.
func (f *FirstAuth) Read(frame []byte) (*Result, *Bootstrap, error) {
	return readBoot(&f.Request, f.signPub, frame, func(signedHeader, envelope []byte) ([]byte, error) {
		return termcrypto.OpenEnvelope(f.replyKey, signedHeader, envelope)
	})
}

// readBoot checks a bootstrap response against its request and, on success, verifies the version
// signature before open unseals the key envelope.
func readBoot(req *Request, signPub ed25519.PublicKey, frame []byte, open func(signedHeader, envelope []byte) ([]byte, error)) (*Result, *Bootstrap, error) {
	resp, result, err := read(req, frame)
	if err != nil {
		return nil, nil, err
	}
	if result.Status != termv1.Status_STATUS_SUCCESS {
		if err := verifyRejectSig(signPub, resp, result); err != nil {
			return nil, nil, err
		}
		return result, nil, nil
	}
	signedHeader := resp.Header.SignedBytes()
	if err := termcrypto.VerifyBootResp(signPub, signedHeader, resp.Payload); err != nil {
		return nil, nil, err
	}
	result.Authenticated = true
	var body termv1.FirstAuthResp
	if err := proto.Unmarshal(resp.Payload, &body); err != nil {
		return nil, nil, err
	}
	raw, err := open(signedHeader, body.GetKeyEnvelope())
	if err != nil {
		return nil, nil, err
	}
	defer clear(raw)
	var plain termv1.KeyEnvelopePlain
	if err := proto.Unmarshal(raw, &plain); err != nil {
		return nil, nil, err
	}
	session, err := NewSession(plain.GetSessionId(), plain.GetSessionKey(), plain.GetSignKey())
	if err != nil {
		return nil, nil, err
	}
	session.SetVersionSignPub(signPub)
	return result, &Bootstrap{
		Session:           session,
		SessionKey:        plain.GetSessionKey(),
		SignKey:           plain.GetSignKey(),
		ReissueKeyID:      plain.GetNewReissueKeyId(),
		ReissueKey:        plain.GetNewReissueKey(),
		Rights:            plain.GetRightsSnapshot(),
		PromoOptOut:       plain.GetPromoOptOut(),
		GraceWindowMs:     plain.GetGraceWindowMs(),
		HeartbeatInterval: orDefault(plain.GetHeartbeatIntervalMs(), DefaultHeartbeatInterval),
		SessionTTL:        orDefault(plain.GetSessionTtlMs(), DefaultSessionTTL),
		Release:           releaseOf(&body),
		Lease:             plain.GetLease(),
		LeaseSig:          plain.GetLeaseSig(),
		GraceGrant:        plain.GetGraceGrant(),
		GraceGrantSig:     plain.GetGraceGrantSig(),
	}, nil
}

// releaseOf reads the build a bootstrap response offers, or nil without one.
func releaseOf(body *termv1.FirstAuthResp) *termv1.ReleaseOffer {
	if body.GetLatestVersionId() == "" {
		return nil
	}
	return &termv1.ReleaseOffer{
		LatestVersionId: body.GetLatestVersionId(), DownloadUrl: body.GetDownloadUrl(),
		Manifest: body.GetManifest(), ManifestSig: body.GetManifestSig(),
		LatestTitle: body.GetLatestTitle(), LatestNotes: body.GetLatestNotes(),
	}
}
