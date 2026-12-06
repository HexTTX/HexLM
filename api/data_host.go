package api

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"hexlm/config"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	dataHostAuditModule = "data_host"
	dataHostNotFound    = "文件不存在"
	// dataHostRetrySeconds is how long a refused transfer waits before trying again.
	dataHostRetrySeconds = 10
)

func dataHostService(c *gin.Context) *services.DataHostService {
	return serviceProvider().DataHost().WithContext(c.Request.Context())
}

// GetCloudStorage returns a line's data hosting: the quota, the platform's bounds, the line's usage
// and the people keeping files, most used first; q narrows them to user names containing it.
func GetCloudStorage(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	overview, err := dataHostService(c).Overview(appID, c.Query("q"), time.Now())
	if err != nil {
		writeDataHostError(c, err)
		return
	}
	c.JSON(http.StatusOK, overview)
}

type dataHostQuotaRequest struct {
	AppID        string `json:"app_id"`
	PerUserBytes int64  `json:"per_user_bytes"`
}

// SaveCloudStorageQuota sets the quota per person, turning data hosting on.
func SaveCloudStorageQuota(c *gin.Context) {
	var req dataHostQuotaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	if !ownedLineBody(c, req.AppID) {
		return
	}
	userID, _ := getUserID(c)
	view, err := dataHostService(c).SaveQuota(req.AppID, req.PerUserBytes, userID, time.Now())
	if err != nil {
		writeDataHostError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: req.AppID, Module: dataHostAuditModule, Action: "quota_save", TargetID: req.AppID,
		Detail: fmt.Sprintf("每人额度 %s", formatMegabytes(view.PerUserBytes)),
	})
	c.JSON(http.StatusOK, view)
}

// DisableCloudStorageQuota removes the quota: no more uploads, what people keep stays theirs.
func DisableCloudStorageQuota(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	if err := dataHostService(c).DisableQuota(appID); err != nil {
		writeDataHostError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: appID, Module: dataHostAuditModule, Action: "quota_off", TargetID: appID, Detail: "关闭数据托管"})
	c.JSON(http.StatusOK, gin.H{"message": "已关闭"})
}

// GetCloudStorageObjects lists what one identity of the line keeps: keys, sizes and times, never
// the contents.
func GetCloudStorageObjects(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	objects, err := dataHostService(c).Objects(appID, c.Param("id"))
	if err != nil {
		writeDataHostError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": objects})
}

// DeleteCloudStorageObject removes one hosted file; another owner's file answers like a missing one.
func DeleteCloudStorageObject(c *gin.Context) {
	service := dataHostService(c)
	object, err := service.ObjectByID(c.Param("id"))
	if err != nil && !errors.Is(err, services.ErrDataHostNotFound) {
		writeDataHostError(c, err)
		return
	}
	if err != nil || !verifyAppOwnershipByAppID(c, object.AppID) {
		c.JSON(http.StatusNotFound, gin.H{"error": dataHostNotFound})
		return
	}
	if err := service.RemoveObject(object); err != nil {
		writeDataHostError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: object.AppID, Module: dataHostAuditModule, Action: "object_delete", TargetID: object.ObjectID,
		Detail: fmt.Sprintf("删除文件 %s（用户 %s）", object.Key, object.EndUserID),
	})
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

// formatMegabytes writes a byte count as whole or one-decimal megabytes.
func formatMegabytes(bytes int64) string {
	megabytes := float64(bytes) / (1 << 20)
	if megabytes == float64(int64(megabytes)) {
		return strconv.FormatInt(int64(megabytes), 10) + " MB"
	}
	return strconv.FormatFloat(megabytes, 'f', 1, 64) + " MB"
}

func writeDataHostError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrDataHostQuotaInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "每人额度要大于 0，且不超过平台上限"})
	case errors.Is(err, services.ErrDataHostNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": dataHostNotFound})
	default:
		kit.Logger.Error("data hosting operation failed", zap.String("path", c.FullPath()), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "云端存档暂时不可用，请稍后重试"})
	}
}

// dataHostTransferTimeout bounds one upload or download request so stalled clients cannot hold
// transfer slots indefinitely; tests can shorten it.
var dataHostTransferTimeout = config.GetPresignTransferTimeout

func isDeadlineUnsupported(err error) bool {
	return errors.Is(err, http.ErrNotSupported) || errors.Is(err, errors.ErrUnsupported)
}

func isTransferTimeoutError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

// applyTransferDeadline sets bounded read/write deadlines on the underlying HTTP connection via
// ResponseController and returns a cleanup callback that flushes buffered output under the active
// deadline before clearing connection deadlines for keep-alive reuse.
func applyTransferDeadline(w gin.ResponseWriter, read, write bool) func() {
	timeout := dataHostTransferTimeout()
	if timeout <= 0 {
		timeout = config.DefaultPresignTransferTimeoutSeconds * time.Second
	}
	rc := http.NewResponseController(w)
	now := time.Now()
	readApplied, writeApplied := false, false
	if read {
		if err := rc.SetReadDeadline(now.Add(timeout)); err == nil {
			readApplied = true
		} else if !isDeadlineUnsupported(err) && kit.Logger != nil {
			kit.Logger.Warn("failed to set transfer read deadline", zap.Error(err))
		}
	}
	if write {
		// Leave a short bounded write grace past the read deadline so a 408 timeout response can
		// still be flushed cleanly after a stalled upload read expires.
		writeTimeout := timeout
		if read {
			writeTimeout += min(timeout, 5*time.Second)
		}
		if err := rc.SetWriteDeadline(now.Add(writeTimeout)); err == nil {
			writeApplied = true
		} else if !isDeadlineUnsupported(err) && kit.Logger != nil {
			kit.Logger.Warn("failed to set transfer write deadline", zap.Error(err))
		}
	}
	if !readApplied && !writeApplied {
		return func() {}
	}
	return func() {
		if w.Written() {
			w.Flush()
		}
		if readApplied {
			_ = rc.SetReadDeadline(time.Time{})
		}
		if writeApplied {
			_ = rc.SetWriteDeadline(time.Time{})
		}
	}
}

// writeTransferError answers a transfer: an address that does not verify is forbidden, a file that is
// gone is not found, and a full instance, or one that stopped data hosting, asks the client to
// come back.
func writeTransferError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrDataHostLinkInvalid), errors.Is(err, services.ErrDataHostPaused):
		c.JSON(http.StatusForbidden, gin.H{"error": "地址无效或已过期"})
	case errors.Is(err, services.ErrDataHostNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": dataHostNotFound})
	case errors.Is(err, services.ErrDataHostSizeMismatch):
		c.JSON(http.StatusBadRequest, gin.H{"error": "上传的大小跟换地址时说的不一致"})
	case errors.Is(err, services.ErrDataHostBusy):
		c.Header("Retry-After", strconv.Itoa(dataHostRetrySeconds))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "传输太多，请稍后再试"})
	case errors.Is(err, services.ErrDataHostStopped), errors.Is(err, kit.ErrSharedUnavailable):
		c.Header("Retry-After", strconv.Itoa(dataHostRetrySeconds))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "暂时不可用，请稍后重试"})
	case errors.Is(err, services.ErrCloudQuotaFull), errors.Is(err, services.ErrDataHostOff):
		c.JSON(http.StatusConflict, gin.H{"error": "额度已满或已不收新文件"})
	case isTransferTimeoutError(err):
		c.JSON(http.StatusRequestTimeout, gin.H{"error": "传输超时，请重试"})
	default:
		kit.Logger.Error("hosted file transfer failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "暂时不可用，请稍后重试"})
	}
}

// PutDataHostTransfer takes an upload to a signed address. It must say its length up front, equal to
// the size the address was signed for; chunked bodies are refused.
func PutDataHostTransfer(c *gin.Context) {
	if c.Request.ContentLength < 0 {
		c.JSON(http.StatusLengthRequired, gin.H{"error": "需要 Content-Length"})
		return
	}
	cleanupDeadline := applyTransferDeadline(c.Writer, true, true)
	defer cleanupDeadline()
	object, err := dataHostService(c).Upload(c.Param("token"), c.Request.ContentLength, c.Request.Body, time.Now())
	if err != nil {
		writeTransferError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"key": object.Key, "size_bytes": object.SizeBytes, "uploaded_at": object.UploadedAt.UnixMilli()})
}

// GetDataHostTransfer serves a signed download as an attachment.
func GetDataHostTransfer(c *gin.Context) {
	cleanupDeadline := applyTransferDeadline(c.Writer, false, true)
	data, name, release, err := dataHostService(c).Download(c.Param("token"), time.Now())
	if err != nil {
		writeTransferError(c, err)
		cleanupDeadline()
		return
	}
	defer release()
	defer cleanupDeadline()
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/octet-stream", data)
}
