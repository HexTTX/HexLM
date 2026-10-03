package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestNormalizeAgentLadder(t *testing.T) {
	good := models.AgentRateLadder{
		{ThresholdMinor: 0, RateBps: 500},
		{ThresholdMinor: 500000, RateBps: 800, KeepMinor: 300000},
		{ThresholdMinor: 2000000, RateBps: 1200, KeepMinor: 2000000},
	}
	ladder, err := NormalizeAgentLadder(good)
	require.NoError(t, err)
	require.Equal(t, good, ladder)

	ladder, err = NormalizeAgentLadder(nil)
	require.NoError(t, err)
	require.Equal(t, models.AgentRateLadder{}, ladder, "no tiers means no commission")

	tooMany := models.AgentRateLadder{{RateBps: 100}}
	for i := 1; i <= models.AgentTermsMaxSteps; i++ {
		tooMany = append(tooMany, models.AgentRateStep{ThresholdMinor: int64(i) * 100000, RateBps: int64(100 + i*100), KeepMinor: 1})
	}
	cases := []struct {
		name   string
		ladder models.AgentRateLadder
		reason string
	}{
		{"six tiers", tooMany, "最多 5 档"},
		{"first tier above zero", models.AgentRateLadder{{ThresholdMinor: 100, RateBps: 500}}, "第一档门槛为零，没有保级线"},
		{"first tier keep line", models.AgentRateLadder{{RateBps: 500, KeepMinor: 100}}, "第一档门槛为零，没有保级线"},
		{"threshold not rising", models.AgentRateLadder{{RateBps: 500}, {ThresholdMinor: 0, RateBps: 800, KeepMinor: 1}}, "第 2 档的门槛要高于上一档"},
		{"rate not rising", models.AgentRateLadder{{RateBps: 500}, {ThresholdMinor: 1000, RateBps: 500, KeepMinor: 1}}, "第 2 档的费率要高于上一档"},
		{"no keep line", models.AgentRateLadder{{RateBps: 500}, {ThresholdMinor: 1000, RateBps: 800}}, "第 2 档的保级线要高于零、不高于本档门槛"},
		{"keep line above threshold", models.AgentRateLadder{{RateBps: 500}, {ThresholdMinor: 1000, RateBps: 800, KeepMinor: 1001}}, "第 2 档的保级线要高于零、不高于本档门槛"},
		{"rate above 100%", models.AgentRateLadder{{RateBps: 10001}}, "第 1 档的费率要在 0% 到 100% 之间"},
		{"negative rate", models.AgentRateLadder{{RateBps: -1}}, "第 1 档的费率要在 0% 到 100% 之间"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NormalizeAgentLadder(tc.ladder)
			var ladderErr *AgentLadderError
			require.ErrorAs(t, err, &ladderErr)
			require.Equal(t, tc.reason, ladderErr.Reason)
		})
	}
}

func TestDescribeAgentTerms(t *testing.T) {
	require.Equal(t, "未设阶梯", DescribeAgentLadder(nil))
	require.Equal(t, "1 档 5%", DescribeAgentLadder(models.AgentRateLadder{{RateBps: 500}}))
	require.Equal(t, "3 档 5%–12.5%", DescribeAgentLadder(models.AgentRateLadder{{RateBps: 500}, {RateBps: 825}, {RateBps: 1250}}))
	discount, minQty := int64(8000), int64(10)
	require.Equal(t, "批发付 80%，起订 10 张", DescribeAgentWholesale(&discount, &minQty))
	require.Equal(t, "未设批发折扣", DescribeAgentWholesale(nil, nil))
	require.Equal(t, "8.25%", agentBpsPercent(825))
}

// createChainAgent adds an agent of owner-1 under the given upline through the service.
func createChainAgent(t *testing.T, service *AdminAgentService, id, parent string) error {
	t.Helper()
	agent := &models.Agent{AgentID: id, UserID: "owner-1", Name: id, Username: id, Status: models.AgentStatusActive}
	if parent != "" {
		agent.ParentAgentID = &parent
	}
	return service.CreateAgent(agent, AgentTermsInput{}, time.Now())
}

func moveAgent(t *testing.T, service *AdminAgentService, db *gorm.DB, id, parent string) error {
	t.Helper()
	var agent models.Agent
	require.NoError(t, db.First(&agent, "agent_id = ?", id).Error)
	return service.UpdateAgent(&agent, map[string]any{}, AgentChange{ParentID: &parent}, time.Now())
}

func TestAgentChainPlacement(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	require.NoError(t, createChainAgent(t, service, "a", ""))
	require.NoError(t, createChainAgent(t, service, "b", "a"))
	require.NoError(t, createChainAgent(t, service, "c", "b"))
	require.ErrorIs(t, createChainAgent(t, service, "d", "c"), ErrAgentChainTooDeep, "three levels at most")
	require.ErrorIs(t, createChainAgent(t, service, "e", "nobody"), ErrAgentParentInvalid)

	other := &models.Agent{AgentID: "other", UserID: "owner-2", Name: "other", Username: "other", Status: models.AgentStatusActive}
	require.NoError(t, service.CreateAgent(other, AgentTermsInput{}, time.Now()))
	require.ErrorIs(t, createChainAgent(t, service, "f", "other"), ErrAgentParentInvalid, "another owner's agent is no upline")

	require.ErrorIs(t, moveAgent(t, service, db, "a", "a"), ErrAgentParentInvalid, "not himself")
	require.ErrorIs(t, moveAgent(t, service, db, "a", "c"), ErrAgentParentInvalid, "not his own downline")

	require.NoError(t, createChainAgent(t, service, "x", ""))
	require.ErrorIs(t, moveAgent(t, service, db, "a", "x"), ErrAgentChainTooDeep, "a brings b and c along: c would sit at four")
	require.NoError(t, moveAgent(t, service, db, "b", "x"), "b brings c along: x, b, c is three levels")
	require.NoError(t, moveAgent(t, service, db, "c", "x"))
	require.NoError(t, moveAgent(t, service, db, "b", ""), "an empty upline hangs him directly under the owner")
	var b models.Agent
	require.NoError(t, db.First(&b, "agent_id = ?", "b").Error)
	require.Nil(t, b.ParentAgentID)

	var x models.Agent
	require.NoError(t, db.First(&x, "agent_id = ?", "x").Error)
	require.ErrorIs(t, service.DeleteAgentCascade(&x), ErrAgentHasDownline, "c still hangs under x")
	require.NoError(t, moveAgent(t, service, db, "c", "a"))
	require.NoError(t, service.DeleteAgentCascade(&x))
}

func TestAgentTermsFollowTheKind(t *testing.T) {
	db := setupAdminAgentServiceTestDB(t)
	service := NewAdminAgentService(db)
	discount, minQty := int64(8000), int64(10)
	terms := AgentTermsInput{Ladder: models.AgentRateLadder{{RateBps: 500}}, WholesaleDiscountBps: &discount, WholesaleMinQty: &minQty}

	promoter := &models.Agent{AgentID: "promoter", UserID: "owner-1", Name: "p", Username: "p", Status: models.AgentStatusActive}
	require.NoError(t, service.CreateAgent(promoter, terms, time.Now()))
	view, err := service.AgentView("owner-1", "promoter")
	require.NoError(t, err)
	require.Nil(t, view.WholesaleDiscountBps, "a promoter keeps no wholesale terms")
	require.Equal(t, models.AgentRateLadder{{RateBps: 500}}, view.RateLadder)

	wholesaler := &models.Agent{AgentID: "wholesaler", UserID: "owner-1", Name: "w", Username: "w", Status: models.AgentStatusActive, Kind: models.AgentKindWholesaler}
	require.NoError(t, service.CreateAgent(wholesaler, terms, time.Now()))
	view, err = service.AgentView("owner-1", "wholesaler")
	require.NoError(t, err)
	require.EqualValues(t, 8000, *view.WholesaleDiscountBps)
	require.EqualValues(t, 10, *view.WholesaleMinQty)

	promote := models.AgentKindPromoter
	require.NoError(t, service.UpdateAgent(wholesaler, map[string]any{}, AgentChange{Kind: &promote}, time.Now()))
	view, err = service.AgentView("owner-1", "wholesaler")
	require.NoError(t, err)
	require.Equal(t, models.AgentKindPromoter, view.Kind)
	require.Nil(t, view.WholesaleDiscountBps, "turning promoter clears the wholesale terms")
	require.Nil(t, view.WholesaleMinQty)
	require.Equal(t, models.AgentRateLadder{{RateBps: 500}}, view.RateLadder, "the ladder stays")

	for _, discount := range []int64{0, 99, 10001} {
		bad := AgentTermsInput{WholesaleDiscountBps: &discount}
		broken := &models.Agent{AgentID: "broken", UserID: "owner-1", Name: "b", Username: "b", Kind: models.AgentKindWholesaler}
		require.ErrorIs(t, service.CreateAgent(broken, bad, time.Now()), ErrAgentWholesaleTermsInvalid, "a wholesaler pays 1% to 100%")
	}
	odd := &models.Agent{AgentID: "odd", UserID: "owner-1", Name: "o", Username: "o", Kind: "Reseller"}
	require.ErrorIs(t, service.CreateAgent(odd, AgentTermsInput{}, time.Now()), ErrAgentKindInvalid)
	var count int64
	require.NoError(t, db.Model(&models.Agent{}).Where("agent_id IN ?", []string{"broken", "odd"}).Count(&count).Error)
	require.Zero(t, count, "a rejected agent is not created")

	var stored models.AgentTerms
	require.NoError(t, db.First(&stored, "agent_id = ?", "promoter").Error)
	require.NoError(t, service.DeleteAgentCascade(promoter))
	require.ErrorIs(t, db.First(&stored, "agent_id = ?", "promoter").Error, gorm.ErrRecordNotFound, "his terms go with him")
}

func TestAgentProgramDefaultsAndRanges(t *testing.T) {
	service := NewAdminAgentService(setupAdminAgentServiceTestDB(t))
	program, err := service.AgentProgram("owner-1")
	require.NoError(t, err)
	require.Equal(t, AgentProgramView{RenewWindowDays: 90, ZeroStreakLimit: 3}, program)

	for _, bad := range []AgentProgramView{{0, 3}, {366, 3}, {90, 0}, {90, 13}} {
		_, err := service.SaveAgentProgram("owner-1", bad, time.Now())
		require.ErrorIs(t, err, ErrAgentProgramInvalid, bad)
	}
	_, err = service.SaveAgentProgram("owner-1", AgentProgramView{RenewWindowDays: 30, ZeroStreakLimit: 6}, time.Now())
	require.NoError(t, err)
	_, err = service.SaveAgentProgram("owner-1", AgentProgramView{RenewWindowDays: 365, ZeroStreakLimit: 12}, time.Now())
	require.NoError(t, err)
	program, err = service.AgentProgram("owner-1")
	require.NoError(t, err)
	require.Equal(t, AgentProgramView{RenewWindowDays: 365, ZeroStreakLimit: 12}, program)
	program, err = service.AgentProgram("owner-2")
	require.NoError(t, err)
	require.Equal(t, 90, program.RenewWindowDays, "each owner has his own program")
}
