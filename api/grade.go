package api

import (
	"errors"
	"net/http"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func respondGradeError(c *gin.Context, action string, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, services.ErrGradeFilterInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "筛选条件不对"})
	case errors.Is(err, services.ErrGradeAgentNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "游商不存在"})
	default:
		kit.Logger.Error(action+"失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": action + "失败，请稍后再试"})
	}
	return false
}

// GetAgentGrades lists where each of the owner's agents stands this month.
func GetAgentGrades(c *gin.Context) {
	userID, _ := getUserID(c)
	list, err := serviceProvider().Grades().List(userID, services.GradeFilter{Query: c.Query("q"), Kind: c.Query("kind")}, time.Now())
	if !respondGradeError(c, "读取游商档位", err) {
		return
	}
	c.JSON(http.StatusOK, list)
}

// GetAgentGradePeriods lists the monthly periods of one of the owner's agents.
func GetAgentGradePeriods(c *gin.Context) {
	userID, _ := getUserID(c)
	periods, err := serviceProvider().Grades().OwnerPeriods(userID, c.Param("id"))
	if !respondGradeError(c, "读取各期记录", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": periods})
}

// GetAgentPortalGrade gives the agent his own grade page.
func GetAgentPortalGrade(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	card, err := serviceProvider().Grades().AgentCard(agent, time.Now())
	if !respondGradeError(c, "读取我的档位", err) {
		return
	}
	c.JSON(http.StatusOK, card)
}
