package hexlm

import (
	"context"
	"time"
)

// Grace is whether the identity may keep working while the server cannot be reached.
type Grace struct {
	// Allowed is true inside the offline window the server granted.
	Allowed bool
	// Until is when the window closes on the local clock; zero when there is no window.
	Until time.Time
	// RolledBack is set when the local clock went back behind the last server contact or did not
	// move since the last check; the window then counts as used up.
	RolledBack bool
}

// Offline applies the three offline grace rules to the stored chain: the window counts from the
// server time of the last verified response; a clock earlier than that anchor means it was turned
// back; and every check must read a later local time than the one before, so a frozen clock fails
// too. Only hardware key identities are granted a window; the others are never allowed offline.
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
	if err != nil || record == nil || record.GraceMs == 0 {
		return Grace{}, err
	}
	now := time.Now().UnixMilli()
	corrected := now + record.OffsetMs
	end := record.AnchorMs + int64(record.GraceMs) // #nosec G115 -- a window of days
	grace := Grace{Until: time.UnixMilli(end - record.OffsetMs)}
	if corrected < record.AnchorMs || now <= record.LocalMs {
		grace.RolledBack = true
		return grace, nil
	}
	record.LocalMs = now
	if err := saveChain(c.store, record); err != nil {
		return Grace{}, err
	}
	grace.Allowed = corrected < end
	return grace, nil
}
