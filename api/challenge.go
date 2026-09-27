/******************************************************************************
 *  File: api/challenge.go
 *  Description: HTTP API handlers for challenge, with helper functions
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

package api

import (
	"hexlm/database/models"
	"strings"
)

func getChallengeScenes() []string {
	raw := GetConfigValue(models.ConfigChallengeScenes)
	if raw == "" {
		return []string{"register"}
	}
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	if len(result) == 0 {
		return []string{"register"}
	}
	return result
}

// hasChallengeChannel reports whether an owner has an enabled email or SMS sending service.
func hasChallengeChannel(ownerID string) bool {
	return ownerChannelEnabled(ownerID, models.SenderChannelEmail) || ownerChannelEnabled(ownerID, models.SenderChannelSMS)
}
