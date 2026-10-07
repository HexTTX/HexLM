package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const appealAuditModule = "appeal"

type appealResolveRequest struct {
	Verdict string `json:"verdict"`
}

// appealScope is who is asking about appeals: the owner over the lines he owns, or an agent over
// his authorized lines and only for his customers. A line asked for that is not theirs answers 403.
func appealScope(c *gin.Context, agent bool) (appIDs []string, agentID string, ok bool) {
	wanted := c.Query("app_id")
	if agent {
		current, found := getCurrentAgent(c)
		if !found {
			return nil, "", false
		}
		appIDs, agentID = []string(current.AuthorizedApps), current.AgentID
	} else {
		userID, _ := getUserID(c)
		owned, err := serviceProvider().EndUserAdmin().WithContext(c.Request.Context()).OwnerAppIDs(userID)
		if err != nil {
			kit.Logger.Error("load owner lines failed", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "申诉暂时读不到，请稍后再试"})
			return nil, "", false
		}
		appIDs = owned
	}
	if wanted != "" {
		if !slices.Contains(appIDs, wanted) {
			c.JSON(http.StatusForbidden, gin.H{"error": "没有这条软件线的权限"})
			return nil, "", false
		}
		appIDs = []string{wanted}
	}
	return appIDs, agentID, true
}

// GetAppeals lists the appeals of the owner's lines (FD 11.10).
func GetAppeals(c *gin.Context) { listAppeals(c, false) }

// GetAgentAppeals lists the appeals of an agent's customers (FD 13.10).
func GetAgentAppeals(c *gin.Context) {
	if requireAgentGrant(c, models.AgentGrantAppealIntake) {
		listAppeals(c, true)
	}
}

func listAppeals(c *gin.Context, agent bool) {
	appIDs, agentID, ok := appealScope(c, agent)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	items, total, err := serviceProvider().Appeals().WithContext(c.Request.Context()).List(services.AppealListFilter{
		AppIDs: appIDs, AgentID: agentID, Stage: c.Query("stage"), Keyword: c.Query("keyword"), Page: page, PageSize: pageSize, Now: time.Now(),
	})
	if !respondAppealError(c, "读取申诉", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// GetAppeal reads one appeal of the owner's lines.
func GetAppeal(c *gin.Context) { readAppeal(c, false) }

// GetAgentAppeal reads one appeal of an agent's customers.
func GetAgentAppeal(c *gin.Context) {
	if requireAgentGrant(c, models.AgentGrantAppealIntake) {
		readAppeal(c, true)
	}
}

func readAppeal(c *gin.Context, agent bool) {
	appeal, ok := findAppeal(c, agent)
	if !ok {
		return
	}
	detail, err := serviceProvider().Appeals().WithContext(c.Request.Context()).Detail(appeal, time.Now())
	if !respondAppealError(c, "读取申诉", err) {
		return
	}
	c.JSON(http.StatusOK, detail)
}

func findAppeal(c *gin.Context, agent bool) (*models.Appeal, bool) {
	appIDs, agentID, ok := appealScope(c, agent)
	if !ok {
		return nil, false
	}
	appeal, err := serviceProvider().Appeals().WithContext(c.Request.Context()).Find(appIDs, agentID, c.Param("code"))
	return appeal, respondAppealError(c, "读取申诉", err)
}

// AcceptAppeal takes an appeal up (AppealIntake).
func AcceptAppeal(c *gin.Context) { acceptAppeal(c, false) }

// AcceptAgentAppeal takes up an appeal of the agent's customer, with the AppealIntake grant.
func AcceptAgentAppeal(c *gin.Context) {
	if requireAgentGrant(c, models.AgentGrantAppealIntake) {
		acceptAppeal(c, true)
	}
}

func acceptAppeal(c *gin.Context, agent bool) {
	runAppealStep(c, agent, "accept", "受理申诉", func(service *services.AppealService, appeal *models.Appeal, by string, now time.Time) error {
		return service.Accept(appeal, by, now)
	})
}

// ResolveAppeal decides an accepted appeal (AppealReview with AppealResolve); the owner's alone.
func ResolveAppeal(c *gin.Context) {
	var req appealResolveRequest
	if err := bindStrictJSON(c, &req); err != nil || (req.Verdict != models.AppealVerdictApproved && req.Verdict != models.AppealVerdictRejected) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择通过或驳回"})
		return
	}
	words := "驳回申诉"
	if req.Verdict == models.AppealVerdictApproved {
		words = "通过申诉"
	}
	runAppealStep(c, false, "resolve", words, func(service *services.AppealService, appeal *models.Appeal, by string, now time.Time) error {
		return service.Resolve(appeal, req.Verdict, by, now)
	})
}

// ReplyAppeal sends the identity the result of its resolved appeal (AppealIntake).
func ReplyAppeal(c *gin.Context) { replyAppeal(c, false) }

// ReplyAgentAppeal sends the result to the agent's customer, with the AppealIntake grant.
func ReplyAgentAppeal(c *gin.Context) {
	if requireAgentGrant(c, models.AgentGrantAppealIntake) {
		replyAppeal(c, true)
	}
}

func replyAppeal(c *gin.Context, agent bool) {
	runAppealStep(c, agent, "reply", "发送申诉结果", func(service *services.AppealService, appeal *models.Appeal, by string, now time.Time) error {
		return service.Reply(appeal, by, now)
	})
}

type appealStep func(service *services.AppealService, appeal *models.Appeal, by string, now time.Time) error

// runAppealStep takes one step on an appeal, records it and answers the appeal as the dialog shows it.
func runAppealStep(c *gin.Context, agent bool, action, words string, step appealStep) {
	appeal, ok := findAppeal(c, agent)
	if !ok {
		return
	}
	by, _ := getUserID(c)
	if agent {
		if current, found := getCurrentAgent(c); found {
			by = current.AgentID
		}
	}
	service, now := serviceProvider().Appeals().WithContext(c.Request.Context()), time.Now()
	if !respondAppealError(c, words, step(service, appeal, by, now)) {
		return
	}
	detail, err := service.Detail(appeal, now)
	if !respondAppealError(c, words, err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: appeal.AppID, Module: appealAuditModule, Action: "appeal_" + action,
		TargetID: appeal.AppealID, Detail: words + ": 申诉 " + appeal.DisplayCode})
	c.JSON(http.StatusOK, detail)
}

func respondAppealError(c *gin.Context, action string, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, services.ErrAppealNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "申诉不存在"})
	case errors.Is(err, services.ErrAppealStage):
		c.JSON(http.StatusConflict, gin.H{"error": "这条申诉刚被处理过，已刷新"})
	case errors.Is(err, services.ErrAppealFilterInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "筛选条件不对"})
	default:
		kit.Logger.Error(action+"失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": action + "失败，请稍后再试"})
	}
	return false
}
