/******************************************************************************
 *  File: internal/services/amount.go
 *  Description: Business service for amount, providing Amount and related types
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
	"math"
)

// Amount 金额类型（以分为单位，避免浮点精度问题）
type Amount int64

// 常量
const (
	Cent     Amount = 1      // 分
	Yuan     Amount = 100    // 元（100分）
	KiloYuan Amount = 100000 // 千元（100000分）
)

// NewAmountFromYuan 从元创建金额（浮点数）
func NewAmountFromYuan(yuan float64) Amount {
	return amountFromFloat(yuan * 100)
}

const (
	maxAmountInt64 = float64(^uint64(0) >> 1)
	minAmountInt64 = -maxAmountInt64 - 1
)

// amountFromFloat converts a computed amount without allowing float or int64
// overflow to wrap into a plausible-looking balance.
func amountFromFloat(value float64) Amount {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	if value >= maxAmountInt64 {
		return Amount(math.MaxInt64)
	}
	if value <= minAmountInt64 {
		return Amount(math.MinInt64)
	}
	return Amount(math.Round(value))
}

// NewAmountFromFen 从分创建金额（整数）
func NewAmountFromFen(fen int64) Amount {
	return Amount(fen)
}

// Yuan 转换为元（浮点数）
func (a Amount) Yuan() float64 {
	return float64(a) / 100
}

// Fen 转换为分（整数）
func (a Amount) Fen() int64 {
	return int64(a)
}

// String 返回金额字符串（元格式，保留2位小数）
func (a Amount) String() string {
	return fmt.Sprintf("%.2f", a.Yuan())
}

// YuanString 返回金额字符串（带"元"后缀）
func (a Amount) YuanString() string {
	return fmt.Sprintf("%.2f元", a.Yuan())
}

// Add 加法
func (a Amount) Add(b Amount) Amount {
	if b > 0 && a > Amount(math.MaxInt64)-b {
		return Amount(math.MaxInt64)
	}
	if b < 0 && a < Amount(math.MinInt64)-b {
		return Amount(math.MinInt64)
	}
	return a + b
}

// Sub 减法
func (a Amount) Sub(b Amount) Amount {
	if b < 0 && a > Amount(math.MaxInt64)+b {
		return Amount(math.MaxInt64)
	}
	if b > 0 && a < Amount(math.MinInt64)+b {
		return Amount(math.MinInt64)
	}
	return a - b
}

// Mul 乘法
func (a Amount) Mul(factor float64) Amount {
	return amountFromFloat(float64(a) * factor)
}

// Div 除法
func (a Amount) Div(divisor float64) Amount {
	if divisor == 0 || math.IsNaN(divisor) || math.IsInf(divisor, 0) {
		return 0
	}
	return amountFromFloat(float64(a) / divisor)
}

// CalculateFee 计算手续费
// feeRate: 手续费率（百分比，如 3.5 表示 3.5%）
// minFee: 最低手续费（分）
// maxFee: 最高手续费（分），0 表示不限
func (a Amount) CalculateFee(feeRate float64, minFee, maxFee Amount) Amount {
	// 手续费按文档向上取整，避免低额交易因四舍五入少收一分。
	if math.IsNaN(feeRate) || math.IsInf(feeRate, 0) || feeRate < 0 {
		feeRate = 0
	}
	fee := amountFromFloat(math.Ceil(float64(a) * feeRate / 100))

	// 最低手续费
	if fee < minFee {
		fee = minFee
	}

	// 最高手续费
	if maxFee > 0 && fee > maxFee {
		fee = maxFee
	}

	return fee
}

// CalculateTotalWithFee 计算含手续费的支付金额
// amount: 订单金额
// feeRate: 手续费率（百分比）
// minFee: 最低手续费
// maxFee: 最高手续费
func CalculateTotalWithFee(amount Amount, feeRate float64, minFee, maxFee Amount) Amount {
	fee := amount.CalculateFee(feeRate, minFee, maxFee)
	return amount.Add(fee)
}

// CalculateDiscount 计算折扣金额
// discountRate: 折扣率（百分比，如 90 表示 9折）
func (a Amount) CalculateDiscount(discountRate float64) Amount {
	discountRate = normalizeDiscountRate(discountRate)
	return a.Mul((100 - discountRate) / 100)
}

// CalculateDiscountedPrice 计算折扣后价格
func (a Amount) CalculateDiscountedPrice(discountRate float64) Amount {
	return a.Mul(normalizeDiscountRate(discountRate) / 100)
}

func normalizePercentage(value float64) float64 {
	if math.IsNaN(value) || value <= 0 {
		return 0
	}
	if math.IsInf(value, 1) || value >= 100 {
		return 100
	}
	return value
}

func normalizeDiscountRate(value float64) float64 {
	if math.IsNaN(value) || value < 0 {
		return 100
	}
	if math.IsInf(value, 1) || value > 100 {
		return 100
	}
	return value
}

func isFiniteNonNegativeMoney(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0
}

func addIntWithoutOverflow(left, right int) (int, bool) {
	maxInt := int(^uint(0) >> 1)
	minInt := -maxInt - 1
	if right > 0 && left > maxInt-right {
		return 0, true
	}
	if right < 0 && left < minInt-right {
		return 0, true
	}
	return left + right, false
}

// ========== 手续费精确计算 ==========

// FeeCalculationResult 手续费计算结果
type FeeCalculationResult struct {
	OriginalAmount Amount  `json:"original_amount"` // 原始金额
	FeeRate        float64 `json:"fee_rate"`        // 费率（百分比）
	FeeAmount      Amount  `json:"fee_amount"`      // 手续费金额
	TotalAmount    Amount  `json:"total_amount"`    // 总支付金额
	EffectiveRate  float64 `json:"effective_rate"`  // 实际费率
}

// CalculateFeeWithDetail 计算手续费并返回详情
// 使用向上取整确保商家不亏损
func CalculateFeeWithDetail(originalAmount Amount, feeRate float64, minFee, maxFee Amount) FeeCalculationResult {
	fee := originalAmount.CalculateFee(feeRate, minFee, maxFee)
	total := originalAmount.Add(fee)

	var effectiveRate float64
	if originalAmount > 0 {
		effectiveRate = float64(fee) / float64(originalAmount) * 100
	}

	return FeeCalculationResult{
		OriginalAmount: originalAmount,
		FeeRate:        feeRate,
		FeeAmount:      fee,
		TotalAmount:    total,
		EffectiveRate:  effectiveRate,
	}
}

// CalculatePlatformFee 计算平台手续费（渠道成本）
// platformFeeRate: 平台手续费率（如微信支付 0.6%）
func (a Amount) CalculatePlatformFee(platformFeeRate float64) Amount {
	// 平台手续费通常精确到分，向下取整（商家承担损失）
	if math.IsNaN(platformFeeRate) || math.IsInf(platformFeeRate, 0) || platformFeeRate < 0 {
		return 0
	}
	platformFeeRate = normalizePercentage(platformFeeRate)
	return amountFromFloat(math.Floor(float64(a) * platformFeeRate / 100))
}

// CalculateProfit 计算利润
// feeRate: 向用户收取的手续费率
// platformFeeRate: 平台手续费率
func (a Amount) CalculateProfit(feeRate, platformFeeRate float64) Amount {
	userFee := a.CalculateFee(feeRate, 0, 0)
	platformFee := a.CalculatePlatformFee(platformFeeRate)
	return userFee.Sub(platformFee)
}

// ========== 分润计算 ==========

// SplitResult 分润结果
type SplitResult struct {
	PlatformAmount Amount `json:"platform_amount"` // 平台金额
	AgentAmount    Amount `json:"agent_amount"`    // 代理金额
	TotalAmount    Amount `json:"total_amount"`    // 总金额
}

// CalculateSplit 计算分润
// totalAmount: 总金额
// agentRate: 代理分润比例（百分比，如 30 表示 30%）
func CalculateSplit(totalAmount Amount, agentRate float64) SplitResult {
	agentAmount := totalAmount.Mul(normalizePercentage(agentRate) / 100)
	platformAmount := totalAmount.Sub(agentAmount)

	return SplitResult{
		PlatformAmount: platformAmount,
		AgentAmount:    agentAmount,
		TotalAmount:    totalAmount,
	}
}

// ========== 价格计算工具 ==========

// PriceCalculator 价格计算器
type PriceCalculator struct {
	FeeRate         float64 // 手续费率
	MinFee          Amount  // 最低手续费
	MaxFee          Amount  // 最高手续费
	PlatformFeeRate float64 // 平台手续费率
	AgentRate       float64 // 代理分润比例
}

// NewPriceCalculator 创建价格计算器
func NewPriceCalculator(feeRate float64, minFee, maxFee Amount, platformFeeRate, agentRate float64) *PriceCalculator {
	return &PriceCalculator{
		FeeRate:         feeRate,
		MinFee:          minFee,
		MaxFee:          maxFee,
		PlatformFeeRate: platformFeeRate,
		AgentRate:       agentRate,
	}
}

// CalculateUserPay 计算用户实际支付金额
func (c *PriceCalculator) CalculateUserPay(originalAmount Amount) Amount {
	return CalculateTotalWithFee(originalAmount, c.FeeRate, c.MinFee, c.MaxFee)
}

// CalculateAgentIncome 计算代理收入
func (c *PriceCalculator) CalculateAgentIncome(originalAmount Amount) Amount {
	split := CalculateSplit(originalAmount, c.AgentRate)
	return split.AgentAmount
}

// CalculatePlatformIncome 计算平台收入
func (c *PriceCalculator) CalculatePlatformIncome(originalAmount Amount) Amount {
	// 平台收入 = 原始金额 - 代理分润 + 手续费收入 - 平台手续费
	agentIncome := c.CalculateAgentIncome(originalAmount)
	userFee := originalAmount.CalculateFee(c.FeeRate, c.MinFee, c.MaxFee)
	platformFee := originalAmount.CalculatePlatformFee(c.PlatformFeeRate)

	return originalAmount.Sub(agentIncome).Add(userFee).Sub(platformFee)
}

// IsZero 判断金额是否为零
func (a Amount) IsZero() bool {
	return a == 0
}

// IsPositive 判断金额是否为正数
func (a Amount) IsPositive() bool {
	return a > 0
}

// IsNegative 判断金额是否为负数
func (a Amount) IsNegative() bool {
	return a < 0
}

// Compare 比较两个金额
// 返回: -1 小于, 0 等于, 1 大于
func (a Amount) Compare(b Amount) int {
	if a < b {
		return -1
	} else if a > b {
		return 1
	}
	return 0
}

// GTE 大于等于
func (a Amount) GTE(b Amount) bool {
	return a >= b
}

// LTE 小于等于
func (a Amount) LTE(b Amount) bool {
	return a <= b
}

// GT 大于
func (a Amount) GT(b Amount) bool {
	return a > b
}

// LT 小于
func (a Amount) LT(b Amount) bool {
	return a < b
}

// Max 返回较大值
func (a Amount) Max(b Amount) Amount {
	if a > b {
		return a
	}
	return b
}

// Min 返回较小值
func (a Amount) Min(b Amount) Amount {
	if a < b {
		return a
	}
	return b
}

// Clamp 限制金额在指定范围内
func (a Amount) Clamp(min, max Amount) Amount {
	if a < min {
		return min
	}
	if a > max {
		return max
	}
	return a
}
