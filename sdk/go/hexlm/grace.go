package hexlm

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"math"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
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
// verified response; and any backward jump of the local clock permanently revokes the window
// until the next verified online SignIn or Reissue.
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
	if record.Kind != kindHardKey {
		return Grace{}, nil
	}
	if record.RolledBack {
		return Grace{RolledBack: true}, nil
	}
	if record.GraceMs == 0 {
		return Grace{}, nil
	}
	if !verifyDogPresent(c.cfg.Dog) {
		return Grace{}, nil
	}
	if record.AnchorMs < 0 || record.GraceMs > uint64(math.MaxInt64-record.AnchorMs) { // #nosec G115 -- AnchorMs >= 0 checked on left
		return Grace{}, nil
	}
	now := time.Now().UnixMilli()
	if (record.OffsetMs > 0 && now > math.MaxInt64-record.OffsetMs) ||
		(record.OffsetMs < 0 && now < math.MinInt64-record.OffsetMs) {
		return Grace{}, nil
	}
	corrected := now + record.OffsetMs
	end := record.AnchorMs + int64(record.GraceMs) // #nosec G115 -- range-checked above
	if (record.OffsetMs < 0 && end > math.MaxInt64+record.OffsetMs) ||
		(record.OffsetMs > 0 && end < math.MinInt64+record.OffsetMs) {
		return Grace{}, nil
	}
	untilMs := end - record.OffsetMs
	if corrected < record.AnchorMs || now < record.LocalMs {
		// Persist sticky revocation so turning the wall clock forward again cannot restore access.
		record.RolledBack = true
		record.GraceMs = 0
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
