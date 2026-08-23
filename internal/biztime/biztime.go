/******************************************************************************
 *  File: internal/biztime/biztime.go
 *  Description: Business time handling for biztime, exposing GetBizLocation, ToBizTime, ToBizDateStr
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

package biztime

import (
	"time"

	// Keep named business timezone rules available in minimal/Windows environments.
	_ "time/tzdata"
)

// 业务时区配置
const (
	// BizTZName 业务时区名称
	BizTZName = "Asia/Shanghai"
	// BizTZOffsetHours 业务时区偏移小时数（UTC+8）
	BizTZOffsetHours = 8
	// BizTZOffsetSeconds 业务时区偏移秒数
	BizTZOffsetSeconds = 8 * 60 * 60
)

var (
	// bizLocation 业务时区
	bizLocation *time.Location
)

func init() {
	var err error
	bizLocation, err = time.LoadLocation(BizTZName)
	if err != nil {
		// 如果加载失败，使用固定偏移
		bizLocation = time.FixedZone("CST", BizTZOffsetSeconds)
	}
}

// GetBizLocation 获取业务时区
func GetBizLocation() *time.Location {
	return bizLocation
}

// ToBizTime 将时间转换为业务时区
func ToBizTime(t time.Time) time.Time {
	return t.In(bizLocation)
}

// ========== 日期格式化 ==========

// ToBizDateStr 转换为业务时区日期字符串（YYYY-MM-DD）
func ToBizDateStr(t time.Time) string {
	return ToBizTime(t).Format("2006-01-02")
}

// GetBizDayStart 获取指定日期的开始时间（00:00:00）
func GetBizDayStart(t time.Time) time.Time {
	bizT := ToBizTime(t)
	return time.Date(bizT.Year(), bizT.Month(), bizT.Day(), 0, 0, 0, 0, bizLocation)
}

// ParseBizDateTime 解析业务日期时间字符串（YYYY-MM-DD HH:mm:ss）
func ParseBizDateTime(dateTimeStr string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02 15:04:05", dateTimeStr, bizLocation)
}
