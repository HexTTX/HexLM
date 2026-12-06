package services

import (
	"context"
	"errors"
	"math"
	"slices"
	"sync"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// User levels: every business day the
// settlement adds what an identity earned the day before, takes back what refunds and idleness
// cost it, and sets its level from the points.

const (
	// levelCatchUpDays is how far back a settlement that missed days goes.
	levelCatchUpDays = 7
	// activeKeepDays is how long the online marks are kept: enough for a week and for idleness.
	activeKeepDays = 14
	// levelIdleStep is how often an idle identity loses points again after the first time.
	levelIdleStep = 30
	// levelUseWindow is the span in which one use of a feature counts once.
	levelUseWindow = 60 * time.Second
	levelPageSize  = 200
	// levelLedgerShown is how many ledger rows the console shows of one identity.
	levelLedgerShown = 30
	// levelRenewalMonthlyLimit caps how many paid renewals earn RenewalPoints per user per
	// business month, preventing cheap micro-renewal farming from bypassing spending progression.
	levelRenewalMonthlyLimit = 2
)

// levelDay is the start of the business day that t falls on, in UTC so every row of a day is
// written the same way.
func levelDay(t time.Time) time.Time {
	return biztime.GetBizDayStart(t).UTC()
}

// LevelThresholds returns the points each level starts at: the points cap times the strategy's
// curve at the level's place, rounded to tens; level 1 starts at 0.
func LevelThresholds(policy *models.LevelPolicy) []int64 {
	count := min(max(policy.LevelCount, levelCountMin), levelCountMax)
	curve := func(x float64) float64 { return math.Pow(x, 1.5) }
	switch policy.Strategy {
	case models.LevelStrategyStep:
		curve = func(x float64) float64 { return x }
	case models.LevelStrategyAccelerate:
		curve = func(x float64) float64 { return x * x }
	}
	limit := float64(max(policy.PointsCap, 0))
	thresholds := make([]int64, count)
	for i := range thresholds {
		thresholds[i] = int64(math.Round(limit*curve(float64(i)/float64(count-1))/10)) * 10
	}
	return thresholds
}

// levelFor is the level the points reach.
func levelFor(thresholds []int64, points int64) int {
	level := 1
	for i, threshold := range thresholds {
		if points >= threshold {
			level = i + 1
		}
	}
	return level
}

// nextLevelGap is how many points the next level is away, or false at the top.
func nextLevelGap(thresholds []int64, points int64) (int64, bool) {
	for _, threshold := range thresholds {
		if threshold > points {
			return threshold - points, true
		}
	}
	return 0, false
}

// activeMarks remembers which identities this process already marked online today, so a
// heartbeat costs a database write once a day at most.
var activeMarks = struct {
	mu   sync.Mutex
	day  time.Time
	seen map[string]bool
}{seen: map[string]bool{}}

// MarkActive records that an identity was online on today's business day: a first
// authentication, a session rebuild or a heartbeat.
func MarkActive(ctx context.Context, db *gorm.DB, appID, endUserID string, now time.Time) error {
	if appID == "" || endUserID == "" || selectServiceDB(db) == nil {
		return nil
	}
	day := levelDay(now)
	activeMarks.mu.Lock()
	if !activeMarks.day.Equal(day) {
		activeMarks.day, activeMarks.seen = day, map[string]bool{}
	}
	if activeMarks.seen[endUserID] {
		activeMarks.mu.Unlock()
		return nil
	}
	activeMarks.seen[endUserID] = true
	activeMarks.mu.Unlock()
	conn := selectServiceDB(db)
	if conn == nil {
		return nil
	}
	err := conn.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).
		Create(&models.ActiveDay{EndUserID: endUserID, Day: day, AppID: appID}).Error
	if err != nil {
		activeMarks.mu.Lock()
		delete(activeMarks.seen, endUserID)
		activeMarks.mu.Unlock()
	}
	return err
}

// RecordTerminalPresence updates end_users.last_seen_at and records today's active_days row in one
// database transaction when the identity has not yet been marked active today, avoiding two back-to-back
// SQLite commits during sign-in and session rebuild.
func RecordTerminalPresence(ctx context.Context, db *gorm.DB, appID, endUserID string, now time.Time) error {
	conn := selectServiceDB(db)
	if appID == "" || endUserID == "" || conn == nil {
		return nil
	}
	day := levelDay(now)
	needActiveDay := false
	activeMarks.mu.Lock()
	if !activeMarks.day.Equal(day) {
		activeMarks.day, activeMarks.seen = day, map[string]bool{}
	}
	if !activeMarks.seen[endUserID] {
		activeMarks.seen[endUserID] = true
		needActiveDay = true
	}
	activeMarks.mu.Unlock()

	if !needActiveDay {
		return conn.WithContext(ctx).Model(&models.EndUser{}).
			Where("app_id = ? AND end_user_id = ?", appID, endUserID).
			Update("last_seen_at", now).Error
	}

	err := conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.EndUser{}).
			Where("app_id = ? AND end_user_id = ?", appID, endUserID).
			Update("last_seen_at", now).Error; err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).
			Create(&models.ActiveDay{EndUserID: endUserID, Day: day, AppID: appID}).Error
	})
	if err != nil {
		activeMarks.mu.Lock()
		delete(activeMarks.seen, endUserID)
		activeMarks.mu.Unlock()
	}
	return err
}

// entitlementBeforeInTx reads what the identity holds before a grant lands; nil when it holds
// nothing yet.
func entitlementBeforeInTx(tx *gorm.DB, appID, endUserID string) (*models.Entitlement, error) {
	var entitlement models.Entitlement
	err := tx.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&entitlement).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &entitlement, err
}

// levelCreditInput is one payment that earns level points.
type levelCreditInput struct {
	appID, endUserID, purchaseID string
	redeemCodeID                 *string
	paidMinor                    int64
	// timeGrant says the payment bought time; with time running before, or lapsed less than the
	// line's lapse days ago, it is a renewal.
	timeGrant bool
	before    *models.Entitlement
}

// recordLevelCreditInTx keeps a payment for the next settlement, on a line that keeps user levels;
// payments made before the line turned levels on are never counted.
func recordLevelCreditInTx(tx *gorm.DB, input levelCreditInput, now time.Time) error {
	var policy models.LevelPolicy
	err := tx.Select("app_id", "lapse_reset_days").Where("app_id = ?", input.appID).Take(&policy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	renewal := false
	if before := input.before; input.paidMinor > 0 && input.timeGrant && before != nil && before.ExpiresAt != nil && before.ActiveTier != models.TimeTierLife {
		renewal = before.ExpiresAt.After(now.AddDate(0, 0, -policy.LapseResetDays))
	}
	return tx.Create(&models.LevelCredit{
		CreditID: uuid.NewString(), AppID: input.appID, EndUserID: input.endUserID, PurchaseID: input.purchaseID,
		RedeemCodeID: input.redeemCodeID, PaidMinor: max(input.paidMinor, 0), Renewal: renewal, CreatedAt: now,
	}).Error
}

// recordCardCreditInTx keeps the payment behind a redeemed store card for whoever redeemed it,
// with the card's share of what its order paid. Trial cards and cards of console, wholesale or
// in-app orders earn nothing here.
func recordCardCreditInTx(tx *gorm.DB, card *models.RedeemCode, endUserID string, grant Grant, before *models.Entitlement, now time.Time) error {
	if card.Kind != models.RedeemCodeKindPaid || card.PurchaseID == "" {
		return nil
	}
	var lines int64
	if err := tx.Model(&models.LevelPolicy{}).Where("app_id = ?", card.AppID).Count(&lines).Error; err != nil || lines == 0 {
		return err
	}
	var purchase models.Purchase
	if err := tx.Select("purchase_id", "channel", "amount_minor").Where("purchase_id = ?", card.PurchaseID).Take(&purchase).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if purchase.Channel != models.PurchaseChannelStore || purchase.AmountMinor <= 0 {
		return nil
	}
	var cards int64
	if err := tx.Model(&models.RedeemCode{}).Where("purchase_id = ?", card.PurchaseID).Count(&cards).Error; err != nil {
		return err
	}
	cardID := card.RedeemCodeID
	return recordLevelCreditInTx(tx, levelCreditInput{
		appID: card.AppID, endUserID: endUserID, purchaseID: card.PurchaseID, redeemCodeID: &cardID,
		paidMinor: purchase.AmountMinor / max(cards, 1), timeGrant: grant.Kind == GrantTime, before: before,
	}, now)
}

// revokeLevelCreditsInTx marks the payments of a refunded order; what they earned is taken back at
// the next settlement, and what was not settled yet is never given.
func revokeLevelCreditsInTx(tx *gorm.DB, purchaseID string, now time.Time) error {
	return tx.Model(&models.LevelCredit{}).Where("purchase_id = ? AND revoked_at IS NULL", purchaseID).
		Update("revoked_at", now).Error
}

// LevelService runs the daily settlement and reads an identity's levels for the console.
type LevelService struct {
	db *gorm.DB
}

// NewLevelService returns the level service on the given or the default database.
func NewLevelService(db ...*gorm.DB) *LevelService {
	return &LevelService{db: selectServiceDB(db...)}
}

// SettleDue settles, line by line, the business days that ended and were not settled yet, oldest
// first and at most seven days back; a line that just turned levels on starts with yesterday. It
// returns how many line days it settled.
func (s *LevelService) SettleDue(now time.Time) (int, error) {
	yesterday := levelDay(now).AddDate(0, 0, -1)
	earliest := yesterday.AddDate(0, 0, -(levelCatchUpDays - 1))
	var policies []models.LevelPolicy
	if err := s.db.Find(&policies).Error; err != nil {
		return 0, err
	}
	settled := 0
	for i := range policies {
		policy := &policies[i]
		from := yesterday
		if policy.SettledThrough != nil {
			from = levelDay(*policy.SettledThrough).AddDate(0, 0, 1)
		}
		if from.Before(earliest) {
			from = earliest
		}
		for day := from; !day.After(yesterday); day = day.AddDate(0, 0, 1) {
			if err := s.SettleDay(policy, day, now); err != nil {
				return settled, err
			}
			if err := s.db.Model(&models.LevelPolicy{}).Where("app_id = ?", policy.AppID).Update("settled_through", day).Error; err != nil {
				return settled, err
			}
			settled++
		}
	}
	cutoff := levelDay(now).AddDate(0, 0, -activeKeepDays)
	condition, value := instantCondition(s.db, "day", "<", cutoff)
	return settled, s.db.Where(condition, value).Delete(&models.ActiveDay{}).Error
}

// levelLine is what settling one day of one line reads once.
type levelLine struct {
	app        models.App
	policy     *models.LevelPolicy
	thresholds []int64
	features   *lineFeatures
	lineCodes  map[string]bool
	day        time.Time
	dayEnd     time.Time
	monthStart time.Time
	now        time.Time
}

// SettleDay settles one business day of one line for every identity on it that has not been
// settled for that day; enterprise identities take no part.
func (s *LevelService) SettleDay(policy *models.LevelPolicy, day, now time.Time) error {
	line := &levelLine{policy: policy, thresholds: LevelThresholds(policy), day: day, dayEnd: day.AddDate(0, 0, 1), now: now}
	if err := s.db.Where("app_id = ?", policy.AppID).Take(&line.app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	bizDay := biztime.ToBizTime(day)
	line.monthStart = time.Date(bizDay.Year(), bizDay.Month(), 1, 0, 0, 0, 0, biztime.GetBizLocation()).UTC()
	features, err := loadLineFeatures(s.db, policy.AppID)
	if err != nil {
		return err
	}
	line.features = features
	codes, err := LineFeatCodes(s.db, policy.AppID)
	if err != nil {
		return err
	}
	line.lineCodes = map[string]bool{}
	for _, code := range codes {
		line.lineCodes[code] = true
	}
	after := ""
	for {
		var users []models.EndUser
		err := s.db.Where("app_id = ? AND end_user_id > ?", policy.AppID, after).
			Where("NOT EXISTS (SELECT 1 FROM credentials c WHERE c.end_user_id = end_users.end_user_id AND c.organization_id IS NOT NULL)").
			Order("end_user_id").Limit(levelPageSize).Find(&users).Error
		if err != nil || len(users) == 0 {
			return err
		}
		after = users[len(users)-1].EndUserID
		if err := s.settlePage(line, users); err != nil {
			return err
		}
		if len(users) < levelPageSize {
			return nil
		}
	}
}

// levelPage is what one page of identities brings to the settlement, keyed by identity.
type levelPage struct {
	done          map[string]bool
	entitlements  map[string]*models.Entitlement
	active        map[string]map[int64]bool
	credits       map[string][]models.LevelCredit
	clawbacks     map[string][]models.LevelCredit
	month         map[string]*models.LevelLedger
	monthRenewals map[string]int64
	uses          map[string][]models.TelemetryEvent
	trials        map[string][]models.LevelTrial
}

func (s *LevelService) loadPage(line *levelLine, ids []string) (*levelPage, error) {
	page := &levelPage{
		done: map[string]bool{}, entitlements: map[string]*models.Entitlement{}, active: map[string]map[int64]bool{},
		credits: map[string][]models.LevelCredit{}, clawbacks: map[string][]models.LevelCredit{}, month: map[string]*models.LevelLedger{},
		monthRenewals: map[string]int64{}, uses: map[string][]models.TelemetryEvent{}, trials: map[string][]models.LevelTrial{},
	}
	var done []string
	condition, value := instantCondition(s.db, "settle_day", "=", line.day)
	if err := s.db.Model(&models.LevelLedger{}).Where("end_user_id IN ?", ids).Where(condition, value).Pluck("end_user_id", &done).Error; err != nil {
		return nil, err
	}
	for _, id := range done {
		page.done[id] = true
	}
	var entitlements []models.Entitlement
	if err := s.db.Where("app_id = ? AND end_user_id IN ?", line.app.AppID, ids).Find(&entitlements).Error; err != nil {
		return nil, err
	}
	for i := range entitlements {
		page.entitlements[entitlements[i].EndUserID] = &entitlements[i]
	}
	var marks []models.ActiveDay
	since, sinceValue := instantCondition(s.db, "day", ">=", line.day.AddDate(0, 0, -(activeKeepDays-1)))
	until, untilValue := instantCondition(s.db, "day", "<", line.dayEnd)
	if err := s.db.Where("end_user_id IN ?", ids).Where(since, sinceValue).Where(until, untilValue).Find(&marks).Error; err != nil {
		return nil, err
	}
	for _, mark := range marks {
		if page.active[mark.EndUserID] == nil {
			page.active[mark.EndUserID] = map[int64]bool{}
		}
		page.active[mark.EndUserID][levelDay(mark.Day).Unix()] = true
	}
	var credits []models.LevelCredit
	from, fromValue := instantCondition(s.db, "created_at", ">=", line.day)
	to, toValue := instantCondition(s.db, "created_at", "<", line.dayEnd)
	if err := s.db.Where("end_user_id IN ? AND settled_day IS NULL AND revoked_at IS NULL", ids).
		Where(from, fromValue).Where(to, toValue).Order("created_at, credit_id").Find(&credits).Error; err != nil {
		return nil, err
	}
	for _, credit := range credits {
		page.credits[credit.EndUserID] = append(page.credits[credit.EndUserID], credit)
	}
	var clawbacks []models.LevelCredit
	revoked, revokedValue := instantCondition(s.db, "revoked_at", "<", line.dayEnd)
	if err := s.db.Where("end_user_id IN ? AND points > 0 AND deducted_day IS NULL AND revoked_at IS NOT NULL", ids).
		Where(revoked, revokedValue).Find(&clawbacks).Error; err != nil {
		return nil, err
	}
	for _, credit := range clawbacks {
		page.clawbacks[credit.EndUserID] = append(page.clawbacks[credit.EndUserID], credit)
	}
	var month []struct {
		EndUserID                                  string
		NormalEarned, AdvancedEarned, ActiveEarned int64
	}
	monthFrom, monthFromValue := instantCondition(s.db, "settle_day", ">=", line.monthStart)
	monthTo, monthToValue := instantCondition(s.db, "settle_day", "<", line.day)
	if err := s.db.Model(&models.LevelLedger{}).
		Select("end_user_id, SUM(normal_earned) AS normal_earned, SUM(advanced_earned) AS advanced_earned, SUM(active_earned) AS active_earned").
		Where("end_user_id IN ?", ids).Where(monthFrom, monthFromValue).Where(monthTo, monthToValue).
		Group("end_user_id").Scan(&month).Error; err != nil {
		return nil, err
	}
	for _, row := range month {
		page.month[row.EndUserID] = &models.LevelLedger{NormalEarned: row.NormalEarned, AdvancedEarned: row.AdvancedEarned, ActiveEarned: row.ActiveEarned}
	}
	var renewals []struct {
		EndUserID string
		Count     int64
	}
	renFrom, renFromValue := instantCondition(s.db, "settled_day", ">=", line.monthStart)
	renTo, renToValue := instantCondition(s.db, "settled_day", "<", line.day)
	if err := s.db.Model(&models.LevelCredit{}).
		Select("end_user_id, COUNT(*) AS count").
		Where("app_id = ? AND end_user_id IN ? AND renewal = ? AND paid_minor > 0 AND settled_day IS NOT NULL AND revoked_at IS NULL",
			line.app.AppID, ids, true).
		Where(renFrom, renFromValue).Where(renTo, renToValue).
		Group("end_user_id").Scan(&renewals).Error; err != nil {
		return nil, err
	}
	for _, row := range renewals {
		page.monthRenewals[row.EndUserID] = row.Count
	}
	if line.policy.TelemetryScoring {
		var uses []models.TelemetryEvent
		ingestedFrom, ingestedFromValue := instantCondition(s.db, "ingested_at", ">=", line.day)
		ingestedTo, ingestedToValue := instantCondition(s.db, "ingested_at", "<", line.dayEnd)
		if err := s.db.Select("end_user_id", "event_type", "feat_code", "occurred_at").
			Where("app_id = ? AND end_user_id IN ? AND feat_code <> ''", line.app.AppID, ids).
			Where(ingestedFrom, ingestedFromValue).Where(ingestedTo, ingestedToValue).
			Order("occurred_at").Find(&uses).Error; err != nil {
			return nil, err
		}
		for _, use := range uses {
			page.uses[use.EndUserID] = append(page.uses[use.EndUserID], use)
		}
	}
	var trials []models.LevelTrial
	if err := s.db.Where("app_id = ? AND end_user_id IN ?", line.app.AppID, ids).Find(&trials).Error; err != nil {
		return nil, err
	}
	for _, trial := range trials {
		page.trials[trial.EndUserID] = append(page.trials[trial.EndUserID], trial)
	}
	return page, nil
}

func (s *LevelService) settlePage(line *levelLine, users []models.EndUser) error {
	ids := make([]string, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.EndUserID)
	}
	page, err := s.loadPage(line, ids)
	if err != nil {
		return err
	}

	type pendingSettlement struct {
		endUserID string
		outcome   levelOutcome
	}
	pending := make([]pendingSettlement, 0, len(users))
	for i := range users {
		if page.done[users[i].EndUserID] {
			continue
		}
		outcome := line.settle(page, &users[i])
		if !outcome.write && len(outcome.user) == 0 && len(outcome.creditsPaid) == 0 && len(outcome.clawed) == 0 && len(outcome.trials) == 0 {
			continue
		}
		pending = append(pending, pendingSettlement{endUserID: users[i].EndUserID, outcome: outcome})
	}
	if len(pending) == 0 {
		return nil
	}

	// Commit an entire page inside one transaction so SQLite does not fsync/commit once per user.
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, item := range pending {
			if err := applyLevelOutcomeTx(tx, line.day, item.endUserID, item.outcome); err != nil {
				return err
			}
		}
		return nil
	})
}

// levelOutcome is one identity's settled day.
type levelOutcome struct {
	ledger      models.LevelLedger
	write       bool
	user        map[string]any
	creditsPaid map[string]int64
	clawed      []string
	trials      []models.LevelTrial
}

func applyLevelOutcomeTx(tx *gorm.DB, day time.Time, endUserID string, outcome levelOutcome) error {
	if outcome.write {
		created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&outcome.ledger)
		if created.Error != nil || created.RowsAffected == 0 {
			// Someone settled this identity's day first.
			return created.Error
		}
	}
	if len(outcome.user) > 0 {
		if err := tx.Model(&models.EndUser{}).Where("end_user_id = ?", endUserID).Updates(outcome.user).Error; err != nil {
			return err
		}
	}
	for creditID, points := range outcome.creditsPaid {
		if err := tx.Model(&models.LevelCredit{}).Where("credit_id = ?", creditID).
			Updates(map[string]any{"points": points, "settled_day": day}).Error; err != nil {
			return err
		}
	}
	if len(outcome.clawed) > 0 {
		if err := tx.Model(&models.LevelCredit{}).Where("credit_id IN ?", outcome.clawed).Update("deducted_day", day).Error; err != nil {
			return err
		}
	}
	if len(outcome.trials) > 0 {
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&outcome.trials).Error
	}
	return nil
}

// settle works out one identity's day without writing anything.
func (line *levelLine) settle(page *levelPage, user *models.EndUser) levelOutcome {
	policy := line.policy
	outcome := levelOutcome{user: map[string]any{}, creditsPaid: map[string]int64{}}
	entitlement := page.entitlements[user.EndUserID]
	if entitlement == nil {
		entitlement = &models.Entitlement{AppID: line.app.AppID, EndUserID: user.EndUserID}
	}
	timeBilled := line.app.BillingMode != models.BillingModePoints
	month := page.month[user.EndUserID]
	if month == nil {
		month = &models.LevelLedger{}
	}

	// Feature use: a code the identity holds counts as advanced, a code nothing on the line sells
	// as normal, anything else not at all; one use of a code counts once a minute.
	var normalUses, advancedUses int64
	if policy.TelemetryScoring {
		held := map[string]bool{}
		for _, code := range line.features.effective(featureInput{
			entitlement: entitlement, timeBilled: timeBilled, level: user.Level, trials: page.trials[user.EndUserID],
		}, line.day) {
			held[code] = true
		}
		last := map[string]time.Time{}
		for _, use := range page.uses[user.EndUserID] {
			key := use.EventType + "\x00" + use.FeatCode
			if previous, seen := last[key]; seen && use.OccurredAt.Sub(previous) < levelUseWindow {
				continue
			}
			last[key] = use.OccurredAt
			switch {
			case held[use.FeatCode]:
				advancedUses++
			case !line.lineCodes[use.FeatCode]:
				normalUses++
			}
		}
	}
	normal := capped(normalUses*int64(policy.NormalPoints), int64(policy.NormalMonthlyCap)-month.NormalEarned)
	advanced := capped(advancedUses*int64(policy.AdvancedPoints), int64(policy.AdvancedMonthlyCap)-month.AdvancedEarned)

	// Activity: online today, and on a Sunday online every day of the week.
	var active int64
	marks := page.active[user.EndUserID]
	if marks[line.day.Unix()] {
		active = int64(policy.DailyActivePoints)
		if biztime.ToBizTime(line.day).Weekday() == time.Sunday {
			whole := true
			for back := 1; back < 7; back++ {
				whole = whole && marks[line.day.AddDate(0, 0, -back).Unix()]
			}
			if whole {
				active += int64(policy.WeeklyActivePoints)
			}
		}
	}
	active = capped(active, int64(policy.ActiveMonthlyCap)-month.ActiveEarned)

	// Payments and renewals: each payment on its own, whole points only; zero-payment credits
	// never earn renewal points and paid renewals are capped per user per business month.
	var paid int64
	renewalsUsed := page.monthRenewals[user.EndUserID]
	for _, credit := range page.credits[user.EndUserID] {
		points := int64(0)
		if policy.YuanPerPoint > 0 && credit.PaidMinor > 0 {
			points = credit.PaidMinor / (int64(policy.YuanPerPoint) * 100)
		}
		if credit.Renewal && credit.PaidMinor > 0 && renewalsUsed < levelRenewalMonthlyLimit {
			points += int64(policy.RenewalPoints)
			renewalsUsed++
		}
		outcome.creditsPaid[credit.CreditID] = points
		paid += points
	}

	// Seniority, on a time-billed line: unbroken subscription from SeniorSince, cleared by a lapse
	// longer than the lapse days.
	var seniority int64
	if timeBilled {
		subscribed := entitlement.ActiveTier == models.TimeTierLife ||
			entitlement.ExpiresAt != nil && !entitlement.ExpiresAt.Before(line.dayEnd)
		switch {
		case subscribed && user.SeniorSince == nil:
			outcome.user["senior_since"] = line.day
		case subscribed && policy.SeniorityMonths > 0:
			start := biztime.ToBizTime(*user.SeniorSince)
			current := biztime.ToBizTime(line.day)
			months := (current.Year()-start.Year())*12 + int(current.Month()) - int(start.Month())
			if months > 0 && months%policy.SeniorityMonths == 0 && levelDay(start.AddDate(0, months, 0)).Equal(line.day) {
				seniority = int64(policy.SeniorityPoints)
			}
		case !subscribed && user.SeniorSince != nil:
			lapsed := entitlement.ExpiresAt == nil || entitlement.ExpiresAt.Before(line.dayEnd.AddDate(0, 0, -policy.LapseResetDays))
			if lapsed {
				outcome.user["senior_since"] = nil
			}
		}
	}

	room := max(int64(policy.PointsCap)-user.LevelPoints, 0)
	earned := min(normal+advanced+active+paid+seniority, room)
	balance := user.LevelPoints + earned

	// Refunds take back what their payments earned; idleness costs a share of the points on the
	// day it reaches the idle days and every 30 days after.
	var deducted int64
	for _, credit := range page.clawbacks[user.EndUserID] {
		deducted += credit.Points
		outcome.clawed = append(outcome.clawed, credit.CreditID)
	}
	if policy.IdleDecayDays > 0 && policy.IdleDecayPercent > 0 {
		lastOnline := levelDay(user.CreatedAt)
		if user.LastSeenAt != nil && user.LastSeenAt.After(lastOnline) {
			lastOnline = levelDay(*user.LastSeenAt)
		}
		for back := 0; back < activeKeepDays; back++ {
			if day := line.day.AddDate(0, 0, -back); marks[day.Unix()] {
				if day.After(lastOnline) {
					lastOnline = day
				}
				break
			}
		}
		idle := int(line.day.Sub(lastOnline).Hours() / 24)
		if idle >= policy.IdleDecayDays && (idle-policy.IdleDecayDays)%levelIdleStep == 0 {
			deducted += max(balance-deducted, 0) * int64(policy.IdleDecayPercent) / 100
		}
	}
	deducted = min(deducted, balance)
	balance -= deducted

	// The level follows the points at once on the way up, and on the way down only once the hold
	// that the last rise started is over.
	level, computed := user.Level, levelFor(line.thresholds, balance)
	switch {
	case computed > user.Level:
		level = computed
		outcome.user["level_held_until"] = line.dayEnd.AddDate(0, 0, policy.HoldDays)
	case computed < user.Level && (user.LevelHeldUntil == nil || !user.LevelHeldUntil.After(line.day)):
		level = computed
	}

	// A first reach of a sale edition's trial level brings its trial, once per edition.
	rank := line.features.rankOf(entitlement)
	had := map[string]bool{}
	for _, trial := range page.trials[user.EndUserID] {
		had[trial.EditionID] = true
	}
	for _, edition := range line.features.editions {
		if edition.Kind != models.EditionKindSale || edition.TrialLevel <= 0 || edition.TrialDays <= 0 ||
			level < edition.TrialLevel || edition.Rank <= rank || had[edition.EditionID] {
			continue
		}
		outcome.trials = append(outcome.trials, models.LevelTrial{
			TrialID: uuid.NewString(), AppID: line.app.AppID, EndUserID: user.EndUserID, EditionID: edition.EditionID,
			StartedAt: line.now, EndsAt: line.now.AddDate(0, 0, edition.TrialDays),
		})
	}

	if earned != 0 || deducted != 0 || level != user.Level {
		outcome.write = true
		outcome.ledger = models.LevelLedger{
			LedgerID: uuid.NewString(), AppID: line.app.AppID, EndUserID: user.EndUserID, SettleDay: line.day,
			Earned: earned, NormalEarned: normal, AdvancedEarned: advanced, ActiveEarned: active,
			Deducted: deducted, Balance: balance, Level: level,
		}
		outcome.user["level_points"], outcome.user["level"] = balance, level
	}
	return outcome
}

// capped keeps points within what the month still allows.
func capped(points, room int64) int64 {
	return max(min(points, room), 0)
}

// LevelView is an identity's level for the console: the level and points, how far the next level
// is, how long the level is held, its level trials and its latest ledger rows.
type LevelView struct {
	Enabled   bool              `json:"enabled"`
	Level     int               `json:"level"`
	Points    int64             `json:"points"`
	NextGap   *int64            `json:"next_gap,omitempty"`
	HeldUntil *time.Time        `json:"held_until,omitempty"`
	Trials    []LevelTrialView  `json:"trials"`
	Ledger    []LevelLedgerView `json:"ledger"`
}

// LevelTrialView is one level trial of an identity.
type LevelTrialView struct {
	EditionName string    `json:"edition_name"`
	EndsAt      time.Time `json:"ends_at"`
}

// LevelLedgerView is one settled day of an identity.
type LevelLedgerView struct {
	Day      time.Time `json:"day"`
	Earned   int64     `json:"earned"`
	Deducted int64     `json:"deducted"`
	Balance  int64     `json:"balance"`
	Level    int       `json:"level"`
}

// IdentityLevel reads an identity's level on its line. An enterprise identity, or a line without
// user levels, reads as not enabled.
func (s *LevelService) IdentityLevel(appID, endUserID string) (*LevelView, error) {
	view := &LevelView{Trials: []LevelTrialView{}, Ledger: []LevelLedgerView{}}
	var policy models.LevelPolicy
	err := s.db.Where("app_id = ?", appID).Take(&policy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return view, nil
	}
	if err != nil {
		return nil, err
	}
	var enterprise int64
	if err := s.db.Model(&models.Credential{}).Where("end_user_id = ? AND organization_id IS NOT NULL", endUserID).Count(&enterprise).Error; err != nil {
		return nil, err
	}
	if enterprise > 0 {
		return view, nil
	}
	var user models.EndUser
	if err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrEndUserNotFound
		}
		return nil, err
	}
	view.Enabled, view.Level, view.Points, view.HeldUntil = true, user.Level, user.LevelPoints, user.LevelHeldUntil
	if gap, ok := nextLevelGap(LevelThresholds(&policy), user.LevelPoints); ok {
		view.NextGap = &gap
	}
	var trials []models.LevelTrial
	if err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Order("ends_at DESC").Find(&trials).Error; err != nil {
		return nil, err
	}
	features, err := loadLineFeatures(s.db, appID)
	if err != nil {
		return nil, err
	}
	for _, trial := range trials {
		name := ""
		if edition := features.edition(trial.EditionID); edition != nil {
			name = edition.Name
		}
		view.Trials = append(view.Trials, LevelTrialView{EditionName: name, EndsAt: trial.EndsAt})
	}
	var rows []models.LevelLedger
	if err := s.db.Where("end_user_id = ?", endUserID).Order(newestFirst(s.db, "settle_day", "ledger_id")).
		Limit(levelLedgerShown).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		view.Ledger = append(view.Ledger, LevelLedgerView{Day: row.SettleDay, Earned: row.Earned, Deducted: row.Deducted, Balance: row.Balance, Level: row.Level})
	}
	slices.SortStableFunc(view.Ledger, func(a, b LevelLedgerView) int { return b.Day.Compare(a.Day) })
	return view, nil
}
