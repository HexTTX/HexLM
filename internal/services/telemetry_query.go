package services

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
)

// ErrTelemetryCursorInvalid refuses a cursor that did not come from the event list, rather than
// quietly starting over from the newest event.
var ErrTelemetryCursorInvalid = errors.New("telemetry cursor is invalid")

const (
	telemetryCursorPrefix = "tele|"
	// TelemetryPageMax bounds one page of the event list.
	TelemetryPageMax = 100
)

// TelemetrySince turns a range in business days into the first moment it covers: 1 is today,
// 7 the last seven days including today. Zero or less means everything still kept.
func TelemetrySince(days int, now time.Time) *time.Time {
	if days <= 0 {
		return nil
	}
	since := biztime.GetBizDayStart(now).AddDate(0, 0, -(days - 1)).UTC()
	return &since
}

// TelemetryTypeCount is one event type of the summary.
type TelemetryTypeCount struct {
	EventType string `json:"event_type"`
	Events    int64  `json:"events"`
	Users     int64  `json:"users"`
}

// TelemetrySummary counts the events of each type, and the identities that sent them, taken in
// since the given moment; the busiest type comes first.
func (s *TelemetryService) TelemetrySummary(appID string, since *time.Time) (int64, []TelemetryTypeCount, error) {
	query := s.db.Model(&models.TelemetryEvent{}).Where("app_id = ?", appID)
	if since != nil {
		sinceCond, sinceVal := instantCondition(s.db, "ingested_at", ">=", *since)
		query = query.Where(sinceCond, sinceVal)
	}
	var items []TelemetryTypeCount
	if err := query.Select("event_type, COUNT(*) AS events, COUNT(DISTINCT end_user_id) AS users").
		Group("event_type").Order("events DESC, event_type").Scan(&items).Error; err != nil {
		return 0, nil, err
	}
	var total int64
	for _, item := range items {
		total += item.Events
	}
	return total, items, nil
}

// TelemetryEventFilter narrows the event list. Query matches a user name, an identity ID or a
// feature code exactly.
type TelemetryEventFilter struct {
	AppID     string
	Since     *time.Time
	EventType string
	Query     string
	Cursor    string
	Limit     int
}

// TelemetryEventRow is one event with whom it came from.
type TelemetryEventRow struct {
	models.TelemetryEvent
	// UserLabel is the user name, else the dog serial, else the start of the identity ID; card
	// numbers are never shown in the console.
	UserLabel string
	// Shared marks an enterprise shared credential, which has no user profile to open.
	Shared bool
}

func encodeTelemetryCursor(row models.TelemetryEvent) string {
	return base64.RawURLEncoding.EncodeToString([]byte(telemetryCursorPrefix + strconv.FormatInt(row.IngestedAt.UnixNano(), 10) + "|" + row.EventID))
}

func decodeTelemetryCursor(cursor string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || !strings.HasPrefix(string(raw), telemetryCursorPrefix) {
		return time.Time{}, "", ErrTelemetryCursorInvalid
	}
	parts := strings.SplitN(strings.TrimPrefix(string(raw), telemetryCursorPrefix), "|", 2)
	if len(parts) != 2 || parts[1] == "" {
		return time.Time{}, "", ErrTelemetryCursorInvalid
	}
	nanos, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, "", ErrTelemetryCursorInvalid
	}
	return time.Unix(0, nanos).UTC(), parts[1], nil
}

// TelemetryEvents pages through the events newest first by the time they were taken in. The cursor
// carries the last event of the previous page, so events arriving meanwhile never shift a page.
func (s *TelemetryService) TelemetryEvents(filter TelemetryEventFilter) ([]TelemetryEventRow, string, error) {
	limit := filter.Limit
	if limit <= 0 || limit > TelemetryPageMax {
		limit = 50
	}
	query := s.db.Model(&models.TelemetryEvent{}).Where("app_id = ?", filter.AppID)
	if filter.Since != nil {
		sinceCond, sinceVal := instantCondition(s.db, "ingested_at", ">=", *filter.Since)
		query = query.Where(sinceCond, sinceVal)
	}
	if filter.EventType != "" {
		query = query.Where("event_type = ?", filter.EventType)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		named := s.db.Model(&models.Credential{}).Select("end_user_id").Where("app_id = ? AND user_name = ?", filter.AppID, q)
		query = query.Where("end_user_id IN (?) OR end_user_id = ? OR feat_code = ?", named, q, q)
	}
	if filter.Cursor != "" {
		at, id, err := decodeTelemetryCursor(filter.Cursor)
		if err != nil {
			return nil, "", err
		}
		ltCond, ltVal := instantCondition(s.db, "ingested_at", "<", at)
		eqCond, eqVal := instantCondition(s.db, "ingested_at", "=", at)
		query = query.Where("("+ltCond+") OR ("+eqCond+" AND event_id < ?)", ltVal, eqVal, id)
	}
	var events []models.TelemetryEvent
	if err := query.Order(newestFirst(s.db, "ingested_at", "event_id")).Limit(limit + 1).Find(&events).Error; err != nil {
		return nil, "", err
	}
	next := ""
	if len(events) > limit {
		events = events[:limit]
		next = encodeTelemetryCursor(events[len(events)-1])
	}
	rows, err := s.labelTelemetry(filter.AppID, events)
	return rows, next, err
}

// labelTelemetry names the identity of each event in one query.
func (s *TelemetryService) labelTelemetry(appID string, events []models.TelemetryEvent) ([]TelemetryEventRow, error) {
	ids := make([]string, 0, len(events))
	seen := map[string]bool{}
	for _, event := range events {
		if !seen[event.EndUserID] {
			seen[event.EndUserID] = true
			ids = append(ids, event.EndUserID)
		}
	}
	credentials := map[string]models.Credential{}
	if len(ids) > 0 {
		var rows []models.Credential
		if err := s.db.Select("end_user_id, user_name, dog_serial, organization_id").Where("app_id = ? AND end_user_id IN ?", appID, ids).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			credentials[row.EndUserID] = row
		}
	}
	out := make([]TelemetryEventRow, 0, len(events))
	for _, event := range events {
		row := TelemetryEventRow{TelemetryEvent: event, UserLabel: shortTelemetryID(event.EndUserID)}
		if credential, ok := credentials[event.EndUserID]; ok {
			switch {
			case credential.UserName != nil && *credential.UserName != "":
				row.UserLabel = *credential.UserName
			case credential.DogSerial != nil && *credential.DogSerial != "":
				row.UserLabel = *credential.DogSerial
			}
			row.Shared = credential.OrganizationID != nil
		}
		out = append(out, row)
	}
	return out, nil
}

func shortTelemetryID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}
