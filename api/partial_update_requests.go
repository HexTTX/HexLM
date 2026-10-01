/******************************************************************************
 *  File: api/partial_update_requests.go
 *  Description: HTTP API handlers for partial update requests, providing the partial update request types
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
	"reflect"
	"strings"
)

func hasPartialUpdates(updates map[string]interface{}) bool {
	return len(updates) > 0
}

// pointerFieldUpdates maps non-nil pointer fields to their JSON field names.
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
