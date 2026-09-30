package api

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const codeSendLogReadError = "发码记录暂时读不到，请稍后再试"

var (
	codeLogPurposes = []string{models.VerifyPurposeSignup, models.VerifyPurposeRecover}
	codeLogChannels = []string{models.SenderChannelEmail, models.SenderChannelSMS}
	codeLogResults  = []string{models.CodeSendSent, models.CodeSendFailed, models.CodeSendSkipped}
)

// GetCodeSendLogs lists the current owner's sign-up and recovery code requests, newest first.
// A contact is matched exactly, through its digest: the log keeps no plaintext to search.
func GetCodeSendLogs(c *gin.Context) {
	userID, _ := getUserID(c)
	filter := services.CodeLogFilter{
		AppID: strings.TrimSpace(c.Query("app_id")), Purpose: strings.TrimSpace(c.Query("purpose")),
		Channel: strings.TrimSpace(c.Query("channel")), Result: strings.TrimSpace(c.Query("result")),
	}
	for _, check := range []struct {
		value   string
		allowed []string
	}{{filter.Purpose, codeLogPurposes}, {filter.Channel, codeLogChannels}, {filter.Result, codeLogResults}} {
		if check.value != "" && !slices.Contains(check.allowed, check.value) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "筛选条件不对"})
			return
		}
	}
	if contact := strings.TrimSpace(c.Query("contact")); contact != "" {
		kind := kit.ContactPhone
		if strings.Contains(contact, "@") {
			kind = kit.ContactEmail
		}
		digest, err := kit.ContactDigest(kind, contact)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请输入完整的邮箱或手机号"})
			return
		}
		filter.ContactDigest = digest
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	items, total, err := serviceProvider().VerifyCode().WithContext(c.Request.Context()).ListLogs(userID, filter, page, pageSize)
	if err != nil {
		kit.Logger.Error("读取发码记录失败", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": codeSendLogReadError})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// GetCodeSendLogStats counts the current owner's code requests of the last 30 days, on one line
// or on all of them.
func GetCodeSendLogStats(c *gin.Context) {
	userID, _ := getUserID(c)
	stats, err := serviceProvider().VerifyCode().WithContext(c.Request.Context()).Stats(userID, strings.TrimSpace(c.Query("app_id")), time.Now())
	if err != nil {
		kit.Logger.Error("统计发码记录失败", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": codeSendLogReadError})
		return
	}
	c.JSON(http.StatusOK, stats)
}
