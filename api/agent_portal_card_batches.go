package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// The agent portal's card page is the owner's page seen through the agent's scope (AgentScope):
// only the lines authorized to him, and on them only his own batches, meaning the trial cards he
// issued and the wholesale cards he bought. He may issue trial cards (IssueCard, an agent Base
// capability) under the line-wide trial cap; revoking stays with the owner.

const agentCardNotFoundError = "没有这张卡，或者它不是你发出的"

// agentLineIDs resolves the agent's lines, or the one requested when it is his; a line outside
// his authorization is refused with 403.
func agentLineIDs(c *gin.Context, agent *models.Agent, requested string, loadError string) ([]string, bool) {
	appIDs, authorized, err := getAgentAuthorizedAppIDs(agent, strings.TrimSpace(requested))
	if err != nil {
		kit.Logger.Error("load agent lines failed", zap.String("agent_id", agent.AgentID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": loadError})
		return nil, false
	}
	if !authorized {
		c.JSON(http.StatusForbidden, gin.H{"error": cardBatchAppAccessError})
		return nil, false
	}
	return appIDs, true
}

// agentLine checks one required line against the agent's authorization.
func agentLine(c *gin.Context, agent *models.Agent, appID string) bool {
	if strings.TrimSpace(appID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": cardBatchInputError})
		return false
	}
	_, ok := agentLineIDs(c, agent, appID, cardBatchLoadError)
	return ok
}

// GetAgentCardBatches lists the agent's batches on one authorized line, or on all of them, with
// the owner's filters and row shape.
func GetAgentCardBatches(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	appIDs, ok := agentLineIDs(c, agent, c.Query("app_id"), cardBatchLoadError)
	if !ok {
		return
	}
	service := serviceProvider().CardBatchAdmin().WithContext(c.Request.Context())
	writeCardBatchList(c, service, cardBatchListFilter(c, appIDs, agent.AgentID))
}

// GetAgentTrialCardAllowance reports the line-wide trial allowance: the owner's and every agent's
// live trial cards share one cap.
func GetAgentTrialCardAllowance(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	appID := strings.TrimSpace(c.Query("app_id"))
	if !agentLine(c, agent, appID) {
		return
	}
	writeTrialCardAllowance(c, appID)
}

// IssueAgentTrialCards issues trial cards credited to the agent: the order records him, so whoever
// redeems one becomes his customer. The operation log names the agent as the operator.
func IssueAgentTrialCards(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	req, ok := bindTrialIssueRequest(c)
	if !ok || !agentLine(c, agent, req.AppID) {
		return
	}
	issueTrialCards(c, services.IssueTrialCardsInput{
		AppID: req.AppID, ItemCode: req.ItemCode, Count: req.Count, Remark: req.Remark, AgentID: agent.AgentID,
		OperatorID: agent.AgentID, OperatorName: agent.Name, OperatorType: models.UserRoleAgent,
	})
}

// LookupAgentCard finds a card by its number among the agent's own batches; any other card gets
// the same 404, so the agent learns nothing about cards he did not issue.
func LookupAgentCard(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	var req cardCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": cardBatchInputError})
		return
	}
	appIDs, ok := agentLineIDs(c, agent, req.AppID, cardBatchLoadError)
	if !ok {
		return
	}
	lookup, err := serviceProvider().CardBatchAdmin().WithContext(c.Request.Context()).
		AgentLookupByCode(agent.AgentID, appIDs, req.Code, time.Now())
	if !writeCardLookupError(c, err, agentCardNotFoundError) {
		return
	}
	c.JSON(http.StatusOK, lookup)
}

// agentCardBatch resolves the batch in the path among the agent's own batches. Anyone else's
// batch gets the same 404 as a missing one.
func agentCardBatch(c *gin.Context) (appID, batchID string, ok bool) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return "", "", false
	}
	batchID = c.Param("id")
	appIDs, _, err := getAgentAuthorizedAppIDs(agent, "")
	if err == nil {
		appID, err = serviceProvider().CardBatchAdmin().WithContext(c.Request.Context()).AgentBatchAppID(agent.AgentID, appIDs, batchID)
	}
	if errors.Is(err, services.ErrCardBatchNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": cardBatchNotFoundError})
		return "", "", false
	}
	if err != nil {
		kit.Logger.Error("load agent card batch failed", zap.String("agent_id", agent.AgentID), zap.String("batch_id", batchID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardBatchLoadError})
		return "", "", false
	}
	return appID, batchID, true
}

// GetAgentCardBatch returns one of the agent's batches.
func GetAgentCardBatch(c *gin.Context) {
	appID, batchID, ok := agentCardBatch(c)
	if !ok {
		return
	}
	writeCardBatch(c, appID, batchID)
}

// GetAgentCardBatchCards lists the cards of one of the agent's batches, without their numbers.
func GetAgentCardBatchCards(c *gin.Context) {
	appID, batchID, ok := agentCardBatch(c)
	if !ok {
		return
	}
	writeCardBatchCards(c, appID, batchID)
}
