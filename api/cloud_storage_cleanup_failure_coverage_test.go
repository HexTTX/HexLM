/******************************************************************************
 *  File: api/cloud_storage_cleanup_failure_coverage_test.go
 *  Description: Coverage tests for cloud storage cleanup processing errors
 ******************************************************************************/

package api

import (
	"errors"
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestDeleteCloudStorageFileReportsCleanupProcessingError(t *testing.T) {
	env := setupCloudStorageAPITestEnv(t)
	item := &models.CloudStorage{
		ID:       "storage-cleanup-processing-error",
		UserID:   env.ownerID,
		AppID:    "app-cloud-storage",
		Name:     "release.zip",
		Path:     "apps/app-cloud-storage/releases/release.zip",
		Category: "document",
	}
	require.NoError(t, env.db.Create(item).Error)

	failClaim := true
	require.NoError(t, env.db.Callback().Update().Before("gorm:update").Register("test:fail-cleanup-task-claim", func(tx *gorm.DB) {
		if failClaim && tx.Statement.Table == "app_file_cleanup_tasks" {
			failClaim = false
			_ = tx.AddError(errors.New("forced cleanup task claim failure"))
		}
	}))

	response := invokeHandler(t, DeleteCloudStorageFile, http.MethodDelete, "/cloud/storage/"+item.ID, nil, func(c *gin.Context) {
		c.Set("user_id", env.ownerID)
		c.Params = gin.Params{{Key: "id", Value: item.ID}}
	})
	require.Equal(t, http.StatusInternalServerError, response.Code)

	var task models.AppFileCleanupTask
	require.NoError(t, env.db.Where("resource_key = ?", item.ID).First(&task).Error)
	require.Equal(t, models.AppFileCleanupStatusPending, task.Status)

	var remaining, failedAudits int64
	require.NoError(t, env.db.Unscoped().Model(&models.CloudStorage{}).Where("id = ? AND deleted_at IS NULL", item.ID).Count(&remaining).Error)
	require.NoError(t, env.db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ? AND success = ?", "cloud_storage", "delete", item.ID, false).Count(&failedAudits).Error)
	require.Zero(t, remaining)
	require.EqualValues(t, 1, failedAudits)
}
