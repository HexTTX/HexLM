/******************************************************************************
 *  File: internal/services/amount_service_test.go
 *  Description: Unit tests for amount_service module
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
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAmountConversionsAndFormatting(t *testing.T) {
	amount := NewAmountFromYuan(12.345)
	require.Equal(t, int64(1235), amount.Fen())
	require.Equal(t, 12.35, amount.Yuan())
	require.Equal(t, "12.35", amount.String())
	require.Equal(t, "12.35元", amount.YuanString())

	require.Equal(t, Amount(99), NewAmountFromFen(99))
}

func TestAmountArithmeticFeeDiscountAndProfit(t *testing.T) {
	amount := NewAmountFromFen(10000)

	require.Equal(t, Amount(12500), amount.Add(NewAmountFromFen(2500)))
	require.Equal(t, Amount(7500), amount.Sub(NewAmountFromFen(2500)))
	require.Equal(t, Amount(3333), amount.Div(3))
	require.Equal(t, Amount(13500), amount.Mul(1.35))

	require.Equal(t, Amount(350), amount.CalculateFee(3.5, 0, 0))
	require.Equal(t, Amount(500), amount.CalculateFee(3.5, 500, 0))
	require.Equal(t, Amount(200), amount.CalculateFee(3.5, 0, 200))
	require.Equal(t, Amount(10500), CalculateTotalWithFee(amount, 3.5, 500, 0))

	require.Equal(t, Amount(1000), amount.CalculateDiscount(90))
	require.Equal(t, Amount(9000), amount.CalculateDiscountedPrice(90))
	require.Equal(t, Amount(0), amount.CalculateDiscount(100))
	require.Equal(t, Amount(60), amount.CalculatePlatformFee(0.6))
	require.Equal(t, Amount(290), amount.CalculateProfit(3.5, 0.6))
	require.Equal(t, Amount(1), NewAmountFromFen(101).CalculateFee(0.5, 0, 0))
	require.Equal(t, Amount(10000), amount.CalculateDiscountedPrice(-10))
	require.Equal(t, Amount(0), amount.CalculateDiscount(-10))
	require.Equal(t, Amount(10000), amount.CalculateDiscountedPrice(math.NaN()))
}

func TestAmountArithmeticSaturatesInt64Overflow(t *testing.T) {
	max := Amount(math.MaxInt64)
	min := Amount(math.MinInt64)
	require.Equal(t, max, max.Add(1))
	require.Equal(t, min, min.Sub(1))
	require.Zero(t, NewAmountFromYuan(math.Inf(1)))
	require.Zero(t, Amount(100).Mul(math.Inf(1)))
	require.Zero(t, Amount(100).Div(0))
	require.Zero(t, Amount(100).Div(math.NaN()))
	require.Zero(t, Amount(100).CalculateFee(math.Inf(1), 0, 0))
	require.Zero(t, Amount(100).CalculatePlatformFee(math.Inf(1)))
}

func TestCalculateFeeWithDetailAndSplit(t *testing.T) {
	detail := CalculateFeeWithDetail(NewAmountFromFen(20000), 2.5, NewAmountFromFen(100), NewAmountFromFen(300))
	require.Equal(t, Amount(20000), detail.OriginalAmount)
	require.Equal(t, 2.5, detail.FeeRate)
	require.Equal(t, Amount(300), detail.FeeAmount)
	require.Equal(t, Amount(20300), detail.TotalAmount)
	require.Equal(t, 1.5, detail.EffectiveRate)

	zeroDetail := CalculateFeeWithDetail(0, 2.5, 0, 0)
	require.Zero(t, zeroDetail.EffectiveRate)

	split := CalculateSplit(NewAmountFromFen(10000), 30)
	require.Equal(t, Amount(3000), split.AgentAmount)
	require.Equal(t, Amount(7000), split.PlatformAmount)
	require.Equal(t, Amount(10000), split.TotalAmount)
}

func TestPriceCalculator(t *testing.T) {
	calculator := NewPriceCalculator(3.5, NewAmountFromFen(200), NewAmountFromFen(500), 0.6, 30)
	original := NewAmountFromFen(10000)

	require.Equal(t, Amount(10350), calculator.CalculateUserPay(original))
	require.Equal(t, Amount(3000), calculator.CalculateAgentIncome(original))
	require.Equal(t, Amount(7290), calculator.CalculatePlatformIncome(original))
}

func TestAmountComparisonHelpers(t *testing.T) {
	amount := NewAmountFromFen(100)

	require.True(t, Amount(0).IsZero())
	require.True(t, amount.IsPositive())
	require.True(t, Amount(-1).IsNegative())

	require.Equal(t, -1, amount.Compare(NewAmountFromFen(101)))
	require.Equal(t, 0, amount.Compare(NewAmountFromFen(100)))
	require.Equal(t, 1, amount.Compare(NewAmountFromFen(99)))

	require.True(t, amount.GTE(NewAmountFromFen(100)))
	require.True(t, amount.LTE(NewAmountFromFen(100)))
	require.True(t, amount.GT(NewAmountFromFen(99)))
	require.True(t, amount.LT(NewAmountFromFen(101)))

	require.Equal(t, Amount(120), amount.Max(NewAmountFromFen(120)))
	require.Equal(t, Amount(80), amount.Min(NewAmountFromFen(80)))
	require.Equal(t, Amount(100), amount.Clamp(NewAmountFromFen(90), NewAmountFromFen(120)))
	require.Equal(t, Amount(110), amount.Clamp(NewAmountFromFen(110), NewAmountFromFen(120)))
	require.Equal(t, Amount(90), amount.Clamp(NewAmountFromFen(80), NewAmountFromFen(90)))
}
