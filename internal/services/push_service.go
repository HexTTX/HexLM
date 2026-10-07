package services

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Push errors.
var (
	ErrPushContentInvalid  = errors.New("message body is empty or too long")
	ErrPushPriorityInvalid = errors.New("message priority must be mandatory or promo")
	// ErrPushNotQueued is a message the send guards kept back; PushSkipError says which guard.
	ErrPushNotQueued = errors.New("message not queued")
)

// Reasons a message was kept back.
const (
	PushSkipOptOut = "opt_out"
	PushSkipCapped = "capped"
	PushSkipQuiet  = "quiet"
	PushSkipFull   = "full"
	PushSkipHeld   = "held"
)

// PushSkipError is a message the send guards kept back.
type PushSkipError struct {
	Reason string
}

func (e *PushSkipError) Error() string {
	return "message not queued: " + e.Reason
}

func (e *PushSkipError) Unwrap() error {
	return ErrPushNotQueued
}

// PushSkipReason returns the guard that kept a message back, or "" for any other error.
func PushSkipReason(err error) string {
	var skip *PushSkipError
	if errors.As(err, &skip) {
		return skip.Reason
	}
	return ""
}

// Placeholders a scene text may use; each scene takes its own.
const (
	PlaceholderExpiresAt  = "{到期时间}"
	PlaceholderDaysLeft   = "{剩余天数}"
	PlaceholderFreezeEnds = "{恢复计时时间}"
	// PlaceholderAction says what an enforcement does, in the enforcement notice.
	PlaceholderAction = "{处置}"
	// PlaceholderAppealCode is the appeal's display code, in the appeal result.
	PlaceholderAppealCode = "{申诉号}"
)

// SceneTextScenes are the scenes an owner can write a text for, with the placeholders each takes.
var SceneTextScenes = map[string][]string{
	models.PushSceneExpiryAhead:   {PlaceholderExpiresAt, PlaceholderDaysLeft},
	models.PushSceneFreezeEnding:  {PlaceholderFreezeEnds},
	models.PushSceneEnforceNotice: {PlaceholderExpiresAt, PlaceholderAction},
	models.PushSceneAppealResult:  {PlaceholderAppealCode},
}

// sceneVariants are the texts a scene keeps: the appeal result one for each verdict, every other
// scene a single one.
var sceneVariants = map[string][]string{
	models.PushSceneAppealResult: {models.AppealVerdictApproved, models.AppealVerdictRejected},
}

func variantsOf(scene string) []string {
	if variants, ok := sceneVariants[scene]; ok {
		return variants
	}
	return []string{""}
}

// sceneTextOrder is the order scene texts are listed in.
var sceneTextOrder = []string{models.PushSceneExpiryAhead, models.PushSceneFreezeEnding, models.PushSceneEnforceNotice, models.PushSceneAppealResult}

// DefaultEnforceNoticeText is said when the owner wrote nothing for the enforcement notice.
const DefaultEnforceNoticeText = "检测到异常使用，账号暂时{处置}，到期后自动恢复。"

// enforceActionWords is what {处置} becomes for each enforcement action.
var enforceActionWords = map[string]string{
	models.EnforceNotify:         "被记入观察",
	models.EnforceThrottle:       "被放慢请求",
	models.EnforceRestrictDevice: "不能免费更换新设备",
	models.EnforceDrop:           "被断开连接",
	models.EnforceRevoke:         "需要重新登录",
}

// MandatorySceneDefaults are the scenes that must be said: they are always on and fall back to a
// neutral sentence when the owner wrote none.
var MandatorySceneDefaults = map[string]string{
	models.PushSceneEnforceNotice: DefaultEnforceNoticeText,
	models.PushSceneAppealResult:  DefaultAppealApprovedText,
}

// The appeal result's neutral defaults, one for each verdict.
const (
	DefaultAppealApprovedText = "你的申诉已通过，相关限制已解除。"
	DefaultAppealRejectedText = "你的申诉未通过，原处置保持不变。"
)

// sceneDefault is what a mandatory scene says when the owner wrote nothing for that variant.
func sceneDefault(scene, variant string) string {
	if scene == models.PushSceneAppealResult && variant == models.AppealVerdictRejected {
		return DefaultAppealRejectedText
	}
	return MandatorySceneDefaults[scene]
}

const (
	// reachScanInterval is how often expiry and freeze reminders are looked for.
	reachScanInterval = 10 * time.Minute
	// reachCatchUp is how long after an expiry enters its reminder window the reminder is still
	// written even though the entitlement changed since: two scans, so one late scan misses none.
	reachCatchUp  = 2 * reachScanInterval
	reachPageSize = 200
	// pushPendingLimit bounds the pending rows read to pick the next message; the queue depth
	// keeps it far below.
	pushPendingLimit = 200
)

// PushInput is one message for one identity.
type PushInput struct {
	AppID     string
	EndUserID string
	Priority  string
	StyleID   uint32
	Content   string
	// Scene and SceneKey are set on messages the server writes on its own.
	Scene    string
	SceneKey *time.Time
	RecordID *string
	SendID   *string
	Now      time.Time
}

// PushService keeps in-client messages: it queues them behind the send guards, hands out the one
// that is due, settles acknowledgements, and withdraws the ones whose moment has passed.
type PushService struct {
	db *gorm.DB
}

// NewPushService creates a message store. A DB may be injected for tests.
func NewPushService(db ...*gorm.DB) *PushService {
	return &PushService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *PushService) WithContext(ctx context.Context) *PushService {
	if ctx == nil {
		return s
	}
	return &PushService{db: s.db.WithContext(ctx)}
}

// ValidatePushContent checks a message body: not blank and within the length limit.
func ValidatePushContent(content string) error {
	if strings.TrimSpace(content) == "" || utf8.RuneCountInString(content) > config.GetPushMaxChars() {
		return ErrPushContentInvalid
	}
	return nil
}

// pendingScope selects the unacknowledged, unwithdrawn messages of one identity.
func pendingScope(db *gorm.DB, appID, endUserID string) *gorm.DB {
	return db.Model(&models.PushMessage{}).
		Where("app_id = ? AND end_user_id = ? AND acked_at IS NULL AND withdrawn_at IS NULL", appID, endUserID)
}

// reachedScope selects messages that reached or may still reach the identity: a message withdrawn
// before anyone acknowledged it never did, so it counts toward neither the cap nor the quiet period.
func reachedScope(db *gorm.DB, endUserID string) *gorm.DB {
	return db.Model(&models.PushMessage{}).
		Where("end_user_id = ? AND (withdrawn_at IS NULL OR acked_at IS NOT NULL)", endUserID)
}

// guard runs the send guards for one message and returns the reason it must not be queued, or "".
// Mandatory messages skip the marketing switch, the cap and the quiet period; only the server's own
// mandatory notices may go past a full queue, since saying them is an obligation.
func guard(tx *gorm.DB, endUser *models.EndUser, in PushInput) (string, error) {
	promo := in.Priority == models.PushPriorityPromo
	if promo && endUser.PromoOptOut {
		return PushSkipOptOut, nil
	}
	if promo {
		var sent int64
		if err := reachedScope(tx, endUser.EndUserID).
			Where("priority = ? AND created_at > ?", models.PushPriorityPromo, in.Now.Add(-24*time.Hour)).
			Count(&sent).Error; err != nil {
			return "", err
		}
		if sent >= int64(config.GetReachPromoPerDay()) {
			return PushSkipCapped, nil
		}
		if in.Scene != "" {
			var recent int64
			if err := reachedScope(tx, endUser.EndUserID).
				Where("scene = ? AND created_at > ?", in.Scene, in.Now.Add(-config.GetReachQuietSpan())).
				Count(&recent).Error; err != nil {
				return "", err
			}
			if recent > 0 {
				return PushSkipQuiet, nil
			}
		}
	}
	if in.Priority == models.PushPriorityMandatory && in.Scene != "" {
		return "", nil
	}
	var pending int64
	if err := pendingScope(tx, endUser.AppID, endUser.EndUserID).Count(&pending).Error; err != nil {
		return "", err
	}
	if pending >= int64(config.GetPushMaxPending()) {
		return PushSkipFull, nil
	}
	return "", nil
}

// Enqueue queues one message behind the send guards. A message a guard keeps back returns a
// *PushSkipError; one whose scene already has a message for the same cause returns
// ErrPushNotQueued with the quiet reason, so a repeated scan writes nothing twice.
func (s *PushService) Enqueue(in PushInput) (*models.PushMessage, error) {
	if in.Priority != models.PushPriorityMandatory && in.Priority != models.PushPriorityPromo {
		return nil, ErrPushPriorityInvalid
	}
	if err := ValidatePushContent(in.Content); err != nil {
		return nil, err
	}
	var queued *models.PushMessage
	err := s.db.Transaction(func(tx *gorm.DB) error {
		message, err := enqueueInTx(tx, in)
		queued = message
		return err
	})
	if err != nil {
		return nil, err
	}
	termsession.Default().SetHint(in.AppID, in.EndUserID, true)
	return queued, nil
}

func enqueueInTx(tx *gorm.DB, in PushInput) (*models.PushMessage, error) {
	endUser, err := getEndUserInTx(tx, in.AppID, in.EndUserID)
	if err != nil {
		return nil, err
	}
	reason, err := guard(tx, endUser, in)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return nil, &PushSkipError{Reason: reason}
	}
	if in.Scene != "" && in.SceneKey != nil {
		var same int64
		if err := tx.Model(&models.PushMessage{}).
			Where("end_user_id = ? AND scene = ? AND scene_key = ?", in.EndUserID, in.Scene, *in.SceneKey).
			Count(&same).Error; err != nil {
			return nil, err
		}
		if same > 0 {
			return nil, &PushSkipError{Reason: PushSkipQuiet}
		}
	}
	message := models.PushMessage{
		MsgID: uuid.NewString(), AppID: in.AppID, EndUserID: in.EndUserID,
		StyleID: in.StyleID, Priority: in.Priority, Content: in.Content, CreatedAt: in.Now,
		Scene: in.Scene, SceneKey: in.SceneKey, RecordID: in.RecordID, SendID: in.SendID,
	}
	if err := tx.Create(&message).Error; err != nil {
		return nil, err
	}
	return &message, nil
}

// HasPending reports whether the identity has messages waiting; the heartbeat hint starts from it
// when a session is built. It does not check whether they lapsed: the hint only invites a fetch.
func (s *PushService) HasPending(appID, endUserID string) (bool, error) {
	var count int64
	if err := pendingScope(s.db, appID, endUserID).Limit(1).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// Next returns the message due to ride along for the identity, or nil. Enforcement notices come
// first, then the other mandatory messages, then promotional ones, older before newer. Messages
// whose moment has passed are withdrawn on the way: a reminder whose cause changed, a notice whose
// enforcement ended, a manual message past its lifetime, and a promotional one after the identity
// turned marketing off. The heartbeat hint follows the result.
func (s *PushService) Next(appID, endUserID string, now time.Time) (*models.PushMessage, error) {
	var pending []models.PushMessage
	err := pendingScope(s.db, appID, endUserID).
		Order("CASE WHEN scene = '" + models.PushSceneEnforceNotice + "' THEN 0 WHEN priority = '" + models.PushPriorityMandatory + "' THEN 1 ELSE 2 END").
		Order("created_at").Order("msg_id").Limit(pushPendingLimit).Find(&pending).Error
	if err != nil || len(pending) == 0 {
		if err == nil {
			termsession.Default().SetHint(appID, endUserID, false)
		}
		return nil, err
	}
	facts, err := s.lapseFacts(appID, endUserID, pending)
	if err != nil {
		return nil, err
	}
	var lapsed []string
	var due *models.PushMessage
	for i := range pending {
		if facts.lapsed(&pending[i], now) {
			lapsed = append(lapsed, pending[i].MsgID)
			continue
		}
		if due == nil {
			due = &pending[i]
		}
	}
	if len(lapsed) > 0 {
		if err := s.db.Model(&models.PushMessage{}).Where("msg_id IN ? AND acked_at IS NULL AND withdrawn_at IS NULL", lapsed).
			Update("withdrawn_at", now).Error; err != nil {
			return nil, err
		}
	}
	termsession.Default().SetHint(appID, endUserID, due != nil)
	return due, nil
}

// lapseInputs are what deciding a lapse needs to know about the identity.
type lapseInputs struct {
	promoOptOut bool
	entitlement *models.Entitlement
	manualTTL   time.Duration
	// enforcing holds the IDs of the noticed enforcement records that are still in effect.
	enforcing map[string]bool
}

func (s *PushService) lapseFacts(appID, endUserID string, pending []models.PushMessage) (lapseInputs, error) {
	facts := lapseInputs{manualTTL: config.GetPushManualTTL()}
	needUser, needRights := false, false
	var records []string
	for i := range pending {
		needUser = needUser || pending[i].Priority == models.PushPriorityPromo
		if pending[i].Scene == models.PushSceneEnforceNotice {
			if pending[i].RecordID != nil {
				records = append(records, *pending[i].RecordID)
			}
			continue
		}
		needRights = needRights || pending[i].Scene != ""
	}
	if len(records) > 0 {
		var active []string
		if err := s.db.Model(&models.EnforcementRecord{}).
			Where("app_id = ? AND end_user_id = ? AND record_id IN ? AND status = ?", appID, endUserID, records, models.EnforceStatusActive).
			Pluck("record_id", &active).Error; err != nil {
			return facts, err
		}
		facts.enforcing = make(map[string]bool, len(active))
		for _, id := range active {
			facts.enforcing[id] = true
		}
	}
	if needUser {
		endUser, err := getEndUserInTx(s.db, appID, endUserID)
		if err != nil {
			return facts, err
		}
		facts.promoOptOut = endUser.PromoOptOut
	}
	if needRights {
		var entitlement models.Entitlement
		err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&entitlement).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return facts, err
		}
		if err == nil {
			facts.entitlement = &entitlement
		}
	}
	return facts, nil
}

func sameMoment(a *time.Time, b *time.Time) bool {
	return a != nil && b != nil && a.UnixMilli() == b.UnixMilli()
}

// lapsed reports whether a pending message should no longer ride along.
func (f lapseInputs) lapsed(message *models.PushMessage, now time.Time) bool {
	if message.Priority == models.PushPriorityPromo && f.promoOptOut {
		return true
	}
	switch message.Scene {
	case "":
		return !message.CreatedAt.Add(f.manualTTL).After(now)
	case models.PushSceneExpiryAhead:
		e := f.entitlement
		return e == nil || e.ActiveTier == models.TimeTierLife || !sameMoment(e.ExpiresAt, message.SceneKey) || !message.SceneKey.After(now)
	case models.PushSceneFreezeEnding:
		e := f.entitlement
		return e == nil || !sameMoment(e.FreezeUntil, message.SceneKey) || !message.SceneKey.After(now)
	case models.PushSceneEnforceNotice:
		return message.RecordID == nil || !f.enforcing[*message.RecordID]
	}
	return false
}

// Ack settles the identity's message: it stops riding along, and a send it came from counts one
// more seen. An ID that is unknown, someone else's, or already settled changes nothing; the
// acknowledgement only decides whether to carry the message again, it proves nothing more.
//
// An enforcement notice is never settled by its acknowledgement. It may only be once the owner
// can be told through outbound events, and no line subscribes to them yet; until then it rides
// along for as long as its enforcement runs, so refusing to show it cannot make the notice go away.
func (s *PushService) Ack(appID, endUserID, msgID string, now time.Time) error {
	if msgID == "" {
		return nil
	}
	settled := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var message models.PushMessage
		err := tx.Where("msg_id = ? AND app_id = ? AND end_user_id = ? AND acked_at IS NULL AND withdrawn_at IS NULL", msgID, appID, endUserID).
			Take(&message).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if message.Scene == models.PushSceneEnforceNotice {
			return nil
		}
		result := tx.Model(&models.PushMessage{}).Where("msg_id = ? AND acked_at IS NULL", msgID).Update("acked_at", now)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		settled = true
		if message.SendID == nil {
			return nil
		}
		return tx.Model(&models.PushSend{}).Where("send_id = ?", *message.SendID).
			Update("seen_count", gorm.Expr("seen_count + 1")).Error
	})
	if err != nil || !settled {
		return err
	}
	return s.refreshHint(appID, endUserID)
}

// refreshHint sets the heartbeat hint of the identity's sessions from its queue.
func (s *PushService) refreshHint(appID, endUserID string) error {
	pending, err := s.HasPending(appID, endUserID)
	if err != nil {
		return err
	}
	termsession.Default().SetHint(appID, endUserID, pending)
	return nil
}

// PushSweepResult is what one sweep did.
type PushSweepResult struct {
	Withdrawn int
	Deleted   int64
}

// Sweep withdraws messages whose moment has passed and deletes finished ones past retention. The
// ride-along path withdraws lapsed messages too; the sweep reaches identities that stay away.
func (s *PushService) Sweep(now time.Time) (PushSweepResult, error) {
	var result PushSweepResult
	var candidates []models.PushMessage
	err := s.db.Where("acked_at IS NULL AND withdrawn_at IS NULL AND (scene <> '' OR created_at <= ?)", now.Add(-config.GetPushManualTTL())).
		Order("end_user_id").Limit(5000).Find(&candidates).Error
	if err != nil {
		return result, err
	}
	byIdentity := map[[2]string][]models.PushMessage{}
	for _, message := range candidates {
		key := [2]string{message.AppID, message.EndUserID}
		byIdentity[key] = append(byIdentity[key], message)
	}
	for key, messages := range byIdentity {
		facts, err := s.lapseFacts(key[0], key[1], messages)
		if errors.Is(err, ErrEndUserNotFound) {
			continue
		}
		if err != nil {
			return result, err
		}
		var lapsed []string
		for i := range messages {
			if facts.lapsed(&messages[i], now) {
				lapsed = append(lapsed, messages[i].MsgID)
			}
		}
		if len(lapsed) == 0 {
			continue
		}
		update := s.db.Model(&models.PushMessage{}).Where("msg_id IN ? AND acked_at IS NULL AND withdrawn_at IS NULL", lapsed).Update("withdrawn_at", now)
		if update.Error != nil {
			return result, update.Error
		}
		result.Withdrawn += int(update.RowsAffected)
		if err := s.refreshHint(key[0], key[1]); err != nil {
			return result, err
		}
	}
	cutoff := now.Add(-config.GetPushRetention())
	deleted := s.db.Where("created_at < ? AND ((acked_at IS NOT NULL AND acked_at < ?) OR (withdrawn_at IS NOT NULL AND withdrawn_at < ?))", cutoff, cutoff, cutoff).
		Delete(&models.PushMessage{})
	if deleted.Error != nil {
		return result, deleted.Error
	}
	result.Deleted = deleted.RowsAffected
	return result, nil
}

// RenderSceneText fills a scene text's placeholders. Times are written in the business time zone
// to the minute; the days left are rounded up, so a reminder never says less than what is left.
func RenderSceneText(content string, moment time.Time, now time.Time) string {
	at := biztime.ToBizTime(moment).Format("2006-01-02 15:04")
	days := int(math.Ceil(moment.Sub(now).Hours() / 24))
	if days < 0 {
		days = 0
	}
	return strings.NewReplacer(
		PlaceholderExpiresAt, at,
		PlaceholderFreezeEnds, at,
		PlaceholderDaysLeft, strconv.Itoa(days),
	).Replace(content)
}

// sceneCandidate is one entitlement a scene reminder may be written for.
type sceneCandidate struct {
	entitlement models.Entitlement
	moment      time.Time
}

// GenerateSceneReminders writes the expiry and freeze reminders that are due, for lines whose
// owner wrote and enabled the text. A reminder is written once per cause: when the expiry or the
// end of the freeze moves, the new moment is a new cause.
func (s *PushService) GenerateSceneReminders(now time.Time) (int, error) {
	written := 0
	for _, scene := range []string{models.PushSceneExpiryAhead, models.PushSceneFreezeEnding} {
		var texts []models.ReachSceneText
		if err := s.db.Where("scene = ? AND variant = '' AND enabled = ?", scene, true).Find(&texts).Error; err != nil {
			return written, err
		}
		for _, text := range texts {
			if strings.TrimSpace(text.Content) == "" {
				continue
			}
			count, err := s.generateForLine(text, now)
			written += count
			if err != nil {
				return written, err
			}
		}
	}
	return written, nil
}

func (s *PushService) generateForLine(text models.ReachSceneText, now time.Time) (int, error) {
	written, after := 0, ""
	for {
		candidates, last, err := s.sceneCandidates(text.AppID, text.Scene, after, now)
		if err != nil || last == "" {
			return written, err
		}
		after = last
		held, err := heldEndUsers(s.db, text.AppID, candidates)
		if err != nil {
			return written, err
		}
		for _, candidate := range candidates {
			if held[candidate.entitlement.EndUserID] {
				continue
			}
			moment := candidate.moment
			_, err := s.Enqueue(PushInput{
				AppID: text.AppID, EndUserID: candidate.entitlement.EndUserID, Priority: models.PushPriorityPromo,
				StyleID: text.StyleID, Content: RenderSceneText(text.Content, moment, now),
				Scene: text.Scene, SceneKey: &moment, Now: now,
			})
			switch {
			case err == nil:
				written++
			case errors.Is(err, ErrPushNotQueued), errors.Is(err, ErrEndUserNotFound), errors.Is(err, ErrPushContentInvalid):
			case isUniqueViolationOn(err, "push_messages", "idx_push_messages_scene", "scene_key"):
				// Another instance wrote the same reminder a moment ago.
			default:
				return written, err
			}
		}
	}
}

// sceneCandidates returns the next page of entitlements whose reminder is due, and the last
// entitlement ID read, or "" when the line has no more.
func (s *PushService) sceneCandidates(appID, scene, after string, now time.Time) ([]sceneCandidate, string, error) {
	query := s.db.Where("app_id = ? AND entitlement_id > ?", appID, after).Order("entitlement_id").Limit(reachPageSize)
	var lead time.Duration
	switch scene {
	case models.PushSceneExpiryAhead:
		lead = config.GetReachExpiryLead()
		query = query.Where("expires_at > ? AND expires_at <= ? AND active_tier <> ?", now, now.Add(lead), models.TimeTierLife)
	case models.PushSceneFreezeEnding:
		lead = config.GetReachFreezeLead()
		query = query.Where("freeze_until > ? AND freeze_until <= ?", now, now.Add(lead))
	default:
		return nil, "", nil
	}
	var rows []models.Entitlement
	if err := query.Find(&rows).Error; err != nil || len(rows) == 0 {
		return nil, "", err
	}
	var due []sceneCandidate
	for _, row := range rows {
		if moment, ok := reminderDue(scene, &row, lead, now); ok {
			due = append(due, sceneCandidate{entitlement: row, moment: moment})
		}
	}
	return due, rows[len(rows)-1].EntitlementID, nil
}

// reminderDue decides whether an entitlement inside the reminder window gets its reminder.
// The reminder belongs to the moment the window opens: time bought when the window is already
// open, such as a day card, gets none. An entitlement untouched since the window opened qualifies
// however late the scan; one changed since qualifies only within the catch-up of the opening, so
// an unrelated change, such as a coin spend, cannot swallow the reminder of a scan on time.
// A freeze shorter than twice the lead gets no reminder: its start is not stored, so it counts
// from the last change, which a freeze sets.
func reminderDue(scene string, e *models.Entitlement, lead time.Duration, now time.Time) (time.Time, bool) {
	switch scene {
	case models.PushSceneExpiryAhead:
		opens := e.ExpiresAt.Add(-lead)
		return *e.ExpiresAt, !e.UpdatedAt.After(opens) || opens.After(now.Add(-reachCatchUp))
	case models.PushSceneFreezeEnding:
		return *e.FreezeUntil, !e.UpdatedAt.After(e.FreezeUntil.Add(-2 * lead))
	}
	return time.Time{}, false
}

// heldEndUsers returns which of the candidates are under a manual hold: they cannot sign in, so
// nothing is written for them.
func heldEndUsers(db *gorm.DB, appID string, candidates []sceneCandidate) (map[string]bool, error) {
	held := map[string]bool{}
	if len(candidates) == 0 {
		return held, nil
	}
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.entitlement.EndUserID)
	}
	var rows []string
	err := db.Model(&models.EnforcementRecord{}).
		Where("app_id = ? AND end_user_id IN ? AND action = ? AND triggered_by_tag = ? AND status = ?",
			appID, ids, models.EnforceHold, models.EnforceTagManualHold, models.EnforceStatusActive).
		Pluck("end_user_id", &rows).Error
	for _, id := range rows {
		held[id] = true
	}
	return held, err
}

// RunReachPass sweeps lapsed messages and writes the scene reminders that are due; the scheduler
// runs it on one instance at a time.
func (s *PushService) RunReachPass(now time.Time) {
	swept, err := s.Sweep(now)
	if err != nil && kit.Logger != nil {
		kit.Logger.Warn("in-client message sweep failed", zap.Error(err))
	}
	written, err := s.GenerateSceneReminders(now)
	if err != nil && kit.Logger != nil {
		kit.Logger.Warn("scene reminder pass failed", zap.Error(err))
	}
	if kit.Logger != nil && (swept.Withdrawn > 0 || swept.Deleted > 0 || written > 0) {
		kit.Logger.Info("in-client message pass completed",
			zap.Int("withdrawn", swept.Withdrawn), zap.Int64("deleted", swept.Deleted), zap.Int("written", written))
	}
}
