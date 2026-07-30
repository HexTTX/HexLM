package api

import (
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCloudPushCreateRejectsUnsupportedTargetsWithoutSuccessAudit(t *testing.T) {
	for _, targetType := range []string{"tag", "unknown"} {
		t.Run(targetType, func(t *testing.T) {
			db := setupAPI024CloudContextTest(t)
			require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)

			response := invokeJSONHandler(t, CreateCloudPush, http.MethodPost, "/cloud/pushes", map[string]any{
				"app_id":       "app",
				"title":        "unsupported target",
				"target_type":  targetType,
				"target_value": "vip",
			}, func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", "owner")
			})

			require.Equal(t, http.StatusBadRequest, response.Code)
			var pushCount int64
			require.NoError(t, db.Model(&models.CloudPush{}).Count(&pushCount).Error)
			require.Zero(t, pushCount)
			var successfulAudits int64
			require.NoError(t, db.Model(&models.OperationLog{}).
				Where("module = ? AND action = ? AND success = ?", "cloud_push", "create", true).
				Count(&successfulAudits).Error)
			require.Zero(t, successfulAudits)
		})
	}
}
