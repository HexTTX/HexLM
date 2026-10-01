package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	cardAuditModule          = "card"
	cardBatchNotFoundError   = "批次不存在"
	cardBatchForbiddenError  = "无权访问此批次"
	cardBatchLoadError       = "卡密暂时不可用，请稍后再试"
	cardBatchInputError      = "请求参数错误"
	cardBatchFilterError     = "筛选条件无效"
	cardBatchAppAccessError  = "无权访问此应用"
	cardNotFoundError        = "没有找到这张卡"
	cardAlreadyRevokedError  = "这张卡已经吊销"
	cardBatchRevokeConfirm   = "请输入订单号确认吊销整批"
	cardBatchNothingToRevoke = "这一批的卡都已吊销"
	cardRevokeError          = "吊销失败，请稍后再试"
	trialIssueError          = "发放试用卡失败，请稍后再试"
	trialRemarkRequiredError = "请填写用途备注"
	trialRemarkTooLongError  = "用途备注最多 255 字"
)

// GetCardBatches lists the card batches of one line, or of every line the caller owns.
func GetCardBatches(c *gin.Context) {
	service := serviceProvider().CardBatchAdmin().WithContext(c.Request.Context())
	appIDs, ok := cardBatchAppIDs(c, service, c.Query("app_id"))
	if !ok {
		return
	}
	writeCardBatchList(c, service, cardBatchListFilter(c, appIDs, ""))
}

// cardBatchListFilter reads the list's filters from the query; agentID narrows it to one agent's
// batches for the agent portal.
func cardBatchListFilter(c *gin.Context, appIDs []string, agentID string) services.CardBatchListFilter {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	return services.CardBatchListFilter{
		AppIDs: appIDs, AgentID: agentID, Source: c.Query("source"), Keyword: c.Query("keyword"),
		Page: page, PageSize: pageSize, Now: time.Now(),
	}
}

func writeCardBatchList(c *gin.Context, service *services.CardBatchAdminService, filter services.CardBatchListFilter) {
	items, total, err := service.List(filter)
	if errors.Is(err, services.ErrCardBatchFilterInvalid) {
		c.JSON(http.StatusBadRequest, gin.H{"error": cardBatchFilterError})
		return
	}
	if err != nil {
		kit.Logger.Error("load card batches failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardBatchLoadError})
		return
	}
	c.JSON(http.StatusOK, gin.H{"total": total, "items": items})
}

// cardBatchAppIDs checks the requested line, or falls back to every line the caller owns.
func cardBatchAppIDs(c *gin.Context, service *services.CardBatchAdminService, appID string) ([]string, bool) {
	if appID = strings.TrimSpace(appID); appID != "" {
		if !verifyAppOwnershipByAppID(c, appID) {
			c.JSON(http.StatusForbidden, gin.H{"error": cardBatchAppAccessError})
			return nil, false
		}
		return []string{appID}, true
	}
	userID, _ := getUserID(c)
	appIDs, err := service.OwnerAppIDs(userID)
	if err != nil {
		kit.Logger.Error("load owner lines failed", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardBatchLoadError})
		return nil, false
	}
	return appIDs, true
}

// ownedCardBatch resolves the batch in the path and checks that the caller owns its line.
func ownedCardBatch(c *gin.Context) (appID, batchID string, ok bool) {
	batchID = c.Param("id")
	appID, err := serviceProvider().CardBatchAdmin().WithContext(c.Request.Context()).AppIDOf(batchID)
	if errors.Is(err, services.ErrCardBatchNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": cardBatchNotFoundError})
		return "", "", false
	}
	if err != nil {
		kit.Logger.Error("load card batch failed", zap.String("batch_id", batchID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardBatchLoadError})
		return "", "", false
	}
	if !verifyAppOwnershipByAppID(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": cardBatchForbiddenError})
		return "", "", false
	}
	return appID, batchID, true
}

// GetCardBatch returns one batch.
func GetCardBatch(c *gin.Context) {
	appID, batchID, ok := ownedCardBatch(c)
	if !ok {
		return
	}
	writeCardBatch(c, appID, batchID)
}

func writeCardBatch(c *gin.Context, appID, batchID string) {
	batch, err := serviceProvider().CardBatchAdmin().WithContext(c.Request.Context()).Batch(appID, batchID, time.Now())
	if errors.Is(err, services.ErrCardBatchNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": cardBatchNotFoundError})
		return
	}
	if err != nil {
		kit.Logger.Error("load card batch failed", zap.String("batch_id", batchID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardBatchLoadError})
		return
	}
	c.JSON(http.StatusOK, batch)
}

// GetCardBatchCards lists the cards of one batch, without their numbers.
func GetCardBatchCards(c *gin.Context) {
	appID, batchID, ok := ownedCardBatch(c)
	if !ok {
		return
	}
	writeCardBatchCards(c, appID, batchID)
}

func writeCardBatchCards(c *gin.Context, appID, batchID string) {
	cards, err := serviceProvider().CardBatchAdmin().WithContext(c.Request.Context()).
		Cards(appID, batchID, c.Query("state"), time.Now())
	switch {
	case errors.Is(err, services.ErrCardBatchFilterInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": cardBatchFilterError})
	case errors.Is(err, services.ErrCardBatchNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": cardBatchNotFoundError})
	case err != nil:
		kit.Logger.Error("load batch cards failed", zap.String("batch_id", batchID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardBatchLoadError})
	default:
		c.JSON(http.StatusOK, gin.H{"items": cards})
	}
}

// GetTrialCardAllowance reports how many trial cards of a line are live against the cap, and
// what the line's trial cards grant.
func GetTrialCardAllowance(c *gin.Context) {
	appID := strings.TrimSpace(c.Query("app_id"))
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": cardBatchInputError})
		return
	}
	if !verifyAppOwnershipByAppID(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": cardBatchAppAccessError})
		return
	}
	writeTrialCardAllowance(c, appID)
}

// writeTrialCardAllowance reports the line-wide allowance: the owner's and every agent's live
// trial cards count against one cap, together with the sign-up gifts still being used.
func writeTrialCardAllowance(c *gin.Context, appID string) {
	allowance, err := serviceProvider().TrialCards().WithContext(c.Request.Context()).Allowance(appID, time.Now())
	if errors.Is(err, services.ErrTrialIssueInvalid) {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在"})
		return
	}
	if err != nil {
		kit.Logger.Error("load trial card allowance failed", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardBatchLoadError})
		return
	}
	remaining := int64(allowance.Cap) - allowance.Live
	if remaining < 0 {
		remaining = 0
	}
	c.JSON(http.StatusOK, gin.H{
		"live": allowance.Live, "cards": allowance.Cards, "gifts": allowance.Gifts, "cap": allowance.Cap, "remaining": remaining,
		"grant_kind":      allowance.GrantKind,
		"redeem_ttl_days": int(config.GetRedeemTTL(true) / (24 * time.Hour)),
	})
}

type issueTrialCardsRequest struct {
	AppID    string `json:"app_id" binding:"required"`
	ItemCode string `json:"item_code" binding:"required"`
	Count    int    `json:"count" binding:"required"`
	Remark   string `json:"remark"`
}

// IssueTrialCards issues one batch of free trial cards. The card numbers are in this response
// only; the console cannot show them again.
func IssueTrialCards(c *gin.Context) {
	req, ok := bindTrialIssueRequest(c)
	if !ok {
		return
	}
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": cardBatchAppAccessError})
		return
	}
	operatorID, _ := getUserID(c)
	issueTrialCards(c, services.IssueTrialCardsInput{
		AppID: req.AppID, ItemCode: req.ItemCode, Count: req.Count, Remark: req.Remark, OperatorID: operatorID,
	})
}

// bindTrialIssueRequest reads the issue request and checks its remark, which comes back trimmed.
func bindTrialIssueRequest(c *gin.Context) (issueTrialCardsRequest, bool) {
	var req issueTrialCardsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": cardBatchInputError})
		return req, false
	}
	req.Remark = strings.TrimSpace(req.Remark)
	switch {
	case req.Remark == "":
		c.JSON(http.StatusBadRequest, gin.H{"error": trialRemarkRequiredError})
		return req, false
	case utf8.RuneCountInString(req.Remark) > 255:
		c.JSON(http.StatusBadRequest, gin.H{"error": trialRemarkTooLongError})
		return req, false
	}
	return req, true
}

// issueTrialCards issues the batch, records the operator (the owner, or the agent on the portal)
// and answers with the batch and its numbers, shown this once.
func issueTrialCards(c *gin.Context, input services.IssueTrialCardsInput) {
	now := time.Now()
	input.Now = now
	issue, err := serviceProvider().TrialCards().WithContext(c.Request.Context()).Issue(input)
	if err != nil {
		writeTrialIssueError(c, err)
		return
	}
	batchID := issue.Purchase.PurchaseID
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: input.AppID, Module: cardAuditModule, Action: "issue_trial", TargetID: batchID,
		Detail: fmt.Sprintf("发放试用卡 %d 张（%s）：%s", len(issue.Cards), input.ItemCode, input.Remark),
	})
	codes := make([]string, len(issue.Cards))
	for i, card := range issue.Cards {
		codes[i] = card.Code
	}
	batch, err := serviceProvider().CardBatchAdmin().WithContext(c.Request.Context()).Batch(input.AppID, batchID, now)
	if err != nil {
		kit.Logger.Error("load issued batch failed", zap.String("batch_id", batchID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardBatchLoadError})
		return
	}
	writeNoStoreHeaders(c)
	c.JSON(http.StatusCreated, gin.H{"batch": batch, "codes": codes})
}

// writeNoStoreHeaders keeps a response out of caches, history and referrers, for responses that
// carry what must be shown only once, such as new card numbers.
func writeNoStoreHeaders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.Header("Referrer-Policy", "no-referrer")
}

func writeTrialIssueError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrTrialCapReached):
		c.JSON(http.StatusConflict, gin.H{"error": "试用卡在外的张数已到上限，等已发的卡兑换或过期后再发"})
	case errors.Is(err, services.ErrTrialPermanent):
		c.JSON(http.StatusBadRequest, gin.H{"error": "试用卡不发永久"})
	case errors.Is(err, services.ErrTrialGrantMismatch):
		c.JSON(http.StatusBadRequest, gin.H{"error": "试用卡的内容要跟软件线的计费方式一致"})
	case errors.Is(err, services.ErrTrialIssueInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "试用卡的内容或张数无效"})
	default:
		kit.Logger.Error("issue trial cards failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": trialIssueError})
	}
}

type cardCodeRequest struct {
	AppID string `json:"app_id"`
	Code  string `json:"code" binding:"required"`
}

// lookupCardByCode finds a card by its number among the caller's lines. The number travels in
// the body so it stays out of addresses and access logs.
func lookupCardByCode(c *gin.Context) (*services.CardLookup, string, bool) {
	var req cardCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": cardBatchInputError})
		return nil, "", false
	}
	service := serviceProvider().CardBatchAdmin().WithContext(c.Request.Context())
	appIDs, ok := cardBatchAppIDs(c, service, req.AppID)
	if !ok {
		return nil, "", false
	}
	lookup, err := service.LookupByCode(appIDs, req.Code, time.Now())
	if !writeCardLookupError(c, err, cardNotFoundError) {
		return nil, "", false
	}
	return lookup, req.Code, true
}

// writeCardLookupError answers a failed lookup and reports whether the caller goes on.
func writeCardLookupError(c *gin.Context, err error, notFound string) bool {
	switch {
	case errors.Is(err, services.ErrRedeemCodeNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": notFound})
		return false
	case err != nil:
		kit.Logger.Error("look up card failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardBatchLoadError})
		return false
	}
	return true
}

// LookupCard shows where a card stands and which batch it belongs to.
func LookupCard(c *gin.Context) {
	lookup, _, ok := lookupCardByCode(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, lookup)
}

// RevokeCardByCode revokes the card with the given number.
func RevokeCardByCode(c *gin.Context) {
	lookup, code, ok := lookupCardByCode(c)
	if !ok {
		return
	}
	if lookup.Card.State == services.RedeemCodeStateRevoked {
		c.JSON(http.StatusConflict, gin.H{"error": cardAlreadyRevokedError})
		return
	}
	result, err := serviceProvider().RedeemCodes().WithContext(c.Request.Context()).
		RevokeByCode(lookup.Batch.AppID, code, time.Now())
	if !writeRevokeResult(c, result, err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: lookup.Batch.AppID, Module: cardAuditModule, Action: "revoke_card", TargetID: lookup.Card.ID,
		Detail: fmt.Sprintf("按卡号吊销订单 %s 的第 %d 张卡%s", lookup.Batch.OrderNo, lookup.Card.Index, reclaimNote(result)),
	})
	c.JSON(http.StatusOK, result)
}

type revokeCardBatchRequest struct {
	Confirm string `json:"confirm"`
}

// RevokeCardBatch revokes every card of a batch that is not revoked yet. The caller repeats the
// order number, standing in for the re-authentication the design asks for.
func RevokeCardBatch(c *gin.Context) {
	appID, batchID, ok := ownedCardBatch(c)
	if !ok {
		return
	}
	var req revokeCardBatchRequest
	_ = c.ShouldBindJSON(&req)
	now := time.Now()
	batch, err := serviceProvider().CardBatchAdmin().WithContext(c.Request.Context()).Batch(appID, batchID, now)
	if err != nil {
		kit.Logger.Error("load card batch failed", zap.String("batch_id", batchID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardBatchLoadError})
		return
	}
	if strings.TrimSpace(req.Confirm) != batch.OrderNo {
		c.JSON(http.StatusBadRequest, gin.H{"error": cardBatchRevokeConfirm})
		return
	}
	if batch.Counts.Revoked == batch.Counts.Total {
		c.JSON(http.StatusConflict, gin.H{"error": cardBatchNothingToRevoke})
		return
	}
	result, err := serviceProvider().RedeemCodes().WithContext(c.Request.Context()).RevokeBatch(appID, batchID, now)
	if !writeRevokeResult(c, result, err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: cardAuditModule, Action: "revoke_batch", TargetID: batchID,
		Detail: fmt.Sprintf("吊销订单 %s 的 %d 张卡%s", batch.OrderNo, result.Revoked, reclaimNote(result)),
	})
	c.JSON(http.StatusOK, result)
}

// RevokeBatchCard revokes one card of a batch, picked from the batch page.
func RevokeBatchCard(c *gin.Context) {
	appID, batchID, ok := ownedCardBatch(c)
	if !ok {
		return
	}
	cardID := c.Param("card_id")
	result, err := serviceProvider().RedeemCodes().WithContext(c.Request.Context()).
		RevokeCard(appID, batchID, cardID, time.Now())
	if !writeRevokeResult(c, result, err) {
		return
	}
	var purchase models.Purchase
	_ = serviceProvider().DB().Select("display_code").Where("purchase_id = ?", batchID).Take(&purchase).Error
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: cardAuditModule, Action: "revoke_card", TargetID: cardID,
		Detail: fmt.Sprintf("吊销订单 %s 的一张卡%s", purchase.DisplayCode, reclaimNote(result)),
	})
	c.JSON(http.StatusOK, result)
}

// writeRevokeResult answers a failed or empty revocation and reports whether the caller goes on.
func writeRevokeResult(c *gin.Context, result *services.RevokeResult, err error) bool {
	switch {
	case errors.Is(err, services.ErrRedeemCodeNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": cardNotFoundError})
		return false
	case err != nil:
		kit.Logger.Error("revoke cards failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardRevokeError})
		return false
	case result.Revoked == 0:
		c.JSON(http.StatusConflict, gin.H{"error": cardAlreadyRevokedError})
		return false
	}
	return true
}

func reclaimNote(result *services.RevokeResult) string {
	if result.Reclaimed == 0 {
		return ""
	}
	return fmt.Sprintf("，其中 %d 张已兑换、权益已扣回", result.Reclaimed)
}
