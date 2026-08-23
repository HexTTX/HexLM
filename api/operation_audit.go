/******************************************************************************
 *  File: api/operation_audit.go
 *  Description: HTTP API handlers for audit, providing adminOperationAuditInput
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-07
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"strings"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type adminOperationAuditInput struct {
	AppID    string
	Module   string
	Action   string
	TargetID string
	Detail   string
	Success  bool
	Error    string
}

func recordAdminOperation(c *gin.Context, input adminOperationAuditInput) {
	if strings.EqualFold(config.GetDatabaseType(), "sqlite") {
		if _, held := c.Get("sqlite_write_admission_held"); !held {
			release, acquired := kit.TryAcquireSQLiteWriteAdmission()
			if !acquired {
				kit.Logger.Warn("SQLite 写入繁忙，跳过后台操作日志")
				return
			}
			defer release()
		}
	}
	userID, _ := getUserID(c)
	userID = strings.TrimSpace(userID)
	if userID == "" {
		userID = "system"
	}
	log := models.OperationLog{
		LogID:     uuid.New().String(),
		AppID:     strings.TrimSpace(input.AppID),
		UserID:    userID,
		Module:    strings.TrimSpace(input.Module),
		Action:    strings.TrimSpace(input.Action),
		TargetID:  strings.TrimSpace(input.TargetID),
		Detail:    strings.TrimSpace(input.Detail),
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
		Success:   input.Success,
		Error:     strings.TrimSpace(input.Error),
	}
	if log.Module == "" || log.Action == "" {
		return
	}
	if err := serviceProvider().LogManagement().CreateOperationLog(&log); err != nil {
		kit.Logger.Error("记录后台操作日志失败",
			zap.String("module", log.Module),
			zap.String("action", log.Action),
			zap.String("target_id", log.TargetID),
			zap.Error(err))
	}
}

func recordSuccessfulAdminOperation(c *gin.Context, input adminOperationAuditInput) {
	input.Success = true
	recordAdminOperation(c, input)
}
