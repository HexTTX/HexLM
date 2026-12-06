package hexlm

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"math"
	"strings"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"

	"google.golang.org/protobuf/proto"
)

// Grace is whether the identity may keep working while the server cannot be reached.
type Grace struct {
	// Allowed is true inside the offline window the server granted.
	Allowed bool
	// Until is when the window closes on the local clock; zero when there is no window.
	Until time.Time
	// RolledBack is set when the local clock went back behind the last server contact or behind
	// the last check; once triggered, the window stays revoked until a fresh online bootstrap.
	RolledBack bool
}

// Offline applies the offline grace rules to the stored chain: only hardware key identities with
// a live attached dongle may work offline; the window counts from the server time of the last
// verified response (or the server-signed GraceGrant when present); and any backward jump of the
// local clock permanently revokes the window until the next verified online SignIn or Reissue.
func (c *Client) Offline(ctx context.Context) (Grace, error) {
	if c.isClosed() {
		return Grace{}, ErrClosed
	}
	_, unlock, err := c.lockArea(ctx)
	if err != nil {
		return Grace{}, err
	}
	defer unlock()
	// The anchor on disk may trail the last contact by up to a minute, which only shortens the
	// window; writing it here would also stamp the local reading this check is about to compare.
	record, err := loadChain(c.store)
	if err != nil || record == nil {
		return Grace{}, err
	}
	defer clear(record.Key)
	if record.Kind != kindHardKey {
		return Grace{}, nil
	}
	if record.RolledBack {
		return Grace{RolledBack: true}, nil
	}
	if !verifyDogPresent(c.cfg.Dog) {
		return Grace{}, nil
	}

	anchorMs := record.AnchorMs
	graceMs := record.GraceMs
	if len(record.GraceGrant) > 0 || len(record.GraceGrantSig) > 0 {
		if !termcrypto.VerifyGraceGrant(c.signPub, record.GraceGrant, record.GraceGrantSig) {
			return Grace{}, nil
		}
		var grant termv1.GraceGrant
		if err := proto.Unmarshal(record.GraceGrant, &grant); err != nil {
			return Grace{}, nil
		}
		if grant.GetSoftwareId() != c.version.SoftwareID || grant.GetVersionId() != c.version.VersionID {
			return Grace{}, nil
		}
		if grant.GetDogId() != "" && !strings.EqualFold(grant.GetDogId(), c.cfg.Dog.PublicKey()) {
			return Grace{}, nil
		}
		if grant.GetAnchorMs() > math.MaxInt64 {
			return Grace{}, nil
		}
		anchorMs = int64(grant.GetAnchorMs()) // #nosec G115 -- range-checked above
		graceMs = grant.GetGraceWindowMs()
	}
	if graceMs == 0 {
		return Grace{}, nil
	}
	if anchorMs < 0 || graceMs > uint64(math.MaxInt64-anchorMs) { // #nosec G115 -- anchorMs >= 0 checked on left
		return Grace{}, nil
	}
	now := time.Now().UnixMilli()
	if (record.OffsetMs > 0 && now > math.MaxInt64-record.OffsetMs) ||
		(record.OffsetMs < 0 && now < math.MinInt64-record.OffsetMs) {
		return Grace{}, nil
	}
	corrected := now + record.OffsetMs
	end := anchorMs + int64(graceMs) // #nosec G115 -- range-checked above
	if (record.OffsetMs < 0 && end > math.MaxInt64+record.OffsetMs) ||
		(record.OffsetMs > 0 && end < math.MinInt64+record.OffsetMs) {
		return Grace{}, nil
	}
	untilMs := end - record.OffsetMs
	if corrected < anchorMs || now < record.LocalMs {
		// Persist sticky revocation so turning the wall clock forward again cannot restore access.
		record.RolledBack = true
		record.GraceMs = 0
		record.GraceGrant = nil
		record.GraceGrantSig = nil
		_ = saveChain(c.store, record)
		return Grace{RolledBack: true}, nil
	}
	record.LocalMs = now
	if err := saveChain(c.store, record); err != nil {
		return Grace{}, err
	}
	return Grace{
		Allowed: corrected < end,
		Until:   time.UnixMilli(untilMs),
	}, nil
}

// verifyDogPresent proves the configured hardware key is attached by verifying a fresh random
// challenge signature against its public key.
func verifyDogPresent(dog Dog) bool {
	if dog == nil || dog.KeyVer() != termcrypto.DogKeyEd25519 {
		return false
	}
	pub, err := hex.DecodeString(dog.PublicKey())
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	var challenge [32]byte
	if _, err := rand.Read(challenge[:]); err != nil {
		return false
	}
	sig, err := dog.Sign(challenge[:])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(pub), challenge[:], sig)
}
