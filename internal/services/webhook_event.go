package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit/alert"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Outbound events: a line may point one endpoint of its owner's
// own systems at HexLM. An event the endpoint subscribes to is queued in the same write that makes
// it happen; a worker then posts it, signed, until the endpoint takes it or the tries run out.

// eventSchemaVer is the payload shape version every event carries; the first shape of all seven.
const eventSchemaVer = "1"

// eventExpiredCatchUp is how far back an expiry still gets its TimeExpired event, so a scan that
// ran late or a restart misses none. It stays well inside the time delivered events are kept,
// which is what keeps an expiry from being queued twice.
const eventExpiredCatchUp = 24 * time.Hour

// QueueOverflowAlert is the alert the owner gets when a line's queue is full and the oldest
// waiting event is dropped.
const QueueOverflowAlert = "webhook.queue_overflow"

// subscribesTo reports whether the comma joined event list holds the event type.
func subscribesTo(events, eventType string) bool {
	for _, event := range strings.Split(events, ",") {
		if strings.TrimSpace(event) == eventType {
			return true
		}
	}
	return false
}

// liveEventID names an event that happens once, at the moment it is queued.
func liveEventID() string {
	return "evt_" + strings.ReplaceAll(uuid.NewString(), "-", "")
}

// foundEventID names an event a scan finds from what it reads, so a second scan of the same thing
// names the same event and queues nothing new.
func foundEventID(appID, eventType, subject string, moment time.Time) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{appID, eventType, subject, moment.UTC().Format(time.RFC3339Nano)}, "|")))
	return "evt_" + hex.EncodeToString(sum[:16])
}

// eventPayload is the payload object of one event; SchemaVer is added when it is queued.
type eventPayload map[string]any

// queueEventInTx queues an event for the line's endpoint when the line has one that is enabled and
// subscribes to the event; otherwise nothing is written. An event already queued under the same ID
// is left as it is.
func queueEventInTx(tx *gorm.DB, appID, eventType, eventID string, payload eventPayload, now time.Time) error {
	_, err := queueEventRow(tx, appID, eventType, eventID, payload, now)
	return err
}

// queueEventRow is queueEventInTx that also reports whether it wrote a new event.
func queueEventRow(tx *gorm.DB, appID, eventType, eventID string, payload eventPayload, now time.Time) (bool, error) {
	var endpoint models.WebhookConfig
	err := tx.Select("config_id", "status", "events").Where("app_id = ?", appID).Take(&endpoint).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if endpoint.Status != models.WebhookConfigActive || !subscribesTo(endpoint.Events, eventType) {
		return false, nil
	}
	payload["SchemaVer"] = eventSchemaVer
	body, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}
	row := models.WebhookDelivery{
		EventID: eventID, AppID: appID, ConfigID: endpoint.ConfigID, EventType: eventType, Payload: string(body),
		Status: models.WebhookDeliveryPending, CreatedAt: now,
	}
	created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if created.Error != nil || created.RowsAffected == 0 {
		return false, created.Error
	}
	return true, trimEventQueueInTx(tx, appID)
}

// trimEventQueueInTx keeps a line's waiting events within the queue cap: past it the oldest ones
// are dropped and the owner is told once. Dropping is allowed; dropping
// silently is not.
func trimEventQueueInTx(tx *gorm.DB, appID string) error {
	limit := int64(config.GetEventDelivery().QueueCap)
	var waiting int64
	if err := tx.Model(&models.WebhookDelivery{}).Where("app_id = ? AND status = ?", appID, models.WebhookDeliveryPending).
		Count(&waiting).Error; err != nil || waiting <= limit {
		return err
	}
	var oldest []string
	if err := tx.Model(&models.WebhookDelivery{}).Where("app_id = ? AND status = ?", appID, models.WebhookDeliveryPending).
		Order("created_at ASC").Order("event_id ASC").Limit(int(waiting-limit)).Pluck("event_id", &oldest).Error; err != nil {
		return err
	}
	if err := tx.Where("event_id IN ?", oldest).Delete(&models.WebhookDelivery{}).Error; err != nil {
		return err
	}
	alert.SendEvent(QueueOverflowAlert, alert.LevelWarning, QueueOverflowAlert+":"+appID, "出站事件队列已满",
		fmt.Sprintf("软件线 %s 积压的出站事件到了上限 %d 条，丢掉了最老的 %d 条", appID, limit, len(oldest)),
		alert.Field{Key: "app_id", Value: appID})
	return nil
}

// QueueSessionOpened queues SessionOpened for a session a first authentication or a session
// rebuild just made. It carries no session ID.
func QueueSessionOpened(ctx context.Context, db *gorm.DB, appID, endUserID, deviceID string, now time.Time) error {
	return queueEventInTx(selectServiceDB(db).WithContext(ctx), appID, models.EventSessionOpened, liveEventID(),
		eventPayload{"EndUserID": endUserID, "DeviceID": deviceID}, now)
}

// queueDeviceReboundInTx queues DeviceRebound for a device switch that freed an old device's slot.
func queueDeviceReboundInTx(tx *gorm.DB, appID, endUserID, oldChainID, newDeviceID string, now time.Time) error {
	var oldDevice string
	if err := tx.Model(&models.ReissueCredential{}).Where("chain_id = ?", oldChainID).
		Select("device_id").Scan(&oldDevice).Error; err != nil {
		return err
	}
	return queueEventInTx(tx, appID, models.EventDeviceRebound, liveEventID(),
		eventPayload{"EndUserID": endUserID, "OldDevice": oldDevice, "NewDevice": newDeviceID}, now)
}

// createEnforcementInTx writes an enforcement record and queues EnforcementApplied for it. A record
// on no identity, such as one on a shared machine alone, is not an event of an identity, and the
// restrictions a refunded or revoked rebind card leaves are not risk enforcement.
func createEnforcementInTx(tx *gorm.DB, record *models.EnforcementRecord) error {
	if err := tx.Create(record).Error; err != nil {
		return err
	}
	if record.EndUserID == nil || record.TriggeredByTag == models.EnforceTagRefundReclaim || record.TriggeredByTag == models.EnforceTagCardRevoke {
		return nil
	}
	payload := eventPayload{"EndUserID": *record.EndUserID, "Action": record.Action, "TriggeredByTag": record.TriggeredByTag}
	if record.ExpiresAt != nil {
		payload["ExpiresAt"] = record.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return queueEventInTx(tx, record.AppID, models.EventEnforcementApplied, liveEventID(), payload, record.OccurredAt)
}

// queuePurchaseFulfilledInTx queues PurchaseFulfilled for an order whose rights were just granted.
// It names the order by its display code and carries no amount.
func queuePurchaseFulfilledInTx(tx *gorm.DB, purchaseID string, now time.Time) error {
	var purchase models.Purchase
	if err := tx.Select("app_id", "display_code", "end_user_id", "organization_id", "item_type", "item_code").
		Where("purchase_id = ?", purchaseID).Take(&purchase).Error; err != nil {
		return err
	}
	buyer := ""
	switch {
	case purchase.EndUserID != nil:
		buyer = *purchase.EndUserID
	case purchase.OrganizationID != nil:
		buyer = *purchase.OrganizationID
	}
	return queueEventInTx(tx, purchase.AppID, models.EventPurchaseFulfilled, liveEventID(), eventPayload{
		"DisplayCode": purchase.DisplayCode, "BuyerRef": buyer, "ItemType": purchase.ItemType, "ItemCode": purchase.ItemCode,
	}, now)
}

// ScanTimeEvents queues TimeExpiringSoon for time about to run out, as early as the in-app expiry
// reminder (reach.expiry_lead), and TimeExpired for time that ran out, on the lines whose endpoint
// subscribes to them. Lifetime time never runs out and gets neither. It returns how many it queued.
func (s *WebhookEventService) ScanTimeEvents(now time.Time) (int, error) {
	var endpoints []models.WebhookConfig
	if err := s.db.Select("app_id", "events").Where("status = ?", models.WebhookConfigActive).Find(&endpoints).Error; err != nil {
		return 0, err
	}
	queued := 0
	for _, endpoint := range endpoints {
		if subscribesTo(endpoint.Events, models.EventTimeExpiringSoon) {
			count, err := s.scanLine(endpoint.AppID, models.EventTimeExpiringSoon, now)
			queued += count
			if err != nil {
				return queued, err
			}
		}
		if subscribesTo(endpoint.Events, models.EventTimeExpired) {
			count, err := s.scanLine(endpoint.AppID, models.EventTimeExpired, now)
			queued += count
			if err != nil {
				return queued, err
			}
		}
	}
	return queued, nil
}

// scanLine queues one line's time events of one kind, a page of entitlements at a time.
func (s *WebhookEventService) scanLine(appID, eventType string, now time.Time) (int, error) {
	lead := config.GetReachExpiryLead()
	queued, after := 0, ""
	for {
		query := s.db.Where("app_id = ? AND entitlement_id > ? AND active_tier <> ?", appID, after, models.TimeTierLife).
			Order("entitlement_id").Limit(reachPageSize)
		if eventType == models.EventTimeExpiringSoon {
			query = query.Where("expires_at > ? AND expires_at <= ?", now, now.Add(lead))
		} else {
			query = query.Where("expires_at > ? AND expires_at <= ?", now.Add(-eventExpiredCatchUp), now)
		}
		var rows []models.Entitlement
		if err := query.Find(&rows).Error; err != nil || len(rows) == 0 {
			return queued, err
		}
		after = rows[len(rows)-1].EntitlementID
		optOut, err := promoOptOuts(s.db, appID, rows)
		if err != nil {
			return queued, err
		}
		for i := range rows {
			row := &rows[i]
			// Time bought when the reminder window is already open, such as a day card, gets no
			// reminder: the same rule as the in-app one.
			if eventType == models.EventTimeExpiringSoon {
				if _, due := reminderDue(models.PushSceneExpiryAhead, row, lead, now); !due {
					continue
				}
			}
			payload := eventPayload{
				"EndUserID": row.EndUserID, "ActiveTier": row.ActiveTier,
				"ExpiresAt": row.ExpiresAt.UTC().Format(time.RFC3339), "PromoOptOut": optOut[row.EndUserID],
			}
			eventID := foundEventID(appID, eventType, row.EntitlementID, *row.ExpiresAt)
			fresh, err := queueEventRow(s.db, appID, eventType, eventID, payload, now)
			if err != nil {
				return queued, err
			}
			if fresh {
				queued++
			}
		}
		if len(rows) < reachPageSize {
			return queued, nil
		}
	}
}

// promoOptOuts reads which of the entitlements' identities turned marketing messages off; the time
// events pass it on for the owner to honor.
func promoOptOuts(db *gorm.DB, appID string, rows []models.Entitlement) (map[string]bool, error) {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.EndUserID)
	}
	var users []models.EndUser
	if err := db.Select("end_user_id", "promo_opt_out").Where("app_id = ? AND end_user_id IN ?", appID, ids).Find(&users).Error; err != nil {
		return nil, err
	}
	optOut := make(map[string]bool, len(users))
	for _, user := range users {
		optOut[user.EndUserID] = user.PromoOptOut
	}
	return optOut, nil
}
