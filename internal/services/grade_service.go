package services

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	// ErrGradeFilterInvalid is returned for a kind the grade page does not know.
	ErrGradeFilterInvalid = errors.New("grade filter invalid")
	// ErrGradeAgentNotFound is returned for an agent that is not the owner's.
	ErrGradeAgentNotFound = errors.New("grade agent not found")
)

const (
	// gradeKeepPeriods is how many periods in a row below the keep line take a grade down:
	// one slow month is usually the season.
	gradeKeepPeriods = 2
	// gradeCatchUpMonths caps how far back a close goes for an agent that never had a period.
	gradeCatchUpMonths = 24
	// gradeHistoryMax caps the periods a history shows.
	gradeHistoryMax = 60
)

// monthStart is the first instant of the month t is in, in the business time zone.
func monthStart(t time.Time) time.Time {
	local := t.In(biztime.GetBizLocation())
	return time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, local.Location())
}

// gradeStep is where a period leaves an agent.
type gradeStep struct {
	grade, low, zero int
	rateBps          int64
	stopLinks        bool
}

// nextGrade works out the period that just ended: reaching a
// higher threshold moves straight up to the highest one reached; otherwise two periods in a row
// under the current grade's keep line take it down one; zero sales for the program's periods stop
// his links and start the count again. The previous grade is read on the ladder as it is now.
func nextGrade(previous models.AgentPeriod, ladder models.AgentRateLadder, net int64, zeroLimit int) gradeStep {
	step := gradeStep{}
	if net <= 0 {
		step.zero = previous.ZeroStreak + 1
		if step.zero >= zeroLimit {
			step.stopLinks, step.zero = true, 0
		}
	}
	if len(ladder) == 0 {
		return step
	}
	current := min(max(previous.Grade, 1), len(ladder))
	reached := 1
	for index, rung := range ladder {
		if net >= rung.ThresholdMinor {
			reached = index + 1
		}
	}
	step.grade = current
	switch keep := ladder[current-1].KeepMinor; {
	case reached > current:
		step.grade = reached
	case current > 1 && keep > 0 && net < keep:
		step.low = previous.LowStreak + 1
		if step.low >= gradeKeepPeriods {
			step.grade, step.low = current-1, 0
		}
	}
	step.rateBps = ladder[step.grade-1].RateBps
	return step
}

// gradeRate is the rate of a grade on a ladder as it stands; a ladder that shrank gives its top.
func gradeRate(ladder models.AgentRateLadder, grade int) int64 {
	if len(ladder) == 0 {
		return 0
	}
	return ladder[min(max(grade, 1), len(ladder))-1].RateBps
}

// currentGrade is the grade an agent is in at now: the one the latest period before this month
// left him in, the first for an agent without one.
func currentGrade(db *gorm.DB, agentID string, now time.Time) (*models.AgentPeriod, error) {
	condition, at := instantCondition(db, "period_start", "<", monthStart(now))
	var period models.AgentPeriod
	err := db.Where("agent_id = ?", agentID).Where(condition, at).Order(newestFirst(db, "period_start", "period_id")).Take(&period).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &period, nil
}

// agentTeam lists an agent and everyone below him, deleted downlines included: what they sold in
// the month still counts.
func agentTeam(db *gorm.DB, agentID string) ([]string, error) {
	team := []string{agentID}
	level := []string{agentID}
	for depth := 1; depth < len(commissionTiers) && len(level) > 0; depth++ {
		var below []string
		if err := db.Unscoped().Model(&models.Agent{}).Where("parent_agent_id IN ?", level).Pluck("agent_id", &below).Error; err != nil {
			return nil, err
		}
		below = slices.DeleteFunc(below, func(id string) bool { return slices.Contains(team, id) })
		team = append(team, below...)
		level = below
	}
	return team, nil
}

// teamNet sums the net sales of agents in a span: the shop and in-app orders recorded for them and
// their wholesale buys fulfilled in it, less refunds that went through in it of orders that had been
// fulfilled.
func teamNet(db *gorm.DB, agentIDs []string, currency string, start, end time.Time) (int64, error) {
	if len(agentIDs) == 0 {
		return 0, nil
	}
	inSpan := func(query *gorm.DB, column string) *gorm.DB {
		from, fromAt := instantCondition(db, column, ">=", start)
		to, toAt := instantCondition(db, column, "<", end)
		return query.Where(from, fromAt).Where(to, toAt)
	}
	sum := func(query *gorm.DB, column string) (int64, error) {
		var total int64
		err := query.Select("COALESCE(SUM(" + column + "), 0)").Scan(&total).Error
		return total, err
	}
	sold, err := sum(inSpan(db.Model(&models.Purchase{}).Where("channel IN ? AND sold_by_agent_id IN ? AND amount_minor > 0 AND currency = ?",
		commissionChannels, agentIDs, currency), "fulfilled_at"), "amount_minor")
	if err != nil {
		return 0, err
	}
	bought, err := sum(inSpan(db.Model(&models.Purchase{}).Where("channel = ? AND buyer_agent_id IN ? AND amount_minor > 0 AND currency = ?",
		models.PurchaseChannelWholesale, agentIDs, currency), "fulfilled_at"), "amount_minor")
	if err != nil {
		return 0, err
	}
	refunded, err := sum(inSpan(db.Table("refund_asks AS r").Joins("JOIN purchases AS p ON p.purchase_id = r.purchase_id").
		Where("r.status = ? AND p.channel IN ? AND p.sold_by_agent_id IN ? AND p.fulfilled_at IS NOT NULL AND p.amount_minor > 0 AND p.currency = ?",
			models.RefundAskRefunded, commissionChannels, agentIDs, currency), "r.resolved_at"), "p.amount_minor")
	if err != nil {
		return 0, err
	}
	return sold + bought - refunded, nil
}

// GradeService writes agents' monthly periods and reads their grades.
type GradeService struct {
	db *gorm.DB
}

// NewGradeService creates the service. A DB may be injected for tests.
func NewGradeService(db ...*gorm.DB) *GradeService {
	return &GradeService{db: selectServiceDB(db...)}
}

// ownerProgram reads an owner's program, the defaults when he never saved one.
func ownerProgram(db *gorm.DB, ownerID string) (models.AgentProgram, error) {
	program := models.AgentProgram{UserID: ownerID, Currency: models.CurrencyCNY, ZeroStreakLimit: models.AgentProgramZeroStreakLimitDefault,
		RenewWindowDays: models.AgentProgramRenewWindowDaysDefault}
	err := db.Where("user_id = ?", ownerID).Take(&program).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return program, nil
	}
	if program.ZeroStreakLimit < 1 {
		program.ZeroStreakLimit = models.AgentProgramZeroStreakLimitDefault
	}
	return program, err
}

// Close writes the periods that are over and not written yet, for every agent not deleted, in
// order from the month after his last one, or the month he was created in.
// It says how many it wrote.
func (s *GradeService) Close(now time.Time) (int, error) {
	month := monthStart(now)
	var agents []models.Agent
	if err := s.db.Select("agent_id", "user_id", "created_at").Order("created_at, agent_id").Find(&agents).Error; err != nil {
		return 0, err
	}
	programs := map[string]models.AgentProgram{}
	written := 0
	for _, agent := range agents {
		program, ok := programs[agent.UserID]
		if !ok {
			var err error
			if program, err = ownerProgram(s.db, agent.UserID); err != nil {
				return written, err
			}
			programs[agent.UserID] = program
		}
		var last models.AgentPeriod
		err := s.db.Where("agent_id = ?", agent.AgentID).Order(newestFirst(s.db, "period_start", "period_id")).Take(&last).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return written, err
		}
		start := monthStart(agent.CreatedAt)
		if err == nil {
			start = monthStart(last.PeriodStart).AddDate(0, 1, 0)
		} else {
			last = models.AgentPeriod{}
		}
		if floor := month.AddDate(0, -gradeCatchUpMonths, 0); start.Before(floor) {
			start = floor
		}
		for ; start.Before(month); start = start.AddDate(0, 1, 0) {
			period, err := s.closeOne(agent.AgentID, program, last, start, now)
			if err != nil {
				return written, err
			}
			last = *period
			written++
		}
	}
	return written, nil
}

// closeOne writes one agent's period starting at start and, when its zero streak reaches the
// program's limit, takes back his links in the same transaction.
func (s *GradeService) closeOne(agentID string, program models.AgentProgram, previous models.AgentPeriod, start, now time.Time) (*models.AgentPeriod, error) {
	team, err := agentTeam(s.db, agentID)
	if err != nil {
		return nil, err
	}
	net, err := teamNet(s.db, team, program.Currency, start, start.AddDate(0, 1, 0))
	if err != nil {
		return nil, err
	}
	var terms models.AgentTerms
	if err := s.db.Select("agent_id", "rate_ladder").Where("agent_id = ?", agentID).Take(&terms).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	step := nextGrade(previous, terms.RateLadder, net, program.ZeroStreakLimit)
	period := &models.AgentPeriod{PeriodID: uuid.NewString(), AgentID: agentID, Currency: program.Currency, NetGMVMinor: net, Grade: step.grade,
		NextRateBps: step.rateBps, LowStreak: step.low, ZeroStreak: step.zero, PeriodStart: start, CreatedAt: now}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(period).Error; err != nil {
			return err
		}
		if step.stopLinks {
			return retireAgentStoreLinks(tx, agentID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return period, nil
}

// RunClosePass runs one close; the scheduler calls it, and failures are logged rather than returned.
func (s *GradeService) RunClosePass(now time.Time) {
	written, err := s.Close(now)
	if kit.Logger == nil {
		return
	}
	if err != nil {
		kit.Logger.Warn("agent period close failed", zap.Error(err))
	} else if written > 0 {
		kit.Logger.Info("agent periods written", zap.Int("count", written))
	}
}

// AgentGrade is where one agent stands now: the grade the last period left him in and its rate on
// his ladder today, this month's net sales so far and how far they are from the next threshold
// and the keep line.
type AgentGrade struct {
	AgentID            string     `json:"agent_id"`
	Name               string     `json:"name"`
	Kind               string     `json:"kind"`
	Status             string     `json:"status"`
	Grade              int        `json:"grade"`
	RateBps            int64      `json:"rate_bps"`
	Steps              int        `json:"steps"`
	NetMinor           int64      `json:"net_minor"`
	OwnMinor           int64      `json:"own_minor"`
	NextThresholdMinor *int64     `json:"next_threshold_minor"`
	KeepMinor          *int64     `json:"keep_minor"`
	LowStreak          int        `json:"low_streak"`
	ZeroStreak         int        `json:"zero_streak"`
	GradedPeriod       *time.Time `json:"graded_period"`
}

// GradeFilter narrows the grade list by a search over names and accounts and by kind.
type GradeFilter struct {
	Query, Kind string
}

// GradeList is the owner's agents with where they stand, this month's start and the program's
// limit of periods without sales.
type GradeList struct {
	Items           []AgentGrade `json:"items"`
	PeriodStart     time.Time    `json:"period_start"`
	ZeroStreakLimit int          `json:"zero_streak_limit"`
}

// gradeOf works out where an agent stands at now.
func (s *GradeService) gradeOf(agent models.Agent, ladder models.AgentRateLadder, currency string, now time.Time) (AgentGrade, error) {
	view := AgentGrade{AgentID: agent.AgentID, Name: agent.Name, Kind: agent.Kind, Status: agent.Status, Steps: len(ladder)}
	period, err := currentGrade(s.db, agent.AgentID, now)
	if err != nil {
		return view, err
	}
	if period != nil {
		view.LowStreak, view.ZeroStreak = period.LowStreak, period.ZeroStreak
		graded := period.PeriodStart
		view.GradedPeriod = &graded
	}
	if len(ladder) > 0 {
		view.Grade = 1
		if period != nil {
			view.Grade = min(max(period.Grade, 1), len(ladder))
		}
		view.RateBps = ladder[view.Grade-1].RateBps
		if view.Grade < len(ladder) {
			next := ladder[view.Grade].ThresholdMinor
			view.NextThresholdMinor = &next
		}
		if keep := ladder[view.Grade-1].KeepMinor; view.Grade > 1 && keep > 0 {
			view.KeepMinor = &keep
		}
	}
	start := monthStart(now)
	team, err := agentTeam(s.db, agent.AgentID)
	if err != nil {
		return view, err
	}
	if view.NetMinor, err = teamNet(s.db, team, currency, start, start.AddDate(0, 1, 0)); err != nil {
		return view, err
	}
	view.OwnMinor, err = teamNet(s.db, []string{agent.AgentID}, currency, start, start.AddDate(0, 1, 0))
	return view, err
}

// ladders reads the ladders of agents.
func agentLadders(db *gorm.DB, agentIDs []string) (map[string]models.AgentRateLadder, error) {
	ladders := map[string]models.AgentRateLadder{}
	if len(agentIDs) == 0 {
		return ladders, nil
	}
	var terms []models.AgentTerms
	if err := db.Select("agent_id", "rate_ladder").Where("agent_id IN ?", agentIDs).Find(&terms).Error; err != nil {
		return nil, err
	}
	for _, row := range terms {
		ladders[row.AgentID] = row.RateLadder
	}
	return ladders, nil
}

// List reads where each of the owner's agents stands now, the highest net sales this month first.
func (s *GradeService) List(ownerID string, filter GradeFilter, now time.Time) (*GradeList, error) {
	query := s.db.Model(&models.Agent{}).Where("user_id = ?", ownerID)
	switch filter.Kind {
	case "":
	case models.AgentKindPromoter, models.AgentKindWholesaler:
		query = query.Where("kind = ?", filter.Kind)
	default:
		return nil, ErrGradeFilterInvalid
	}
	if keyword := kit.SanitizeSearchKeyword(strings.TrimSpace(filter.Query)); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("(name LIKE ? OR username LIKE ?)", like, like)
	}
	var agents []models.Agent
	if err := query.Find(&agents).Error; err != nil {
		return nil, err
	}
	program, err := ownerProgram(s.db, ownerID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(agents))
	for _, agent := range agents {
		ids = append(ids, agent.AgentID)
	}
	ladders, err := agentLadders(s.db, ids)
	if err != nil {
		return nil, err
	}
	list := &GradeList{Items: make([]AgentGrade, 0, len(agents)), PeriodStart: monthStart(now), ZeroStreakLimit: program.ZeroStreakLimit}
	for _, agent := range agents {
		view, err := s.gradeOf(agent, ladders[agent.AgentID], program.Currency, now)
		if err != nil {
			return nil, err
		}
		list.Items = append(list.Items, view)
	}
	slices.SortStableFunc(list.Items, func(a, b AgentGrade) int {
		return cmp.Or(cmp.Compare(b.NetMinor, a.NetMinor), strings.Compare(a.Name, b.Name))
	})
	return list, nil
}

// Periods reads an agent's periods, the newest first.
func (s *GradeService) Periods(agentID string) ([]models.AgentPeriod, error) {
	periods := []models.AgentPeriod{}
	err := s.db.Where("agent_id = ?", agentID).Order(newestFirst(s.db, "period_start", "period_id")).Limit(gradeHistoryMax).Find(&periods).Error
	return periods, err
}

// OwnerPeriods reads the periods of one of the owner's agents.
func (s *GradeService) OwnerPeriods(ownerID, agentID string) ([]models.AgentPeriod, error) {
	var count int64
	if err := s.db.Model(&models.Agent{}).Where("agent_id = ? AND user_id = ?", agentID, ownerID).Count(&count).Error; err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, ErrGradeAgentNotFound
	}
	return s.Periods(agentID)
}

// AgentGradeCard is an agent's own page: where he stands, his ladder and his periods. Of his
// downlines he sees only their total.
type AgentGradeCard struct {
	Current         AgentGrade             `json:"current"`
	DownlineMinor   int64                  `json:"downline_minor"`
	Ladder          models.AgentRateLadder `json:"ladder"`
	Periods         []models.AgentPeriod   `json:"periods"`
	PeriodStart     time.Time              `json:"period_start"`
	ZeroStreakLimit int                    `json:"zero_streak_limit"`
}

// AgentCard reads an agent's own grade page.
func (s *GradeService) AgentCard(agent *models.Agent, now time.Time) (*AgentGradeCard, error) {
	program, err := ownerProgram(s.db, agent.UserID)
	if err != nil {
		return nil, err
	}
	ladders, err := agentLadders(s.db, []string{agent.AgentID})
	if err != nil {
		return nil, err
	}
	ladder := ladders[agent.AgentID]
	if ladder == nil {
		ladder = models.AgentRateLadder{}
	}
	current, err := s.gradeOf(*agent, ladder, program.Currency, now)
	if err != nil {
		return nil, err
	}
	periods, err := s.Periods(agent.AgentID)
	if err != nil {
		return nil, err
	}
	for i := range periods {
		periods[i].AgentID, periods[i].PeriodID = "", ""
	}
	return &AgentGradeCard{Current: current, DownlineMinor: current.NetMinor - current.OwnMinor, Ladder: ladder, Periods: periods,
		PeriodStart: monthStart(now), ZeroStreakLimit: program.ZeroStreakLimit}, nil
}
