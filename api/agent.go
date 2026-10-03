package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	agentAuditModule        = "agent"
	agentNotFoundMessage    = "游商不存在"
	agentLoginExistsMessage = "登录账号已存在，请更换后重试"
	agentBadRequestMessage  = "请求不完整，请刷新后再试"
)

// agentErrorAnswers say on the agent page why a save did not go through.
var agentErrorAnswers = []struct {
	err    error
	status int
	words  string
}{
	{services.ErrAgentKindInvalid, http.StatusBadRequest, "型号只有推广型与批发型"},
	{services.ErrAgentParentInvalid, http.StatusBadRequest, "上级要选会长名下别的游商，不能是他自己或他的下级"},
	{services.ErrAgentChainTooDeep, http.StatusBadRequest, "挂上去会超过三级，请换一个上级"},
	{services.ErrAgentWholesaleTermsInvalid, http.StatusBadRequest, "批发折扣填 1% 到 100%，起订量至少 1 张"},
	{services.ErrAgentHasDownline, http.StatusConflict, "他还有下级，先把下级换到别的上级或直属会长"},
	{services.ErrAgentProgramInvalid, http.StatusBadRequest, "续费窗口填 1 到 365 天，零成交停链填 1 到 12 期"},
	{gorm.ErrRecordNotFound, http.StatusNotFound, agentNotFoundMessage},
}

// agentTermsRequest replaces an agent's terms as a whole.
type agentTermsRequest struct {
	RateLadder           models.AgentRateLadder `json:"rate_ladder"`
	WholesaleDiscountBps *int64                 `json:"wholesale_discount_bps"`
	WholesaleMinQty      *int64                 `json:"wholesale_min_qty"`
}

func (r *agentTermsRequest) input() services.AgentTermsInput {
	if r == nil {
		return services.AgentTermsInput{}
	}
	return services.AgentTermsInput{Ladder: r.RateLadder, WholesaleDiscountBps: r.WholesaleDiscountBps, WholesaleMinQty: r.WholesaleMinQty}
}

// CreateAgentRequest is a new agent: his profile, account, place in the chain and terms.
type CreateAgentRequest struct {
	Name           string             `json:"name"`
	Contact        string             `json:"contact"`
	Phone          string             `json:"phone"`
	Email          string             `json:"email"`
	Status         string             `json:"status"`
	Kind           string             `json:"kind"`
	ParentAgentID  string             `json:"parent_agent_id"`
	Terms          *agentTermsRequest `json:"terms"`
	AuthorizedApps []string           `json:"authorized_apps"`
	GrantedCfg     []string           `json:"granted_cfg"`
	Username       string             `json:"username"`
	Password       string             `json:"password"`
	Remark         string             `json:"remark"`
}

// UpdateAgentRequest changes what it carries; a missing field stays, an empty password keeps the
// old one and an empty upline hangs the agent directly under the owner.
type UpdateAgentRequest struct {
	Name           *string            `json:"name"`
	Contact        *string            `json:"contact"`
	Phone          *string            `json:"phone"`
	Email          *string            `json:"email"`
	Status         *string            `json:"status"`
	Kind           *string            `json:"kind"`
	ParentAgentID  *string            `json:"parent_agent_id"`
	Terms          *agentTermsRequest `json:"terms"`
	AuthorizedApps *[]string          `json:"authorized_apps"`
	GrantedCfg     *[]string          `json:"granted_cfg"`
	Username       *string            `json:"username"`
	Password       *string            `json:"password"`
	Remark         *string            `json:"remark"`
}

type agentProgramRequest struct {
	RenewWindowDays int `json:"renew_window_days"`
	ZeroStreakLimit int `json:"zero_streak_limit"`
}

// agentProfileLimits are the longest each profile field may be, in characters.
var agentProfileLimits = []struct {
	field string
	words string
	limit int
}{
	{"name", "名称", 64},
	{"contact", "联系人", 64},
	{"phone", "电话", 20},
	{"email", "邮箱", 100},
	{"remark", "备注", 500},
}

// checkAgentProfile checks the profile fields an update or a create carries.
func checkAgentProfile(values map[string]string) string {
	for _, limit := range agentProfileLimits {
		value, ok := values[limit.field]
		if !ok {
			continue
		}
		if limit.field == "name" && value == "" {
			return "请填游商名称"
		}
		if utf8.RuneCountInString(value) > limit.limit {
			return limit.words + "最多 " + strconv.Itoa(limit.limit) + " 字"
		}
	}
	return ""
}

// normalizeAgentGrantedCfg keeps known grants in their fixed order; nil turns them all off.
func normalizeAgentGrantedCfg(values []string) (models.StringArray, bool) {
	requested := make(map[string]bool, len(values))
	for _, value := range values {
		name := strings.TrimSpace(value)
		if !models.IsAgentGrant(name) {
			return nil, false
		}
		requested[name] = true
	}
	granted := models.StringArray{}
	for _, grant := range models.AgentGrants {
		if requested[grant] {
			granted = append(granted, grant)
		}
	}
	return granted, true
}

func isValidAgentStatus(status string) bool {
	return status == models.AgentStatusActive || status == models.AgentStatusInactive || status == models.AgentStatusPending
}

func isDuplicatedUsernameError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	errText := strings.ToLower(err.Error())
	return strings.Contains(errText, "unique constraint failed") || strings.Contains(errText, "duplicate")
}

// respondAgentError answers a failed step; it reports whether the step went through.
func respondAgentError(c *gin.Context, userID, action string, err error) bool {
	if err == nil {
		return true
	}
	var ladder *services.AgentLadderError
	if errors.As(err, &ladder) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "费率阶梯：" + ladder.Reason})
		return false
	}
	for _, answer := range agentErrorAnswers {
		if errors.Is(err, answer.err) {
			c.JSON(answer.status, gin.H{"error": answer.words})
			return false
		}
	}
	if isDuplicatedUsernameError(err) {
		c.JSON(http.StatusBadRequest, gin.H{"error": agentLoginExistsMessage})
		return false
	}
	kit.Logger.Error(action+"失败", zap.String("user_id", userID), zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": action + "失败，请稍后再试"})
	return false
}

// GetAgents lists the owner's agents across all his lines.
func GetAgents(c *gin.Context) {
	userID, _ := getUserID(c)
	status, kind := c.Query("status"), c.Query("kind")
	if status != "" && status != "all" && !isValidAgentStatus(status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "筛选条件不对"})
		return
	}
	if kind != "" && kind != "all" && kind != models.AgentKindPromoter && kind != models.AgentKindWholesaler {
		c.JSON(http.StatusBadRequest, gin.H{"error": "筛选条件不对"})
		return
	}
	items, err := serviceProvider().AdminAgent().ListAgents(c.Request.Context(), services.AdminAgentListParams{
		UserID: userID, Status: status, Kind: kind, Keyword: kit.SanitizeSearchKeyword(c.Query("q")),
	})
	if !respondAgentError(c, userID, "读取游商", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

// GetAgent reads one of the owner's agents.
func GetAgent(c *gin.Context) {
	userID, _ := getUserID(c)
	view, err := serviceProvider().AdminAgent().AgentView(userID, c.Param("id"))
	if !respondAgentError(c, userID, "读取游商", err) {
		return
	}
	c.JSON(http.StatusOK, view)
}

// CreateAgent opens an agent account with its kind, upline and terms.
func CreateAgent(c *gin.Context) {
	userID, _ := getUserID(c)
	var req CreateAgentRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": agentBadRequestMessage})
		return
	}
	req.Name, req.Username, req.Password = strings.TrimSpace(req.Name), strings.TrimSpace(req.Username), strings.TrimSpace(req.Password)
	if words := checkAgentProfile(map[string]string{
		"name": req.Name, "contact": req.Contact, "phone": req.Phone, "email": req.Email, "remark": req.Remark,
	}); words != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": words})
		return
	}
	if req.Username == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填登录账号"})
		return
	}
	if req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填登录口令"})
		return
	}
	if err := kit.ValidateAccountPassword(req.Password); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Status == "" {
		req.Status = models.AgentStatusPending
	}
	if !isValidAgentStatus(req.Status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "状态只有正常、停用与待审核"})
		return
	}
	grantedCfg, ok := normalizeAgentGrantedCfg(req.GrantedCfg)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "委托权限无效"})
		return
	}

	agentService := serviceProvider().AdminAgent()
	conflicted, err := agentService.HasConflictingLoginUsername(req.Username, "")
	if !respondAgentError(c, userID, "新建游商", err) {
		return
	}
	if conflicted {
		c.JSON(http.StatusBadRequest, gin.H{"error": agentLoginExistsMessage})
		return
	}
	hash, err := kit.HashPassword(req.Password)
	if !respondAgentError(c, userID, "新建游商", err) {
		return
	}
	agent := models.Agent{
		UserID: userID, Name: req.Name, Contact: req.Contact, Phone: req.Phone, Email: req.Email, Status: req.Status,
		Kind: req.Kind, ParentAgentID: &req.ParentAgentID, AuthorizedApps: req.AuthorizedApps, GrantedCfg: grantedCfg,
		Username: req.Username, PasswordHash: string(hash), Remark: req.Remark,
	}
	if agent.AuthorizedApps == nil {
		agent.AuthorizedApps = models.StringArray{}
	}
	if !respondAgentError(c, userID, "新建游商", agentService.CreateAgent(&agent, req.Terms.input(), time.Now())) {
		return
	}
	view, err := agentService.AgentView(userID, agent.AgentID)
	if !respondAgentError(c, userID, "新建游商", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: agentAuditModule, Action: "create", TargetID: view.ID,
		Detail: "新建游商: " + view.Name + "（" + view.Username + "），" + describeAgentPlacement(view)})
	c.JSON(http.StatusCreated, view)
}

// describeAgentPlacement sums up an agent's kind, upline and terms for the operation log.
func describeAgentPlacement(view *services.AgentView) string {
	words := "推广型"
	if view.Kind == models.AgentKindWholesaler {
		words = "批发型"
	}
	if view.ParentAgentID == nil {
		words += "，直属"
	} else {
		words += "，上级 " + view.ParentName
	}
	words += "；费率阶梯 " + services.DescribeAgentLadder(view.RateLadder)
	if view.Kind == models.AgentKindWholesaler {
		words += "；" + services.DescribeAgentWholesale(view.WholesaleDiscountBps, view.WholesaleMinQty)
	}
	return words
}

// buildAgentUpdates turns an update into column changes, checking each field it carries.
func buildAgentUpdates(c *gin.Context, req UpdateAgentRequest, agent *models.Agent) (map[string]any, bool) {
	userID, _ := getUserID(c)
	updates := pointerFieldUpdates(req)
	for _, field := range []string{"kind", "parent_agent_id", "terms", "password", "username"} {
		delete(updates, field)
	}
	profile := map[string]string{}
	for _, limit := range agentProfileLimits {
		if value, ok := updates[limit.field].(string); ok {
			if limit.field == "name" {
				value = strings.TrimSpace(value)
				updates["name"] = value
			}
			profile[limit.field] = value
		}
	}
	if words := checkAgentProfile(profile); words != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": words})
		return nil, false
	}
	if req.Status != nil && !isValidAgentStatus(*req.Status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "状态只有正常、停用与待审核"})
		return nil, false
	}
	if req.AuthorizedApps != nil {
		updates["authorized_apps"] = models.StringArray(*req.AuthorizedApps)
	}
	if req.GrantedCfg != nil {
		granted, ok := normalizeAgentGrantedCfg(*req.GrantedCfg)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "委托权限无效"})
			return nil, false
		}
		updates["granted_cfg"] = granted
	}
	if req.Username != nil {
		username := strings.TrimSpace(*req.Username)
		if username == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请填登录账号"})
			return nil, false
		}
		conflicted, err := serviceProvider().AdminAgent().HasConflictingLoginUsername(username, agent.AgentID)
		if !respondAgentError(c, userID, "保存游商", err) {
			return nil, false
		}
		if conflicted {
			c.JSON(http.StatusBadRequest, gin.H{"error": agentLoginExistsMessage})
			return nil, false
		}
		updates["username"] = username
	}
	if req.Password != nil && strings.TrimSpace(*req.Password) != "" {
		password := strings.TrimSpace(*req.Password)
		if err := kit.ValidateAccountPassword(password); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return nil, false
		}
		hash, err := kit.HashPassword(password)
		if !respondAgentError(c, userID, "保存游商", err) {
			return nil, false
		}
		updates["password_hash"] = string(hash)
	}
	return updates, true
}

// UpdateAgent changes an agent's profile, account, place in the chain or terms.
func UpdateAgent(c *gin.Context) {
	userID, _ := getUserID(c)
	agentService := serviceProvider().AdminAgent()
	agent, err := agentService.GetAgentForUser(c.Param("id"), userID)
	if !respondAgentError(c, userID, "保存游商", err) {
		return
	}
	before, err := agentService.AgentView(userID, agent.AgentID)
	if !respondAgentError(c, userID, "保存游商", err) {
		return
	}
	var req UpdateAgentRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": agentBadRequestMessage})
		return
	}
	updates, ok := buildAgentUpdates(c, req, agent)
	if !ok {
		return
	}
	change := services.AgentChange{Kind: req.Kind, ParentID: req.ParentAgentID}
	if req.Terms != nil {
		terms := req.Terms.input()
		change.Terms = &terms
	}
	if !respondAgentError(c, userID, "保存游商", agentService.UpdateAgent(agent, updates, change, time.Now())) {
		return
	}
	view, err := agentService.AgentView(userID, agent.AgentID)
	if !respondAgentError(c, userID, "保存游商", err) {
		return
	}
	detail := "更新游商: " + view.Name
	if placement := describeAgentPlacement(view); placement != describeAgentPlacement(before) {
		detail += "，改为 " + placement
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: agentAuditModule, Action: "update", TargetID: view.ID, Detail: detail})
	c.JSON(http.StatusOK, view)
}

// DeleteAgent deletes an agent who has no agents under him; what he brought stays.
func DeleteAgent(c *gin.Context) {
	userID, _ := getUserID(c)
	agentService := serviceProvider().AdminAgent()
	agent, err := agentService.GetAgentForUser(c.Param("id"), userID)
	if !respondAgentError(c, userID, "删除游商", err) {
		return
	}
	if !respondAgentError(c, userID, "删除游商", agentService.DeleteAgentCascade(agent)) {
		return
	}
	// His own logs went with him; this one stays.
	if err := agentService.CreateOperationLog(&models.OperationLog{
		LogID: uuid.New().String(), UserID: userID, Module: agentAuditModule, Action: "delete", TargetID: agent.AgentID,
		Detail: "删除游商: " + agent.Name + "（" + agent.Username + "）", IP: c.ClientIP(), UserAgent: c.GetHeader("User-Agent"), Success: true,
	}); err != nil {
		kit.Logger.Error("记录删除游商日志失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
	}
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

// UpdateAgentStatus starts or stops an agent; stopping takes back only his own links.
func UpdateAgentStatus(c *gin.Context) {
	userID, _ := getUserID(c)
	agentService := serviceProvider().AdminAgent()
	agent, err := agentService.GetAgentForUser(c.Param("id"), userID)
	if !respondAgentError(c, userID, "改游商状态", err) {
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := bindStrictJSON(c, &req); err != nil || !isValidAgentStatus(req.Status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "状态只有正常、停用与待审核"})
		return
	}
	oldStatus := agent.Status
	if !respondAgentError(c, userID, "改游商状态", agentService.UpdateAgentStatus(agent, req.Status)) {
		return
	}
	view, err := agentService.AgentView(userID, agent.AgentID)
	if !respondAgentError(c, userID, "改游商状态", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: agentAuditModule, Action: "status_change", TargetID: view.ID,
		Detail: "状态变更: " + view.Name + " 从 " + oldStatus + " 变更为 " + req.Status})
	c.JSON(http.StatusOK, view)
}

// GetAgentProgram reads the owner's agent program.
func GetAgentProgram(c *gin.Context) {
	userID, _ := getUserID(c)
	program, err := serviceProvider().AdminAgent().AgentProgram(userID)
	if !respondAgentError(c, userID, "读取分销方案", err) {
		return
	}
	c.JSON(http.StatusOK, program)
}

// UpdateAgentProgram saves the owner's agent program; it reaches only orders made afterwards.
func UpdateAgentProgram(c *gin.Context) {
	userID, _ := getUserID(c)
	var req agentProgramRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": agentBadRequestMessage})
		return
	}
	program, err := serviceProvider().AdminAgent().SaveAgentProgram(userID, services.AgentProgramView{
		RenewWindowDays: req.RenewWindowDays, ZeroStreakLimit: req.ZeroStreakLimit,
	}, time.Now())
	if !respondAgentError(c, userID, "保存分销方案", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: agentAuditModule, Action: "program", TargetID: userID,
		Detail: "分销方案: 续费窗口 " + strconv.Itoa(program.RenewWindowDays) + " 天，连续 " + strconv.Itoa(program.ZeroStreakLimit) + " 期零成交停链"})
	c.JSON(http.StatusOK, program)
}
