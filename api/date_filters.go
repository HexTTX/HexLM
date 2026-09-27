/******************************************************************************
 *  File: api/date_filters.go
 *  Description: Shared query date-range parsing for API list endpoints
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-23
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
	"fmt"
	"strings"
	"time"
)

const apiDateLayout = "2006-01-02"

func parseAPIQueryDateRange(startValue, endValue string) (*time.Time, *time.Time, error) {
	startValue = strings.TrimSpace(startValue)
	endValue = strings.TrimSpace(endValue)
	var start, end *time.Time
	if startValue != "" {
		parsed, err := time.Parse(apiDateLayout, startValue)
		if err != nil {
			return nil, nil, fmt.Errorf("start_date 格式无效")
		}
		start = &parsed
	}
	if endValue != "" {
		parsed, err := time.Parse(apiDateLayout, endValue)
		if err != nil {
			return nil, nil, fmt.Errorf("end_date 格式无效")
		}
		exclusive := parsed.AddDate(0, 0, 1)
		end = &exclusive
	}
	if start != nil && end != nil && !start.Before(*end) {
		return nil, nil, fmt.Errorf("日期范围无效")
	}
	return start, end, nil
}
