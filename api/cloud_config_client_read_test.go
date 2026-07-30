package api

import (
	"fmt"
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestReviewCLD019ClientCloudConfigHandlerReturnsEntriesBeyondLegacyLimit(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	items := make([]models.CloudConfig, 0, 1001)
	for i := 0; i < 1001; i++ {
		items = append(items, models.CloudConfig{
			ID:      "cfg-client-large-" + formatReviewCLD019Index(i),
			AppID:   "app",
			UserID:  "owner",
			Key:     "key-" + formatReviewCLD019Index(i),
			Value:   "value",
			Type:    "string",
			Status:  models.CloudConfigStatusActive,
			Version: 1,
		})
	}
	require.NoError(t, db.CreateInBatches(&items, 250).Error)

	response := invokeJSONHandler(t, ClientGetCloudConfigs, http.MethodGet, "/client/configs", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &models.App{AppID: "app"})
		c.Set("user", &models.LicenseUser{UserID: "user"})
	})

	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), `"key-0000"`)
	require.Contains(t, response.Body.String(), `"key-1000"`)
}

func formatReviewCLD019Index(index int) string {
	return fmt.Sprintf("%04d", index)
}
