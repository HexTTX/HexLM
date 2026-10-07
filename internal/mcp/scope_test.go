package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/glebarez/sqlite"
	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// mcpScopeFixture holds the identities and card numbers of seedMCPScope.
type mcpScopeFixture struct {
	mine, theirs, store, cardUser, nobody, second, stranger string
	mineCard, theirsCard, storeCard, loginCard, spareCard   string
}

// setupMCPScopeTestDB is a database with the identity, card and log tables, served to the tools
// through mcpProvider. Password hashing runs with a small work factor.
func setupMCPScopeTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.Agent{}, &models.EndUser{}, &models.Credential{}, &models.OAuthBinding{}, &models.Entitlement{},
		&models.EnforcementRecord{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.RedeemCode{}, &models.CoinSpend{}, &models.TimeSpend{}, &models.Purchase{},
		&models.Session{}, &models.OperationLog{}, &models.CardFetchRecord{}, &models.Edition{}, &models.User{},
		&models.Organization{}, &models.SeatGrant{}, &models.OrgProvider{}, &models.SeatLog{},
	))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	previousConfig := config.ConfigData
	cfg := config.DefaultConfig()
	cfg.Password.KdfMemory = 8
	cfg.Password.KdfTime = 1
	config.ConfigData = cfg
	previousProvider := mcpProvider
	mcpProvider = func() services.Provider { return services.NewProvider(db) }
	previousLogger := kit.Logger
	kit.Logger = zap.NewNop()
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		mcpProvider = previousProvider
		kit.Logger = previousLogger
	})
	discardMCPToolCallAudit(t)
	return db
}

// seedMCPScope puts, on owner-a's line-1: agent-a's customer (mine), agent-b's customer (theirs),
// a shop customer (store), a card sign-in identity that bought at the shop (cardUser) and an
// identity without cards (nobody). agent-a's customer on line-2 (second) is outside his
// authorization, and owner-b's line holds a stranger. agent-a's trial batch also has an unused and
// a revoked card.
func seedMCPScope(t *testing.T, db *gorm.DB) mcpScopeFixture {
	t.Helper()
	for _, app := range []models.App{
		{AppID: "line-1", UserID: "owner-a", Name: "Line 1", Status: "active", AgentEnabled: true},
		{AppID: "line-2", UserID: "owner-a", Name: "Line 2", Status: "active", AgentEnabled: true},
		{AppID: "other-line", UserID: "owner-b", Name: "Other", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, agent := range []models.Agent{
		{AgentID: "agent-a", UserID: "owner-a", Name: "Agent A", Username: "agent-a", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"line-1"}},
		{AgentID: "agent-b", UserID: "owner-a", Name: "Agent B", Username: "agent-b", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"line-1"}},
	} {
		require.NoError(t, db.Create(&agent).Error)
	}
	// Each batch is a purchase: the agents' trial issues are credited to them as sellers, the store
	// sales to nobody. Readable identifiers keep the batch assertions legible.
	agentA, agentB := "agent-a", "agent-b"
	trial := func(id, appID string, agentID *string) models.Purchase {
		return models.Purchase{
			PurchaseID: id, AppID: appID, Channel: models.PurchaseChannelIssue, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierDays,
			Quantity: 1, SoldByAgentID: agentID, Status: models.PurchaseStatusFulfilled,
		}
	}
	sale := func(id, appID string) models.Purchase {
		return models.Purchase{
			PurchaseID: id, AppID: appID, Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
			AmountMinor: 2990, Status: models.PurchaseStatusFulfilled,
		}
	}
	for _, purchase := range []models.Purchase{
		trial("trial-a", "line-1", &agentA), trial("trial-b", "line-1", &agentB), sale("store", "line-1"),
		trial("trial-a-2", "line-2", &agentA), sale("other", "other-line"),
	} {
		services.PreparePurchase(&purchase, time.Now())
		require.NoError(t, db.Create(&purchase).Error)
	}

	code := func(seed string) string {
		value, err := kit.DeriveCardCode(seed)
		require.NoError(t, err)
		return value
	}
	f := mcpScopeFixture{
		mineCard: code("mcp-mine"), theirsCard: code("mcp-theirs"), storeCard: code("mcp-store"),
		loginCard: code("mcp-login"), spareCard: code("mcp-spare"),
	}
	identities := services.NewIdentityService(db)
	account := func(appID, name string) string {
		identity, err := identities.CreateEndUser(services.CreateEndUserInput{
			AppID: appID, Mode: models.EndUserModeAccount, UserName: name, Password: "Correct-Horse-9", Now: time.Now(),
		})
		require.NoError(t, err)
		return identity.EndUser.EndUserID
	}
	f.mine, f.theirs, f.store, f.nobody = account("line-1", "mine"), account("line-1", "theirs"), account("line-1", "store"), account("line-1", "nobody")
	f.second, f.stranger = account("line-2", "second"), account("other-line", "stranger")
	cardIdentity, err := identities.CreateEndUser(services.CreateEndUserInput{AppID: "line-1", Mode: models.EndUserModeOneCard, CardCode: f.loginCard, Now: time.Now()})
	require.NoError(t, err)
	f.cardUser = cardIdentity.EndUser.EndUserID

	now := time.Now().UTC()
	card := func(id, purchaseID, appID, kind, cardCode, redeemer string, revoked bool) {
		hash, err := kit.HashCardCode(cardCode)
		require.NoError(t, err)
		row := models.RedeemCode{
			RedeemCodeID: id, PurchaseID: purchaseID, AppID: appID, CodeHash: hash, Kind: kind,
			CreatedAt: now.Add(-2 * time.Hour), ExpiresAt: now.Add(24 * time.Hour),
		}
		if redeemer != "" {
			redeemedAt := now.Add(-time.Hour)
			row.RedeemedByEndUserID, row.RedeemedAt = &redeemer, &redeemedAt
		}
		if revoked {
			revokedAt := now.Add(-time.Minute)
			row.RevokedAt = &revokedAt
		}
		require.NoError(t, db.Create(&row).Error)
	}
	card("card-mine", "trial-a", "line-1", models.RedeemCodeKindTrial, f.mineCard, f.mine, false)
	card("card-spare", "trial-a", "line-1", models.RedeemCodeKindTrial, f.spareCard, "", false)
	card("card-revoked", "trial-a", "line-1", models.RedeemCodeKindTrial, code("mcp-revoked"), "", true)
	card("card-theirs", "trial-b", "line-1", models.RedeemCodeKindTrial, f.theirsCard, f.theirs, false)
	card("card-store", "store", "line-1", models.RedeemCodeKindPaid, f.storeCard, f.store, false)
	card("card-login", "store", "line-1", models.RedeemCodeKindPaid, f.loginCard, f.cardUser, false)
	card("card-second", "trial-a-2", "line-2", models.RedeemCodeKindTrial, code("mcp-second"), f.second, false)
	card("card-other", "other", "other-line", models.RedeemCodeKindPaid, code("mcp-other"), f.stranger, false)
	return f
}

func mcpOwnerPrincipal(userID string) Principal {
	return Principal{
		TokenID: "token-" + userID, OwnerType: models.MCPTokenOwnerTypeAdmin, UserID: userID, Username: userID,
		Role: models.UserRoleAdmin, PermissionLevel: models.MCPTokenPermissionOperations,
	}
}

func mcpAgentPrincipal(agentID string, lines ...string) Principal {
	return Principal{
		TokenID: "token-" + agentID, OwnerType: models.MCPTokenOwnerTypeAgent, UserID: agentID, Username: agentID,
		Role: models.UserRoleAgent, PermissionLevel: models.MCPTokenPermissionOperations,
		AgentID: agentID, AgentOwnerUserID: "owner-a", AuthorizedAppIDs: lines,
	}
}

// allowMCPAgentWritesForTest lets agent write tools past the rate limiter.
func allowMCPAgentWritesForTest(t *testing.T) {
	t.Helper()
	original := allowMCPAgentWrite
	allowMCPAgentWrite = func(context.Context, string, kit.AgentWriteRateLimit) (bool, error) {
		return true, nil
	}
	t.Cleanup(func() { allowMCPAgentWrite = original })
}

// callMCPTool calls a tool the way the MCP endpoint does, from a known client address.
func callMCPTool(t *testing.T, definition ToolDefinition, principal Principal, arguments string) *mcpgo.CallToolResult {
	t.Helper()
	result, err := definition.call(WithClientIP(context.Background(), "127.0.0.1"), principal, toolCallRequest(arguments))
	require.NoError(t, err)
	require.NotNil(t, result)
	return result
}

// decodeMCPResult reads a successful tool result into target.
func decodeMCPResult(t *testing.T, result *mcpgo.CallToolResult, target any) {
	t.Helper()
	require.False(t, result.IsError, toolErrorText(t, result))
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), target))
}

// requireMCPError checks that a tool refused with want.
func requireMCPError(t *testing.T, result *mcpgo.CallToolResult, want error) {
	t.Helper()
	require.True(t, result.IsError)
	require.Equal(t, want.Error(), toolErrorText(t, result))
}

// operationLogs returns the operation log rows of a module and action.
func operationLogs(t *testing.T, db *gorm.DB, module, action string) []models.OperationLog {
	t.Helper()
	var logs []models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", module, action).Order("created_at").Find(&logs).Error)
	return logs
}
