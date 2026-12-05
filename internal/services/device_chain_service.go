package services

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	mathrand "math/rand/v2"
	"strings"
	"time"
	"unicode"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ReissueKeySize is the length of a reissue key.
const ReissueKeySize = 32

// DeviceLabelMaxRunes is how many characters of a reported device name are kept.
const DeviceLabelMaxRunes = 64

const staleReissueKeyCachePrefix = "term:reissue:stale:"

// Device chain errors.
var (
	// ErrChainGone is a chain that is revoked, expired or missing.
	ErrChainGone = errors.New("device chain is revoked or expired")
	// ErrChainMoved is a rotation against a generation another rotation already replaced.
	ErrChainMoved = errors.New("device chain has already been rotated")
	// ErrReissueKeyUnknown is a key ID that is neither a live chain's key nor a remembered old one.
	ErrReissueKeyUnknown = errors.New("reissue key is unknown")
	// ErrDeviceQuotaFull is a new device for an identity whose device slots are all taken.
	ErrDeviceQuotaFull = errors.New("device quota is full")
)

// StaleReissueKeyError reports a key ID that belonged to an earlier generation of a live chain.
// The caller decides whether the presenter holds Key before treating it as theft; a key ID alone
// is not a secret and must never revoke a chain.
type StaleReissueKeyError struct {
	ChainID    string
	Generation int64
	Key        []byte
}

func (e *StaleReissueKeyError) Error() string {
	return fmt.Sprintf("reissue key of generation %d of chain %s was replaced", e.Generation, e.ChainID)
}

// IssuedChain is a chain together with its plaintext key, which leaves the server exactly once,
// inside the key envelope of the response that opened or rotated the chain.
type IssuedChain struct {
	Chain      models.ReissueCredential
	ReissueKey []byte
	// Charge and EvictedChainID are set when the chain took the slot of the oldest one.
	Charge         SwitchCharge
	EvictedChainID string
	// ReplacedChainIDs are the live chains of the same identity on the same device that the new
	// chain replaced.
	ReplacedChainIDs []string
}

// OpenChainInput describes a first authentication that needs a device chain.
type OpenChainInput struct {
	App       *models.App
	EndUserID string
	// DeviceID is the identifier the terminal reported; hardware-key identities pass the dog ID.
	DeviceID string
	// DeviceLabel is the display name the terminal reported; it is cleaned before it is kept.
	DeviceLabel string
	Now         time.Time
	// Quota, when above zero, is how many live chains the identity may hold, counting this one.
	Quota int
	// Organization is set for an enterprise identity: a new device must fit under its chain cap,
	// and a seat grant of the device's earlier chain follows to the new one.
	Organization *models.Organization
	// Switch, when set, lets a new device take the slot of the oldest one once the quota is full.
	Switch *SwitchRequest
}

// staleReissueKey is what the cache keeps of a replaced key until its chain expires.
type staleReissueKey struct {
	ChainID    string `json:"chain_id"`
	Generation int64  `json:"generation"`
	SealedKey  string `json:"sealed_key"`
}

// DeviceChainService opens, rotates and revokes device chains.
//
// Concurrency: Safe for concurrent use. Rotation is a compare-and-swap on Generation, so of two
// rotations that read the same generation exactly one succeeds.
type DeviceChainService struct {
	db *gorm.DB
}

// NewDeviceChainService creates a device chain service; tests may inject the DB.
func NewDeviceChainService(db ...*gorm.DB) *DeviceChainService {
	return &DeviceChainService{db: selectServiceDB(db...)}
}

// WithContext returns an immutable request-scoped service instance.
func (s *DeviceChainService) WithContext(ctx context.Context) *DeviceChainService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// ReissueTTLFor returns how long a new chain on the line lasts: the line's own setting when it
// has one, otherwise the platform default.
func ReissueTTLFor(app *models.App) time.Duration {
	if app != nil && app.ReissueTTLSeconds != nil &&
		*app.ReissueTTLSeconds >= config.MinTerminalReissueTTLSeconds && *app.ReissueTTLSeconds <= config.MaxTerminalReissueTTLSeconds {
		return time.Duration(*app.ReissueTTLSeconds) * time.Second
	}
	return config.GetTerminalReissueTTL()
}

// JitteredTTL adds a random 0 to TTLJitterPercent share to ttl, so lifetimes that start together
// do not end together.
func JitteredTTL(ttl time.Duration) time.Duration {
	spread := int64(ttl) * int64(config.GetTerminalTTLJitterPercent()) / 100
	if spread <= 0 {
		return ttl
	}
	// #nosec G404 -- spreading expiries needs no unpredictability.
	return ttl + time.Duration(mathrand.Int64N(spread+1))
}

// OpenChain opens a chain for an identity on a device. A live chain of the same identity on the
// same device is revoked first, so signing in again from one machine never takes a second slot.
// With a quota, a device that would take one slot too many gets ErrDeviceQuotaFull and nothing is
// written; the count runs in the same transaction as the insert. At exactly the quota, a switch
// request may free the oldest slot instead; above it, as after an edition lapsed, new devices wait
// until chains lapse back within it, while devices already bound carry on.
func (s *DeviceChainService) OpenChain(input OpenChainInput) (*IssuedChain, error) {
	if input.App == nil || input.EndUserID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	fingerprint, err := kit.DeviceFingerprint(input.DeviceID)
	if err != nil {
		return nil, err
	}
	key, keyID, sealed, err := newReissueKey()
	if err != nil {
		return nil, err
	}
	issued := &IssuedChain{ReissueKey: key}
	chainID := uuid.NewString()
	err = s.db.Transaction(func(tx *gorm.DB) error {
		// Serialize concurrent chain openings on the quota-owning parent row so device caps,
		// organization chain caps and free switch counters cannot race past their limits.
		orgCap := 0
		if input.Organization != nil {
			orgCap = input.Organization.ChainCap()
			var lockedOrg models.Organization
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("organization_id = ?", input.Organization.OrganizationID).Take(&lockedOrg).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err == nil {
				orgCap = lockedOrg.ChainCap()
			}
		} else {
			var lockedEntitlement models.Entitlement
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("entitlement_id").
				Where("app_id = ? AND end_user_id = ?", input.App.AppID, input.EndUserID).Take(&lockedEntitlement).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		device, err := deviceForFingerprint(tx, fingerprint, input.Now)
		if err != nil {
			return err
		}
		sameDevice := tx.Model(&models.ReissueCredential{}).
			Where("end_user_id = ? AND device_id = ? AND revoked_at IS NULL AND expires_at > ?", input.EndUserID, device.DeviceID, input.Now)
		if err := sameDevice.Session(&gorm.Session{}).Pluck("chain_id", &issued.ReplacedChainIDs).Error; err != nil {
			return err
		}
		replaced := sameDevice.Session(&gorm.Session{}).Update("revoked_at", input.Now)
		if replaced.Error != nil {
			return replaced.Error
		}
		if org := input.Organization; org != nil && replaced.RowsAffected == 0 {
			live, err := liveOrgChainsInTx(tx, org.OrganizationID, input.Now)
			if err != nil {
				return err
			}
			if live >= int64(orgCap) {
				return ErrChainCapReached
			}
		}
		// A device that is still bound signs in again in its own slot: that is no new device, even
		// when the identity holds more devices than its quota allows now.
		if input.Quota > 0 && replaced.RowsAffected == 0 {
			var live int64
			if err := tx.Model(&models.ReissueCredential{}).
				Where("end_user_id = ? AND revoked_at IS NULL AND expires_at > ?", input.EndUserID, input.Now).
				Count(&live).Error; err != nil {
				return err
			}
			switch {
			case live > int64(input.Quota), live == int64(input.Quota) && input.Switch == nil:
				return ErrDeviceQuotaFull
			case live == int64(input.Quota):
				charge, evicted, err := switchDevice(tx, input, chainID)
				if err != nil {
					return err
				}
				issued.Charge, issued.EvictedChainID = charge, evicted
				if err := queueDeviceReboundInTx(tx, input.App.AppID, input.EndUserID, evicted, device.DeviceID, input.Now); err != nil {
					return err
				}
			}
		}
		issued.Chain = models.ReissueCredential{
			ChainID: chainID, EndUserID: input.EndUserID, AppID: input.App.AppID, DeviceID: device.DeviceID,
			DeviceLabel:  CleanDeviceLabel(input.DeviceLabel),
			ReissueKeyID: keyID, ReissueKey: sealed, Generation: 1,
			CreatedAt: input.Now, ExpiresAt: input.Now.Add(JitteredTTL(ReissueTTLFor(input.App))),
		}
		if err := tx.Create(&issued.Chain).Error; err != nil {
			return err
		}
		if input.Organization == nil {
			return nil
		}
		return followSeatGrantTx(tx, input.EndUserID, device.DeviceID, chainID, input.Now)
	})
	if err != nil {
		return nil, err
	}
	return issued, nil
}

// CleanDeviceLabel makes a reported device name safe to show: invalid bytes, control and format
// characters (which can reorder or hide text on screen) and surrounding spaces go, and the rest
// is cut to DeviceLabelMaxRunes characters.
func CleanDeviceLabel(label string) string {
	label = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(label, ""))
	label = strings.TrimSpace(label)
	if runes := []rune(label); len(runes) > DeviceLabelMaxRunes {
		label = strings.TrimSpace(string(runes[:DeviceLabelMaxRunes]))
	}
	return label
}

// deviceForFingerprint returns the device with the fingerprint, creating it on first sight.
func deviceForFingerprint(tx *gorm.DB, fingerprint string, now time.Time) (*models.Device, error) {
	device := models.Device{DeviceID: uuid.NewString(), FingerprintHash: fingerprint, FirstSeenAt: now}
	// A concurrent first sighting inserts the same fingerprint; the loser reads the winner's row.
	if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "fingerprint_hash"}}, DoNothing: true}).
		Create(&device).Error; err != nil {
		return nil, err
	}
	// Read into a fresh value: GORM would add the attempted primary key to the lookup.
	var stored models.Device
	if err := tx.Where("fingerprint_hash = ?", fingerprint).Take(&stored).Error; err != nil {
		return nil, err
	}
	return &stored, nil
}

// LiveChains returns the identity's chains that can still rebuild sessions, oldest first.
func (s *DeviceChainService) LiveChains(endUserID string, now time.Time) ([]models.ReissueCredential, error) {
	var chains []models.ReissueCredential
	err := s.db.Where("end_user_id = ? AND revoked_at IS NULL AND expires_at > ?", endUserID, now).
		Order("created_at ASC").Order("chain_id ASC").Find(&chains).Error
	return chains, err
}

// CountLiveChains returns how many device slots the identity holds at now.
func (s *DeviceChainService) CountLiveChains(endUserID string, now time.Time) (int64, error) {
	var count int64
	err := s.db.Model(&models.ReissueCredential{}).
		Where("end_user_id = ? AND revoked_at IS NULL AND expires_at > ?", endUserID, now).Count(&count).Error
	return count, err
}

// FindByKeyID returns the live chain whose current key has the ID, with the plaintext key. An ID
// of a replaced key of a live chain returns *StaleReissueKeyError; anything else returns
// ErrReissueKeyUnknown or ErrChainGone.
func (s *DeviceChainService) FindByKeyID(keyID string, now time.Time) (*models.ReissueCredential, []byte, error) {
	var chain models.ReissueCredential
	err := s.db.Where("reissue_key_id = ?", keyID).Take(&chain).Error
	switch {
	case err == nil:
		if !chain.Live(now) {
			return nil, nil, ErrChainGone
		}
		key, err := openReissueKey(chain.ReissueKey)
		if err != nil {
			return nil, nil, err
		}
		return &chain, key, nil
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil, err
	}
	var stale staleReissueKey
	if err := core.CacheGet(staleReissueKeyCachePrefix+keyID, &stale); err != nil || stale.ChainID == "" {
		// Without the remembered key the old ID cannot be told apart from a made-up one.
		return nil, nil, ErrReissueKeyUnknown
	}
	key, err := openReissueKey(stale.SealedKey)
	if err != nil {
		return nil, nil, err
	}
	return nil, nil, &StaleReissueKeyError{ChainID: stale.ChainID, Generation: stale.Generation, Key: key}
}

// RotateChain replaces the key of a live chain that is still at generation. The replaced key is
// remembered in the cache until the chain expires, so a later reuse of it can be proven.
func (s *DeviceChainService) RotateChain(chainID string, generation int64, now time.Time) (*IssuedChain, error) {
	var chain models.ReissueCredential
	if err := s.db.Where("chain_id = ?", chainID).Take(&chain).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrChainGone
		}
		return nil, err
	}
	if !chain.Live(now) {
		return nil, ErrChainGone
	}
	if chain.Generation != generation {
		return nil, ErrChainMoved
	}
	key, keyID, sealed, err := newReissueKey()
	if err != nil {
		return nil, err
	}
	result := s.db.Model(&models.ReissueCredential{}).
		Where("chain_id = ? AND generation = ? AND revoked_at IS NULL", chainID, generation).
		Updates(map[string]any{"reissue_key_id": keyID, "reissue_key": sealed, "generation": generation + 1})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrChainMoved
	}
	remember := staleReissueKey{ChainID: chainID, Generation: generation, SealedKey: chain.ReissueKey}
	if err := core.CacheSet(staleReissueKeyCachePrefix+chain.ReissueKeyID, remember, chain.ExpiresAt.Sub(now)); err != nil && kit.Logger != nil {
		// Losing it only means a later reuse of the old key reads as unknown instead of as theft.
		kit.Logger.Warn("failed to remember a replaced reissue key")
	}
	chain.ReissueKeyID, chain.ReissueKey, chain.Generation = keyID, sealed, generation+1
	return &IssuedChain{Chain: chain, ReissueKey: key}, nil
}

// RevokeChain ends one chain at now, with the seat grant it held; revoking an ended chain is a
// no-op.
func (s *DeviceChainService) RevokeChain(chainID string, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return revokeChainInTx(tx, chainID, now)
	})
}

// PurgeStaleChains removes expired or long-revoked device chains older than cutoff so the table
// stays bounded over long-running deployments.
func (s *DeviceChainService) PurgeStaleChains(cutoff time.Time) (int64, error) {
	result := s.db.Where("expires_at < ? OR (revoked_at IS NOT NULL AND revoked_at < ?)", cutoff, cutoff).
		Delete(&models.ReissueCredential{})
	return result.RowsAffected, result.Error
}

func revokeChainInTx(tx *gorm.DB, chainID string, now time.Time) error {
	if err := tx.Model(&models.SeatGrant{}).Where("chain_id = ? AND revoked_at IS NULL", chainID).Update("revoked_at", now).Error; err != nil {
		return err
	}
	return tx.Model(&models.ReissueCredential{}).
		Where("chain_id = ? AND revoked_at IS NULL", chainID).Update("revoked_at", now).Error
}

// AbandonChain ends a chain that never served a session because the sign-in failed after opening
// it. A seat grant that followed it stays in effect, so the machine's next chain takes it again.
func (s *DeviceChainService) AbandonChain(chainID string, now time.Time) error {
	return s.db.Model(&models.ReissueCredential{}).
		Where("chain_id = ? AND revoked_at IS NULL", chainID).Update("revoked_at", now).Error
}

// RevokeLineChains ends every live chain of a line at now and returns how many it ended. Closing
// a line does this, or a terminal could rebuild its session with the old chain once the line
// opens again. Seat grants stay: once the line opens, a machine's new chain takes its grant back.
func (s *DeviceChainService) RevokeLineChains(appID string, now time.Time) (int64, error) {
	result := s.db.Model(&models.ReissueCredential{}).
		Where("app_id = ? AND revoked_at IS NULL", appID).Update("revoked_at", now)
	return result.RowsAffected, result.Error
}

// RevokeEndUserChains ends every chain of an identity at now and returns how many it ended.
func (s *DeviceChainService) RevokeEndUserChains(appID, endUserID string, now time.Time) (int64, error) {
	return revokeEndUserChainsTx(s.db, appID, endUserID, now)
}

// revokeEndUserChainsTx ends every chain of an identity with the seat grants they held.
func revokeEndUserChainsTx(tx *gorm.DB, appID, endUserID string, now time.Time) (int64, error) {
	chains := tx.Model(&models.ReissueCredential{}).Select("chain_id").
		Where("app_id = ? AND end_user_id = ? AND revoked_at IS NULL", appID, endUserID)
	if err := revokeChainGrantsTx(tx, chains, now); err != nil {
		return 0, err
	}
	result := tx.Model(&models.ReissueCredential{}).
		Where("app_id = ? AND end_user_id = ? AND revoked_at IS NULL", appID, endUserID).Update("revoked_at", now)
	return result.RowsAffected, result.Error
}

// RevokeOldestChain ends the identity's oldest live chain, freeing one device slot, and returns
// it. It returns ErrChainGone when the identity has no live chain.
func (s *DeviceChainService) RevokeOldestChain(endUserID string, now time.Time) (*models.ReissueCredential, error) {
	chains, err := s.LiveChains(endUserID, now)
	if err != nil {
		return nil, err
	}
	if len(chains) == 0 {
		return nil, ErrChainGone
	}
	oldest := chains[0]
	if err := s.RevokeChain(oldest.ChainID, now); err != nil {
		return nil, err
	}
	revoked := now
	oldest.RevokedAt = &revoked
	return &oldest, nil
}

// newReissueKey returns a fresh key, its ID and its sealed form.
func newReissueKey() (key []byte, keyID, sealed string, err error) {
	key = make([]byte, ReissueKeySize)
	if _, err = rand.Read(key); err != nil {
		return nil, "", "", err
	}
	sealed, err = kit.EncryptKey(base64.StdEncoding.EncodeToString(key))
	if err != nil {
		return nil, "", "", err
	}
	return key, uuid.NewString(), sealed, nil
}

func openReissueKey(sealed string) ([]byte, error) {
	encoded, err := kit.DecryptKey(sealed)
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != ReissueKeySize {
		return nil, fmt.Errorf("stored reissue key is corrupt")
	}
	return key, nil
}
