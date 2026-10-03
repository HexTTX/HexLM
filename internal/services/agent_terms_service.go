package services

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// agentRateBpsMax is a rate of 100%.
	agentRateBpsMax = 10000
	// agentLadderAmountMax caps a threshold or keep line at one hundred million yuan.
	agentLadderAmountMax = 10_000_000_000
	// agentWholesaleDiscountMinBps is the least share of the list price a wholesaler pays, 1%.
	agentWholesaleDiscountMinBps = 100
	// agentWholesaleMinQtyMax caps a wholesale minimum order.
	agentWholesaleMinQtyMax = 100000
	agentRenewWindowDaysMax = 365
	agentZeroStreakLimitMax = 12
)

var (
	// ErrAgentKindInvalid is returned for a kind other than promoter or wholesaler.
	ErrAgentKindInvalid = errors.New("agent kind invalid")
	// ErrAgentParentInvalid is returned for an upline that is not another of the owner's agents,
	// or is the agent himself or one of his downline.
	ErrAgentParentInvalid = errors.New("agent upline invalid")
	// ErrAgentChainTooDeep is returned when hanging an agent under an upline would make the chain
	// deeper than three levels.
	ErrAgentChainTooDeep = errors.New("agent chain deeper than three levels")
	// ErrAgentWholesaleTermsInvalid is returned for a discount outside 1% to 100% or a minimum
	// order below one card.
	ErrAgentWholesaleTermsInvalid = errors.New("agent wholesale terms invalid")
	// ErrAgentHasDownline is returned when deleting an agent who still has agents under him.
	ErrAgentHasDownline = errors.New("agent still has a downline")
	// ErrAgentProgramInvalid is returned for a renewal window or a zero-sales limit out of range.
	ErrAgentProgramInvalid = errors.New("agent program invalid")
)

// AgentLadderError says what is wrong with a rate ladder, row by row as the owner fills it in.
type AgentLadderError struct {
	Reason string
}

func (e *AgentLadderError) Error() string {
	return "agent rate ladder invalid: " + e.Reason
}

func ladderError(format string, args ...any) error {
	return &AgentLadderError{Reason: fmt.Sprintf(format, args...)}
}

// NormalizeAgentLadder checks a rate ladder: at most five tiers, the
// first starting at zero without a keep line, thresholds and rates rising tier by tier, and each
// later tier's keep line above zero and not above its own threshold. An empty ladder is allowed:
// the agent then earns nothing.
func NormalizeAgentLadder(ladder models.AgentRateLadder) (models.AgentRateLadder, error) {
	if len(ladder) == 0 {
		return models.AgentRateLadder{}, nil
	}
	if len(ladder) > models.AgentTermsMaxSteps {
		return nil, ladderError("最多 %d 档", models.AgentTermsMaxSteps)
	}
	for i, step := range ladder {
		tier := i + 1
		if step.RateBps < 0 || step.RateBps > agentRateBpsMax {
			return nil, ladderError("第 %d 档的费率要在 0%% 到 100%% 之间", tier)
		}
		if step.ThresholdMinor < 0 || step.ThresholdMinor > agentLadderAmountMax || step.KeepMinor < 0 || step.KeepMinor > agentLadderAmountMax {
			return nil, ladderError("第 %d 档的金额超出范围", tier)
		}
		if i == 0 {
			if step.ThresholdMinor != 0 || step.KeepMinor != 0 {
				return nil, ladderError("第一档门槛为零，没有保级线")
			}
			continue
		}
		previous := ladder[i-1]
		if step.ThresholdMinor <= previous.ThresholdMinor {
			return nil, ladderError("第 %d 档的门槛要高于上一档", tier)
		}
		if step.RateBps <= previous.RateBps {
			return nil, ladderError("第 %d 档的费率要高于上一档", tier)
		}
		if step.KeepMinor <= 0 || step.KeepMinor > step.ThresholdMinor {
			return nil, ladderError("第 %d 档的保级线要高于零、不高于本档门槛", tier)
		}
	}
	return slices.Clone(ladder), nil
}

// agentBpsPercent writes basis points as a percentage: 500 is "5%", 1250 is "12.5%".
func agentBpsPercent(bps int64) string {
	whole, fraction := bps/100, bps%100
	switch {
	case fraction == 0:
		return fmt.Sprintf("%d%%", whole)
	case fraction%10 == 0:
		return fmt.Sprintf("%d.%d%%", whole, fraction/10)
	}
	return fmt.Sprintf("%d.%02d%%", whole, fraction)
}

// DescribeAgentLadder sums a ladder up for the operation log: "3 档 5%–12%".
func DescribeAgentLadder(ladder models.AgentRateLadder) string {
	switch len(ladder) {
	case 0:
		return "未设阶梯"
	case 1:
		return "1 档 " + agentBpsPercent(ladder[0].RateBps)
	}
	return fmt.Sprintf("%d 档 %s–%s", len(ladder), agentBpsPercent(ladder[0].RateBps), agentBpsPercent(ladder[len(ladder)-1].RateBps))
}

// DescribeAgentWholesale sums wholesale terms up for the operation log.
func DescribeAgentWholesale(discountBps, minQty *int64) string {
	words := "未设批发折扣"
	if discountBps != nil {
		words = "批发付 " + agentBpsPercent(*discountBps)
	}
	if minQty != nil {
		words += fmt.Sprintf("，起订 %d 张", *minQty)
	}
	return words
}

// AgentTermsInput is an agent's ladder and, for a wholesaler, his wholesale terms.
type AgentTermsInput struct {
	Ladder               models.AgentRateLadder
	WholesaleDiscountBps *int64
	WholesaleMinQty      *int64
}

// normalizeAgentTerms checks terms for an agent of the kind; a promoter keeps no wholesale terms.
func normalizeAgentTerms(kind string, input AgentTermsInput) (AgentTermsInput, error) {
	ladder, err := NormalizeAgentLadder(input.Ladder)
	if err != nil {
		return AgentTermsInput{}, err
	}
	out := AgentTermsInput{Ladder: ladder}
	if kind != models.AgentKindWholesaler {
		return out, nil
	}
	if discount := input.WholesaleDiscountBps; discount != nil {
		if *discount < agentWholesaleDiscountMinBps || *discount > agentRateBpsMax {
			return AgentTermsInput{}, ErrAgentWholesaleTermsInvalid
		}
		value := *discount
		out.WholesaleDiscountBps = &value
	}
	if minQty := input.WholesaleMinQty; minQty != nil {
		if *minQty < 1 || *minQty > agentWholesaleMinQtyMax {
			return AgentTermsInput{}, ErrAgentWholesaleTermsInvalid
		}
		value := *minQty
		out.WholesaleMinQty = &value
	}
	return out, nil
}

// saveAgentTermsInTx writes an agent's terms in the caller's transaction.
func saveAgentTermsInTx(tx *gorm.DB, agentID string, terms AgentTermsInput, by string, now time.Time) error {
	row := models.AgentTerms{
		AgentID: agentID, RateLadder: terms.Ladder, WholesaleDiscountBps: terms.WholesaleDiscountBps,
		WholesaleMinQty: terms.WholesaleMinQty, UpdatedBy: by, UpdatedAt: now,
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "agent_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"rate_ladder", "wholesale_discount_bps", "wholesale_min_qty", "updated_by", "updated_at"}),
	}).Create(&row).Error
}

// agentDepth is how many levels down from the owner an agent sits: one for an agent directly
// under the owner.
func agentDepth(tx *gorm.DB, ownerID, agentID string) (int, error) {
	depth := 0
	current := agentID
	for current != "" && depth <= models.AgentChainMaxDepth+1 {
		var agent models.Agent
		if err := tx.Select("agent_id", "parent_agent_id").Where("agent_id = ? AND user_id = ?", current, ownerID).Take(&agent).Error; err != nil {
			return 0, err
		}
		depth++
		current = ""
		if agent.ParentAgentID != nil {
			current = *agent.ParentAgentID
		}
	}
	return depth, nil
}

// downlineHeight is how many levels an agent's own branch spans, himself included.
func downlineHeight(tx *gorm.DB, agentID string) (int, error) {
	height := 1
	frontier := []string{agentID}
	for len(frontier) > 0 && height <= models.AgentChainMaxDepth+1 {
		var children []string
		if err := tx.Model(&models.Agent{}).Where("parent_agent_id IN ?", frontier).Pluck("agent_id", &children).Error; err != nil {
			return 0, err
		}
		if len(children) == 0 {
			break
		}
		height++
		frontier = children
	}
	return height, nil
}

// isDownlineOf reports whether candidate sits anywhere below agentID.
func isDownlineOf(tx *gorm.DB, agentID, candidate string) (bool, error) {
	frontier := []string{agentID}
	for level := 0; len(frontier) > 0 && level <= models.AgentChainMaxDepth; level++ {
		var children []string
		if err := tx.Model(&models.Agent{}).Where("parent_agent_id IN ?", frontier).Pluck("agent_id", &children).Error; err != nil {
			return false, err
		}
		if slices.Contains(children, candidate) {
			return true, nil
		}
		frontier = children
	}
	return false, nil
}

// checkAgentPlacement checks an upline for an agent of the owner (agentID empty for a new one):
// another of the owner's agents, not the agent or his downline, and the chain no deeper than
// three levels.
func checkAgentPlacement(tx *gorm.DB, ownerID, agentID, parentID string) error {
	if parentID == "" {
		return nil
	}
	if parentID == agentID {
		return ErrAgentParentInvalid
	}
	var count int64
	if err := tx.Model(&models.Agent{}).Where("agent_id = ? AND user_id = ?", parentID, ownerID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return ErrAgentParentInvalid
	}
	height := 1
	if agentID != "" {
		below, err := isDownlineOf(tx, agentID, parentID)
		if err != nil {
			return err
		}
		if below {
			return ErrAgentParentInvalid
		}
		if height, err = downlineHeight(tx, agentID); err != nil {
			return err
		}
	}
	depth, err := agentDepth(tx, ownerID, parentID)
	if err != nil {
		return err
	}
	if depth+height > models.AgentChainMaxDepth {
		return ErrAgentChainTooDeep
	}
	return nil
}

// NormalizeAgentKind reads a kind, a new agent being a promoter by default.
func NormalizeAgentKind(kind string) (string, error) {
	switch strings.TrimSpace(kind) {
	case "", models.AgentKindPromoter:
		return models.AgentKindPromoter, nil
	case models.AgentKindWholesaler:
		return models.AgentKindWholesaler, nil
	}
	return "", ErrAgentKindInvalid
}

// AgentProgramView is an owner's agent program as the console edits it.
type AgentProgramView struct {
	RenewWindowDays int `json:"renew_window_days"`
	ZeroStreakLimit int `json:"zero_streak_limit"`
}

// AgentProgram reads the owner's program, the defaults when he never saved one.
func (s *AdminAgentService) AgentProgram(ownerID string) (AgentProgramView, error) {
	var row models.AgentProgram
	err := s.db.Where("user_id = ?", ownerID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return AgentProgramView{RenewWindowDays: models.AgentProgramRenewWindowDaysDefault, ZeroStreakLimit: models.AgentProgramZeroStreakLimitDefault}, nil
	}
	if err != nil {
		return AgentProgramView{}, err
	}
	return AgentProgramView{RenewWindowDays: row.RenewWindowDays, ZeroStreakLimit: row.ZeroStreakLimit}, nil
}

// SaveAgentProgram stores the owner's program; changes only reach orders made afterwards.
func (s *AdminAgentService) SaveAgentProgram(ownerID string, input AgentProgramView, now time.Time) (AgentProgramView, error) {
	if input.RenewWindowDays < 1 || input.RenewWindowDays > agentRenewWindowDaysMax ||
		input.ZeroStreakLimit < 1 || input.ZeroStreakLimit > agentZeroStreakLimitMax {
		return AgentProgramView{}, ErrAgentProgramInvalid
	}
	row := models.AgentProgram{
		UserID: ownerID, Currency: models.CurrencyCNY, ZeroStreakLimit: input.ZeroStreakLimit,
		RenewWindowDays: input.RenewWindowDays, UpdatedBy: ownerID, UpdatedAt: now,
	}
	if err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"zero_streak_limit", "renew_window_days", "updated_by", "updated_at"}),
	}).Create(&row).Error; err != nil {
		return AgentProgramView{}, err
	}
	return input, nil
}
