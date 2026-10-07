package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// appealReasonMax is the longest reason an identity may write, in characters.
const appealReasonMax = 500

// Stages an appeal goes through; which one it is in follows from the times of its steps.
const (
	AppealStageAccept  = "accept"
	AppealStageResolve = "resolve"
	AppealStageReply   = "reply"
	AppealStageDone    = "done"
)

var (
	// ErrAppealNotAllowed is an enforcement that cannot be appealed: only over-quota records can.
	// The terminal answers 52.
	ErrAppealNotAllowed = errors.New("enforcement cannot be appealed")
	// ErrAppealReasonInvalid is an empty reason or one longer than appealReasonMax.
	ErrAppealReasonInvalid = errors.New("appeal reason is empty or too long")
	// ErrAppealNotFound is an appeal the caller does not have.
	ErrAppealNotFound = errors.New("appeal not found")
	// ErrAppealStage is a step taken out of turn, such as resolving before accepting, or twice.
	ErrAppealStage = errors.New("appeal is not at this step")
)

// AppealStage is where an appeal stands.
func AppealStage(appeal *models.Appeal) string {
	switch {
	case appeal.AcceptedAt == nil:
		return AppealStageAccept
	case appeal.ResolvedAt == nil:
		return AppealStageResolve
	case appeal.RepliedAt == nil:
		return AppealStageReply
	}
	return AppealStageDone
}

// AppealService takes appeals from identities and moves them through the console's three steps.
type AppealService struct {
	db *gorm.DB
}

// NewAppealService creates the service. A DB may be injected for tests.
func NewAppealService(db ...*gorm.DB) *AppealService {
	return &AppealService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *AppealService) WithContext(ctx context.Context) *AppealService {
	if ctx == nil {
		return s
	}
	return &AppealService{db: s.db.WithContext(ctx)}
}

// Submit files an identity's appeal against one of its enforcement records, or returns the one it
// already filed, whose first reason stands. Someone else's record reads as one
// that does not exist.
func (s *AppealService) Submit(appID, endUserID, recordID, reason string, now time.Time) (*models.Appeal, error) {
	var record models.EnforcementRecord
	err := s.db.Where("app_id = ? AND end_user_id = ? AND record_id = ?", appID, endUserID, recordID).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrEnforcementNotFound
	}
	if err != nil {
		return nil, err
	}
	var existing models.Appeal
	err = s.db.Where("record_id = ?", recordID).Take(&existing).Error
	if err == nil {
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if record.TriggeredByTag != models.EnforceTagQuotaAbuse {
		return nil, ErrAppealNotAllowed
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > appealReasonMax {
		return nil, ErrAppealReasonInvalid
	}
	snapshot, score, err := s.snapshot(appID, endUserID, record.OccurredAt)
	if err != nil {
		return nil, err
	}
	id := kit.NewProtocolID(models.AppealIDPrefix)
	owner := endUserID
	appeal := models.Appeal{
		AppealID: id, DisplayCode: kit.DisplayCodeOf(id), AppID: appID, EndUserID: &owner, RecordID: recordID,
		Reason: reason, SubmittedAt: now, SignalSnapshot: snapshot, ScoreThen: score,
	}
	created := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&appeal)
	if created.Error != nil {
		return nil, created.Error
	}
	if created.RowsAffected == 0 {
		// Another submission of the same record won the race.
		if err := s.db.Where("record_id = ?", recordID).Take(&existing).Error; err != nil {
			return nil, err
		}
		return &existing, nil
	}
	return &appeal, nil
}

// snapshot copies the signals an enforcement was judged on, as of the enforcement, with what each
// took off, and the score they left.
func (s *AppealService) snapshot(appID, endUserID string, at time.Time) (string, int, error) {
	identity, err := NewIdentityService(s.db).Get(appID, endUserID)
	if err != nil {
		return "", 0, err
	}
	since, from := instantCondition(s.db, "occurred_at", ">", at.Add(-config.GetRiskTrustDecay()))
	until, to := instantCondition(s.db, "occurred_at", "<=", at)
	var signals []models.RiskSignal
	if err := s.db.Where("app_id = ? AND end_user_id = ? AND signal_type IN ? AND overturned_at IS NULL", appID, endUserID, scoredSignals).
		Where(since, from).Where(until, to).Order("occurred_at DESC").Find(&signals).Error; err != nil {
		return "", 0, err
	}
	score := trustScore(scoreStart(config.GetRiskScore(), identity), signals, at)
	encoded, err := json.Marshal(score.Signals)
	return string(encoded), score.Score, err
}

// AppealSignals reads an appeal's snapshot, each signal marked when it was overturned since.
func (s *AppealService) AppealSignals(appeal *models.Appeal) ([]AppealSignal, error) {
	var scored []ScoredSignal
	if err := json.Unmarshal([]byte(appeal.SignalSnapshot), &scored); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(scored))
	for _, signal := range scored {
		ids = append(ids, signal.SignalID)
	}
	overturned := map[string]bool{}
	if len(ids) > 0 {
		var rows []models.RiskSignal
		if err := s.db.Select("signal_id").Where("signal_id IN ? AND overturned_at IS NOT NULL", ids).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			overturned[row.SignalID] = true
		}
	}
	out := make([]AppealSignal, 0, len(scored))
	for _, signal := range scored {
		out = append(out, AppealSignal{ScoredSignal: signal, Overturned: overturned[signal.SignalID]})
	}
	return out, nil
}

// AppealSignal is one signal of an appeal's snapshot.
type AppealSignal struct {
	ScoredSignal
	Overturned bool `json:"overturned"`
}

// Accept takes an appeal up.
func (s *AppealService) Accept(appeal *models.Appeal, by string, now time.Time) error {
	return s.step(appeal, "accepted_at IS NULL", map[string]any{"accepted_at": now, "accepted_by": by})
}

// Resolve decides an accepted appeal. An approval overturns the snapshot's
// signals, so the next score no longer counts them, and releases the record while it still runs,
// in one transaction; a rejection keeps the enforcement. AppealResolved goes out either way.
func (s *AppealService) Resolve(appeal *models.Appeal, verdict, by string, now time.Time) error {
	if verdict != models.AppealVerdictApproved && verdict != models.AppealVerdictRejected {
		return ErrAppealStage
	}
	var released *models.EnforcementRecord
	err := s.db.Transaction(func(tx *gorm.DB) error {
		update := tx.Model(&models.Appeal{}).Where("appeal_id = ? AND accepted_at IS NOT NULL AND resolved_at IS NULL", appeal.AppealID).
			Updates(map[string]any{"verdict": verdict, "resolved_at": now, "resolved_by": by})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrAppealStage
		}
		if verdict == models.AppealVerdictApproved {
			signals, err := (&AppealService{db: tx}).AppealSignals(appeal)
			if err != nil {
				return err
			}
			ids := make([]string, 0, len(signals))
			for _, signal := range signals {
				ids = append(ids, signal.SignalID)
			}
			if len(ids) > 0 {
				if err := tx.Model(&models.RiskSignal{}).Where("signal_id IN ? AND overturned_at IS NULL", ids).Update("overturned_at", now).Error; err != nil {
					return err
				}
			}
			release := tx.Model(&models.EnforcementRecord{}).Where("record_id = ? AND status = ?", appeal.RecordID, models.EnforceStatusActive).
				Updates(map[string]any{"status": models.EnforceStatusReleased, "released_at": now})
			if release.Error != nil {
				return release.Error
			}
			if release.RowsAffected == 1 {
				var record models.EnforcementRecord
				if err := tx.Where("record_id = ?", appeal.RecordID).Take(&record).Error; err != nil {
					return err
				}
				released = &record
			}
		}
		endUserID := ""
		if appeal.EndUserID != nil {
			endUserID = *appeal.EndUserID
		}
		return queueEventInTx(tx, appeal.AppID, models.EventAppealResolved, liveEventID(), eventPayload{
			"EndUserID": endUserID, "AppealID": appeal.DisplayCode, "RecordID": appeal.RecordID, "Verdict": AppealVerdictWord(verdict),
		}, now)
	})
	if err != nil {
		return err
	}
	if released != nil {
		if err := NewRiskService(s.db).afterEnded(released, now); err != nil && kit.Logger != nil {
			kit.Logger.Warn("released appeal record could not catch the sessions up", zap.String("record_id", released.RecordID), zap.Error(err))
		}
	}
	return s.reload(appeal)
}

// Reply sends the identity the result of its resolved appeal, in the owner's words for the verdict
// or the neutral default, and marks the appeal replied.
func (s *AppealService) Reply(appeal *models.Appeal, by string, now time.Time) error {
	if AppealStage(appeal) != AppealStageReply {
		return ErrAppealStage
	}
	if err := s.step(appeal, "resolved_at IS NOT NULL AND replied_at IS NULL", map[string]any{"replied_at": now, "replied_by": by}); err != nil {
		return err
	}
	if appeal.EndUserID == nil {
		return nil
	}
	content, style := sceneDefault(models.PushSceneAppealResult, appeal.Verdict), uint32(0)
	var text models.ReachSceneText
	err := s.db.Where("app_id = ? AND scene = ? AND variant = ?", appeal.AppID, models.PushSceneAppealResult, appeal.Verdict).Take(&text).Error
	switch {
	case err == nil && strings.TrimSpace(text.Content) != "":
		content, style = text.Content, text.StyleID
	case err != nil && !errors.Is(err, gorm.ErrRecordNotFound):
		return err
	}
	_, err = NewPushService(s.db).Enqueue(PushInput{
		AppID: appeal.AppID, EndUserID: *appeal.EndUserID, Priority: models.PushPriorityMandatory, StyleID: style,
		Content: strings.ReplaceAll(content, PlaceholderAppealCode, appeal.DisplayCode), Scene: models.PushSceneAppealResult, Now: now,
	})
	var skipped *PushSkipError
	if errors.As(err, &skipped) {
		return nil
	}
	return err
}

func (s *AppealService) step(appeal *models.Appeal, when string, set map[string]any) error {
	update := s.db.Model(&models.Appeal{}).Where("appeal_id = ?", appeal.AppealID).Where(when).Updates(set)
	if update.Error != nil {
		return update.Error
	}
	if update.RowsAffected != 1 {
		return ErrAppealStage
	}
	return s.reload(appeal)
}

func (s *AppealService) reload(appeal *models.Appeal) error {
	return s.db.Where("appeal_id = ?", appeal.AppealID).Take(appeal).Error
}

// AppealVerdictWord is how a verdict is written on the wire: Approved or Rejected;
// empty before one is given.
func AppealVerdictWord(verdict string) string {
	switch verdict {
	case models.AppealVerdictApproved:
		return "Approved"
	case models.AppealVerdictRejected:
		return "Rejected"
	}
	return ""
}
