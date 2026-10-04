package api

import (
	"net/http"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestTheOwnerOpensAnOrganizationWithASeatOrder(t *testing.T) {
	db, _ := setupOrderAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.Organization{}))
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "line-refund").Update("enterprise_enabled", true).Error)
	now := time.Now()
	require.NoError(t, db.Create(&models.Organization{OrganizationID: "org-api", AppID: "line-refund", Name: "星河网吧", MemberMode: models.OrgMemberShared,
		Status: models.OrgStatusActive, CreatedAt: now, UpdatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Pricing{PriceID: uuid.NewString(), AppID: "line-refund", ItemType: models.ItemTypeSeatPack, ItemCode: "Seat:365",
		AmountMinor: 10000, Currency: models.CurrencyCNY, Channels: "Direct", CreatedAt: now, UpdatedAt: now}).Error)

	create := func(body string) (int, seatOrderSeen) {
		recorder, view := orderCall(t, CreateOrder, http.MethodPost, "/api/v1/market/orders", merchantTestOwner, "", body)
		return recorder.Code, seatOrderSeen{Code: view.OrderCode, ID: view.PurchaseID, Org: view.BuyerOrgName, Words: view.ItemWords, Amount: view.AmountMinor, Seats: view.Quantity}
	}
	code, _ := create(`{"app_id":"line-refund","buyer":"org","organization_id":"org-api","seat_action":"add","seats":2,"item_type":"SeatPack","item_code":"Seat:365"}`)
	require.Equal(t, http.StatusBadRequest, code, "a bare organization renews first")
	code, opened := create(`{"app_id":"line-refund","buyer":"org","organization_id":"org-api","seat_action":"renew","seats":5,"item_type":"SeatPack","item_code":"Seat:365"}`)
	require.Equal(t, http.StatusCreated, code)
	require.Equal(t, "星河网吧", opened.Org)
	require.Equal(t, "席位续期 · 5 席 · 365 天", opened.Words)
	require.EqualValues(t, 50000, opened.Amount)

	paid, view := orderCall(t, MarkOrderPaid, http.MethodPost, "/api/v1/market/orders/"+opened.ID+"/mark-paid", merchantTestOwner, opened.ID,
		`{"offline_ref":"BANK-SEAT-API","confirm":"`+opened.Code+`"}`)
	require.Equal(t, http.StatusOK, paid.Code, paid.Body.String())
	require.Equal(t, "Fulfilled", view.Status)
	var org models.Organization
	require.NoError(t, db.First(&org, "organization_id = ?", "org-api").Error)
	require.Equal(t, 5, org.SeatCap)
	require.NotNil(t, org.ExpiresAt)
}

// seatOrderSeen keeps the parts of an order the seat test reads.
type seatOrderSeen struct {
	Code, ID, Org, Words string
	Amount, Seats        int64
}
