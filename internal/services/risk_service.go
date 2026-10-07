package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// priorOffenceWindow is how far back an earlier protocol anomaly turns a new one into a repeat.
const priorOffenceWindow = time.Duration(config.MinRiskSignalRetentionDays) * 24 * time.Hour

// stepDownBatch bounds the records one step-down query reads.
const stepDownBatch = 200

// maxReportedPinBytes is the width of risk_signals.reported_pin.
const maxReportedPinBytes = 128

// Errors of releasing an enforcement record.
var (
	ErrEnforcementNotFound      = errors.New("enforcement record not found")
	ErrEnforcementNotReleasable = errors.New("enforcement record is not running or is not released here")
)

// RiskService applies the risk engine's deterministic rules and keeps enforcement moving: it
// judges protocol anomaly streaks, restricts the users of revoked rebind cards, steps records
// down when their time runs out, and ends the records an owner releases.
type RiskService struct {
	db *gorm.DB
}

// NewRiskService creates a risk service. A DB may be injected for tests.
func NewRiskService(db ...*gorm.DB) *RiskService {
	return &RiskService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *RiskService) WithContext(ctx context.Context) *RiskService {
	if ctx == nil {
		return s
	}
	return &RiskService{db: s.db.WithContext(ctx)}
}

// FailStreak implements termserver.RiskSink. The judgment outlives the request that completed
// the streak, so it does not take the request's cancellation.
func (s *RiskService) FailStreak(ctx context.Context, session termsession.Session, now time.Time) {
	service := s.WithContext(context.WithoutCancel(ctx))
	var err error
	if session.OrganizationID != "" {
		_, err = service.ApplyChainFailStreak(session.AppID, session.EndUserID, session.ChainID, now)
	} else {
		_, err = service.ApplyFailStreak(session.AppID, session.EndUserID, now)
	}
	if err != nil && kit.Logger != nil {
		kit.Logger.Warn("protocol anomaly could not be enforced",
			zap.String("app_id", session.AppID), zap.String("end_user_id", session.EndUserID), zap.Error(err))
	}
}

// ApplyFailStreak judges one protocol anomaly streak of an identity. It writes a FailStreak signal
// and a RestrictDevice that runs restrict_hours, which the identity is told about; when the
// identity already had a protocol anomaly in the last seven days, whatever became of it, the
// enforcement is a Revoke instead: every device chain is taken back and every session ends, and
// signing in again with the credential still works. A Revoke that is still running is applied
// again rather than stacked. An identity that no longer exists yields nil and no error.
func (s *RiskService) ApplyFailStreak(appID, endUserID string, now time.Time) (*models.EnforcementRecord, error) {
	var record *models.EnforcementRecord
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := getEndUserInTx(tx, appID, endUserID); err != nil {
			return err
		}
		var running models.EnforcementRecord
		err := tx.Where("app_id = ? AND end_user_id = ? AND action = ? AND triggered_by_tag = ? AND status = ?",
			appID, endUserID, models.EnforceRevoke, models.EnforceTagProtocolAnomaly, models.EnforceStatusActive).
			Order("occurred_at DESC").Take(&running).Error
		switch {
		case err == nil:
			record = &running
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		default:
			var prior int64
			if err := tx.Model(&models.EnforcementRecord{}).
				Where("app_id = ? AND end_user_id = ? AND triggered_by_tag = ? AND occurred_at > ?",
					appID, endUserID, models.EnforceTagProtocolAnomaly, now.Add(-priorOffenceWindow)).
				Count(&prior).Error; err != nil {
				return err
			}
			owner := endUserID
			record = &models.EnforcementRecord{
				RecordID: uuid.NewString(), EndUserID: &owner, AppID: appID, Action: models.EnforceRevoke,
				TriggeredByTag: models.EnforceTagProtocolAnomaly, OccurredAt: now, Status: models.EnforceStatusActive,
			}
			if prior == 0 {
				expires := now.Add(config.GetRiskEnforceTTL(models.EnforceRestrictDevice))
				record.Action, record.ExpiresAt = models.EnforceRestrictDevice, &expires
			}
			if err := createEnforcementInTx(tx, record); err != nil {
				return err
			}
		}
		if record.Action != models.EnforceRevoke {
			return nil
		}
		_, err = revokeEndUserChainsTx(tx, appID, endUserID, now)
		return err
	})
	if errors.Is(err, ErrEndUserNotFound) {
		return nil, nil
	}
	s.recordSignal(models.RiskSignal{AppID: appID, SignalType: models.SignalFailStreak, EndUserID: &endUserID, OccurredAt: now})
	if err != nil {
		return nil, err
	}
	switch record.Action {
	case models.EnforceRevoke:
		termsession.Default().End(termsession.Match{AppIDs: []string{appID}, EndUserID: endUserID}, termsession.EndDisconnected, now)
	case models.EnforceRestrictDevice:
		if err := s.notice(record, now); err != nil && kit.Logger != nil {
			kit.Logger.Warn("enforcement notice could not be queued", zap.String("record_id", record.RecordID), zap.Error(err))
		}
	}
	return record, nil
}

// ApplyChainFailStreak judges a protocol anomaly streak of an enterprise machine. A shared
// credential stands for a whole room of machines, so only the one that misbehaved is acted on:
// its chain is revoked with its seat grant and its session ends, and the admin has to put it back
// on the list. The record is written already expired, since the act is over and nothing runs on;
// a restriction of free switches would mean nothing to an enterprise identity.
func (s *RiskService) ApplyChainFailStreak(appID, endUserID, chainID string, now time.Time) (*models.EnforcementRecord, error) {
	owner := endUserID
	record := &models.EnforcementRecord{
		RecordID: uuid.NewString(), EndUserID: &owner, AppID: appID, Action: models.EnforceRevoke,
		TriggeredByTag: models.EnforceTagProtocolAnomaly, OccurredAt: now, ExpiresAt: &now, Status: models.EnforceStatusExpired,
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := getEndUserInTx(tx, appID, endUserID); err != nil {
			return err
		}
		if err := createEnforcementInTx(tx, record); err != nil {
			return err
		}
		return revokeChainInTx(tx, chainID, now)
	})
	if errors.Is(err, ErrEndUserNotFound) {
		return nil, nil
	}
	s.recordSignal(models.RiskSignal{AppID: appID, SignalType: models.SignalFailStreak, EndUserID: &endUserID, OccurredAt: now})
	if err != nil {
		return nil, err
	}
	termsession.Default().End(termsession.Match{ChainID: chainID}, termsession.EndDisconnected, now)
	return record, nil
}

// notice queues the enforcement notice of a running risk enforcement: mandatory, keyed by the
// moment the enforcement took effect, in the owner's words or the neutral default, with what the
// enforcement does filled in.
func (s *RiskService) notice(record *models.EnforcementRecord, now time.Time) error {
	if record.EndUserID == nil || record.ExpiresAt == nil {
		return nil
	}
	content, style := DefaultEnforceNoticeText, uint32(0)
	var text models.ReachSceneText
	err := s.db.Where("app_id = ? AND scene = ? AND variant = ''", record.AppID, models.PushSceneEnforceNotice).Take(&text).Error
	switch {
	case err == nil && strings.TrimSpace(text.Content) != "":
		content, style = text.Content, text.StyleID
	case err != nil && !errors.Is(err, gorm.ErrRecordNotFound):
		return err
	}
	occurred := record.OccurredAt
	_, err = NewPushService(s.db).Enqueue(PushInput{
		AppID: record.AppID, EndUserID: *record.EndUserID, Priority: models.PushPriorityMandatory, StyleID: style,
		Content: strings.ReplaceAll(RenderSceneText(content, *record.ExpiresAt, now), PlaceholderAction, enforceActionWords[record.Action]), Scene: models.PushSceneEnforceNotice,
		SceneKey: &occurred, RecordID: &record.RecordID, Now: now,
	})
	var skipped *PushSkipError
	if errors.As(err, &skipped) {
		return nil
	}
	return err
}

// restrictForRebindTx stops the free device switches of the identity that used a rebind card now
// revoked or refunded: a RestrictDevice with no expiry and no notice, until the owner releases it,
// recorded under tag (CardRevoke or RefundReclaim). It reports whether it wrote one; an identity
// already so restricted for the same cause, or erased, gets none.
func restrictForRebindTx(tx *gorm.DB, appID, endUserID, tag string, now time.Time) (bool, error) {
	if _, err := getEndUserInTx(tx, appID, endUserID); err != nil {
		if errors.Is(err, ErrEndUserNotFound) {
			return false, nil
		}
		return false, err
	}
	var running int64
	if err := tx.Model(&models.EnforcementRecord{}).
		Where("app_id = ? AND end_user_id = ? AND action = ? AND triggered_by_tag = ? AND status = ?",
			appID, endUserID, models.EnforceRestrictDevice, tag, models.EnforceStatusActive).
		Count(&running).Error; err != nil {
		return false, err
	}
	if running > 0 {
		return false, nil
	}
	owner := endUserID
	return true, createEnforcementInTx(tx, &models.EnforcementRecord{
		RecordID: uuid.NewString(), EndUserID: &owner, AppID: appID, Action: models.EnforceRestrictDevice,
		TriggeredByTag: tag, OccurredAt: now, Status: models.EnforceStatusActive,
	})
}

// RecordPinMismatch keeps the certificate pin a client reported instead of the line's, for the
// identity it signed in as.
func (s *RiskService) RecordPinMismatch(appID, endUserID, pin string, now time.Time) {
	if len(pin) > maxReportedPinBytes {
		pin = pin[:maxReportedPinBytes]
	}
	s.recordSignal(models.RiskSignal{AppID: appID, SignalType: models.SignalPinMismatch, EndUserID: &endUserID, OccurredAt: now, ReportedPin: &pin})
}

// recordSignal hands a signal to the background writer, or writes it here when the writer is not
// running or its queue is full.
func (s *RiskService) recordSignal(signal models.RiskSignal) {
	signal.SignalID = uuid.NewString()
	if riskSignals.offer(signal) {
		return
	}
	if err := s.db.Create(&signal).Error; err != nil && kit.Logger != nil {
		kit.Logger.Warn("risk signal could not be written", zap.String("type", signal.SignalType), zap.Error(err))
	}
}

// Throttled reports whether a Throttle enforcement runs on the identity at now.
func (s *RiskService) Throttled(appID, endUserID string, now time.Time) (bool, error) {
	return runningEnforcement(s.db, appID, endUserID, models.EnforceThrottle, now)
}

// RestrictsFreeSwitch reports whether a RestrictDevice enforcement runs on the identity at now.
func (s *RiskService) RestrictsFreeSwitch(appID, endUserID string, now time.Time) (bool, error) {
	return runningEnforcement(s.db, appID, endUserID, models.EnforceRestrictDevice, now)
}

func runningEnforcement(db *gorm.DB, appID, endUserID, action string, now time.Time) (bool, error) {
	var count int64
	err := db.Model(&models.EnforcementRecord{}).
		Where("app_id = ? AND end_user_id = ? AND action = ? AND status = ? AND (expires_at IS NULL OR expires_at > ?)",
			appID, endUserID, action, models.EnforceStatusActive, now).
		Limit(1).Count(&count).Error
	return count > 0, err
}

// StepDownResult counts what one step-down pass did.
type StepDownResult struct {
	SteppedDown int
	Expired     int
}

// StepDown moves the records whose time ran out. A RestrictDevice or Drop is marked degraded and
// followed by a Throttle that runs throttle_hours from now; any other record is marked expired.
// Records without an expiry, Revoke and Hold among them, are never picked. Live sessions follow
// the throttle at once, and the notice of a record that ended is withdrawn.
func (s *RiskService) StepDown(now time.Time) (StepDownResult, error) {
	var result StepDownResult
	for {
		var due []models.EnforcementRecord
		if err := s.db.Where("status = ? AND expires_at IS NOT NULL AND expires_at <= ?", models.EnforceStatusActive, now).
			Order("expires_at").Limit(stepDownBatch).Find(&due).Error; err != nil {
			return result, err
		}
		for i := range due {
			stepped, changed, err := s.stepDownOne(&due[i], now)
			if err != nil {
				return result, err
			}
			switch {
			case stepped:
				result.SteppedDown++
			case changed:
				result.Expired++
			}
		}
		if len(due) < stepDownBatch {
			return result, nil
		}
	}
}

// stepDownOne moves one record and reports whether it stepped down to a Throttle and whether it
// changed at all; a record someone else moved first is left alone.
func (s *RiskService) stepDownOne(record *models.EnforcementRecord, now time.Time) (stepped, changed bool, err error) {
	stepsDown := record.Action == models.EnforceRestrictDevice || record.Action == models.EnforceDrop
	next := models.EnforceStatusExpired
	if stepsDown {
		next = models.EnforceStatusDegraded
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		update := tx.Model(&models.EnforcementRecord{}).
			Where("record_id = ? AND status = ?", record.RecordID, models.EnforceStatusActive).Update("status", next)
		if update.Error != nil || update.RowsAffected == 0 {
			return update.Error
		}
		changed = true
		if !stepsDown || record.EndUserID == nil {
			return nil
		}
		stepped = true
		expires := now.Add(config.GetRiskEnforceTTL(models.EnforceThrottle))
		return createEnforcementInTx(tx, &models.EnforcementRecord{
			RecordID: uuid.NewString(), EndUserID: record.EndUserID, AppID: record.AppID, Action: models.EnforceThrottle,
			TriggeredByTag: record.TriggeredByTag, OccurredAt: now, ExpiresAt: &expires, Status: models.EnforceStatusActive,
		})
	})
	if err != nil || !changed {
		return false, false, err
	}
	record.Status = next
	return stepped, true, s.afterEnded(record, now)
}

// ReleaseRecord ends one enforcement record an owner lifts: a running risk enforcement, or the
// restriction a revoked rebind card left. It is marked released at now; device chains already
// taken back stay revoked. A manual hold is released by EnforcementService.Release instead.
func (s *RiskService) ReleaseRecord(appID, endUserID, recordID string, now time.Time) (*models.EnforcementRecord, error) {
	var record models.EnforcementRecord
	err := s.db.Transaction(func(tx *gorm.DB) error {
		err := tx.Where("app_id = ? AND end_user_id = ? AND record_id = ?", appID, endUserID, recordID).Take(&record).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrEnforcementNotFound
		}
		if err != nil {
			return err
		}
		if !ReleasableRecord(&record) {
			return ErrEnforcementNotReleasable
		}
		update := tx.Model(&models.EnforcementRecord{}).
			Where("record_id = ? AND status = ?", recordID, models.EnforceStatusActive).
			Updates(map[string]any{"status": models.EnforceStatusReleased, "released_at": now})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected == 0 {
			return ErrEnforcementNotReleasable
		}
		record.Status, record.ReleasedAt = models.EnforceStatusReleased, &now
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &record, s.afterEnded(&record, now)
}

// ReleasableRecord reports whether an owner may release the record from the identity's
// enforcement list: it is running, it is not a manual hold, and the risk engine or a revoked or
// refunded rebind card raised it.
func ReleasableRecord(record *models.EnforcementRecord) bool {
	return record.Status == models.EnforceStatusActive && record.Action != models.EnforceHold &&
		(record.TriggeredByTag == models.EnforceTagProtocolAnomaly || record.TriggeredByTag == models.EnforceTagCardRevoke ||
			record.TriggeredByTag == models.EnforceTagRefundReclaim || record.TriggeredByTag == models.EnforceTagQuotaAbuse ||
			record.TriggeredByTag == models.EnforceTagBotTraffic)
}

// afterEnded catches the live state up with a record that stopped running: its notice is
// withdrawn and the identity's sessions follow whether a Throttle still runs.
func (s *RiskService) afterEnded(record *models.EnforcementRecord, now time.Time) error {
	if record.EndUserID == nil {
		return nil
	}
	appID, endUserID := record.AppID, *record.EndUserID
	withdrawn := s.db.Model(&models.PushMessage{}).
		Where("app_id = ? AND end_user_id = ? AND scene = ? AND record_id = ? AND acked_at IS NULL AND withdrawn_at IS NULL",
			appID, endUserID, models.PushSceneEnforceNotice, record.RecordID).
		Update("withdrawn_at", now)
	if withdrawn.Error != nil {
		return withdrawn.Error
	}
	if withdrawn.RowsAffected > 0 {
		if err := NewPushService(s.db).refreshHint(appID, endUserID); err != nil {
			return err
		}
	}
	throttled, err := s.Throttled(appID, endUserID, now)
	if err != nil {
		return err
	}
	termsession.Default().SetThrottled(appID, endUserID, throttled)
	return nil
}

// SweepSignals deletes the risk signals older than the retention and returns how many it deleted.
func (s *RiskService) SweepSignals(now time.Time) (int64, error) {
	result := s.db.Where("occurred_at < ?", now.Add(-config.GetRiskSignalRetention())).Delete(&models.RiskSignal{})
	return result.RowsAffected, result.Error
}
