/******************************************************************************
 *  File: frontend/src/types/common.ts
 *  Description: Frontend module for common, exporting StatusConfigItem, PaginationParams, PaginatedResponse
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
 * 通用类型定义
 */

// 状态配置项
export interface StatusConfigItem {
    label: string;
    color: string;
    bg: string;
    border?: string;
}

// 分页参数
export interface PaginationParams {
    page: number;
    pageSize: number;
    total?: number;
}

// 分页响应
export interface PaginatedResponse<T> {
    data: T[];
    total: number;
    page: number;
    pageSize: number;
}

// API 响应
export interface ApiResponse<T = unknown> {
    code: number;
    message: string;
    data: T;
}

// 排序参数
export interface SortParams {
    field: string;
    order: 'asc' | 'desc';
}

// 筛选参数
export interface FilterParams {
    [key: string]: string | number | boolean | string[] | number[] | null;
}

// 时间范围
export interface DateRange {
    start: string;
    end: string;
}

// 操作结果
export interface OperationResult {
    success: boolean;
    message: string;
}
