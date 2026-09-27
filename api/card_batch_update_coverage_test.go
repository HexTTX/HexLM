/******************************************************************************
 *  File: api/card_batch_update_coverage_test.go
 *  Description: Supplementary coverage tests for card_batch_update
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestBatchUpdateCardsCoversValidationAndStateTransitions(t *testing.T) {
	db := setupCardAPITestEnv(t)
	ownerID, appID := "batch-update-owner", "batch-update-app"
	require.NoError(t, db.Create(&models.App{AppID: appID, UserID: ownerID, Name: "Batch App"}).Error)
	require.NoError(t, db.Create([]models.Card{
		{CardID: "batch-expire", AppID: appID, Code: "EXPIRE", Status: models.CardStatusUnused},
		{CardID: "batch-disable", AppID: appID, Code: "DISABLE", Status: models.CardStatusUnused},
		{CardID: "batch-enable", AppID: appID, Code: "ENABLE", Status: models.CardStatusDisabled},
		{CardID: "batch-used", AppID: appID, Code: "USED", Status: models.CardStatusBound},
		{CardID: "batch-recharged", AppID: appID, Code: "RECHARGED", Status: models.CardStatusRecharged},
	}).Error)
	withOwner := withCardAPIUser(ownerID)

	response := invokeJSONHandler(t, BatchUpdateCards, http.MethodPost, "/cards/batch", nil, withOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = invokeJSONHandler(t, BatchUpdateCards, http.MethodPost, "/cards/batch", map[string]any{"action": "disable", "card_ids": []string{}}, withOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = invokeJSONHandler(t, BatchUpdateCards, http.MethodPost, "/cards/batch", map[string]any{"action": "unknown", "card_ids": []string{"batch-expire"}}, withOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = invokeJSONHandler(t, BatchUpdateCards, http.MethodPost, "/cards/batch", map[string]any{"action": "set_expired", "card_ids": []string{"batch-expire"}}, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	var expired models.Card
	require.NoError(t, db.First(&expired, "card_id = ?", "batch-expire").Error)
	require.Equal(t, models.CardStatusExpired, expired.Status)

	response = invokeJSONHandler(t, BatchUpdateCards, http.MethodPost, "/cards/batch", map[string]any{"action": "disable", "card_ids": []string{"batch-recharged"}}, withOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)
	var recharged models.Card
	require.NoError(t, db.First(&recharged, "card_id = ?", "batch-recharged").Error)
	require.Equal(t, models.CardStatusRecharged, recharged.Status)

	response = invokeJSONHandler(t, BatchUpdateCards, http.MethodPost, "/cards/batch", map[string]any{"action": "disable", "card_ids": []string{"batch-disable"}}, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	var disabled models.Card
	require.NoError(t, db.First(&disabled, "card_id = ?", "batch-disable").Error)
	require.Equal(t, models.CardStatusDisabled, disabled.Status)

	response = invokeJSONHandler(t, BatchUpdateCards, http.MethodPost, "/cards/batch", map[string]any{"action": "enable", "card_ids": []string{"batch-used"}}, withOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)
}

func TestBatchUpdateCardsRejectsUnauthorizedOwnership(t *testing.T) {
	db := setupCardAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "batch-owned-app", UserID: "batch-owner", Name: "Owned"}).Error)
	require.NoError(t, db.Create(&models.Card{CardID: "batch-owned-card", AppID: "batch-owned-app", Code: "OWNED", Status: models.CardStatusUnused}).Error)
	response := invokeJSONHandler(t, BatchUpdateCards, http.MethodPost, "/cards/batch", map[string]any{"action": "delete", "card_ids": []string{"batch-owned-card"}}, withCardAPIUser("other-owner"))
	require.Equal(t, http.StatusForbidden, response.Code)
}
