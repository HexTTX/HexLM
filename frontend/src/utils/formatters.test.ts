/******************************************************************************
 *  File: frontend/src/utils/formatters.test.ts
 *  Description: Frontend module for formatters test, with helpers and types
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

import { describe, it, expect } from 'vitest'
import {
  formatTime,
  formatMoney,
  formatMoneyShort,
  formatNumber,
  formatDateTime,
  formatPercent,
  formatFileSize
} from './formatters'

describe('formatTime', () => {
  it('应该返回已用完当分钟数为0', () => {
    expect(formatTime(0)).toBe('已用完')
    expect(formatTime(-1)).toBe('已用完')
  })

  it('应该正确格式化分钟数', () => {
    expect(formatTime(30)).toBe('30分钟')
    expect(formatTime(59)).toBe('59分钟')
  })

  it('应该正确格式化小时数', () => {
    expect(formatTime(60)).toBe('1小时')
    expect(formatTime(120)).toBe('2小时')
    expect(formatTime(1439)).toBe('23小时')
  })

  it('应该正确格式化天数', () => {
    expect(formatTime(1440)).toBe('1天')
    expect(formatTime(2880)).toBe('2天')
    expect(formatTime(43199)).toBe('29天')
  })

  it('应该正确格式化月数', () => {
    expect(formatTime(43200)).toBe('1月')
    expect(formatTime(86400)).toBe('2月')
  })

  it('应该支持自定义空文本', () => {
    expect(formatTime(0, '无剩余')).toBe('无剩余')
  })
})

describe('formatMoney', () => {
  it('应该正确格式化小金额', () => {
    expect(formatMoney(100)).toBe('¥100.00')
    expect(formatMoney(1234.56)).toBe('¥1,234.56')
  })

  it('应该正确格式化万级金额', () => {
    expect(formatMoney(10000)).toBe('¥1.0万')
    expect(formatMoney(12345)).toBe('¥1.2万')
    expect(formatMoney(99999)).toBe('¥10.0万')
  })

  it('应该正确格式化亿级金额', () => {
    expect(formatMoney(100000000)).toBe('¥1.00亿')
    expect(formatMoney(123456789)).toBe('¥1.23亿')
  })

  it('应该支持自定义前缀', () => {
    expect(formatMoney(100, '$')).toBe('$100.00')
  })
})

describe('formatMoneyShort', () => {
  it('应该正确格式化小金额（不带小数）', () => {
    expect(formatMoneyShort(100)).toBe('¥100')
    expect(formatMoneyShort(1234)).toBe('¥1,234')
  })

  it('应该正确格式化万级金额', () => {
    expect(formatMoneyShort(10000)).toBe('¥1.0万')
    expect(formatMoneyShort(12345)).toBe('¥1.2万')
  })

  it('应该正确格式化亿级金额', () => {
    expect(formatMoneyShort(100000000)).toBe('¥1.0亿')
    expect(formatMoneyShort(123456789)).toBe('¥1.2亿')
  })
})

describe('formatNumber', () => {
  it('应该正确格式化小数字', () => {
    expect(formatNumber(100)).toBe('100')
    expect(formatNumber(1234)).toBe('1,234')
  })

  it('应该正确格式化万级数字', () => {
    expect(formatNumber(10000)).toBe('1.0万')
    expect(formatNumber(12345)).toBe('1.2万')
  })

  it('应该正确格式化亿级数字', () => {
    expect(formatNumber(100000000)).toBe('1.0亿')
    expect(formatNumber(123456789)).toBe('1.2亿')
  })
})

describe('formatDateTime', () => {
  const testDate = new Date('2025-01-13T12:30:45')

  it('应该正确格式化日期', () => {
    expect(formatDateTime(testDate, 'date')).toBe('2025-01-13')
  })

  it('应该正确格式化日期时间', () => {
    expect(formatDateTime(testDate, 'datetime')).toBe('2025-01-13 12:30')
  })

  it('应该正确格式化时间', () => {
    expect(formatDateTime(testDate, 'time')).toBe('12:30')
  })

  it('应该支持字符串日期', () => {
    expect(formatDateTime('2025-01-13T12:30:45', 'date')).toBe('2025-01-13')
  })

  it('应该返回无效日期的占位符', () => {
    expect(formatDateTime('invalid-date', 'date')).toBe('-')
  })

  it('应该正确格式化相对时间', () => {
    const now = new Date()
    expect(formatDateTime(now, 'relative')).toBe('刚刚')

    const oneMinuteAgo = new Date(now.getTime() - 60 * 1000)
    expect(formatDateTime(oneMinuteAgo, 'relative')).toBe('1分钟前')

    const oneHourAgo = new Date(now.getTime() - 60 * 60 * 1000)
    expect(formatDateTime(oneHourAgo, 'relative')).toBe('1小时前')

    const oneDayAgo = new Date(now.getTime() - 24 * 60 * 60 * 1000)
    expect(formatDateTime(oneDayAgo, 'relative')).toBe('1天前')

    const oneWeekAgo = new Date(now.getTime() - 7 * 24 * 60 * 60 * 1000)
    expect(formatDateTime(oneWeekAgo, 'relative')).toBe('1周前')

    const oneMonthAgo = new Date(now.getTime() - 30 * 24 * 60 * 60 * 1000)
    expect(formatDateTime(oneMonthAgo, 'relative')).toBe('1个月前')

    const oneYearAgo = new Date(now.getTime() - 365 * 24 * 60 * 60 * 1000)
    expect(formatDateTime(oneYearAgo, 'relative')).toBe('1年前')
  })
})

describe('formatPercent', () => {
  it('应该正确格式化百分比', () => {
    expect(formatPercent(50)).toBe('50.0%')
    expect(formatPercent(75.5)).toBe('75.5%')
    expect(formatPercent(100)).toBe('100.0%')
  })

  it('应该支持自定义小数位数', () => {
    expect(formatPercent(50, 0)).toBe('50%')
    expect(formatPercent(75.555, 2)).toBe('75.56%')
  })
})

describe('formatFileSize', () => {
  it('应该正确格式化字节', () => {
    expect(formatFileSize(0)).toBe('0 B')
    expect(formatFileSize(100)).toBe('100 B')
    expect(formatFileSize(1023)).toBe('1023 B')
  })

  it('应该正确格式化KB', () => {
    expect(formatFileSize(1024)).toBe('1 KB')
    expect(formatFileSize(2048)).toBe('2 KB')
    expect(formatFileSize(1536)).toBe('1.5 KB')
  })

  it('应该正确格式化MB', () => {
    expect(formatFileSize(1024 * 1024)).toBe('1 MB')
    expect(formatFileSize(1024 * 1024 * 2)).toBe('2 MB')
  })

  it('应该正确格式化GB', () => {
    expect(formatFileSize(1024 * 1024 * 1024)).toBe('1 GB')
    expect(formatFileSize(1024 * 1024 * 1024 * 2)).toBe('2 GB')
  })

  it('应该正确格式化TB', () => {
    expect(formatFileSize(1024 * 1024 * 1024 * 1024)).toBe('1 TB')
  })
})