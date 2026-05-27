package biztime

import (
	"fmt"
	"strings"
	"time"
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

// Now 获取业务时区的当前时间
func Now() time.Time {
	return time.Now().In(bizLocation)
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

// ToBizDateTimeStr 转换为业务时区日期时间字符串（YYYY-MM-DD HH:mm:ss）
func ToBizDateTimeStr(t time.Time) string {
	return ToBizTime(t).Format("2006-01-02 15:04:05")
}

// ToBizTimeStr 转换为业务时区时间字符串（HH:mm:ss）
func ToBizTimeStr(t time.Time) string {
	return ToBizTime(t).Format("15:04:05")
}

// FormatBizTime 格式化业务时区时间
func FormatBizTime(t time.Time, layout string) string {
	return ToBizTime(t).Format(layout)
}

// ========== 今日边界 ==========

// GetTodayStart 获取今日开始时间（00:00:00）
func GetTodayStart() time.Time {
	return GetBizDayStart(time.Now())
}

// GetTodayEnd 获取今日结束时间（23:59:59）
func GetTodayEnd() time.Time {
	return GetBizDayEnd(time.Now())
}

// GetBizDayStart 获取指定日期的开始时间（00:00:00）
func GetBizDayStart(t time.Time) time.Time {
	bizT := ToBizTime(t)
	return time.Date(bizT.Year(), bizT.Month(), bizT.Day(), 0, 0, 0, 0, bizLocation)
}

// GetBizDayEnd 获取指定日期的结束时间（23:59:59）
func GetBizDayEnd(t time.Time) time.Time {
	bizT := ToBizTime(t)
	return time.Date(bizT.Year(), bizT.Month(), bizT.Day(), 23, 59, 59, 999999999, bizLocation)
}

// ========== 日期范围 ==========

// BizDayRange 业务日期范围
type BizDayRange struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// GetTodayRange 获取今日日期范围
func GetTodayRange() BizDayRange {
	return BizDayRange{
		Start: GetTodayStart(),
		End:   GetTodayEnd(),
	}
}

// GetYesterdayRange 获取昨日日期范围
func GetYesterdayRange() BizDayRange {
	yesterday := time.Now().AddDate(0, 0, -1)
	return BizDayRange{
		Start: GetBizDayStart(yesterday),
		End:   GetBizDayEnd(yesterday),
	}
}

// GetWeekRange 获取本周日期范围（周一到周日）
func GetWeekRange() BizDayRange {
	now := Now()
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7 // 周日转为7
	}

	monday := now.AddDate(0, 0, -weekday+1)
	sunday := monday.AddDate(0, 0, 6)

	return BizDayRange{
		Start: GetBizDayStart(monday),
		End:   GetBizDayEnd(sunday),
	}
}

// GetMonthRange 获取本月日期范围
func GetMonthRange() BizDayRange {
	now := Now()
	firstDay := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, bizLocation)
	lastDay := firstDay.AddDate(0, 1, -1)

	return BizDayRange{
		Start: firstDay,
		End:   GetBizDayEnd(lastDay),
	}
}

// GetLastNDaysRange 获取最近N天日期范围
func GetLastNDaysRange(n int) BizDayRange {
	now := Now()
	start := now.AddDate(0, 0, -n+1)
	return BizDayRange{
		Start: GetBizDayStart(start),
		End:   GetBizDayEnd(now),
	}
}

// ========== 日期解析 ==========

// ParseBizDate 解析业务日期字符串（YYYY-MM-DD）
func ParseBizDate(dateStr string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", dateStr, bizLocation)
}

// ParseBizDateTime 解析业务日期时间字符串（YYYY-MM-DD HH:mm:ss）
func ParseBizDateTime(dateTimeStr string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02 15:04:05", dateTimeStr, bizLocation)
}

// MustParseBizDate 解析业务日期字符串，失败返回零值
func MustParseBizDate(dateStr string) time.Time {
	t, err := ParseBizDate(dateStr)
	if err != nil {
		return time.Time{}
	}
	return t
}

// ========== 日期比较 ==========

// IsSameDay 判断两个时间是否同一天（业务时区）
func IsSameDay(t1, t2 time.Time) bool {
	return ToBizDateStr(t1) == ToBizDateStr(t2)
}

// IsToday 判断是否是今天（业务时区）
func IsToday(t time.Time) bool {
	return IsSameDay(t, time.Now())
}

// IsYesterday 判断是否是昨天（业务时区）
func IsYesterday(t time.Time) bool {
	yesterday := time.Now().AddDate(0, 0, -1)
	return IsSameDay(t, yesterday)
}

// IsTomorrow 判断是否是明天（业务时区）
func IsTomorrow(t time.Time) bool {
	tomorrow := time.Now().AddDate(0, 0, 1)
	return IsSameDay(t, tomorrow)
}

// ========== 工作日判断 ==========

// IsWorkday 判断是否是工作日（周一到周五）
func IsWorkday(t time.Time) bool {
	weekday := ToBizTime(t).Weekday()
	return weekday >= time.Monday && weekday <= time.Friday
}

// IsWeekend 判断是否是周末
func IsWeekend(t time.Time) bool {
	return !IsWorkday(t)
}

// ========== 时间差计算 ==========

// DaysBetween 计算两个日期之间的天数差
func DaysBetween(start, end time.Time) int {
	startDate := GetBizDayStart(start)
	endDate := GetBizDayStart(end)
	return int(endDate.Sub(startDate).Hours() / 24)
}

// HoursUntilTodayEnd 计算到今天结束还有多少小时
func HoursUntilTodayEnd() float64 {
	return GetTodayEnd().Sub(Now()).Hours()
}

// MinutesUntilTodayEnd 计算到今天结束还有多少分钟
func MinutesUntilTodayEnd() float64 {
	return GetTodayEnd().Sub(Now()).Minutes()
}

// ========== 时间戳转换 ==========

// BizTimestamp 获取业务时区的Unix时间戳（秒）
func BizTimestamp() int64 {
	return Now().Unix()
}

// BizTimestampMilli 获取业务时区的Unix时间戳（毫秒）
func BizTimestampMilli() int64 {
	return Now().UnixMilli()
}

// FromTimestamp 从Unix时间戳转换为业务时区时间
func FromTimestamp(ts int64) time.Time {
	return time.Unix(ts, 0).In(bizLocation)
}

// FromTimestampMilli 从Unix毫秒时间戳转换为业务时区时间
func FromTimestampMilli(ts int64) time.Time {
	return time.UnixMilli(ts).In(bizLocation)
}

// ========== 显示格式化 ==========

// FormatRelativeTime 格式化相对时间（几分钟前、几小时前等）
func FormatRelativeTime(t time.Time, lang string) string {
	now := Now()
	diff := now.Sub(ToBizTime(t))

	seconds := int(diff.Seconds())
	minutes := seconds / 60
	hours := minutes / 60
	days := hours / 24

	if lang == "en" {
		switch {
		case seconds < 60:
			return "Just now"
		case minutes < 60:
			if minutes == 1 {
				return "1 minute ago"
			}
			return fmt.Sprintf("%d minutes ago", minutes)
		case hours < 24:
			if hours == 1 {
				return "1 hour ago"
			}
			return fmt.Sprintf("%d hours ago", hours)
		case days < 7:
			if days == 1 {
				return "Yesterday"
			}
			return fmt.Sprintf("%d days ago", days)
		default:
			return ToBizDateStr(t)
		}
	}

	// 中文
	switch {
	case seconds < 60:
		return "刚刚"
	case minutes < 60:
		return fmt.Sprintf("%d分钟前", minutes)
	case hours < 24:
		return fmt.Sprintf("%d小时前", hours)
	case days < 7:
		if days == 1 {
			return "昨天"
		}
		return fmt.Sprintf("%d天前", days)
	default:
		return ToBizDateStr(t)
	}
}

// FormatDuration 格式化时长
func FormatDuration(d time.Duration, lang string) string {
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	if lang == "en" {
		parts := make([]string, 0)
		if hours > 0 {
			if hours == 1 {
				parts = append(parts, "1 hour")
			} else {
				parts = append(parts, fmt.Sprintf("%d hours", hours))
			}
		}
		if minutes > 0 {
			if minutes == 1 {
				parts = append(parts, "1 minute")
			} else {
				parts = append(parts, fmt.Sprintf("%d minutes", minutes))
			}
		}
		if seconds > 0 && len(parts) == 0 {
			if seconds == 1 {
				parts = append(parts, "1 second")
			} else {
				parts = append(parts, fmt.Sprintf("%d seconds", seconds))
			}
		}
		if len(parts) == 0 {
			return "0 seconds"
		}
		return strings.Join(parts, " ")
	}

	// 中文
	parts := make([]string, 0)
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%d小时", hours))
	}
	if minutes > 0 {
		parts = append(parts, fmt.Sprintf("%d分钟", minutes))
	}
	if seconds > 0 && len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%d秒", seconds))
	}
	if len(parts) == 0 {
		return "0秒"
	}
	return strings.Join(parts, "")
}
