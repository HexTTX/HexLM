package services

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/termsession"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Owner send and scene text errors.
var (
	ErrPushSendNotFound  = errors.New("push send not found")
	ErrPushFilterInvalid = errors.New("a send goes to one identity or to a status and mode filter")
	ErrSceneUnknown      = errors.New("unknown scene")
	ErrSceneTextEmptyOn  = errors.New("an enabled scene text needs a body")
	ErrSceneTextTooLong  = errors.New("scene text is too long")
)

// pushSendChunk is how many identities of a filtered send one transaction queues for.
const pushSendChunk = 200

var sceneTextPlaceholderRe = regexp.MustCompile(`\{[^{}]*\}`)

// SceneTextPlaceholderError names a placeholder the scene does not know.
type SceneTextPlaceholderError struct {
	Placeholder string
}

func (e *SceneTextPlaceholderError) Error() string {
	return "unknown placeholder " + e.Placeholder
}

// PushSendInput is one send by an owner: to one identity, or to everyone a filter matches.
type PushSendInput struct {
	AppID           string
	SenderAccountID string
	// EndUserID picks one identity; empty sends to the filter.
	EndUserID string
	// Status and Mode filter the line's identities as the user list does; empty matches all.
	Status   string
	Mode     string
	Priority string
	Content  string
	Now      time.Time
}

// PushSendCounts are what a send reached, or what a preview expects it to.
type PushSendCounts struct {
	Target     int `json:"target_count"`
	Queued     int `json:"queued_count"`
	SkipOptOut int `json:"skip_opt_out"`
	SkipCapped int `json:"skip_capped"`
	SkipFull   int `json:"skip_full"`
	SkipHeld   int `json:"skip_held"`
}

func (c *PushSendCounts) skip(reason string) {
	switch reason {
	case PushSkipOptOut:
		c.SkipOptOut++
	case PushSkipCapped:
		c.SkipCapped++
	case PushSkipFull:
		c.SkipFull++
	case PushSkipHeld:
		c.SkipHeld++
	}
}

// pushFilter is the filter of a filtered send as it is stored.
type pushFilter struct {
	Status string `json:"status"`
	Mode   string `json:"mode"`
}

func (in PushSendInput) validate() error {
	if in.Priority != models.PushPriorityMandatory && in.Priority != models.PushPriorityPromo {
		return ErrPushPriorityInvalid
	}
	if in.EndUserID == "" {
		// A held identity cannot sign in, so the held filter is no audience.
		if !slices.Contains([]string{"", EndUserStateActive, EndUserStateExpired, EndUserStatePaused}, in.Status) {
			return ErrPushFilterInvalid
		}
		if !slices.Contains([]string{"", models.EndUserModeAccount, models.EndUserModeOneCard, models.EndUserModeHardKey, models.EndUserModeOAuthID}, in.Mode) {
			return ErrPushFilterInvalid
		}
	}
	return nil
}

// targets returns the identities a send goes to and which of them are held.
func (s *PushService) targets(in PushSendInput) ([]string, map[string]bool, error) {
	if in.EndUserID != "" {
		if _, err := getEndUserInTx(s.db, in.AppID, in.EndUserID); err != nil {
			return nil, nil, err
		}
		return []string{in.EndUserID}, map[string]bool{}, nil
	}
	ids, err := NewEndUserAdminService(s.db).MatchingIDs(EndUserListFilter{AppIDs: []string{in.AppID}, Status: in.Status, Mode: in.Mode, Now: in.Now})
	if err != nil {
		return nil, nil, err
	}
	var held []string
	if err := activeHoldsQuery(s.db).Where("app_id = ?", in.AppID).Pluck("end_user_id", &held).Error; err != nil {
		return nil, nil, err
	}
	heldSet := map[string]bool{}
	for _, id := range held {
		heldSet[id] = true
	}
	return ids, heldSet, nil
}

// Preview works out what a send would reach without queueing anything.
func (s *PushService) Preview(in PushSendInput) (*PushSendCounts, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	ids, held, err := s.targets(in)
	if err != nil {
		return nil, err
	}
	counts := &PushSendCounts{Target: len(ids)}
	for _, id := range ids {
		if held[id] {
			counts.skip(PushSkipHeld)
			continue
		}
		endUser, err := getEndUserInTx(s.db, in.AppID, id)
		if errors.Is(err, ErrEndUserNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		reason, err := guard(s.db, endUser, PushInput{AppID: in.AppID, EndUserID: id, Priority: in.Priority, Now: in.Now})
		if err != nil {
			return nil, err
		}
		if reason == "" {
			counts.Queued++
		}
		counts.skip(reason)
	}
	return counts, nil
}

// Send queues an owner's message and records the send. A send to one identity that a guard keeps
// back is refused with a *PushSkipError and leaves no record; a filtered send queues what it can,
// skips the rest by reason and records the counts. Held identities are skipped by a filtered send
// only: one sent to directly sees the message when the hold is released.
func (s *PushService) Send(in PushSendInput) (*models.PushSend, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	if err := ValidatePushContent(in.Content); err != nil {
		return nil, err
	}
	send := &models.PushSend{
		SendID: uuid.NewString(), AppID: in.AppID, SenderAccountID: in.SenderAccountID,
		Priority: in.Priority, Content: in.Content, CreatedAt: in.Now,
	}
	if in.EndUserID != "" {
		return s.sendOne(in, send)
	}
	filter, err := json.Marshal(pushFilter{Status: in.Status, Mode: in.Mode})
	if err != nil {
		return nil, err
	}
	send.Filter = string(filter)
	ids, held, err := s.targets(in)
	if err != nil {
		return nil, err
	}
	counts := PushSendCounts{Target: len(ids)}
	if err := s.db.Create(send).Error; err != nil {
		return nil, err
	}
	var queued []string
	for start := 0; start < len(ids); start += pushSendChunk {
		chunk := ids[start:min(start+pushSendChunk, len(ids))]
		err := s.db.Transaction(func(tx *gorm.DB) error {
			for _, id := range chunk {
				if held[id] {
					counts.skip(PushSkipHeld)
					continue
				}
				_, err := enqueueInTx(tx, s.sendMessage(in, send, id))
				if reason := PushSkipReason(err); reason != "" {
					counts.skip(reason)
					continue
				}
				if errors.Is(err, ErrEndUserNotFound) {
					continue
				}
				if err != nil {
					return err
				}
				counts.Queued++
				queued = append(queued, id)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	for _, id := range queued {
		termsession.Default().SetHint(in.AppID, id, true)
	}
	applyCounts(send, counts)
	if err := s.db.Model(send).Updates(map[string]any{
		"target_count": send.TargetCount, "queued_count": send.QueuedCount, "skip_opt_out": send.SkipOptOut,
		"skip_capped": send.SkipCapped, "skip_full": send.SkipFull, "skip_held": send.SkipHeld,
	}).Error; err != nil {
		return nil, err
	}
	return send, nil
}

func (s *PushService) sendOne(in PushSendInput, send *models.PushSend) (*models.PushSend, error) {
	endUserID := in.EndUserID
	send.EndUserID = &endUserID
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(send).Error; err != nil {
			return err
		}
		if _, err := enqueueInTx(tx, s.sendMessage(in, send, endUserID)); err != nil {
			return err
		}
		applyCounts(send, PushSendCounts{Target: 1, Queued: 1})
		return tx.Model(send).Updates(map[string]any{"target_count": 1, "queued_count": 1}).Error
	})
	if err != nil {
		return nil, err
	}
	termsession.Default().SetHint(in.AppID, endUserID, true)
	return send, nil
}

func (s *PushService) sendMessage(in PushSendInput, send *models.PushSend, endUserID string) PushInput {
	sendID := send.SendID
	return PushInput{
		AppID: in.AppID, EndUserID: endUserID, Priority: in.Priority, StyleID: send.StyleID,
		Content: in.Content, SendID: &sendID, Now: in.Now,
	}
}

func applyCounts(send *models.PushSend, counts PushSendCounts) {
	send.TargetCount, send.QueuedCount = counts.Target, counts.Queued
	send.SkipOptOut, send.SkipCapped, send.SkipFull, send.SkipHeld = counts.SkipOptOut, counts.SkipCapped, counts.SkipFull, counts.SkipHeld
}

// ListSends returns one page of a line's sends, newest first, with the total.
func (s *PushService) ListSends(appID string, page, pageSize int) ([]models.PushSend, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	query := s.db.Model(&models.PushSend{}).Where("app_id = ?", appID)
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var sends []models.PushSend
	err := query.Order("created_at DESC").Order("send_id").Offset((page - 1) * pageSize).Limit(pageSize).Find(&sends).Error
	return sends, total, err
}

// GetSend loads one send.
func (s *PushService) GetSend(sendID string) (*models.PushSend, error) {
	var send models.PushSend
	err := s.db.Where("send_id = ?", sendID).Take(&send).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPushSendNotFound
	}
	if err != nil {
		return nil, err
	}
	return &send, nil
}

// Withdraw stops what a send queued and nobody has acknowledged yet, and returns how many
// messages it withdrew. What was seen cannot be taken back.
func (s *PushService) Withdraw(appID, sendID string, now time.Time) (int, error) {
	var identities []string
	withdrawn := 0
	err := s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.PushSend{}).Where("send_id = ? AND app_id = ? AND withdrawn_at IS NULL", sendID, appID).
			Update("withdrawn_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrPushSendNotFound
		}
		pending := tx.Model(&models.PushMessage{}).Where("send_id = ? AND acked_at IS NULL AND withdrawn_at IS NULL", sendID)
		if err := pending.Session(&gorm.Session{}).Distinct("end_user_id").Pluck("end_user_id", &identities).Error; err != nil {
			return err
		}
		updated := pending.Update("withdrawn_at", now)
		withdrawn = int(updated.RowsAffected)
		return updated.Error
	})
	if err != nil {
		return 0, err
	}
	for _, id := range identities {
		if err := s.refreshHint(appID, id); err != nil {
			return withdrawn, err
		}
	}
	return withdrawn, nil
}

// SendFilter reads back the filter a filtered send stored; ok is false for a send to one identity.
func SendFilter(send *models.PushSend) (status, mode string, ok bool) {
	if send.Filter == "" {
		return "", "", false
	}
	var filter pushFilter
	if json.Unmarshal([]byte(send.Filter), &filter) != nil {
		return "", "", false
	}
	return filter.Status, filter.Mode, true
}

// ValidateSceneText checks a scene text: the scene is one owners write for, the body fits, and
// every placeholder is one the scene fills in.
func ValidateSceneText(scene, content string) error {
	allowed, ok := SceneTextScenes[scene]
	if !ok {
		return ErrSceneUnknown
	}
	if utf8.RuneCountInString(content) > config.GetPushMaxChars() {
		return ErrSceneTextTooLong
	}
	for _, placeholder := range sceneTextPlaceholderRe.FindAllString(content, -1) {
		if !slices.Contains(allowed, placeholder) {
			return &SceneTextPlaceholderError{Placeholder: placeholder}
		}
	}
	return nil
}

// SceneTexts returns the line's texts for the scenes owners write, one per scene and variant; a
// text the owner never wrote comes back empty, and off unless it must be said.
func (s *PushService) SceneTexts(appID string) ([]models.ReachSceneText, error) {
	var rows []models.ReachSceneText
	if err := s.db.Where("app_id = ?", appID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]models.ReachSceneText, 0, len(SceneTextScenes)+1)
	for _, scene := range sceneTextOrder {
		_, mandatory := MandatorySceneDefaults[scene]
		for _, variant := range variantsOf(scene) {
			text := models.ReachSceneText{AppID: appID, Scene: scene, Variant: variant, Enabled: mandatory}
			for _, row := range rows {
				if row.Scene == scene && row.Variant == variant {
					text = row
				}
			}
			out = append(out, text)
		}
	}
	return out, nil
}

// SaveSceneText writes a line's text for one scene. A blank body removes the text, which also
// turns the scene off; a scene cannot be on without a body. A scene that must be said stays on
// whatever enabled says, and a blank body puts its neutral default back.
func (s *PushService) SaveSceneText(appID, scene, variant string, enabled bool, content string, now time.Time) (*models.ReachSceneText, error) {
	if err := ValidateSceneText(scene, content); err != nil {
		return nil, err
	}
	if !slices.Contains(variantsOf(scene), variant) {
		return nil, ErrSceneUnknown
	}
	blank := strings.TrimSpace(content) == ""
	_, mandatory := MandatorySceneDefaults[scene]
	if mandatory {
		enabled = true
	} else if enabled && blank {
		return nil, ErrSceneTextEmptyOn
	}
	var saved *models.ReachSceneText
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var existing models.ReachSceneText
		err := tx.Where("app_id = ? AND scene = ? AND variant = ?", appID, scene, variant).Take(&existing).Error
		found := err == nil
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if blank {
			saved = &models.ReachSceneText{AppID: appID, Scene: scene, Variant: variant, Enabled: mandatory}
			if !found {
				return nil
			}
			return tx.Delete(&existing).Error
		}
		if !found {
			existing = models.ReachSceneText{TextID: uuid.NewString(), AppID: appID, Scene: scene, Variant: variant}
		}
		existing.Enabled, existing.Content, existing.UpdatedAt = enabled, content, now
		saved = &existing
		return tx.Save(&existing).Error
	})
	return saved, err
}
