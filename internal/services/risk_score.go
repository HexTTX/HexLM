package services

import (
	"errors"
	"math"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// scoredSignals are the signals the trust score counts; the protocol anomaly ones are judged by
// their own rule and take nothing off.
var scoredSignals = []string{
	models.SignalConcurrentDevice, models.SignalReqPattern, models.SignalGeoJump, models.SignalLinkDensity, models.SignalPaymentRisk,
}

// Enforcement tiers a falling score passes through.
const (
	tierNone = iota
	tierNotify
	tierRestrict
	tierDrop
)

// scoreCyclePage bounds the identities one cycle query reads.
const scoreCyclePage = 500

// ScoredSignal is one signal with what it still takes off the score.
type ScoredSignal struct {
	SignalID   string    `json:"signal_id"`
	Type       string    `json:"type"`
	OccurredAt time.Time `json:"occurred_at"`
	Deducted   int       `json:"deducted"`
}

// TrustScore is an identity's trust score now: where its kind starts, less what its signals of the
// decay window still take off; and the tag those signals point to, empty when nothing is off.
type TrustScore struct {
	Score   int            `json:"score"`
	Tag     string         `json:"tag"`
	Signals []ScoredSignal `json:"signals"`
}

func signalDeduction(table config.RiskScoreConfig, signalType string) int {
	switch signalType {
	case models.SignalConcurrentDevice:
		return table.ConcurrentDevice
	case models.SignalReqPattern:
		return table.ReqPattern
	case models.SignalGeoJump:
		return table.GeoJump
	case models.SignalLinkDensity:
		return table.LinkDensity
	case models.SignalPaymentRisk:
		return table.PaymentRisk
	}
	return 0
}

// scoreStart is where an identity's score starts: accounts, third-party and enterprise identities
// highest, then hardware keys and cards, and free trials lowest.
func scoreStart(table config.RiskScoreConfig, identity *Identity) int {
	switch {
	case identity.Credential.OrganizationID != nil:
		return table.StartAccount
	case identity.Entitlement.TrialGrant:
		return table.StartTrial
	case identity.EndUser.Mode == models.EndUserModeHardKey:
		return table.StartHardKey
	case identity.EndUser.Mode == models.EndUserModeOneCard:
		return table.StartOneCard
	}
	return table.StartAccount
}

// trustScore works the score out from its start and the identity's signals not overturned. Each
// deduction wears off in a straight line over the decay; the request pattern taking off more than
// all the rest together makes the tag machine traffic, anything else over-quota use.
func trustScore(start int, signals []models.RiskSignal, now time.Time) TrustScore {
	table, decay := config.GetRiskScore(), config.GetRiskTrustDecay()
	result := TrustScore{Signals: []ScoredSignal{}}
	total, bot := 0.0, 0.0
	for _, signal := range signals {
		weight := 1 - float64(now.Sub(signal.OccurredAt))/float64(decay)
		deduction := float64(signalDeduction(table, signal.SignalType))
		if signal.OverturnedAt != nil || weight <= 0 || deduction == 0 {
			continue
		}
		off := deduction * min(weight, 1)
		total += off
		if signal.SignalType == models.SignalReqPattern {
			bot += off
		}
		result.Signals = append(result.Signals, ScoredSignal{SignalID: signal.SignalID, Type: signal.SignalType, OccurredAt: signal.OccurredAt, Deducted: int(math.Ceil(off))})
	}
	result.Score = max(min(int(math.Round(float64(start)-total)), 100), 0)
	switch {
	case total == 0:
	case bot > total-bot:
		result.Tag = models.EnforceTagBotTraffic
	default:
		result.Tag = models.EnforceTagQuotaAbuse
	}
	return result
}

// scoreTier is the enforcement tier a score falls in on a line of the given risk level: a relaxed
// line moves the three lines down, a strict one up.
func scoreTier(score int, riskLevel string) int {
	table := config.GetRiskScore()
	shift := 0
	switch riskLevel {
	case "relaxed":
		shift = -table.LevelShift
	case "strict":
		shift = table.LevelShift
	}
	switch {
	case score < table.DropBelow+shift:
		return tierDrop
	case score < table.RestrictBelow+shift:
		return tierRestrict
	case score < table.NotifyBelow+shift:
		return tierNotify
	}
	return tierNone
}

func actionTier(action string) int {
	switch action {
	case models.EnforceNotify:
		return tierNotify
	case models.EnforceRestrictDevice, models.EnforceThrottle:
		return tierRestrict
	case models.EnforceDrop:
		return tierDrop
	}
	return tierNone
}

// tierAction is what a tier does under a tag: a notice, then fewer free switches or, for machine
// traffic, a slower rate, then a disconnect.
func tierAction(tier int, tag string) string {
	switch tier {
	case tierNotify:
		return models.EnforceNotify
	case tierRestrict:
		if tag == models.EnforceTagBotTraffic {
			return models.EnforceThrottle
		}
		return models.EnforceRestrictDevice
	}
	return models.EnforceDrop
}

func (s *RiskService) scoreSignals(appID, endUserID string, now time.Time) ([]models.RiskSignal, error) {
	since, at := instantCondition(s.db, "occurred_at", ">", now.Add(-config.GetRiskTrustDecay()))
	var signals []models.RiskSignal
	err := s.db.Where("app_id = ? AND end_user_id = ? AND signal_type IN ? AND overturned_at IS NULL", appID, endUserID, scoredSignals).
		Where(since, at).Order("occurred_at DESC").Find(&signals).Error
	return signals, err
}

// TrustScoreOf works an identity's trust score out now, for the owner's page.
func (s *RiskService) TrustScoreOf(appID, endUserID string, now time.Time) (*TrustScore, error) {
	identity, err := NewIdentityService(s.db).Get(appID, endUserID)
	if err != nil {
		return nil, err
	}
	signals, err := s.scoreSignals(appID, endUserID, now)
	if err != nil {
		return nil, err
	}
	score := trustScore(scoreStart(config.GetRiskScore(), identity), signals, now)
	return &score, nil
}

// RunScoreCycle works the scores of the identities with signals in the decay window out again and
// enforces each one that fell into a heavier tier than what already runs on it.
// Enterprise identities are scored but never enforced on here: their seats bound them instead.
func (s *RiskService) RunScoreCycle(now time.Time) (int, error) {
	since, at := instantCondition(s.db, "occurred_at", ">", now.Add(-config.GetRiskTrustDecay()))
	levels := map[string]string{}
	written, after := 0, ""
	for {
		var owners []string
		if err := s.db.Model(&models.RiskSignal{}).Distinct("end_user_id").
			Where("end_user_id IS NOT NULL AND end_user_id > ? AND signal_type IN ? AND overturned_at IS NULL", after, scoredSignals).
			Where(since, at).Order("end_user_id").Limit(scoreCyclePage).Pluck("end_user_id", &owners).Error; err != nil {
			return written, err
		}
		for _, endUserID := range owners {
			done, err := s.scoreOne(endUserID, levels, now)
			if err != nil {
				return written, err
			}
			if done {
				written++
			}
		}
		if len(owners) < scoreCyclePage {
			return written, nil
		}
		after = owners[len(owners)-1]
	}
}

func (s *RiskService) scoreOne(endUserID string, levels map[string]string, now time.Time) (bool, error) {
	var endUser models.EndUser
	err := s.db.Select("end_user_id", "app_id").Where("end_user_id = ?", endUserID).Take(&endUser).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	appID := endUser.AppID
	identity, err := NewIdentityService(s.db).Get(appID, endUserID)
	if errors.Is(err, ErrEndUserNotFound) {
		return false, nil
	}
	if err != nil || identity.Credential.OrganizationID != nil {
		return false, err
	}
	level, ok := levels[appID]
	if !ok {
		var app models.App
		if err := s.db.Select("app_id", "risk_level").Where("app_id = ?", appID).Take(&app).Error; err != nil {
			return false, err
		}
		level, levels[appID] = app.RiskLevel, app.RiskLevel
	}
	signals, err := s.scoreSignals(appID, endUserID, now)
	if err != nil {
		return false, err
	}
	score := trustScore(scoreStart(config.GetRiskScore(), identity), signals, now)
	tier := scoreTier(score.Score, level)
	if tier == tierNone {
		return false, nil
	}
	var running []models.EnforcementRecord
	if err := s.db.Select("action").Where("app_id = ? AND end_user_id = ? AND status = ? AND triggered_by_tag IN ?",
		appID, endUserID, models.EnforceStatusActive, []string{models.EnforceTagQuotaAbuse, models.EnforceTagBotTraffic}).
		Find(&running).Error; err != nil {
		return false, err
	}
	for _, record := range running {
		if actionTier(record.Action) >= tier {
			return false, nil
		}
	}
	return true, s.enforceScore(appID, endUserID, tierAction(tier, score.Tag), score.Tag, now)
}

// enforceScore writes the enforcement of a tier, tells the identity, and brings its live sessions
// in line: slower under a Throttle, ended under a Drop.
func (s *RiskService) enforceScore(appID, endUserID, action, tag string, now time.Time) error {
	owner := endUserID
	expires := now.Add(config.GetRiskEnforceTTL(action))
	record := &models.EnforcementRecord{
		RecordID: uuid.NewString(), EndUserID: &owner, AppID: appID, Action: action, TriggeredByTag: tag,
		OccurredAt: now, ExpiresAt: &expires, Status: models.EnforceStatusActive,
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error { return createEnforcementInTx(tx, record) }); err != nil {
		return err
	}
	switch action {
	case models.EnforceThrottle:
		termsession.Default().SetThrottled(appID, endUserID, true)
	case models.EnforceDrop:
		// The terminal is told when the Drop runs out, as a first authentication would be.
		termsession.Default().EndWithRetry(termsession.Match{AppIDs: []string{appID}, EndUserID: endUserID}, termsession.EndDropped, expires, now)
	}
	if err := s.notice(record, now); err != nil && kit.Logger != nil {
		kit.Logger.Warn("enforcement notice could not be queued", zap.String("record_id", record.RecordID), zap.Error(err))
	}
	return nil
}

// RunningDrop returns the Drop that runs on the identity at now, or nil.
func (s *RiskService) RunningDrop(appID, endUserID string, now time.Time) (*models.EnforcementRecord, error) {
	var record models.EnforcementRecord
	open, at := instantCondition(s.db, "expires_at", ">", now)
	err := s.db.Where("app_id = ? AND end_user_id = ? AND action = ? AND status = ?", appID, endUserID, models.EnforceDrop, models.EnforceStatusActive).
		Where(open, at).Order("expires_at DESC").Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &record, err
}
