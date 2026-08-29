/******************************************************************************
 *  File: internal/services/app_file_cleanup_service.go
 *  Description: Business service for application / service, providing AppFileCleanupProcessResult and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	appFileCleanupInitialRetryDelay = time.Minute
	appFileCleanupMaxRetryDelay     = time.Hour
	appFileCleanupProcessingLease   = 10 * time.Minute
	appFileCleanupMaxErrorLength    = 1024
)

// appFileCleanupClaimPredicate 是任务失败重试领取的公共 SQL 谓词。
const appFileCleanupClaimPredicate = "id = ? AND status = ? AND attempt_count = ?"

var appFileCleanupDeleteTimeout = appFileCleanupProcessingLease

var (
	ErrAppFileCleanupInvalidTask = errors.New("invalid application file cleanup task")
	errAppFileCleanupClaimLost   = errors.New("application file cleanup task claim lost")
)

// AppFileCleanupProcessResult summarizes a bounded due-task processing run.
type AppFileCleanupProcessResult struct {
	Claimed   int
	Completed int
	Failed    int
}

// AppFileCleanupService manages durable cleanup of application-owned directories.
type AppFileCleanupService struct {
	db               *gorm.DB
	now              func() time.Time
	removeAll        func(string) error
	removeFile       func(string) error
	versionUploadDir func() string
	cloudStorageRoot func() string
}

// NewAppFileCleanupService creates the production cleanup service.
func NewAppFileCleanupService(db ...*gorm.DB) *AppFileCleanupService {
	return newAppFileCleanupService(
		selectServiceDB(db...),
		time.Now,
		os.RemoveAll,
		os.Remove,
		config.GetVersionUploadDir,
		configuredCloudStorageRoot,
	)
}

func newAppFileCleanupService(
	db *gorm.DB,
	now func() time.Time,
	removeAll func(string) error,
	removeFile func(string) error,
	versionUploadDir func() string,
	cloudStorageRoot func() string,
) *AppFileCleanupService {
	return &AppFileCleanupService{
		db:               db,
		now:              now,
		removeAll:        removeAll,
		removeFile:       removeFile,
		versionUploadDir: versionUploadDir,
		cloudStorageRoot: cloudStorageRoot,
	}
}

// CreateCloudStorageFileTask queues one file for post-commit physical cleanup.
func (s *AppFileCleanupService) CreateCloudStorageFileTask(tx *gorm.DB, item *models.CloudStorage) (*models.AppFileCleanupTask, error) {
	if tx == nil || item == nil || !isSafeAppFileCleanupAppID(item.AppID) || strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Path) == "" {
		return nil, ErrAppFileCleanupInvalidTask
	}
	task := &models.AppFileCleanupTask{
		AppID:         item.AppID,
		ResourceType:  models.AppFileCleanupResourceCloudStorageFile,
		ResourceKey:   item.ID,
		ResourcePath:  item.Path,
		Status:        models.AppFileCleanupStatusPending,
		NextAttemptAt: s.now().UTC(),
	}
	if err := tx.Create(task).Error; err != nil {
		return nil, err
	}
	return task, nil
}

// FindCloudStorageFileTask locates a task even after the source index was soft-deleted.
func (s *AppFileCleanupService) FindCloudStorageFileTask(fileID string) (*models.AppFileCleanupTask, error) {
	if strings.TrimSpace(fileID) == "" {
		return nil, ErrAppFileCleanupInvalidTask
	}
	var task models.AppFileCleanupTask
	err := s.db.Where("resource_type = ? AND resource_key = ?", models.AppFileCleanupResourceCloudStorageFile, fileID).
		Order("created_at DESC").First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &task, err
}

func configuredCloudStorageRoot() string {
	if root := strings.TrimSpace(os.Getenv("STORAGE_PATH")); root != "" {
		return root
	}
	return "storage"
}

// CreateTasks adds one task for each application-owned filesystem root in tx.
func (s *AppFileCleanupService) CreateTasks(tx *gorm.DB, appID string) ([]models.AppFileCleanupTask, error) {
	if tx == nil || !isSafeAppFileCleanupAppID(appID) {
		return nil, ErrAppFileCleanupInvalidTask
	}
	now := s.now().UTC()
	tasks := []models.AppFileCleanupTask{
		{
			AppID:         appID,
			ResourceType:  models.AppFileCleanupResourceVersionUpload,
			Status:        models.AppFileCleanupStatusPending,
			NextAttemptAt: now,
		},
		{
			AppID:         appID,
			ResourceType:  models.AppFileCleanupResourceCloudStorage,
			Status:        models.AppFileCleanupStatusPending,
			NextAttemptAt: now,
		},
	}
	if err := tx.Create(&tasks).Error; err != nil {
		return nil, err
	}
	return tasks, nil
}

// ProcessTask immediately processes a due task after a deletion transaction commits.
func (s *AppFileCleanupService) ProcessTask(taskID string) (bool, error) {
	if strings.TrimSpace(taskID) == "" {
		return false, ErrAppFileCleanupInvalidTask
	}
	task, claimed, err := s.claimTaskByID(taskID, s.now().UTC())
	if err != nil || !claimed {
		return claimed, err
	}
	_, err = s.processClaimedTask(task)
	return true, err
}

// ProcessDueTasks claims and executes up to limit pending, failed, or stale processing tasks.
func (s *AppFileCleanupService) ProcessDueTasks(limit int) (AppFileCleanupProcessResult, error) {
	if limit <= 0 {
		return AppFileCleanupProcessResult{}, nil
	}
	result := AppFileCleanupProcessResult{}
	for result.Claimed < limit {
		claimed, completed, err := s.processNextDueTask(s.now().UTC())
		if err != nil {
			return result, err
		}
		if !claimed {
			return result, nil
		}
		result.Claimed++
		if completed {
			result.Completed++
		} else {
			result.Failed++
		}
	}
	return result, nil
}

func (s *AppFileCleanupService) processNextDueTask(now time.Time) (claimed, completed bool, err error) {
	task, claimed, err := s.claimNextTask(now)
	if err != nil || !claimed {
		return claimed, false, err
	}
	completed, err = s.processClaimedTask(task)
	return true, completed, err
}

// ProcessTasksForApp immediately attempts the durable tasks created for one deleted app.
func (s *AppFileCleanupService) ProcessTasksForApp(appID string) error {
	if !isSafeAppFileCleanupAppID(appID) {
		return ErrAppFileCleanupInvalidTask
	}
	var taskIDs []string
	if err := s.db.Model(&models.AppFileCleanupTask{}).
		Where("app_id = ? AND status <> ?", appID, models.AppFileCleanupStatusCompleted).
		Order("created_at ASC, resource_type ASC").
		Pluck("id", &taskIDs).Error; err != nil {
		return err
	}
	for _, taskID := range taskIDs {
		if _, err := s.ProcessTask(taskID); err != nil {
			return err
		}
	}
	return nil
}

func (s *AppFileCleanupService) claimTaskByID(taskID string, now time.Time) (*models.AppFileCleanupTask, bool, error) {
	var task models.AppFileCleanupTask
	if err := s.db.Where("id = ?", taskID).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return s.claimTask(&task, now)
}

func (s *AppFileCleanupService) claimNextTask(now time.Time) (*models.AppFileCleanupTask, bool, error) {
	staleBefore := now.Add(-appFileCleanupProcessingLease)
	eligibility, args := appFileCleanupClaimEligibility(now, staleBefore)
	for attempts := 0; attempts < 3; attempts++ {
		var task models.AppFileCleanupTask
		err := s.db.Where(eligibility, args...).Order("next_attempt_at ASC, created_at ASC").First(&task).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		claimedTask, claimed, err := s.claimTask(&task, now)
		if err != nil || claimed {
			return claimedTask, claimed, err
		}
	}
	return nil, false, nil
}

func (s *AppFileCleanupService) claimTask(task *models.AppFileCleanupTask, now time.Time) (*models.AppFileCleanupTask, bool, error) {
	staleBefore := now.Add(-appFileCleanupProcessingLease)
	eligibility, args := appFileCleanupClaimEligibility(now, staleBefore)
	queryArgs := append([]interface{}{task.ID}, args...)
	result := s.db.Model(&models.AppFileCleanupTask{}).
		Where("id = ? AND ("+eligibility+")", queryArgs...).
		Updates(map[string]interface{}{
			"status":                models.AppFileCleanupStatusProcessing,
			"attempt_count":         gorm.Expr("attempt_count + 1"),
			"processing_started_at": now,
			"updated_at":            now,
		})
	if result.Error != nil {
		return nil, false, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, false, nil
	}
	claimed := *task
	claimed.Status = models.AppFileCleanupStatusProcessing
	claimed.AttemptCount++
	claimed.ProcessingStarted = &now
	claimed.UpdatedAt = now
	return &claimed, true, nil
}

func appFileCleanupClaimEligibility(now, staleBefore time.Time) (string, []interface{}) {
	return "(status IN ? AND next_attempt_at <= ?) OR (status = ? AND (processing_started_at IS NULL OR processing_started_at <= ?))", []interface{}{
		[]string{models.AppFileCleanupStatusPending, models.AppFileCleanupStatusFailed},
		now,
		models.AppFileCleanupStatusProcessing,
		staleBefore,
	}
}

func (s *AppFileCleanupService) processClaimedTask(task *models.AppFileCleanupTask) (bool, error) {
	if task != nil && task.ResourceType == models.AppFileCleanupResourceCloudStorageFile {
		return s.processCloudStorageFileTask(task)
	}
	return s.processResolvedCleanupTask(task)
}

func (s *AppFileCleanupService) processCloudStorageFileTask(task *models.AppFileCleanupTask) (bool, error) {
	needed, err := s.cloudStorageFileCleanupNeeded(task)
	if err != nil {
		return s.recordTaskProcessingFailure(task, err)
	}
	if !needed {
		return true, s.completeTask(task)
	}
	return s.processResolvedCleanupTask(task)
}

func (s *AppFileCleanupService) processResolvedCleanupTask(task *models.AppFileCleanupTask) (bool, error) {
	directory, err := s.resolveTaskTarget(task)
	if err == nil {
		err = s.removeTaskTarget(task, directory)
	}
	if err == nil {
		return true, s.completeTask(task)
	}
	return s.recordTaskProcessingFailure(task, err)
}

func (s *AppFileCleanupService) removeTaskTarget(task *models.AppFileCleanupTask, directory string) error {
	if task.ResourceType == models.AppFileCleanupResourceCloudStorageFile {
		return s.removeFileWithLease(task, directory)
	}
	return s.removeAllWithLease(task, directory)
}

func (s *AppFileCleanupService) recordTaskProcessingFailure(task *models.AppFileCleanupTask, taskErr error) (bool, error) {
	if errors.Is(taskErr, ErrAppFileCleanupInvalidTask) {
		if err := s.terminalizeTask(task, taskErr); err != nil {
			return false, err
		}
		return false, nil
	}
	if err := s.failTask(task, taskErr); err != nil {
		return false, err
	}
	return false, nil
}

func (s *AppFileCleanupService) cloudStorageFileCleanupNeeded(task *models.AppFileCleanupTask) (bool, error) {
	if task == nil || strings.TrimSpace(task.ResourceKey) == "" {
		return false, ErrAppFileCleanupInvalidTask
	}
	var item models.CloudStorage
	err := s.db.Unscoped().Where("id = ? AND app_id = ?", task.ResourceKey, task.AppID).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return item.DeletedAt.Valid && item.DeletePending && item.Path == task.ResourcePath, nil
}

func (s *AppFileCleanupService) removeFileWithLease(task *models.AppFileCleanupTask, path string) error {
	return s.removeWithLease(task, path, func(target string) error {
		err := s.removeFile(target)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	})
}

// removeAllWithLease bounds filesystem work and refreshes the durable claim
// while a slow deletion is in progress. The injected deletion function runs in
// a buffered goroutine so a deadline cannot strand the worker on its result.
func (s *AppFileCleanupService) removeAllWithLease(task *models.AppFileCleanupTask, directory string) error {
	return s.removeWithLease(task, directory, s.removeAll)
}

func (s *AppFileCleanupService) removeWithLease(task *models.AppFileCleanupTask, target string, remove func(string) error) error {
	if task == nil {
		return ErrAppFileCleanupInvalidTask
	}
	result := make(chan error, 1)
	go func() { result <- remove(target) }()
	timeout := appFileCleanupDeleteTimeout
	if timeout <= 0 {
		timeout = appFileCleanupProcessingLease
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	renewInterval := appFileCleanupProcessingLease / 3
	if renewInterval <= 0 {
		renewInterval = time.Second
	}
	renew := time.NewTicker(renewInterval)
	defer renew.Stop()
	for {
		select {
		case err := <-result:
			return err
		case <-renew.C:
			if err := s.renewTaskLease(task); err != nil {
				return err
			}
		case <-timer.C:
			return fmt.Errorf("cleanup deletion deadline exceeded")
		}
	}
}

func (s *AppFileCleanupService) renewTaskLease(task *models.AppFileCleanupTask) error {
	now := s.now().UTC()
	result := s.db.Model(&models.AppFileCleanupTask{}).
		Where(appFileCleanupClaimPredicate, task.ID, models.AppFileCleanupStatusProcessing, task.AttemptCount).
		Updates(map[string]interface{}{"processing_started_at": now, "updated_at": now})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errAppFileCleanupClaimLost
	}
	return nil
}

func (s *AppFileCleanupService) completeTask(task *models.AppFileCleanupTask) error {
	now := s.now().UTC()
	result := s.db.Model(&models.AppFileCleanupTask{}).
		Where(appFileCleanupClaimPredicate, task.ID, models.AppFileCleanupStatusProcessing, task.AttemptCount).
		Updates(map[string]interface{}{
			"status":                models.AppFileCleanupStatusCompleted,
			"completed_at":          now,
			"processing_started_at": nil,
			"last_error":            "",
			"updated_at":            now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errAppFileCleanupClaimLost
	}
	return nil
}

func (s *AppFileCleanupService) failTask(task *models.AppFileCleanupTask, taskErr error) error {
	now := s.now().UTC()
	message := appFileCleanupErrorMessage(taskErr)
	result := s.db.Model(&models.AppFileCleanupTask{}).
		Where(appFileCleanupClaimPredicate, task.ID, models.AppFileCleanupStatusProcessing, task.AttemptCount).
		Updates(map[string]interface{}{
			"status":                models.AppFileCleanupStatusFailed,
			"processing_started_at": nil,
			"last_error":            message,
			"next_attempt_at":       now.Add(appFileCleanupRetryDelay(task.AttemptCount)),
			"updated_at":            now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errAppFileCleanupClaimLost
	}
	s.logFailure(task, message)
	return nil
}

func (s *AppFileCleanupService) terminalizeTask(task *models.AppFileCleanupTask, taskErr error) error {
	now := s.now().UTC()
	message := appFileCleanupErrorMessage(taskErr)
	result := s.db.Model(&models.AppFileCleanupTask{}).
		Where(appFileCleanupClaimPredicate, task.ID, models.AppFileCleanupStatusProcessing, task.AttemptCount).
		Updates(map[string]interface{}{
			"status":                models.AppFileCleanupStatusTerminal,
			"processing_started_at": nil,
			"last_error":            message,
			"next_attempt_at":       now,
			"updated_at":            now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errAppFileCleanupClaimLost
	}
	s.logFailure(task, message)
	return nil
}

func (s *AppFileCleanupService) resolveTaskDirectory(task *models.AppFileCleanupTask) (string, error) {
	if task == nil || !isSafeAppFileCleanupAppID(task.AppID) {
		return "", fmt.Errorf("%w: unsafe application identifier", ErrAppFileCleanupInvalidTask)
	}
	var root string
	var components []string
	switch task.ResourceType {
	case models.AppFileCleanupResourceVersionUpload:
		root = s.versionUploadDir()
		components = []string{task.AppID}
	case models.AppFileCleanupResourceCloudStorage:
		root = s.cloudStorageRoot()
		components = []string{"apps", task.AppID}
	default:
		return "", fmt.Errorf("%w: unknown resource type", ErrAppFileCleanupInvalidTask)
	}
	return appFileCleanupChildDirectory(root, components...)
}

func (s *AppFileCleanupService) resolveTaskTarget(task *models.AppFileCleanupTask) (string, error) {
	if task != nil && task.ResourceType == models.AppFileCleanupResourceCloudStorageFile {
		return appFileCleanupCloudStorageFile(s.cloudStorageRoot(), task.AppID, task.ResourcePath)
	}
	return s.resolveTaskDirectory(task)
}

func appFileCleanupCloudStorageFile(root, appID, relativePath string) (string, error) {
	if !isSafeAppFileCleanupAppID(appID) || strings.TrimSpace(relativePath) == "" || filepath.IsAbs(relativePath) {
		return "", fmt.Errorf("%w: unsafe cloud storage file", ErrAppFileCleanupInvalidTask)
	}
	cleanPath := filepath.Clean(relativePath)
	pathSlash := filepath.ToSlash(cleanPath)
	prefix := "apps/" + appID + "/"
	if cleanPath == "." || cleanPath == ".." || strings.HasPrefix(cleanPath, ".."+string(os.PathSeparator)) || !strings.HasPrefix(pathSlash, prefix) || pathSlash == prefix {
		return "", fmt.Errorf("%w: unsafe cloud storage file", ErrAppFileCleanupInvalidTask)
	}
	components := strings.Split(filepath.FromSlash(pathSlash), string(os.PathSeparator))
	parent, err := appFileCleanupChildDirectory(root, components[:len(components)-1]...)
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, components[len(components)-1]), nil
}

func appFileCleanupChildDirectory(root string, components ...string) (string, error) { // NOSONAR: path validation stays adjacent to construction for security reviewability.
	if strings.TrimSpace(root) == "" {
		return "", fmt.Errorf("%w: empty root", ErrAppFileCleanupInvalidTask)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve cleanup root: %w", err)
	}
	absRoot = filepath.Clean(absRoot)
	candidate := filepath.Join(append([]string{absRoot}, components...)...)
	relative, err := filepath.Rel(absRoot, candidate)
	if err != nil {
		return "", fmt.Errorf("resolve cleanup child: %w", err)
	}
	if relative == "." || relative == ".." || filepath.IsAbs(relative) || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: cleanup directory escapes root", ErrAppFileCleanupInvalidTask)
	}

	resolvedRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
		return "", fmt.Errorf("resolve cleanup root links: %w", err)
	}
	resolvedRoot = filepath.Clean(resolvedRoot)

	for parentComponentCount := 1; parentComponentCount < len(components); parentComponentCount++ {
		parent := filepath.Join(append([]string{absRoot}, components[:parentComponentCount]...)...)
		if _, err := os.Lstat(parent); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return candidate, nil
			}
			return "", fmt.Errorf("inspect cleanup parent: %w", err)
		}
		resolvedParent, err := filepath.EvalSymlinks(parent)
		if err != nil {
			return "", fmt.Errorf("resolve cleanup parent links: %w", err)
		}
		if !appFileCleanupPathIsChild(resolvedRoot, resolvedParent) {
			return "", fmt.Errorf("%w: cleanup directory escapes root through a symbolic link", ErrAppFileCleanupInvalidTask)
		}
	}

	info, err := os.Lstat(candidate)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
		return "", fmt.Errorf("inspect cleanup directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%w: cleanup directory must not be a symbolic link", ErrAppFileCleanupInvalidTask)
	}
	resolvedCandidate, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("resolve cleanup directory links: %w", err)
	}
	if !appFileCleanupPathIsChild(resolvedRoot, resolvedCandidate) {
		return "", fmt.Errorf("%w: cleanup directory escapes root through a symbolic link", ErrAppFileCleanupInvalidTask)
	}
	return resolvedCandidate, nil
}

func appFileCleanupPathIsChild(root, candidate string) bool {
	relative, err := filepath.Rel(root, candidate)
	return err == nil && relative != "." && relative != ".." && !filepath.IsAbs(relative) && !strings.HasPrefix(relative, ".."+string(os.PathSeparator))
}

func isSafeAppFileCleanupAppID(appID string) bool {
	if strings.TrimSpace(appID) == "" || appID == "." || appID == ".." || filepath.IsAbs(appID) || filepath.VolumeName(appID) != "" {
		return false
	}
	return !strings.ContainsAny(appID, "/\\")
}

func appFileCleanupRetryDelay(attempt int) time.Duration {
	if attempt <= 1 {
		return appFileCleanupInitialRetryDelay
	}
	delay := appFileCleanupInitialRetryDelay
	for i := 1; i < attempt; i++ {
		if delay >= appFileCleanupMaxRetryDelay/2 {
			return appFileCleanupMaxRetryDelay
		}
		delay *= 2
	}
	return delay
}

func appFileCleanupErrorMessage(err error) string {
	message := strings.TrimSpace(err.Error())
	if len(message) > appFileCleanupMaxErrorLength {
		return message[:appFileCleanupMaxErrorLength]
	}
	return message
}

func (s *AppFileCleanupService) logFailure(task *models.AppFileCleanupTask, message string) {
	if kit.Logger != nil {
		kit.Logger.Warn("application file cleanup failed",
			zap.String("task_id", task.ID),
			zap.String("app_id", task.AppID),
			zap.String("resource_type", task.ResourceType),
			zap.Int("attempt_count", task.AttemptCount),
			zap.String("error", message),
		)
	}
	alert.SendEvent("system.app_file_cleanup_failed", alert.LevelWarning,
		"app_file_cleanup:"+task.ID,
		"application file cleanup failed",
		message,
		alert.Field{Key: "task_id", Value: task.ID},
		alert.Field{Key: "app_id", Value: task.AppID},
		alert.Field{Key: "resource_type", Value: task.ResourceType},
	)
}
