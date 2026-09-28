package api

import (
	"net/http"
	"strconv"
	"strings"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const cardFetchLoadError = "提卡审计暂时不可用，请稍后再试"

// CardFetchListResponse is one page of card fetch records.
type CardFetchListResponse struct {
	Total int64                    `json:"total"`
	Items []models.CardFetchRecord `json:"items"`
}

// GetCardFetchRecords lists the times the owner's agents fetched card numbers from their supply
// orders, on one line or on every line the owner has. The keyword matches the agent's name or
// the supply order number. The records never hold the numbers.
func GetCardFetchRecords(c *gin.Context) {
	userID, _ := getUserID(c)
	var appIDs []string
	if appID := strings.TrimSpace(c.Query("app_id")); appID != "" {
		if !verifyAppOwnershipByAppID(c, appID) {
			c.JSON(http.StatusForbidden, gin.H{"error": cardBatchAppAccessError})
			return
		}
		appIDs = []string{appID}
	} else {
		owned, err := serviceProvider().CardBatchAdmin().WithContext(c.Request.Context()).OwnerAppIDs(userID)
		if err != nil {
			kit.Logger.Error("load owner lines failed", zap.String("user_id", userID), zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": cardFetchLoadError})
			return
		}
		appIDs = owned
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	items, total, err := serviceProvider().CardFetch().WithContext(c.Request.Context()).List(services.CardFetchFilter{
		UserID: userID, AppIDs: appIDs, Keyword: c.Query("keyword"), Page: page, PageSize: pageSize,
	})
	if err != nil {
		kit.Logger.Error("load card fetch records failed", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardFetchLoadError})
		return
	}
	c.JSON(http.StatusOK, CardFetchListResponse{Total: total, Items: items})
}
