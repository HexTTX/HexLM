/******************************************************************************
 *  File: api/partial_update_requests.go
 *  Description: HTTP API handlers for partial update requests, providing optionalNullableDateString and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-20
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
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func hasPartialUpdates(updates map[string]interface{}) bool {
	return len(updates) > 0
}

// optionalNullableDateString distinguishes an omitted field from an explicit JSON null.
type optionalNullableDateString struct {
	present bool
	value   *string
}

func (value *optionalNullableDateString) UnmarshalJSON(data []byte) error {
	value.present = true
	if bytes.Equal(data, []byte("null")) {
		value.value = nil
		return nil
	}
	var decoded string
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	value.value = &decoded
	return nil
}

type cloudConfigUpdateRequest struct {
	Key         *string `json:"key"`
	Value       *string `json:"value"`
	Type        *string `json:"type"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
}

func (request cloudConfigUpdateRequest) updates() map[string]interface{} {
	updates := make(map[string]interface{})
	if request.Key != nil {
		updates["key"] = *request.Key
	}
	if request.Value != nil {
		updates["value"] = *request.Value
	}
	if request.Type != nil {
		updates["type"] = *request.Type
	}
	if request.Description != nil {
		updates["description"] = *request.Description
	}
	if request.Status != nil {
		updates["status"] = *request.Status
	}
	return updates
}

type cloudFunctionUpdateRequest struct {
	Name          *string `json:"name"`
	Description   *string `json:"description"`
	Code          *string `json:"code"`
	Runtime       *string `json:"runtime"`
	Timeout       *int    `json:"timeout"`
	TriggerType   *string `json:"trigger_type"`
	TriggerConfig *string `json:"trigger_config"`
	Status        *string `json:"status"`
}

func (request cloudFunctionUpdateRequest) updates() map[string]interface{} {
	updates := make(map[string]interface{})
	if request.Name != nil {
		updates["name"] = *request.Name
	}
	if request.Description != nil {
		updates["description"] = *request.Description
	}
	if request.Code != nil {
		updates["code"] = *request.Code
	}
	if request.Runtime != nil {
		updates["runtime"] = *request.Runtime
	}
	if request.Timeout != nil {
		updates["timeout"] = *request.Timeout
	}
	if request.TriggerType != nil {
		updates["trigger_type"] = *request.TriggerType
	}
	if request.TriggerConfig != nil {
		updates["trigger_config"] = *request.TriggerConfig
	}
	if request.Status != nil {
		updates["status"] = *request.Status
	}
	return updates
}

type announcementUpdateRequest struct {
	Title         *string                    `json:"title"`
	Content       *string                    `json:"content"`
	Category      *string                    `json:"category"`
	Type          *string                    `json:"type"`
	Priority      *int                       `json:"priority"`
	Status        *string                    `json:"status"`
	ExpiresAt     optionalNullableDateString `json:"expires_at"`
	Pinned        *bool                      `json:"pinned"`
	TargetUsers   *string                    `json:"target_users"`
	TargetVersion *string                    `json:"target_version"`
	TriggerType   *string                    `json:"trigger_type"`
	TriggerValue  *int                       `json:"trigger_value"`
	IdleMinutes   *int                       `json:"idle_minutes"`
}

func (request announcementUpdateRequest) updates() (map[string]interface{}, error) {
	updates := make(map[string]interface{})
	if request.Title != nil {
		updates["title"] = *request.Title
	}
	if request.Content != nil {
		updates["content"] = *request.Content
	}
	if request.Category != nil {
		updates["category"] = *request.Category
	}
	if request.Type != nil {
		updates["type"] = *request.Type
	}
	if request.Priority != nil {
		updates["priority"] = *request.Priority
	}
	if request.Status != nil {
		updates["status"] = *request.Status
	}
	if request.Pinned != nil {
		updates["pinned"] = *request.Pinned
	}
	if request.TargetUsers != nil {
		updates["target_users"] = *request.TargetUsers
	}
	if request.TargetVersion != nil {
		updates["target_version"] = *request.TargetVersion
	}
	if request.TriggerType != nil {
		updates["trigger_type"] = *request.TriggerType
	}
	if request.TriggerValue != nil {
		updates["trigger_value"] = *request.TriggerValue
	}
	if request.IdleMinutes != nil {
		updates["idle_minutes"] = *request.IdleMinutes
	}
	if request.ExpiresAt.present {
		if request.ExpiresAt.value == nil || *request.ExpiresAt.value == "" {
			updates["expires_at"] = nil
		} else {
			expiresAt, err := parseAnnouncementDate(*request.ExpiresAt.value)
			if err != nil {
				return nil, err
			}
			updates["expires_at"] = expiresAt
		}
	}
	return updates, nil
}

func parseAnnouncementDate(value string) (*time.Time, error) {
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return &parsed, nil
		}
	}
	return nil, fmt.Errorf("invalid announcement date")
}

type paymentChannelUpdateRequest struct {
	Name      *string  `json:"name"`
	Code      *string  `json:"code"`
	Type      *string  `json:"type"`
	Icon      *string  `json:"icon"`
	Remark    *string  `json:"remark"`
	Config    *string  `json:"config"`
	FeeRate   *float64 `json:"fee_rate"`
	FixedFee  *float64 `json:"fixed_fee"`
	MinAmount *float64 `json:"min_amount"`
	MaxAmount *float64 `json:"max_amount"`
	Status    *string  `json:"status"`
	SortOrder *int     `json:"sort_order"`
}

func (request paymentChannelUpdateRequest) updates() map[string]interface{} {
	updates := make(map[string]interface{})
	if request.Name != nil {
		updates["name"] = *request.Name
	}
	if request.Code != nil {
		updates["code"] = *request.Code
	}
	if request.Type != nil {
		updates["type"] = *request.Type
	}
	if request.Icon != nil {
		updates["icon"] = *request.Icon
	}
	if request.Remark != nil {
		updates["remark"] = *request.Remark
	}
	if request.Config != nil {
		updates["config"] = *request.Config
	}
	if request.FeeRate != nil {
		updates["fee_rate"] = *request.FeeRate
	}
	if request.FixedFee != nil {
		updates["fixed_fee"] = *request.FixedFee
	}
	if request.MinAmount != nil {
		updates["min_amount"] = *request.MinAmount
	}
	if request.MaxAmount != nil {
		updates["max_amount"] = *request.MaxAmount
	}
	if request.Status != nil {
		updates["status"] = *request.Status
	}
	if request.SortOrder != nil {
		updates["sort_order"] = *request.SortOrder
	}
	return updates
}

type promotionUpdateRequest struct {
	Name            *string                    `json:"name"`
	Description     *string                    `json:"description"`
	Banner          *string                    `json:"banner"`
	Code            *string                    `json:"code"`
	Type            *string                    `json:"type"`
	DiscountType    *string                    `json:"discount_type"`
	DiscountValue   *float64                   `json:"discount_value"`
	GiftTime        *int                       `json:"gift_time"`
	GiftPoints      *int                       `json:"gift_points"`
	MinPurchase     *float64                   `json:"min_purchase"`
	MaxUsageTotal   *int                       `json:"max_usage_total"`
	MaxUsageUser    *int                       `json:"max_usage_user"`
	ApplyToProducts *string                    `json:"apply_to_products"`
	ApplyToUsers    *string                    `json:"apply_to_users"`
	StartAt         optionalNullableDateString `json:"start_at"`
	EndAt           optionalNullableDateString `json:"end_at"`
	Status          *string                    `json:"status"`
}

func (request promotionUpdateRequest) updates() (map[string]interface{}, error) {
	updates := make(map[string]interface{})
	if request.Name != nil {
		updates["name"] = *request.Name
	}
	if request.Description != nil {
		updates["description"] = *request.Description
	}
	if request.Banner != nil {
		updates["banner"] = *request.Banner
	}
	if request.Code != nil {
		updates["code"] = strings.TrimSpace(*request.Code)
	}
	if request.Type != nil {
		updates["type"] = *request.Type
	}
	if request.DiscountType != nil {
		updates["discount_type"] = *request.DiscountType
	}
	if request.DiscountValue != nil {
		updates["discount_value"] = *request.DiscountValue
	}
	if request.GiftTime != nil {
		updates["gift_time"] = *request.GiftTime
	}
	if request.GiftPoints != nil {
		updates["gift_points"] = *request.GiftPoints
	}
	if request.MinPurchase != nil {
		updates["min_purchase"] = *request.MinPurchase
	}
	if request.MaxUsageTotal != nil {
		updates["max_usage_total"] = *request.MaxUsageTotal
	}
	if request.MaxUsageUser != nil {
		updates["max_usage_user"] = *request.MaxUsageUser
	}
	if request.ApplyToProducts != nil {
		updates["apply_to_products"] = *request.ApplyToProducts
	}
	if request.ApplyToUsers != nil {
		updates["apply_to_users"] = *request.ApplyToUsers
	}
	if request.Status != nil {
		updates["status"] = *request.Status
	}
	for _, date := range []struct {
		field string
		value optionalNullableDateString
	}{{"start_at", request.StartAt}, {"end_at", request.EndAt}} {
		if !date.value.present {
			continue
		}
		if date.value.value == nil {
			updates[date.field] = nil
			continue
		}
		parsed, err := parsePromotionDate(*date.value.value)
		if err != nil {
			return nil, err
		}
		updates[date.field] = parsed
	}
	return updates, nil
}
