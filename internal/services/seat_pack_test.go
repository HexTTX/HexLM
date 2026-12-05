package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const seatDay = 24 * time.Hour

// setupSeats is the order fixture on a line that takes enterprises, with org-1 opened bare and two
// seat pack rows: 30 days at 10 yuan a seat and 365 days at 100.
func setupSeats(t *testing.T) *orderFixture {
	t.Helper()
	f := setupOrders(t)
	require.NoError(t, f.db.AutoMigrate(&models.Organization{}))
	require.NoError(t, f.db.Model(&models.App{}).Where("app_id = ?", "line-1").Update("enterprise_enabled", true).Error)
	require.NoError(t, f.db.Create(&models.Organization{OrganizationID: "org-1", AppID: "line-1", Name: "星河网吧", MemberMode: models.OrgMemberShared,
		Status: models.OrgStatusActive, CreatedAt: flowNow, UpdatedAt: flowNow}).Error)
	for _, row := range []models.Pricing{
		{ItemType: models.ItemTypeSeatPack, ItemCode: "Seat:30", AmountMinor: 1000, Channels: "Direct"},
		{ItemType: models.ItemTypeSeatPack, ItemCode: "Seat:365", AmountMinor: 10000, Channels: "Direct"},
	} {
		row.PriceID, row.AppID, row.Currency, row.CreatedAt, row.UpdatedAt = uuid.NewString(), "line-1", models.CurrencyCNY, flowNow, flowNow
		require.NoError(t, f.db.Create(&row).Error)
	}
	return f
}

func forOrg(action, itemCode string, seats int64) OrderCreateInput {
	return OrderCreateInput{OwnerID: "owner-1", AppID: "line-1", Buyer: OrderBuyerOrg, OrganizationID: "org-1", SeatAction: action, Seats: seats,
		ItemType: models.ItemTypeSeatPack, ItemCode: itemCode}
}

func (f *orderFixture) org(t *testing.T) models.Organization {
	t.Helper()
	var org models.Organization
	require.NoError(t, f.db.First(&org, "organization_id = ?", "org-1").Error)
	return org
}

func TestSeatOrdersCountWholeDaysAndRoundHalfUp(t *testing.T) {
	require.EqualValues(t, 11, seatRemainingDays(flowNow.Add(10*seatDay+time.Hour), flowNow), "a part of a day is a whole one")
	require.EqualValues(t, 10, seatRemainingDays(flowNow.Add(10*seatDay), flowNow))
	require.Zero(t, seatRemainingDays(flowNow.Add(-time.Hour), flowNow))
	require.EqualValues(t, 30000, seatOrderAmount(10000, 3, seatOrder{periodDays: 365}))
	require.EqualValues(t, 1000, seatOrderAmount(1000, 3, seatOrder{add: true, periodDays: 30, remainingDays: 10}))
	require.EqualValues(t, 33, seatOrderAmount(1000, 1, seatOrder{add: true, periodDays: 30, remainingDays: 1}))
	require.EqualValues(t, 67, seatOrderAmount(1000, 1, seatOrder{add: true, periodDays: 30, remainingDays: 2}), "half a fen and more rounds up")
	require.EqualValues(t, 1, seatOrderAmount(10, 1, seatOrder{add: true, periodDays: 365, remainingDays: 1}), "paid seat add-on never rounds down to zero fen")
	require.Zero(t, seatOrderAmount(0, 1, seatOrder{add: true, periodDays: 365, remainingDays: 1}))

	order, err := parseSeatOrder("SeatAdd:30:12")
	require.NoError(t, err)
	require.Equal(t, seatOrder{add: true, periodDays: 30, remainingDays: 12}, order)
	require.Equal(t, "SeatAdd:30:12", order.itemCode())
	for _, bad := range []string{"Seat:0", "Seat:3651", "Seat:+5", "SeatAdd:30", "SeatAdd:30:0", "Seats:30"} {
		_, err := parseSeatOrder(bad)
		require.Error(t, err, bad)
	}
}

func TestSeatPacksArePricedPerPeriodOnlyOnLinesWithEnterprisesAndOnlyForTheConsole(t *testing.T) {
	f := setupOrders(t)
	prices := NewPricingService(f.db)
	_, err := prices.Create("line-1", PriceInput{ItemType: models.ItemTypeSeatPack, ItemCode: "Seat:90", AmountMinor: 3000, Channels: []string{"Direct"}}, flowNow)
	require.ErrorIs(t, err, ErrPriceTypeClosed, "a line without enterprises sells no seats")

	require.NoError(t, f.db.Model(&models.App{}).Where("app_id = ?", "line-1").Update("enterprise_enabled", true).Error)
	row, err := prices.Create("line-1", PriceInput{ItemType: models.ItemTypeSeatPack, ItemCode: " Seat:90 ", AmountMinor: 3000, Channels: []string{"Direct"}}, flowNow)
	require.NoError(t, err)
	require.Equal(t, "Seat:90", row.ItemCode)
	_, err = prices.Create("line-1", PriceInput{ItemType: models.ItemTypeSeatPack, ItemCode: "Seat:30", AmountMinor: 1000, Channels: []string{"Direct", "Store"}}, flowNow)
	require.ErrorIs(t, err, ErrPriceChannelInvalid, "the store cannot tell which organization buys")
	_, err = prices.Create("line-1", PriceInput{ItemType: models.ItemTypeSeatPack, ItemCode: "Seat:0", AmountMinor: 1000, Channels: []string{"Direct"}}, flowNow)
	require.ErrorIs(t, err, ErrPriceItemInvalid)
	require.Equal(t, "席位包 · 90 天", StoreItemWords(models.ItemTypeSeatPack, "Seat:90"))
}

func TestARenewalOpensTheOrganizationAndAnAddOnFillsItsTerm(t *testing.T) {
	f := setupSeats(t)
	_, err := f.orders.Create(forOrg(SeatActionRenew, "Seat:365", 0), flowNow)
	require.ErrorIs(t, err, ErrSeatOrderInvalid, "a bare organization needs its seats on its first renewal")
	_, err = f.orders.Create(forOrg(SeatActionAdd, "Seat:30", 2), flowNow)
	require.ErrorIs(t, err, ErrSeatAddNeedsTerm, "nothing to add up to yet")

	opening := f.create(t, forOrg(SeatActionRenew, "Seat:365", 5))
	require.Equal(t, "Seat:365", opening.ItemCode)
	require.EqualValues(t, 5, opening.Quantity)
	require.EqualValues(t, 50000, opening.AmountMinor)
	require.Equal(t, "org-1", *opening.OrganizationID)
	view := f.view(t, opening.PurchaseID, flowNow)
	require.Equal(t, "星河网吧", view.BuyerOrgName)
	require.Equal(t, "席位续期 · 5 席 · 365 天", view.ItemWords)
	paidAt := flowNow.Add(time.Hour)
	f.markPaid(t, opening, "BANK-SEAT-1", paidAt)
	org := f.org(t)
	require.Equal(t, 5, org.SeatCap)
	require.True(t, org.ExpiresAt.Equal(paidAt.Add(365*seatDay)), "from the day it was paid")

	addAt := paidAt.Add(5*seatDay + time.Hour)
	addOn, err := f.orders.Create(forOrg(SeatActionAdd, "Seat:30", 3), addAt)
	require.NoError(t, err)
	require.Equal(t, "SeatAdd:30:360", addOn.ItemCode, "360 days left, a part of one counting whole")
	require.EqualValues(t, 1000*3*360/30, addOn.AmountMinor)
	f.markPaid(t, *addOn, "BANK-SEAT-2", addAt)
	require.Equal(t, 8, f.org(t).SeatCap)
	require.Equal(t, "席位加购 · 加 3 席 · 按剩余 360 天折算", f.view(t, addOn.PurchaseID, addAt).ItemWords)

	renewal := f.create(t, forOrg(SeatActionRenew, "Seat:365", 0))
	require.EqualValues(t, 8, renewal.Quantity, "the organization's seats by default")
	require.EqualValues(t, 80000, renewal.AmountMinor)
	f.markPaid(t, renewal, "BANK-SEAT-3", addAt)
	require.True(t, f.org(t).ExpiresAt.Equal(paidAt.Add(730*seatDay)), "on from the end date, not from today")

	// Refunds take back what each order gave: the add-on its seats, the renewal one period.
	_, err = f.refunds.Start(addOn.PurchaseID, "客户退订", f.owner(addOn.DisplayCode), addAt.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, 5, f.org(t).SeatCap)
	_, err = f.refunds.Start(renewal.PurchaseID, "客户退订", f.owner(renewal.DisplayCode), addAt.Add(time.Hour))
	require.NoError(t, err)
	org = f.org(t)
	require.True(t, org.ExpiresAt.Equal(paidAt.Add(365*seatDay)))
	require.Equal(t, 5, org.SeatCap, "a renewal's seats stay")
}

func TestSeatOrdersGoOnlyToEnabledOrganizationsOfTheLine(t *testing.T) {
	f := setupSeats(t)
	input := forOrg(SeatActionRenew, "Seat:365", 2)
	input.ItemType, input.ItemCode = models.ItemTypeTime, models.TimeTierSeason
	_, err := f.orders.Create(input, flowNow)
	require.ErrorIs(t, err, ErrOrderItemNotForBuyer)
	_, err = f.orders.Create(OrderCreateInput{OwnerID: "owner-1", AppID: "line-1", Buyer: OrderBuyerUser, EndUserID: "alice",
		ItemType: models.ItemTypeSeatPack, ItemCode: "Seat:365"}, flowNow)
	require.ErrorIs(t, err, ErrOrderItemNotForBuyer, "seats are for organizations")
	_, err = f.orders.Create(forOrg("upgrade", "Seat:365", 2), flowNow)
	require.ErrorIs(t, err, ErrSeatOrderInvalid)
	_, err = f.orders.Create(forOrg(SeatActionRenew, "Seat:365", SeatOrderSeatsMax+1), flowNow)
	require.ErrorIs(t, err, ErrSeatOrderInvalid)

	require.NoError(t, f.db.Model(&models.Organization{}).Where("organization_id = ?", "org-1").Update("status", models.OrgStatusDisabled).Error)
	_, err = f.orders.Create(forOrg(SeatActionRenew, "Seat:365", 2), flowNow)
	require.ErrorIs(t, err, ErrSeatOrganizationInvalid)

	require.NoError(t, f.db.Model(&models.Organization{}).Where("organization_id = ?", "org-1").Update("status", models.OrgStatusActive).Error)
	order := f.create(t, forOrg(SeatActionRenew, "Seat:365", 2))
	require.NoError(t, f.db.Where("organization_id = ?", "org-1").Delete(&models.Organization{}).Error)
	err = f.orders.MarkPaid("owner-1", order.PurchaseID, "BANK-SEAT-9", order.DisplayCode, flowNow)
	require.ErrorIs(t, err, ErrSeatOrganizationGone, "the owner voids an order whose organization is gone")
	require.Equal(t, models.PurchaseStatusCreated, f.reload(t, order.PurchaseID).Status)
}

func TestSeatOrderApplyAndReclaimLockOrganizationRow(t *testing.T) {
	f := setupSeats(t)
	locks := recordUpdateLocks(t, f.db)

	opening := f.create(t, forOrg(SeatActionRenew, "Seat:30", 5))
	f.markPaid(t, opening, "BANK-LOCK-1", flowNow)
	require.Contains(t, locks(), (models.Organization{}).TableName())

	locksAfterApply := len(locks())
	_, err := f.refunds.Start(opening.PurchaseID, "客户退订", f.owner(opening.DisplayCode), flowNow.Add(time.Hour))
	require.NoError(t, err)
	require.Contains(t, locks()[locksAfterApply:], (models.Organization{}).TableName())
}
