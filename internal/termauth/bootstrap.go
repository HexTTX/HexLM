// Package termauth answers the two bootstrap paths of the terminal protocol. First
// authentication proves an identity with a credential and opens a device chain and a session for
// it; a session rebuild proves the chain's reissue key, turns the key over and opens a new
// session on the same chain. Both paths share one set of admission caps.
package termauth

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"
	termv1 "hexlm/proto/hexlm/term/v1"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Cache keeps in-flight marks, which stop one frame from being worked on twice at once, and the
// first answers of session rebuilds, which a resent frame gets again.
type Cache interface {
	SetNX(ctx context.Context, key string, value any, expiration time.Duration) (bool, error)
	Set(ctx context.Context, key string, value any, expiration time.Duration) error
	Get(ctx context.Context, key string, dest any) error
	Delete(ctx context.Context, key string) error
}

// Options wires a Bootstrap. Zero values take the configuration and the process-wide stores; the
// caps are read once, when it is built.
type Options struct {
	DB        *gorm.DB
	Store     termsession.Store
	Cache     Cache
	Admission *config.AdmissionLimits
	Backoff   *config.PasswordBackoff
	// Clock measures how long a request has taken, for the miss floor; Sleep waits it out.
	Clock func() time.Time
	Sleep func(ctx context.Context, d time.Duration)
}

// Bootstrap holds what the two bootstrap paths share: the admission caps and the account gate.
//
// Concurrency: Safe for concurrent use.
type Bootstrap struct {
	opts      Options
	admission *admission
	gate      *acctGate
}

// New builds the bootstrap paths.
func New(opts Options) *Bootstrap {
	limits := config.GetAdmissionLimits()
	if opts.Admission != nil {
		limits = *opts.Admission
	}
	backoff := config.GetPasswordBackoff()
	if opts.Backoff != nil {
		backoff = *opts.Backoff
	}
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.Sleep == nil {
		opts.Sleep = sleep
	}
	return &Bootstrap{opts: opts, admission: newAdmission(limits), gate: newAcctGate(backoff)}
}

// FirstAuth returns the handler of first authentication frames.
func (b *Bootstrap) FirstAuth() termserver.BootHandler {
	return firstAuth{b}
}

// Reissue returns the handler of session rebuild frames.
func (b *Bootstrap) Reissue() termserver.BootHandler {
	return reissue{b}
}

func sleep(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

func (b *Bootstrap) store() termsession.Store {
	if b.opts.Store != nil {
		return b.opts.Store
	}
	return termsession.Default()
}

func (b *Bootstrap) cache() Cache {
	if b.opts.Cache != nil {
		return b.opts.Cache
	}
	if manager := kit.GlobalCacheManager(); manager != nil {
		return manager
	}
	return nil
}

// line runs the version check both paths start with: the line and version must exist, the line
// must serve terminals and the version must not be revoked.
func (b *Bootstrap) line(softwareID, versionID string) (*models.App, *models.Version, *termserver.Outcome) {
	app, version, err := services.LoadTerminalLine(b.opts.DB, storedID(softwareID), storedID(versionID))
	var refused termserver.Outcome
	switch {
	case errors.Is(err, services.ErrTerminalLineUnknown):
		refused = reject(termv1.Status_STATUS_VERSION_UNKNOWN)
	case err != nil:
		refused = internalError("bootstrap could not load its line", err)
	case app.Status != models.AppStatusActive:
		refused = reject(termv1.Status_STATUS_TENANT_GATE_CLOSED)
	case version.Status != models.VersionStatusActive:
		refused = reject(termv1.Status_STATUS_VERSION_REVOKED)
	default:
		return app, version, nil
	}
	return nil, nil, &refused
}

func reject(status termv1.Status) termserver.Outcome {
	return termserver.Outcome{Status: status}
}

func retryAt(status termv1.Status, at time.Time) termserver.Outcome {
	return termserver.Outcome{Status: status, Reject: &termv1.RejectPayload{RetryAfter: termserver.UnixMilli(at)}}
}

func internalError(message string, err error, fields ...zap.Field) termserver.Outcome {
	if kit.Logger != nil {
		kit.Logger.Error(message, append(fields, zap.Error(err))...)
	}
	return reject(termv1.Status_STATUS_INTERNAL_ERROR)
}

// storedID turns an ID as the wire carries it, its groups joined without hyphens, into the form
// the database stores: the prefix, then two groups of four. An ID that already has hyphens is
// taken as it is.
func storedID(wire string) string {
	if strings.Contains(wire, "-") || len(wire) <= 8 {
		return wire
	}
	n := len(wire)
	return wire[:n-8] + "-" + wire[n-8:n-4] + "-" + wire[n-4:]
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	cut := value[:limit]
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut
}
