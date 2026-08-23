/******************************************************************************
 *  File: internal/kit/observability.go
 *  Description: Shared utilities for observability, exposing RequestIDFromContext, LogRequestFields, LogErrorCode
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-31
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	LogFieldRequestID        = "request_id"
	LogFieldOperationID      = "operation_id"
	LogFieldAppID            = "app_id"
	LogFieldUserID           = "user_id"
	LogFieldSessionID        = "session_id"
	LogFieldProductID        = "product_id"
	LogFieldOrderNo          = "order_no"
	LogFieldTradeNo          = "trade_no"
	LogFieldPaymentChannelID = "payment_channel_id"
	LogFieldPaymentStatus    = "payment_status"
	LogFieldErrorCode        = "error_code"
)

// RequestIDFromContext returns the request id set by RequestIDMiddleware.
func RequestIDFromContext(c *gin.Context) string {
	if c == nil {
		return ""
	}
	if value, exists := c.Get(LogFieldRequestID); exists {
		if requestID, ok := value.(string); ok {
			return strings.TrimSpace(requestID)
		}
	}
	return ""
}

// LogRequestFields returns stable transport and operation correlation fields.
func LogRequestFields(c *gin.Context, operationCandidates ...string) []zap.Field {
	requestID := RequestIDFromContext(c)
	operationID := firstNonEmpty(operationCandidates...)
	if operationID == "" {
		operationID = requestID
	}

	fields := make([]zap.Field, 0, 2)
	if requestID != "" {
		fields = append(fields, zap.String(LogFieldRequestID, requestID))
	}
	if operationID != "" {
		fields = append(fields, zap.String(LogFieldOperationID, operationID))
	}
	return fields
}

// LogErrorCode returns the canonical structured error code field.
func LogErrorCode(code ErrorCode) zap.Field {
	return zap.Int(LogFieldErrorCode, int(code))
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
