/******************************************************************************
 *  File: frontend/src/types/app.ts
 *  Description: Frontend module for application, exporting AppStatus, App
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
    // The owner's current store link of the line.
    store_id?: string;
    status: AppStatus;
    description?: string;
    version?: string;
    user_count?: number;
    online_count?: number;
    created_at?: string;
    updated_at?: string;
}

// 应用状态配置
export const appStatusConfig: Record<AppStatus, { label: string; color: string; bg: string }> = {
    active: { label: '运行中', color: 'text-green-600', bg: 'bg-green-500/10' },
    inactive: { label: '已停用', color: 'text-muted-foreground', bg: 'bg-muted' },
    maintenance: { label: '维护中', color: 'text-amber-600', bg: 'bg-amber-500/10' }
};
