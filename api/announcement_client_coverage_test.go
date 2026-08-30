/******************************************************************************
 *  File: api/announcement_client_coverage_test.go
 *  Description: Supplementary coverage tests for announcement_client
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
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"hexlm/database/models"
)

func TestClientConfirmAnnouncementPersistsReceipt(t *testing.T) {
	env := setupAnnouncementHandlerCoverageEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.AnnouncementReceipt{}, &models.LicenseUser{}))
	user := models.LicenseUser{UserID: "announcement-client-user", AppID: env.app.AppID, Username: "client-user", Status: models.UserStatusActive}
	require.NoError(t, env.db.Create(&user).Error)
	now := time.Now()
	require.NoError(t, env.db.Create(&models.Announcement{AnnouncementID: "announcement-confirm", AppID: env.app.AppID, UserID: env.app.UserID, Title: "Confirm", Status: models.AnnouncementStatusPublished, PublishedAt: &now}).Error)
	withContext := func(c *gin.Context, _ *http.Request) {
		c.Set("app", &env.app)
		c.Set("user", &user)
		c.Params = gin.Params{{Key: "id", Value: "announcement-confirm"}}
	}
	response := invokeJSONHandler(t, ClientConfirmAnnouncement, http.MethodPost, "/client/announcements/announcement-confirm/confirm", nil, withContext)
	require.Equal(t, http.StatusOK, response.Code)
	require.True(t, decodeJSONBody(t, response)["data"].(map[string]any)["confirmed"].(bool))
	var receipt models.AnnouncementReceipt
	require.NoError(t, env.db.Where("announcement_id = ? AND user_id = ?", "announcement-confirm", user.UserID).First(&receipt).Error)
	require.NotNil(t, receipt.ConfirmedAt)

	response = invokeJSONHandler(t, ClientConfirmAnnouncement, http.MethodPost, "/client/announcements/missing/confirm", nil, func(c *gin.Context, req *http.Request) {
		withContext(c, req)
		c.Params = gin.Params{{Key: "id", Value: "missing"}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	require.NotEqual(t, float64(100), decodeJSONBody(t, response)["code"])
}

func TestGetAppAnnouncementsEnforcesOwnershipAndListsItems(t *testing.T) {
	env := setupAnnouncementHandlerCoverageEnv(t)
	now := time.Now()
	require.NoError(t, env.db.Create(&models.Announcement{AnnouncementID: "announcement-app-list", AppID: env.app.AppID, UserID: env.app.UserID, Title: "Listed", Status: models.AnnouncementStatusPublished, PublishedAt: &now}).Error)
	response := invokeAnnouncementIDHandler(t, GetAppAnnouncements, http.MethodGet, "/apps/announcement-app/announcements", env.app.AppID, nil, env.app.UserID)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, response)["total"])
	response = invokeAnnouncementIDHandler(t, GetAppAnnouncements, http.MethodGet, "/apps/announcement-app/announcements", env.app.AppID, nil, "other-owner")
	require.Equal(t, http.StatusForbidden, response.Code)
}
