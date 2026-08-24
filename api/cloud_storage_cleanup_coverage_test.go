/******************************************************************************
 *  File: api/cloud_storage_cleanup_coverage_test.go
 *  Description: Coverage tests for cloud storage cleanup handler recovery
 ******************************************************************************/

package api

import (
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDeleteCloudStorageFileHandlesRetainedCleanupRecords(t *testing.T) {
	t.Run("completed cleanup supports an idempotent retry", func(t *testing.T) {
		env := setupCloudStorageAPITestEnv(t)
		item := createRetainedCloudStorageCleanupRecord(t, env, "storage-cleanup-completed", true)
		task := &models.AppFileCleanupTask{
			AppID:         item.AppID,
			ResourceType:  models.AppFileCleanupResourceCloudStorageFile,
			ResourceKey:   item.ID,
			ResourcePath:  item.Path,
			Status:        models.AppFileCleanupStatusCompleted,
			NextAttemptAt: env.db.NowFunc(),
		}
		require.NoError(t, env.db.Create(task).Error)

		response := invokeHandler(t, DeleteCloudStorageFile, http.MethodDelete, "/cloud/storage/"+item.ID, nil, func(c *gin.Context) {
			c.Set("user_id", env.ownerID)
			c.Params = gin.Params{{Key: "id", Value: item.ID}}
		})
		require.Equal(t, http.StatusOK, response.Code)

		var taskCount, successAudits int64
		require.NoError(t, env.db.Model(&models.AppFileCleanupTask{}).Where("resource_key = ?", item.ID).Count(&taskCount).Error)
		require.NoError(t, env.db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ? AND success = ?", "cloud_storage", "delete", item.ID, true).Count(&successAudits).Error)
		require.EqualValues(t, 1, taskCount)
		require.EqualValues(t, 1, successAudits)
	})

	t.Run("missing cleanup task reports an intent failure", func(t *testing.T) {
		env := setupCloudStorageAPITestEnv(t)
		item := createRetainedCloudStorageCleanupRecord(t, env, "storage-cleanup-missing-task", true)

		response := invokeHandler(t, DeleteCloudStorageFile, http.MethodDelete, "/cloud/storage/"+item.ID, nil, func(c *gin.Context) {
			c.Set("user_id", env.ownerID)
			c.Params = gin.Params{{Key: "id", Value: item.ID}}
		})
		require.Equal(t, http.StatusInternalServerError, response.Code)

		var failedAudits int64
		require.NoError(t, env.db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ? AND success = ?", "cloud_storage", "delete", item.ID, false).Count(&failedAudits).Error)
		require.EqualValues(t, 1, failedAudits)
	})

	t.Run("unknown record remains not found", func(t *testing.T) {
		env := setupCloudStorageAPITestEnv(t)
		response := invokeHandler(t, DeleteCloudStorageFile, http.MethodDelete, "/cloud/storage/missing-cleanup-record", nil, func(c *gin.Context) {
			c.Set("user_id", env.ownerID)
			c.Params = gin.Params{{Key: "id", Value: "missing-cleanup-record"}}
		})
		require.Equal(t, http.StatusNotFound, response.Code)
	})
}

func createRetainedCloudStorageCleanupRecord(t *testing.T, env *cloudStorageAPITestEnv, id string, deletePending bool) *models.CloudStorage {
	t.Helper()
	item := &models.CloudStorage{
		ID:       id,
		UserID:   env.ownerID,
		AppID:    "app-cloud-storage",
		Name:     "retained.zip",
		Path:     "apps/app-cloud-storage/releases/retained.zip",
		Category: "document",
	}
	require.NoError(t, env.db.Create(item).Error)
	require.NoError(t, env.db.Model(item).Update("delete_pending", deletePending).Error)
	require.NoError(t, env.db.Delete(item).Error)
	return item
}
