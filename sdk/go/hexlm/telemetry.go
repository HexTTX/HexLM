package hexlm

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
)

// Telemetry limits the server takes; a larger event is refused whole, so the SDK refuses it first.
const (
	teleBatch     = 100
	teleKeep      = 1000
	teleNameChars = 64
	teleValue     = 256
	teleExtra     = 20
)

// ErrEventInvalid is an event the server would refuse: a type or feature code longer than 64
// characters, more than 20 extra fields, or an extra field longer than 256.
var ErrEventInvalid = errors.New("hexlm: telemetry event out of bounds")

// Event is one thing the host reports: what happened, the feature it used, and fields of its own.
type Event struct {
	Type     string
	FeatCode string
	At       time.Time
	Extra    map[string]string
}

// Track queues an event; the SDK sends the queue in batches of 100 on each heartbeat and when it
// closes. The queue keeps the 1000 newest events and lives only in memory.
func (c *Client) Track(e Event) error {
	if e.Type == "" || utf8.RuneCountInString(e.Type) > teleNameChars || utf8.RuneCountInString(e.FeatCode) > teleNameChars || len(e.Extra) > teleExtra {
		return ErrEventInvalid
	}
	for k, v := range e.Extra {
		if utf8.RuneCountInString(k) > teleNameChars || utf8.RuneCountInString(v) > teleValue {
			return ErrEventInvalid
		}
	}
	if e.At.IsZero() {
		e.At = c.now()
	}
	event := &termv1.TelemetryEvent{EventType: e.Type, FeatCode: e.FeatCode, OccurredAt: uint64(max(e.At.UnixMilli(), 0)), Extra: e.Extra} // #nosec G115 -- not negative
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, event)
	if over := len(c.events) - teleKeep; over > 0 {
		c.events = append(c.events[:0:0], c.events[over:]...)
	}
	return nil
}

// Flush sends every queued event now. Events a send fails on go back to the front of the queue.
func (c *Client) Flush(ctx context.Context) error {
	for {
		c.mu.Lock()
		n := min(len(c.events), teleBatch)
		batch := append([]*termv1.TelemetryEvent(nil), c.events[:n]...)
		c.events = c.events[n:]
		c.mu.Unlock()
		if n == 0 {
			return nil
		}
		// A batch is never deduplicated, so it carries no OpID: a resend counts again.
		if _, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_TELEMETRY_BATCH,
			Body: &termv1.DailyPlain_Telemetry{Telemetry: &termv1.TelemetryReq{Events: batch}}}); err != nil {
			c.mu.Lock()
			c.events = append(batch, c.events...)
			if over := len(c.events) - teleKeep; over > 0 {
				c.events = c.events[over:]
			}
			c.mu.Unlock()
			return err
		}
	}
}
