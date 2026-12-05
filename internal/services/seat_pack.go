package services

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrSeatOrderInvalid is returned for a seat order without a usable seat count or action.
	ErrSeatOrderInvalid = errors.New("seat order invalid")
	// ErrSeatAddNeedsTerm is returned for an add-on to an organization without an end date, or past it.
	ErrSeatAddNeedsTerm = errors.New("seat add-on needs a running term")
	// ErrSeatOrganizationInvalid is returned for an organization that is not on the line or not enabled.
	ErrSeatOrganizationInvalid = errors.New("seat order organization invalid")
	// ErrSeatOrganizationGone is returned when a seat order is booked after its organization was deleted.
	ErrSeatOrganizationGone = errors.New("seat order organization was deleted")
)

const (
	seatItemPrefix    = "Seat"
	seatAddItemPrefix = "SeatAdd"
	seatPeriodDaysMax = 3650
	// SeatOrderSeatsMax caps the seats of one order.
	SeatOrderSeatsMax = 10000
)

// Actions of a seat order: a renewal pushes the end date one period on, an add-on adds seats up to
// the current end date.
const (
	SeatActionRenew = "renew"
	SeatActionAdd   = "add"
)

// ParseSeatDays reads the period of a seat pack price row, written Seat:days.
func ParseSeatDays(itemCode string) (int64, error) {
	prefix, value, ok := strings.Cut(strings.TrimSpace(itemCode), ":")
	if !ok || prefix != seatItemPrefix {
		return 0, fmt.Errorf("%w: %q is not a seat period", ErrItemCodeInvalid, itemCode)
	}
	days, err := strconv.ParseInt(value, 10, 64)
	if err != nil || days < 1 || days > seatPeriodDaysMax || strconv.FormatInt(days, 10) != value {
		return 0, fmt.Errorf("%w: %q is not a seat period", ErrItemCodeInvalid, itemCode)
	}
	return days, nil
}

// seatOrder is what a seat order's item code records: a renewal is Seat:period, an add-on
// SeatAdd:period:remaining.
type seatOrder struct {
	add                       bool
	periodDays, remainingDays int64
}

func parseSeatOrder(itemCode string) (seatOrder, error) {
	parts := strings.Split(itemCode, ":")
	switch {
	case len(parts) == 2 && parts[0] == seatItemPrefix:
		days, err := ParseSeatDays(itemCode)
		return seatOrder{periodDays: days}, err
	case len(parts) == 3 && parts[0] == seatAddItemPrefix:
		days, err := ParseSeatDays(seatItemPrefix + ":" + parts[1])
		if err != nil {
			return seatOrder{}, err
		}
		remaining, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || remaining < 1 {
			return seatOrder{}, fmt.Errorf("%w: %q is not a seat add-on", ErrItemCodeInvalid, itemCode)
		}
		return seatOrder{add: true, periodDays: days, remainingDays: remaining}, nil
	}
	return seatOrder{}, fmt.Errorf("%w: %q is not a seat order", ErrItemCodeInvalid, itemCode)
}

func (o seatOrder) itemCode() string {
	if o.add {
		return fmt.Sprintf("%s:%d:%d", seatAddItemPrefix, o.periodDays, o.remainingDays)
	}
	return fmt.Sprintf("%s:%d", seatItemPrefix, o.periodDays)
}

// seatRemainingDays counts the days left to an end date, a part of a day as a whole one.
func seatRemainingDays(expiresAt, now time.Time) int64 {
	left := expiresAt.Sub(now)
	if left <= 0 {
		return 0
	}
	return int64((left + 24*time.Hour - 1) / (24 * time.Hour))
}

// seatOrderAmount prices a seat order: a renewal is the unit times the seats, an add-on that times
// the days left over the period, rounded half up to the fen and never below one fen for a paid add-on.
func seatOrderAmount(unitMinor, seats int64, order seatOrder) int64 {
	if !order.add {
		return unitMinor * seats
	}
	amount := (2*unitMinor*seats*order.remainingDays + order.periodDays) / (2 * order.periodDays)
	if unitMinor > 0 && seats > 0 {
		return max(amount, 1)
	}
	return amount
}

// applySeatOrderInTx hands out a paid seat order: a renewal sets the seats to the order's and
// pushes the end date one period on from now or the end date, whichever is later; an add-on adds
// its seats. An organization deleted since leaves the order unpaid.
func applySeatOrderInTx(tx *gorm.DB, purchase *models.Purchase, now time.Time) error {
	order, err := parseSeatOrder(purchase.ItemCode)
	if err != nil {
		return err
	}
	if purchase.OrganizationID == nil || *purchase.OrganizationID == "" {
		return ErrSeatOrganizationGone
	}
	var org models.Organization
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("organization_id = ? AND app_id = ?", *purchase.OrganizationID, purchase.AppID).Take(&org).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrSeatOrganizationGone
	}
	if err != nil {
		return err
	}
	if order.add {
		return tx.Model(&models.Organization{}).Where("organization_id = ?", org.OrganizationID).
			Updates(map[string]any{"seat_cap": gorm.Expr("seat_cap + ?", purchase.Quantity), "updated_at": now}).Error
	}
	base := now
	if org.ExpiresAt != nil && org.ExpiresAt.After(now) {
		base = *org.ExpiresAt
	}
	expires := base.Add(time.Duration(order.periodDays) * 24 * time.Hour)
	return tx.Model(&models.Organization{}).Where("organization_id = ?", org.OrganizationID).
		Updates(map[string]any{"seat_cap": purchase.Quantity, "expires_at": expires, "updated_at": now}).Error
}

// reclaimSeatOrderInTx takes back a refunded seat order: an add-on its seats down
// to none, a renewal one period of the end date down to now. The seats a renewal set stay; the
// owner lowers them if he wants them back.
func reclaimSeatOrderInTx(tx *gorm.DB, purchase *models.Purchase, now time.Time) error {
	order, err := parseSeatOrder(purchase.ItemCode)
	if err != nil {
		return err
	}
	if purchase.OrganizationID == nil || *purchase.OrganizationID == "" {
		return nil
	}
	var org models.Organization
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("organization_id = ?", *purchase.OrganizationID).Take(&org).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if order.add {
		return tx.Model(&models.Organization{}).Where("organization_id = ?", org.OrganizationID).
			Updates(map[string]any{"seat_cap": max(org.SeatCap-int(purchase.Quantity), 0), "updated_at": now}).Error
	}
	if org.ExpiresAt == nil {
		return nil
	}
	expires := org.ExpiresAt.Add(-time.Duration(order.periodDays) * 24 * time.Hour)
	if expires.Before(now) {
		expires = now
	}
	return tx.Model(&models.Organization{}).Where("organization_id = ?", org.OrganizationID).
		Updates(map[string]any{"expires_at": expires, "updated_at": now}).Error
}

// seatOrderWords names what a seat order or price row sells, the way the order pages show it.
func seatOrderWords(itemCode string, seats int64) string {
	order, err := parseSeatOrder(itemCode)
	if err != nil {
		return "席位包"
	}
	if order.add {
		return fmt.Sprintf("席位加购 · 加 %d 席 · 按剩余 %d 天折算", seats, order.remainingDays)
	}
	if seats > 0 {
		return fmt.Sprintf("席位续期 · %d 席 · %d 天", seats, order.periodDays)
	}
	return fmt.Sprintf("席位包 · %d 天", order.periodDays)
}
