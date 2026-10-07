package api

import (
	"errors"
	"net/http"
	"strings"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// The agent portal's user profile is the owner's page seen through the agent's scope (AgentScope):
// only the lines authorized to him, and on them only the customers he brought in, meaning the
// identities that redeemed a card from his trial or wholesale batches. Reads reuse the owner's
// profile service; the two writes also need the grant the owner switched on for him.

const agentEndUserGrantMissing = "会长没有开通这项委托权限"

// GetAgentEndUsers lists the agent's customers on one authorized line, or on all of them, with the
// owner's filters and row shape. A line outside his authorization is refused with 403.
func GetAgentEndUsers(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	appIDs, authorized, err := getAgentAuthorizedAppIDs(agent, strings.TrimSpace(c.Query("app_id")))
	if err != nil {
		kit.Logger.Error("load agent lines failed", zap.String("agent_id", agent.AgentID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": endUserLoadError})
		return
	}
	if !authorized {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return
	}
	service := serviceProvider().EndUserAdmin().WithContext(c.Request.Context())
	writeEndUserList(c, service, endUserListFilter(c, appIDs, agent.AgentID))
}

// agentCustomer resolves the identity in the path among the agent's customers. Anyone else, an
// identity on a line he may not see included, gets the same 404 as a missing identity.
func agentCustomer(c *gin.Context) (agent *models.Agent, appID, endUserID string, ok bool) {
	agent, ok = getCurrentAgent(c)
	if !ok {
		return nil, "", "", false
	}
	endUserID = c.Param("id")
	appIDs, _, err := getAgentAuthorizedAppIDs(agent, "")
	if err == nil {
		appID, err = serviceProvider().EndUserAdmin().WithContext(c.Request.Context()).AgentCustomerAppID(agent.AgentID, appIDs, endUserID)
	}
	if errors.Is(err, services.ErrEndUserNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": endUserNotFoundError})
		return nil, "", "", false
	}
	if err != nil {
		kit.Logger.Error("load agent customer failed", zap.String("agent_id", agent.AgentID), zap.String("end_user_id", endUserID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": endUserLoadError})
		return nil, "", "", false
	}
	return agent, appID, endUserID, true
}

// GetAgentEndUser returns the detail's first tab, the same as the owner sees it: contacts masked,
// the manual hold shown.
func GetAgentEndUser(c *gin.Context) {
	_, appID, endUserID, ok := agentCustomer(c)
	if !ok {
		return
	}
	writeEndUserProfile(c, appID, endUserID, false)
}

// GetAgentEndUserRedemptions lists only the cards from the agent's own batches that the identity
// redeemed.
func GetAgentEndUserRedemptions(c *gin.Context) {
	agent, appID, endUserID, ok := agentCustomer(c)
	if !ok {
		return
	}
	items, err := serviceProvider().EndUserAdmin().WithContext(c.Request.Context()).AgentRedemptions(agent.AgentID, appID, endUserID)
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetAgentEndUserLevel reads a customer's user level the way the owner sees it, read only.
func GetAgentEndUserLevel(c *gin.Context) {
	_, appID, endUserID, ok := agentCustomer(c)
	if !ok {
		return
	}
	view, err := serviceProvider().Levels().IdentityLevel(appID, endUserID)
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

// requireAgentGrant refuses with 403, before anything is looked up or changed, a write the owner
// has not granted to the agent.
func requireAgentGrant(c *gin.Context, grant string) bool {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return false
	}
	if !agent.HasGrant(grant) {
		c.JSON(http.StatusForbidden, gin.H{"error": agentEndUserGrantMissing})
		return false
	}
	return true
}

// ResetAgentEndUserPassword resets the password of an account customer; it needs UserPwdReset.
// The operation log names the agent as the operator.
func ResetAgentEndUserPassword(c *gin.Context) {
	if !requireAgentGrant(c, models.AgentGrantUserPwdReset) {
		return
	}
	_, appID, endUserID, ok := agentCustomer(c)
	if !ok {
		return
	}
	resetEndUserPassword(c, appID, endUserID)
}

// ReportAgentEndUserLostDog reports the dog of a hardkey customer lost; it needs DogSwap. The
// operation log names the agent as the operator.
func ReportAgentEndUserLostDog(c *gin.Context) {
	if !requireAgentGrant(c, models.AgentGrantDogSwap) {
		return
	}
	_, appID, endUserID, ok := agentCustomer(c)
	if !ok {
		return
	}
	reportEndUserLostDog(c, appID, endUserID)
}

// SwapAgentEndUserDog binds a replacement dog to a hardkey customer; it needs DogSwap, like
// reporting the dog lost. The operation log names the agent as the operator.
func SwapAgentEndUserDog(c *gin.Context) {
	if !requireAgentGrant(c, models.AgentGrantDogSwap) {
		return
	}
	_, appID, endUserID, ok := agentCustomer(c)
	if !ok {
		return
	}
	swapEndUserDog(c, appID, endUserID)
}
