package services

import (
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// CodeLogFilter narrows an owner's send log; empty fields match everything.
type CodeLogFilter struct {
	AppID   string
	Purpose string
	Channel string
	Result  string
	// ContactDigest matches one exact contact, the only way the log can be searched by contact.
	ContactDigest string
}

// CodeLogItem is one code request as the send log page shows it.
type CodeLogItem struct {
	LogID         string    `json:"log_id"`
	CreatedAt     time.Time `json:"created_at"`
	AppID         string    `json:"app_id"`
	AppName       string    `json:"app_name"`
	Purpose       string    `json:"purpose"`
	Channel       string    `json:"channel"`
	SenderName    string    `json:"sender_name"`
	ContactMasked string    `json:"contact_masked"`
	Result        string    `json:"result"`
	Reason        string    `json:"reason"`
}

// CodeLogStats counts an owner's code requests of the last 30 days: codes that went out by SMS
// and by email, and sends that failed.
type CodeLogStats struct {
	SMS    int64 `json:"sms"`
	Email  int64 `json:"email"`
	Failed int64 `json:"failed"`
}

// ListLogs returns one page of an owner's code requests, newest first, with the total. The line
// and sending service names come along; a service deleted since leaves its name empty.
func (s *VerifyCodeService) ListLogs(ownerID string, filter CodeLogFilter, page, pageSize int) ([]CodeLogItem, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	query := s.ownerLogs(ownerID, filter.AppID)
	for column, value := range map[string]string{
		"code_send_logs.purpose": filter.Purpose, "code_send_logs.channel": filter.Channel,
		"code_send_logs.result": filter.Result, "code_send_logs.contact_digest": filter.ContactDigest,
	} {
		if value != "" {
			query = query.Where(column+" = ?", value)
		}
	}
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := []CodeLogItem{}
	err := query.
		Select("code_send_logs.log_id, code_send_logs.created_at, code_send_logs.app_id, apps.name AS app_name, " +
			"code_send_logs.purpose, code_send_logs.channel, sender_configs.name AS sender_name, " +
			"code_send_logs.contact_masked, code_send_logs.result, code_send_logs.reason").
		Joins("LEFT JOIN apps ON apps.app_id = code_send_logs.app_id").
		Joins("LEFT JOIN sender_configs ON sender_configs.id = code_send_logs.sender_config_id").
		Order("code_send_logs.created_at DESC").Order("code_send_logs.log_id").
		Offset((page - 1) * pageSize).Limit(pageSize).Scan(&items).Error
	return items, total, err
}

// Stats counts an owner's code requests of the last 30 days, on one line or on all of them.
func (s *VerifyCodeService) Stats(ownerID, appID string, now time.Time) (CodeLogStats, error) {
	var rows []struct {
		Channel string
		Result  string
		Count   int64
	}
	err := s.ownerLogs(ownerID, appID).Where("code_send_logs.created_at >= ?", now.Add(-codeSendLogKeep)).
		Select("code_send_logs.channel, code_send_logs.result, COUNT(*) AS count").
		Group("code_send_logs.channel, code_send_logs.result").Scan(&rows).Error
	var stats CodeLogStats
	for _, row := range rows {
		switch {
		case row.Result == models.CodeSendFailed:
			stats.Failed += row.Count
		case row.Result == models.CodeSendSent && row.Channel == models.SenderChannelSMS:
			stats.SMS += row.Count
		case row.Result == models.CodeSendSent && row.Channel == models.SenderChannelEmail:
			stats.Email += row.Count
		}
	}
	return stats, err
}

func (s *VerifyCodeService) ownerLogs(ownerID, appID string) *gorm.DB {
	query := s.db.Model(&models.CodeSendLog{}).Where("code_send_logs.tenant_account_id = ?", ownerID)
	if appID != "" {
		query = query.Where("code_send_logs.app_id = ?", appID)
	}
	return query
}
