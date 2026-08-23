/******************************************************************************
 *  File: internal/services/script_error_service.go
 *  Description: Business service for service, providing ScriptErrorLogInput and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"gorm.io/gorm"
)

var ErrScriptErrorInvalidCoordinates = errors.New("invalid script error source coordinates")

const maxScriptErrorSourceCoordinate = 1_000_000

// ScriptErrorLogInput 是客户端脚本错误日志创建参数。
type ScriptErrorLogInput struct {
	AppID         string
	UserID        string
	SessionToken  string
	DeviceID      string
	DeviceInfo    string
	ClientVersion string
	IP            string
	UserAgent     string
	Level         string
	Module        string
	ErrorCode     string
	Message       string
	Stack         string
	FileName      string
	LineNo        int
	ColumnNo      int
	ExtraData     string
}

// ScriptErrorLogFilters 是客户端脚本错误日志列表过滤条件。
type ScriptErrorLogFilters struct {
	AppID     string
	Level     string
	Module    string
	Keyword   string
	StartDate *time.Time
	EndDate   *time.Time
}

// ScriptErrorLogListResult 是客户端脚本错误日志列表结果。
type ScriptErrorLogListResult struct {
	Total int64
	Items []ScriptErrorLogDTO
}

type ScriptErrorLogDTO struct {
	models.ScriptErrorLog
	Location string `json:"location"`
	Carrier  string `json:"carrier"`
}

// ScriptErrorLogStats 是客户端脚本错误日志统计。
type ScriptErrorLogStats struct {
	Total         int64
	ErrorCount    int64
	FatalCount    int64
	WarnCount     int64
	TodayCount    int64
	AffectedUsers int64
}

// ScriptErrorService 管理客户端脚本错误日志 DB 访问。
type ScriptErrorService struct {
	db *gorm.DB
}

// NewScriptErrorService 创建脚本错误日志服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewScriptErrorService(db ...*gorm.DB) *ScriptErrorService {
	selectedDB := selectServiceDB(db...)
	return &ScriptErrorService{db: selectedDB}
}

// CreateLog 创建脚本错误日志，并尽量根据 session token 补齐会话、设备和终端用户信息。
func (s *ScriptErrorService) CreateLog(input ScriptErrorLogInput) (*models.ScriptErrorLog, error) {
	if input.LineNo < 0 || input.LineNo > maxScriptErrorSourceCoordinate ||
		input.ColumnNo < 0 || input.ColumnNo > maxScriptErrorSourceCoordinate {
		return nil, ErrScriptErrorInvalidCoordinates
	}

	log := models.ScriptErrorLog{
		AppID:         input.AppID,
		UserID:        input.UserID,
		DeviceID:      input.DeviceID,
		DeviceInfo:    input.DeviceInfo,
		ClientVersion: input.ClientVersion,
		IP:            input.IP,
		UserAgent:     input.UserAgent,
		Level:         input.Level,
		Module:        input.Module,
		ErrorCode:     input.ErrorCode,
		Message:       input.Message,
		Stack:         input.Stack,
		FileName:      input.FileName,
		LineNo:        input.LineNo,
		ColumnNo:      input.ColumnNo,
		ExtraData:     input.ExtraData,
	}

	if input.SessionToken != "" {
		s.applySessionContext(&log, input.AppID, input.SessionToken)
	}

	if err := s.db.Create(&log).Error; err != nil {
		return nil, err
	}

	// 仅 error/fatal 级别触发告警，避免 warn/info 刷屏
	if log.Level == "error" || log.Level == "fatal" {
		alert.SendEvent("system.script_error", alert.LevelWarning,
			"script_error:"+log.AppID+":"+log.Level+":"+log.Module,
			"脚本错误上报",
			"客户端脚本上报了错误",
			alert.Field{Key: "app_id", Value: log.AppID},
			alert.Field{Key: "level", Value: log.Level},
			alert.Field{Key: "module", Value: log.Module},
			alert.Field{Key: "error_code", Value: log.ErrorCode},
			alert.Field{Key: "message", Value: log.Message},
		)
	}

	return &log, nil
}

// ListLogs 获取脚本错误日志列表。
func (s *ScriptErrorService) ListLogs(userID string, filters ScriptErrorLogFilters, page, pageSize int) (*ScriptErrorLogListResult, error) {
	page, pageSize = normalizeScriptErrorPage(page, pageSize)
	query := s.applyFilters(s.baseQuery(userID), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.ScriptErrorLog
	if err := query.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &ScriptErrorLogListResult{Total: total, Items: newScriptErrorLogDTOs(items)}, nil
}

func newScriptErrorLogDTOs(logs []models.ScriptErrorLog) []ScriptErrorLogDTO {
	items := make([]ScriptErrorLogDTO, 0, len(logs))
	for _, log := range logs {
		metadata := ResolveIPDisplayMetadata(log.IP)
		items = append(items, ScriptErrorLogDTO{
			ScriptErrorLog: log,
			Location:       metadata.Location,
			Carrier:        metadata.Carrier,
		})
	}
	return items
}

// GetStats 获取脚本错误日志统计。
func (s *ScriptErrorService) GetStats(userID string, appID string, now time.Time) (ScriptErrorLogStats, error) {
	if now.IsZero() {
		now = time.Now()
	}

	var stats ScriptErrorLogStats
	today := biztime.GetBizDayStart(now)
	if err := s.statsScopeQuery(userID, appID).Select(`
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN level = 'error' THEN 1 ELSE 0 END), 0) AS error_count,
		COALESCE(SUM(CASE WHEN level = 'fatal' THEN 1 ELSE 0 END), 0) AS fatal_count,
		COALESCE(SUM(CASE WHEN level = 'warn' THEN 1 ELSE 0 END), 0) AS warn_count,
		COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0) AS today_count,
		COUNT(DISTINCT CASE WHEN license_user_id <> '' THEN license_user_id END) AS affected_users`, today).Scan(&stats).Error; err != nil {
		return stats, err
	}

	return stats, nil
}

func (s *ScriptErrorService) applySessionContext(log *models.ScriptErrorLog, appID, sessionToken string) {
	var session models.Session
	if err := s.db.Where("app_id = ? AND session_token = ?", appID, sessionToken).First(&session).Error; err != nil {
		return
	}

	log.SessionID = session.SessionID
	if log.DeviceID == "" {
		log.DeviceID = session.DeviceID
	}
	if log.DeviceInfo == "" {
		log.DeviceInfo = session.DeviceInfo
	}

	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND user_id = ?", appID, session.UserID).First(&user).Error; err != nil {
		return
	}
	log.LicenseUserID = user.UserID
	log.Username = user.Username
}

func (s *ScriptErrorService) baseQuery(userID string) *gorm.DB {
	return s.db.Model(&models.ScriptErrorLog{}).Where("user_id = ?", userID)
}

func (s *ScriptErrorService) applyFilters(query *gorm.DB, filters ScriptErrorLogFilters) *gorm.DB {
	query = applyScriptErrorScopeFilters(query, filters.AppID, filters.Level, filters.Module)

	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("(message LIKE ? OR file_name LIKE ? OR username LIKE ? OR device_id LIKE ?)",
				"%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	if filters.StartDate != nil {
		query = query.Where("created_at >= ?", *filters.StartDate)
	}
	if filters.EndDate != nil {
		query = query.Where("created_at <= ?", *filters.EndDate)
	}
	return query
}

func (s *ScriptErrorService) statsScopeQuery(userID string, appID string) *gorm.DB {
	return applyScriptErrorScopeFilters(s.baseQuery(userID), appID, "", "")
}

func applyScriptErrorScopeFilters(query *gorm.DB, appID, level, module string) *gorm.DB {
	if appID != "" {
		query = query.Where("app_id = ?", appID)
	}
	if level != "" && level != "all" {
		if level == "warn" || level == "warning" {
			query = query.Where("level IN ?", []string{"warn", "warning"})
		} else {
			query = query.Where("level = ?", level)
		}
	}
	if module != "" && module != "all" {
		query = query.Where("module = ?", module)
	}
	return query
}

const maxScriptErrorPaginationOffset = 10_000

func normalizeScriptErrorPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	maxPage := maxScriptErrorPaginationOffset/pageSize + 1
	if page > maxPage {
		page = maxPage
	}
	return page, pageSize
}
