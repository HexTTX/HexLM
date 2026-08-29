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
	"reflect"
	"strings"
	"time"
)

func hasPartialUpdates(updates map[string]interface{}) bool {
	return len(updates) > 0
}

// pointerFieldUpdates maps non-nil pointer fields to their JSON field names.
// Optional date wrappers are intentionally handled by their owning request.
func pointerFieldUpdates(request interface{}) map[string]interface{} {
	value := reflect.ValueOf(request)
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	typeOfRequest := value.Type()
	updates := make(map[string]interface{})
	for index := 0; index < value.NumField(); index++ {
		field := value.Field(index)
		if field.Kind() != reflect.Pointer || field.IsNil() {
			continue
		}
		key := strings.Split(typeOfRequest.Field(index).Tag.Get("json"), ",")[0]
		if key != "" && key != "-" {
			updates[key] = field.Elem().Interface()
		}
	}
	return updates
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
	return pointerFieldUpdates(request)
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
	return pointerFieldUpdates(request)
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
	updates := pointerFieldUpdates(request)
	if !request.ExpiresAt.present {
		return updates, nil
	}
	if request.ExpiresAt.value == nil || *request.ExpiresAt.value == "" {
		updates["expires_at"] = nil
		return updates, nil
	}
	expiresAt, err := parseAnnouncementDate(*request.ExpiresAt.value)
	if err != nil {
		return nil, err
	}
	updates["expires_at"] = expiresAt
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
	return pointerFieldUpdates(request)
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
	updates := pointerFieldUpdates(request)
	if request.Code != nil {
		updates["code"] = strings.TrimSpace(*request.Code)
	}
	for field, value := range map[string]optionalNullableDateString{"start_at": request.StartAt, "end_at": request.EndAt} {
		if !value.present {
			continue
		}
		if value.value == nil {
			updates[field] = nil
			continue
		}
		parsed, err := parsePromotionDate(*value.value)
		if err != nil {
			return nil, err
		}
		updates[field] = parsed
	}
	return updates, nil
}
