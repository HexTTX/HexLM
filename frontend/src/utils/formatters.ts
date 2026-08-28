/******************************************************************************
 *  File: frontend/src/utils/formatters.ts
 *  Description: Frontend module for formatters, exporting formatTime, formatMoney, formatMoneyShort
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

/**
 * 通用格式化工具函数
 */

/**
 * 格式化时间（分钟 -> 可读时间）
 * @param minutes 分钟数
 * @param emptyText 为0时显示的文本
 */
export function formatTime(minutes: number, emptyText = '已用完'): string {
    if (minutes <= 0) return emptyText;
    if (minutes < 60) return `${minutes}分钟`;
    if (minutes < 1440) return `${Math.floor(minutes / 60)}小时`;
    if (minutes < 43200) return `${Math.floor(minutes / 1440)}天`;
    return `${Math.floor(minutes / 43200)}月`;
}

/**
 * 格式化金额
 * @param amount 金额
 * @param prefix 前缀，默认 ¥
 */
export function formatMoney(amount: number, prefix = '¥'): string {
    if (amount >= 100000000) {
        return `${prefix}${(amount / 100000000).toFixed(2)}亿`;
    }
    if (amount >= 10000) {
        return `${prefix}${(amount / 10000).toFixed(1)}万`;
    }
    return `${prefix}${amount.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
}

/**
 * 格式化金额（简洁版，不带小数）
 */
export function formatMoneyShort(amount: number, prefix = '¥'): string {
    if (amount >= 100000000) {
        return `${prefix}${(amount / 100000000).toFixed(1)}亿`;
    }
    if (amount >= 10000) {
        return `${prefix}${(amount / 10000).toFixed(1)}万`;
    }
    return `${prefix}${amount.toLocaleString('zh-CN')}`;
}

/**
 * 格式化数量（大数字简写）
 */
export function formatNumber(num: number): string {
    if (num >= 100000000) {
        return `${(num / 100000000).toFixed(1)}亿`;
    }
    if (num >= 10000) {
        return `${(num / 10000).toFixed(1)}万`;
    }
    return num.toLocaleString('zh-CN');
}

function formatRelativeTime(date: Date, now = new Date()): string {
    const seconds = Math.floor((now.getTime() - date.getTime()) / 1000);
    const minutes = Math.floor(seconds / 60);
    const hours = Math.floor(minutes / 60);
    const days = Math.floor(hours / 24);

    if (seconds < 60) return '刚刚';
    if (minutes < 60) return `${minutes}分钟前`;
    if (hours < 24) return `${hours}小时前`;
    if (days < 7) return `${days}天前`;
    if (days < 30) return `${Math.floor(days / 7)}周前`;
    if (days < 365) return `${Math.floor(days / 30)}个月前`;
    return `${Math.floor(days / 365)}年前`;
}

/**
 * 格式化日期时间
 * @param date 日期字符串或Date对象
 * @param format 格式：'date' | 'datetime' | 'time' | 'relative'
 */
export function formatDateTime(date: string | Date | null | undefined, format: 'date' | 'datetime' | 'time' | 'relative' = 'datetime'): string {
    if (!date) return '-';
    const d = typeof date === 'string' ? new Date(date) : date;

    if (Number.isNaN(d.getTime())) return '-';

    if (format === 'relative') {
        return formatRelativeTime(d);
    }

    const year = d.getFullYear();
    const month = String(d.getMonth() + 1).padStart(2, '0');
    const day = String(d.getDate()).padStart(2, '0');
    const hour = String(d.getHours()).padStart(2, '0');
    const minute = String(d.getMinutes()).padStart(2, '0');

    if (format === 'date') return `${year}-${month}-${day}`;
    if (format === 'time') return `${hour}:${minute}`;
    return `${year}-${month}-${day} ${hour}:${minute}`;
}

/**
 * 格式化百分比
 */
export function formatPercent(value: number, decimals = 1): string {
    return `${value.toFixed(decimals)}%`;
}

/**
 * 格式化文件大小
 */
export function formatFileSize(bytes: number): string {
    if (bytes === 0) return '0 B';
    const k = 1024;
    const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return `${Number.parseFloat((bytes / Math.pow(k, i)).toFixed(2))} ${sizes[i]}`;
}
