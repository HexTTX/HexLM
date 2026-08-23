/******************************************************************************
 *  File: internal/services/channel_health_test.go
 *  Description: Unit tests for channel_health module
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

package services

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type channelHealthAlertCapture struct {
	mu       sync.Mutex
	payloads []alert.Payload
}

func (c *channelHealthAlertCapture) Send(payload alert.Payload) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.payloads = append(c.payloads, payload)
	return nil
}

func setupChannelHealthServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	previousLogger := kit.SugaredLogger
	kit.SugaredLogger = zap.NewNop().Sugar()
	t.Cleanup(func() {
		kit.SugaredLogger = previousLogger
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.PaymentChannel{}))
	return db
}

func TestChannelHealthServiceRejectsUnsafeCustomAPIURL(t *testing.T) {
	db := setupChannelHealthServiceTestDB(t)
	service := NewChannelHealthService(db)
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	channel := models.PaymentChannel{
		ID:     "channel-unsafe-api-url",
		UserID: "owner-health",
		Name:   "Unsafe API URL",
		Code:   "custom",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"api_url":"` + server.URL + `"}`,
	}
	require.NoError(t, db.Create(&channel).Error)

	info, err := service.CheckChannelHealth(&channel)
	require.NoError(t, err)

	require.Equal(t, HealthStatusUnhealthy, info.Status)
	require.Contains(t, info.Message, "API 地址不允许访问")
	require.False(t, called, "unsafe local API URL must be rejected before outbound request")
}

func TestValidateExternalAPIURLRejectsPrivateAndMetadataAddresses(t *testing.T) {
	for _, rawURL := range []string{
		"http://127.0.0.1:8080/health",
		"http://localhost:8080/health",
		"http://10.0.0.10/health",
		"http://172.16.0.10/health",
		"http://192.168.1.10/health",
		"http://169.254.169.254/latest/meta-data",
		"file:///etc/passwd",
	} {
		t.Run(rawURL, func(t *testing.T) {
			require.Error(t, ValidateExternalAPIURL(rawURL))
		})
	}
}

func TestValidateExternalAPIURLAllowsPublicHTTPSHostnames(t *testing.T) {
	require.NoError(t, ValidateExternalAPIURL("https://api.example.com/health"))
}

func TestChannelHealthServiceCheckChannelHealthWritesStatus(t *testing.T) {
	db := setupChannelHealthServiceTestDB(t)
	service := NewChannelHealthService(db)
	channel := models.PaymentChannel{
		ID:     "channel-card-health",
		UserID: "owner-health",
		Name:   "Card Pay",
		Code:   "card",
		Type:   "card",
		Status: models.PaymentChannelStatusActive,
	}
	require.NoError(t, db.Create(&channel).Error)

	info, err := service.CheckChannelHealth(&channel)
	require.NoError(t, err)
	require.Equal(t, channel.ID, info.ChannelID)
	require.Equal(t, HealthStatusHealthy, info.Status)
	require.Equal(t, "卡密支付无需外部连接", info.Message)
	require.True(t, info.IsAvailable)
	require.NotNil(t, info.LastCheck)

	var stored models.PaymentChannel
	require.NoError(t, db.Where("id = ?", channel.ID).First(&stored).Error)
	require.Equal(t, string(HealthStatusHealthy), stored.HealthStatus)
	require.Equal(t, "卡密支付无需外部连接", stored.HealthMessage)
	require.NotNil(t, stored.LastHealthCheck)
}

func TestChannelHealthServiceReturnsErrorWhenStatusWriteFails(t *testing.T) {
	db := setupChannelHealthServiceTestDB(t)
	service := NewChannelHealthService(db)
	channel := models.PaymentChannel{
		ID:     "channel-health-write-failure",
		UserID: "owner-health",
		Name:   "Card Pay",
		Code:   "card",
		Type:   "card",
		Status: models.PaymentChannelStatusActive,
	}
	require.NoError(t, db.Create(&channel).Error)
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("fail_health_status_write", func(tx *gorm.DB) {
		if tx.Statement.Table == "payment_channels" {
			_ = tx.AddError(errors.New("health status write failed"))
		}
	}))

	_, err := service.CheckChannelHealth(&channel)
	require.EqualError(t, err, "health status write failed")
}

func TestChannelHealthServicePersistsMalformedConfigAndUnknownChannelAsUnavailable(t *testing.T) {
	db := setupChannelHealthServiceTestDB(t)
	service := NewChannelHealthService(db)
	malformed := models.PaymentChannel{ID: "channel-malformed", UserID: "owner-health", Name: "Malformed", Code: "card", Type: "card", Status: models.PaymentChannelStatusActive, Config: "{"}
	require.NoError(t, db.Create(&malformed).Error)
	info, err := service.CheckChannelHealth(&malformed)
	require.NoError(t, err)
	require.Equal(t, HealthStatusUnhealthy, info.Status)
	var stored models.PaymentChannel
	require.NoError(t, db.First(&stored, "id = ?", malformed.ID).Error)
	require.Equal(t, string(HealthStatusUnhealthy), stored.HealthStatus)

	unknown := models.PaymentChannel{ID: "channel-unknown", UserID: "owner-health", Name: "Unknown", Code: "future", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: ""}
	require.NoError(t, db.Create(&unknown).Error)
	info, err = service.CheckChannelHealth(&unknown)
	require.NoError(t, err)
	require.Equal(t, HealthStatusUnhealthy, info.Status)
	require.False(t, info.IsAvailable)
	stored = models.PaymentChannel{}
	require.NoError(t, db.First(&stored, "id = ?", unknown.ID).Error)
	require.Equal(t, string(HealthStatusUnhealthy), stored.HealthStatus)

	available, err := service.GetAvailableChannels("owner-health")
	require.NoError(t, err)
	for _, item := range available {
		if item.ChannelID == unknown.ID {
			require.False(t, item.IsAvailable)
		}
	}
}

func TestChannelHealthServiceGetAvailableChannelsFiltersAndSorts(t *testing.T) {
	db := setupChannelHealthServiceTestDB(t)
	service := NewChannelHealthService(db)
	channels := []models.PaymentChannel{
		{ID: "channel-second", UserID: "owner-1", Name: "Second", Code: "card", Type: "card", Status: models.PaymentChannelStatusActive, HealthStatus: string(HealthStatusHealthy), SortOrder: 2},
		{ID: "channel-first", UserID: "owner-1", Name: "First", Code: "balance", Type: "offline", Status: models.PaymentChannelStatusActive, HealthStatus: string(HealthStatusHealthy), SortOrder: 1},
		{ID: "channel-unhealthy", UserID: "owner-1", Name: "Unhealthy", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive, HealthStatus: string(HealthStatusUnhealthy), SortOrder: 3},
		{ID: "channel-inactive", UserID: "owner-1", Name: "Inactive", Code: "card", Type: "card", Status: models.PaymentChannelStatusInactive, HealthStatus: string(HealthStatusHealthy), SortOrder: 4},
		{ID: "channel-other-owner", UserID: "owner-2", Name: "Other", Code: "card", Type: "card", Status: models.PaymentChannelStatusActive, HealthStatus: string(HealthStatusHealthy), SortOrder: 0},
	}
	require.NoError(t, db.Create(&channels).Error)

	results, err := service.GetAvailableChannels("owner-1")
	require.NoError(t, err)
	require.Len(t, results, 3)
	require.Equal(t, "channel-first", results[0].ChannelID)
	require.Equal(t, "channel-second", results[1].ChannelID)
	require.Equal(t, "channel-unhealthy", results[2].ChannelID)
	require.True(t, results[0].IsAvailable)
	require.True(t, results[1].IsAvailable)
	require.False(t, results[2].IsAvailable)

	allResults, err := service.GetAvailableChannels("")
	require.NoError(t, err)
	require.Len(t, allResults, 4)
	require.Equal(t, "channel-other-owner", allResults[0].ChannelID)
}

func TestChannelHealthServiceCheckAllChannelsChecksOnlyActive(t *testing.T) {
	db := setupChannelHealthServiceTestDB(t)
	service := NewChannelHealthService(db)
	activeCard := models.PaymentChannel{
		ID:     "channel-check-all-card",
		UserID: "owner-check-all",
		Name:   "Card",
		Code:   "card",
		Type:   "card",
		Status: models.PaymentChannelStatusActive,
	}
	activeManual := models.PaymentChannel{
		ID:     "channel-check-all-manual",
		UserID: "owner-check-all",
		Name:   "Manual",
		Code:   "manual",
		Type:   "offline",
		Status: models.PaymentChannelStatusActive,
	}
	inactive := models.PaymentChannel{
		ID:     "channel-check-all-inactive",
		UserID: "owner-check-all",
		Name:   "Inactive",
		Code:   "card",
		Type:   "card",
		Status: models.PaymentChannelStatusInactive,
	}
	require.NoError(t, db.Create(&activeCard).Error)
	require.NoError(t, db.Create(&activeManual).Error)
	require.NoError(t, db.Create(&inactive).Error)

	results := service.CheckAllChannels()
	require.Len(t, results, 2)
	require.ElementsMatch(t, []string{"channel-check-all-card", "channel-check-all-manual"}, []string{results[0].ChannelID, results[1].ChannelID})

	var storedActive models.PaymentChannel
	require.NoError(t, db.Where("id = ?", activeCard.ID).First(&storedActive).Error)
	require.Equal(t, string(HealthStatusHealthy), storedActive.HealthStatus)

	var storedInactive models.PaymentChannel
	require.NoError(t, db.Where("id = ?", inactive.ID).First(&storedInactive).Error)
	require.Equal(t, string(HealthStatusUnknown), storedInactive.HealthStatus)
}

func TestChannelHealthServiceGetChannelHealth(t *testing.T) {
	db := setupChannelHealthServiceTestDB(t)
	service := NewChannelHealthService(db)
	channel := models.PaymentChannel{
		ID:            "channel-get-health",
		UserID:        "owner-get-health",
		Name:          "Get Health",
		Code:          "card",
		Type:          "card",
		Status:        models.PaymentChannelStatusActive,
		HealthStatus:  string(HealthStatusHealthy),
		HealthMessage: "ok",
		LatencyMs:     12,
	}
	require.NoError(t, db.Create(&channel).Error)

	info, err := service.GetChannelHealth(channel.ID)
	require.NoError(t, err)
	require.Equal(t, channel.ID, info.ChannelID)
	require.Equal(t, channel.Name, info.ChannelName)
	require.Equal(t, HealthStatusHealthy, info.Status)
	require.Equal(t, "ok", info.Message)
	require.Equal(t, 12, info.LatencyMs)
	require.True(t, info.IsAvailable)

	_, err = service.GetChannelHealth("missing-channel")
	require.EqualError(t, err, "channel not found")
}

func TestCountChannelHealthStatusesIgnoresUnknown(t *testing.T) {
	healthy, unhealthy := countChannelHealthStatuses([]ChannelHealthInfo{
		{Status: HealthStatusHealthy},
		{Status: HealthStatusUnhealthy},
		{Status: HealthStatusHealthy},
		{Status: HealthStatusUnknown},
	})

	require.Equal(t, 2, healthy)
	require.Equal(t, 1, unhealthy)
}

func TestHandleHealthCheckSchedulerPanicSendsAlert(t *testing.T) {
	capture := &channelHealthAlertCapture{}
	restore := alert.SetSenderForTest(capture)
	t.Cleanup(func() {
		restore()
		alert.ResetForTest()
	})

	handleHealthCheckSchedulerPanic("boom")

	require.Eventually(t, func() bool {
		capture.mu.Lock()
		defer capture.mu.Unlock()
		return len(capture.payloads) == 1 && capture.payloads[0].Title == "channel health scheduler panic"
	}, time.Second, 2*time.Millisecond)
}
