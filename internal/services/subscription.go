/******************************************************************************
 *  File: internal/services/subscription.go
 *  Description: Business service for subscription, providing ValidityUnit and related types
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
	"fmt"
	"time"
)

// ValidityUnit 有效期单位
type ValidityUnit string

const (
	ValidityDay   ValidityUnit = "day"   // 天
	ValidityWeek  ValidityUnit = "week"  // 周
	ValidityMonth ValidityUnit = "month" // 月
	ValidityYear  ValidityUnit = "year"  // 年
)

// SubscriptionValidity 订阅有效期
type SubscriptionValidity struct {
	Value int          `json:"value"` // 数值
	Unit  ValidityUnit `json:"unit"`  // 单位
}

func validValidity(value int, unit ValidityUnit) bool {
	return value >= 0 && IsValidityUnit(string(unit))
}

func calendarDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func calendarDaysBetween(from, to time.Time) int {
	return int(calendarDate(to).Sub(calendarDate(from)).Hours() / 24)
}

// ComputeValidityDays 计算有效天数
func ComputeValidityDays(value int, unit ValidityUnit, fromDate *time.Time) int {
	if !validValidity(value, unit) {
		return 0
	}

	from := time.Now()
	if fromDate != nil {
		from = *fromDate
	}

	switch unit {
	case ValidityDay:
		return value

	case ValidityWeek:
		return value * 7

	case ValidityMonth:
		target := from.AddDate(0, value, 0)
		return calendarDaysBetween(from, target)

	case ValidityYear:
		target := from.AddDate(value, 0, 0)
		return calendarDaysBetween(from, target)

	default:
		return 0
	}
}

// ComputeExpiryDate 计算过期日期
func ComputeExpiryDate(value int, unit ValidityUnit, fromDate *time.Time) time.Time {
	if !validValidity(value, unit) {
		return time.Time{}
	}

	from := time.Now()
	if fromDate != nil {
		from = *fromDate
	}

	switch unit {
	case ValidityDay:
		return from.AddDate(0, 0, value)

	case ValidityWeek:
		return from.AddDate(0, 0, value*7)

	case ValidityMonth:
		return from.AddDate(0, value, 0)

	case ValidityYear:
		return from.AddDate(value, 0, 0)

	default:
		return time.Time{}
	}
}

// FormatValidityLabel 格式化有效期标签
func FormatValidityLabel(value int, unit ValidityUnit, lang string) string {
	unitLabels := map[ValidityUnit]struct {
		Zh       string
		ZhPlural string
		En       string
		EnPlural string
	}{
		ValidityDay:   {"天", "天", "Day", "Days"},
		ValidityWeek:  {"周", "周", "Week", "Weeks"},
		ValidityMonth: {"月", "月", "Month", "Months"},
		ValidityYear:  {"年", "年", "Year", "Years"},
	}

	labels, ok := unitLabels[unit]
	if !ok {
		return fmt.Sprintf("%d", value)
	}

	if lang == "en" {
		if value > 1 {
			return fmt.Sprintf("%d %s", value, labels.EnPlural)
		}
		return fmt.Sprintf("%d %s", value, labels.En)
	}

	return fmt.Sprintf("%d%s", value, labels.Zh)
}

// FormatValidityFull 格式化完整有效期描述
func FormatValidityFull(value int, unit ValidityUnit, lang string) string {
	if lang == "en" {
		return fmt.Sprintf("Valid for %s", FormatValidityLabel(value, unit, lang))
	}
	return fmt.Sprintf("有效期 %s", FormatValidityLabel(value, unit, lang))
}

// ParseValidityUnit 解析有效期单位
func ParseValidityUnit(s string) ValidityUnit {
	switch s {
	case "day", "d", "days":
		return ValidityDay
	case "week", "w", "weeks":
		return ValidityWeek
	case "month", "m", "months":
		return ValidityMonth
	case "year", "y", "years":
		return ValidityYear
	default:
		return ValidityUnit("")
	}
}

// IsValidityUnit 检查是否为有效的有效期单位
func IsValidityUnit(s string) bool {
	switch s {
	case "day", "d", "days", "week", "w", "weeks", "month", "m", "months", "year", "y", "years":
		return true
	default:
		return false
	}
}

// RemainingDays 计算剩余天数
func RemainingDays(expiryDate time.Time) int {
	return remainingDaysAt(expiryDate, time.Now())
}

func remainingDaysAt(expiryDate, now time.Time) int {
	if expiryDate.Before(now) {
		return 0
	}
	days := calendarDaysBetween(now.In(expiryDate.Location()), expiryDate)
	if days < 0 {
		return 0
	}
	return days
}

// RemainingTimeFormat 格式化剩余时间
func RemainingTimeFormat(expiryDate time.Time, lang string) string {
	return remainingTimeFormatAt(expiryDate, time.Now(), lang)
}

func remainingTimeFormatAt(expiryDate, now time.Time, lang string) string {
	if expiryDate.Before(now) {
		if lang == "en" {
			return "Expired"
		}
		return "已过期"
	}

	duration := expiryDate.Sub(now)
	days := int(duration.Hours() / 24)
	hours := int(duration.Hours()) % 24
	minutes := int(duration.Minutes()) % 60

	if days > 0 {
		if lang == "en" {
			return fmt.Sprintf("%d days %d hours", days, hours)
		}
		return fmt.Sprintf("%d天%d小时", days, hours)
	}

	if hours > 0 {
		if lang == "en" {
			return fmt.Sprintf("%d hours %d minutes", hours, minutes)
		}
		return fmt.Sprintf("%d小时%d分钟", hours, minutes)
	}

	if lang == "en" {
		return fmt.Sprintf("%d minutes", minutes)
	}
	return fmt.Sprintf("%d分钟", minutes)
}

// IsExpired 检查是否已过期
func IsExpired(expiryDate time.Time) bool {
	return expiryDate.Before(time.Now())
}

// WillExpireSoon 检查是否即将过期（默认7天内）
func WillExpireSoon(expiryDate time.Time, days int) bool {
	return willExpireSoonAt(expiryDate, days, time.Now())
}

func willExpireSoonAt(expiryDate time.Time, days int, now time.Time) bool {
	if days <= 0 {
		days = 7
	}
	threshold := now.AddDate(0, 0, days)
	return expiryDate.After(now) && expiryDate.Before(threshold)
}

// ExtendExpiry 延长有效期
func ExtendExpiry(currentExpiry *time.Time, value int, unit ValidityUnit) time.Time {
	if !validValidity(value, unit) {
		return time.Time{}
	}

	// 如果当前未过期，从当前过期时间延长
	if currentExpiry != nil && currentExpiry.After(time.Now()) {
		return ComputeExpiryDate(value, unit, currentExpiry)
	}
	// 否则从现在开始计算
	return ComputeExpiryDate(value, unit, nil)
}

// SubscriptionStatus 订阅状态
type SubscriptionStatus struct {
	IsValid        bool      `json:"is_valid"`
	IsExpired      bool      `json:"is_expired"`
	IsExpiringSoon bool      `json:"is_expiring_soon"`
	ExpiryDate     time.Time `json:"expiry_date"`
	RemainingDays  int       `json:"remaining_days"`
	RemainingText  string    `json:"remaining_text"`
}

// GetSubscriptionStatus 获取订阅状态
func GetSubscriptionStatus(expiryDate time.Time, lang string) SubscriptionStatus {
	now := time.Now()
	isExpired := expiryDate.Before(now)
	remaining := remainingDaysAt(expiryDate, now)

	return SubscriptionStatus{
		IsValid:        !isExpired,
		IsExpired:      isExpired,
		IsExpiringSoon: willExpireSoonAt(expiryDate, 7, now),
		ExpiryDate:     expiryDate,
		RemainingDays:  remaining,
		RemainingText:  remainingTimeFormatAt(expiryDate, now, lang),
	}
}

// SubscriptionPlan 订阅套餐
type SubscriptionPlan struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Price       float64              `json:"price"`
	Validity    SubscriptionValidity `json:"validity"`
	Features    []string             `json:"features"`
	Popular     bool                 `json:"popular"`
}

// GetValidityDays 获取有效天数
func (p *SubscriptionPlan) GetValidityDays() int {
	return ComputeValidityDays(p.Validity.Value, p.Validity.Unit, nil)
}

// GetExpiryDate 获取过期日期
func (p *SubscriptionPlan) GetExpiryDate(from time.Time) time.Time {
	return ComputeExpiryDate(p.Validity.Value, p.Validity.Unit, &from)
}

// GetValidityLabel 获取有效期标签
func (p *SubscriptionPlan) GetValidityLabel(lang string) string {
	return FormatValidityLabel(p.Validity.Value, p.Validity.Unit, lang)
}
