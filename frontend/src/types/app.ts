/******************************************************************************
 *  File: frontend/src/types/app.ts
 *  Description: Frontend module for application, exporting AppStatus, App, AppConfig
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
 * 应用相关类型定义
 */

// 应用状态
export type AppStatus = 'active' | 'inactive' | 'maintenance';

// 应用信息
export interface App {
    name: string;
    app_id: string;
    shop_key?: string;
    status: AppStatus;
    description?: string;
    version?: string;
    user_count?: number;
    online_count?: number;
    created_at?: string;
    updated_at?: string;
}

// 应用配置
export interface AppConfig {
    app_name: string;
    id: string;
    version: string;
    min_version: string;
    force_update: boolean;
    maintenance: boolean;
    maintenance_message: string;
    api_endpoint: string;
    cdn_endpoint: string;
    allow_multi_device: boolean;
    max_devices: number;
    session_timeout: number;
    trial_enabled: boolean;
    trial_duration: number;
}

// 公告类型
export type AnnouncementType = 'info' | 'warning' | 'success' | 'error';

// 公告状态
export type AnnouncementStatus = 'draft' | 'published' | 'scheduled' | 'expired';

// 公告
export interface Announcement {
    id: string;
    title: string;
    content: string;
    type: AnnouncementType;
    status: AnnouncementStatus;
    priority: number;
    target: 'all' | 'vip' | 'new';
    start_time: string;
    end_time: string;
    created_at: string;
}

// 应用状态配置
export const appStatusConfig: Record<AppStatus, { label: string; color: string; bg: string }> = {
    active: { label: '运行中', color: 'text-green-600', bg: 'bg-green-500/10' },
    inactive: { label: '已停用', color: 'text-muted-foreground', bg: 'bg-muted' },
    maintenance: { label: '维护中', color: 'text-amber-600', bg: 'bg-amber-500/10' }
};

// 公告类型配置
export const announcementTypeConfig: Record<AnnouncementType, { label: string; color: string; bg: string }> = {
    info: { label: '通知', color: 'text-blue-600', bg: 'bg-blue-500/10' },
    warning: { label: '警告', color: 'text-amber-600', bg: 'bg-amber-500/10' },
    success: { label: '成功', color: 'text-green-600', bg: 'bg-green-500/10' },
    error: { label: '错误', color: 'text-red-600', bg: 'bg-red-500/10' }
};

// 公告状态配置
export const announcementStatusConfig: Record<AnnouncementStatus, { label: string; color: string; bg: string }> = {
    draft: { label: '草稿', color: 'text-muted-foreground', bg: 'bg-muted' },
    published: { label: '已发布', color: 'text-green-600', bg: 'bg-green-500/10' },
    scheduled: { label: '定时', color: 'text-blue-600', bg: 'bg-blue-500/10' },
    expired: { label: '已过期', color: 'text-muted-foreground', bg: 'bg-muted' }
};
