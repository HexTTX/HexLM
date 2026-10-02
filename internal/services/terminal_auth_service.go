package services

import (
	"context"
	"errors"
	"slices"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrBootNonceSeen is an inner nonce a passed first authentication of the line already used.
var ErrBootNonceSeen = errors.New("first authentication nonce already used")

// ErrTerminalLineUnknown is a bootstrap frame naming a line or version that does not exist, or a
// version of another line. The two are one error, so the answer does not tell which lines exist.
var ErrTerminalLineUnknown = errors.New("terminal line or version unknown")

// LoadTerminalApp loads the line a session belongs to.
func LoadTerminalApp(db *gorm.DB, appID string) (*models.App, error) {
	var app models.App
	if err := selectServiceDB(db).Where("app_id = ?", appID).Take(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTerminalLineUnknown
		}
		return nil, err
	}
	return &app, nil
}

// LoadTerminalLine loads the line and the version a bootstrap frame names.
func LoadTerminalLine(db *gorm.DB, appID, versionID string) (*models.App, *models.Version, error) {
	db = selectServiceDB(db)
	var app models.App
	if err := db.Where("app_id = ?", appID).Take(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrTerminalLineUnknown
		}
		return nil, nil, err
	}
	var version models.Version
	if err := db.Where("version_id = ? AND app_id = ?", versionID, appID).Take(&version).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrTerminalLineUnknown
		}
		return nil, nil, err
	}
	return &app, &version, nil
}

// BootNonceService keeps the replay record of first authentication.
type BootNonceService struct {
	db *gorm.DB
}

// NewBootNonceService creates the record store; tests may inject the DB.
func NewBootNonceService(db ...*gorm.DB) *BootNonceService {
	return &BootNonceService{db: selectServiceDB(db...)}
}

// WithContext returns an immutable request-scoped service instance.
func (s *BootNonceService) WithContext(ctx context.Context) *BootNonceService {
	if ctx == nil {
		return s
	}
	return &BootNonceService{db: s.db.WithContext(ctx)}
}

// Seen reports whether a first authentication of the line already passed with this nonce hash.
func (s *BootNonceService) Seen(appID, nonceHash string) (bool, error) {
	var count int64
	err := s.db.Model(&models.BootNonce{}).Where("app_id = ? AND nonce_hash = ?", appID, nonceHash).Count(&count).Error
	return count > 0, err
}

// Record remembers a passed first authentication. It returns ErrBootNonceSeen when another
// request recorded the same nonce first.
func (s *BootNonceService) Record(appID, nonceHash string, now time.Time) error {
	row := models.BootNonce{AppID: appID, NonceHash: nonceHash, CreatedAt: now}
	result := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrBootNonceSeen
	}
	return nil
}

// Purge drops the rows recorded before cutoff and returns how many it dropped.
func (s *BootNonceService) Purge(cutoff time.Time) (int64, error) {
	result := s.db.Where("created_at < ?", cutoff).Delete(&models.BootNonce{})
	return result.RowsAffected, result.Error
}

// RecordLoginLog writes one row of the login log. The row must never carry a password or a card
// number.
func RecordLoginLog(db *gorm.DB, entry models.LoginLog) error {
	return selectServiceDB(db).Create(&entry).Error
}

// TerminalRights is what an identity holds as its terminal is shown at sign-in, and the quota
// bonuses of the edition in effect.
type TerminalRights struct {
	// TimeBilled tells which half applies: tier and expiry on a time-billed line, coins otherwise.
	TimeBilled bool
	ActiveTier string
	ExpiresAt  *time.Time
	// TimeValid tells whether the time counts on a time-billed line: not while frozen or expired.
	TimeValid bool
	// FreezeUntil is set while a freeze runs.
	FreezeUntil *time.Time
	CoinBalance int64
	// Personal identities carry a level; enterprise identities do not.
	Personal    bool
	Level       int
	LevelPoints int64
	FeatCodes   []string
	// EditionCode and EditionName name the edition in effect; both are empty on the main line.
	EditionCode string
	EditionName string
	// DeviceBonus and SessionBonus are added to the line's device and session quotas,
	// RebindBonus to its free device switches per period.
	DeviceBonus  int
	SessionBonus int
	RebindBonus  int
}

// TerminalRightsFor works out what the identity holds on its line at now. The feature set joins
// the features bought outright, the main line's features, those of the edition in effect and of
// every edition below it, and on a time-billed line the bundle of the identity's TIME tier. On a
// time-billed line the edition and the bundle count only while the time runs and is not frozen; a
// coin line's edition is bought outright. An edition that no longer exists counts as the main line.
func (s *LinePolicyService) TerminalRightsFor(app *models.App, identity *Identity, now time.Time) (*TerminalRights, error) {
	if identity.Credential.OrganizationID != nil {
		return s.enterpriseRights(app, identity, now)
	}
	entitlement := &identity.Entitlement
	rights := &TerminalRights{
		TimeBilled: app.BillingMode != models.BillingModePoints,
		Personal:   true,
	}
	if rights.TimeBilled {
		rights.ActiveTier, rights.ExpiresAt = entitlement.ActiveTier, entitlement.ExpiresAt
		rights.TimeValid = EntitlementTimeActive(entitlement, now)
		if entitlementFrozen(entitlement, now) {
			rights.FreezeUntil = entitlement.FreezeUntil
		}
	} else {
		rights.CoinBalance = entitlement.CoinBalance
	}
	if rights.Personal {
		rights.Level, rights.LevelPoints = identity.EndUser.Level, identity.EndUser.LevelPoints
	}

	features := splitFeatCodes(entitlement.FeatCodes)
	var base models.EditionBase
	err := s.db.Where("app_id = ?", app.AppID).Take(&base).Error
	switch {
	case err == nil:
		features = append(features, splitFeatCodes(base.FeatCodes)...)
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return nil, err
	}
	if id := entitlement.ActiveEditionID; id != nil && *id != "" && (!rights.TimeBilled || EntitlementTimeActive(entitlement, now)) {
		var active models.Edition
		err := s.db.Where("app_id = ? AND edition_id = ?", app.AppID, *id).Take(&active).Error
		switch {
		case err == nil:
			var editions []models.Edition
			if err := s.db.Where("app_id = ? AND edition_rank <= ?", app.AppID, active.Rank).Find(&editions).Error; err != nil {
				return nil, err
			}
			for _, edition := range editions {
				features = append(features, splitFeatCodes(edition.FeatCodes)...)
			}
			rights.DeviceBonus, rights.SessionBonus, rights.RebindBonus = active.DeviceBonus, active.SessionBonus, active.RebindBonus
			rights.EditionCode, rights.EditionName = active.Code, active.Name
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return nil, err
		}
	}
	// The tier bundle comes with the subscription: only while the time runs and is not frozen.
	if rights.TimeBilled && rights.TimeValid {
		bundled, err := TierFeatureCodes(s.db, app.AppID, entitlement.ActiveTier)
		if err != nil {
			return nil, err
		}
		features = append(features, bundled...)
	}
	slices.Sort(features)
	rights.FeatCodes = slices.Compact(features)
	return rights, nil
}

// enterpriseRights works out what an enterprise identity holds: its time is its organization's
// end date on every line, coin lines included, since a shared credential has no time or coins of
// its own; an organization without an end date never runs out. Features are the main line's.
func (s *LinePolicyService) enterpriseRights(app *models.App, identity *Identity, now time.Time) (*TerminalRights, error) {
	rights := &TerminalRights{TimeBilled: true}
	org, err := NewOrganizationService(s.db).ForCredential(app.AppID, &identity.Credential)
	switch {
	case err == nil:
		rights.ExpiresAt = org.ExpiresAt
		rights.TimeValid = org.ExpiresAt == nil || org.ExpiresAt.After(now)
		if org.ExpiresAt == nil {
			rights.ActiveTier = models.TimeTierLife
		}
	case !errors.Is(err, ErrOrganizationNotFound):
		return nil, err
	}
	var base models.EditionBase
	err = s.db.Where("app_id = ?", app.AppID).Take(&base).Error
	switch {
	case err == nil:
		features := splitFeatCodes(base.FeatCodes)
		slices.Sort(features)
		rights.FeatCodes = slices.Compact(features)
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return nil, err
	}
	return rights, nil
}
