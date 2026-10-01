package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const telemetryLoadError = "遥测查询暂时不可用，请稍后重试"

// telemetryEventView is one event as the query page shows it.
type telemetryEventView struct {
	EventID    string            `json:"event_id"`
	EventType  string            `json:"event_type"`
	FeatCode   string            `json:"feat_code"`
	Extra      map[string]string `json:"extra"`
	OccurredAt time.Time         `json:"occurred_at"`
	IngestedAt time.Time         `json:"ingested_at"`
	EndUserID  string            `json:"end_user_id"`
	UserLabel  string            `json:"user_label"`
	Shared     bool              `json:"shared"`
}

func telemetryDays(c *gin.Context) int {
	days, err := strconv.Atoi(c.DefaultQuery("days", "7"))
	if err != nil {
		return 7
	}
	return days
}

// GetTelemetrySummary counts the events of each type in the chosen range.
func GetTelemetrySummary(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	since := services.TelemetrySince(telemetryDays(c), time.Now())
	total, items, err := serviceProvider().Telemetry().WithContext(c.Request.Context()).TelemetrySummary(appID, since)
	if err != nil {
		kit.Logger.Error("telemetry summary failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": telemetryLoadError})
		return
	}
	if items == nil {
		items = []services.TelemetryTypeCount{}
	}
	c.JSON(http.StatusOK, gin.H{"total": total, "items": items})
}

// GetTelemetryEvents pages through the events of the chosen range, newest first.
func GetTelemetryEvents(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	rows, next, err := serviceProvider().Telemetry().WithContext(c.Request.Context()).TelemetryEvents(services.TelemetryEventFilter{
		AppID: appID, Since: services.TelemetrySince(telemetryDays(c), time.Now()), EventType: c.Query("event_type"),
		Query: c.Query("q"), Cursor: c.Query("cursor"), Limit: limit,
	})
	if errors.Is(err, services.ErrTelemetryCursorInvalid) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "翻页位置无效，请从头查看"})
		return
	}
	if err != nil {
		kit.Logger.Error("telemetry events failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": telemetryLoadError})
		return
	}
	items := make([]telemetryEventView, 0, len(rows))
	for _, row := range rows {
		extra := map[string]string{}
		_ = json.Unmarshal([]byte(row.Extra), &extra)
		items = append(items, telemetryEventView{
			EventID: row.EventID, EventType: row.EventType, FeatCode: row.FeatCode, Extra: extra,
			OccurredAt: row.OccurredAt, IngestedAt: row.IngestedAt, EndUserID: row.EndUserID, UserLabel: row.UserLabel, Shared: row.Shared,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "next_cursor": next})
}
