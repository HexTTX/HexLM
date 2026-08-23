/******************************************************************************
 *  File: frontend/src/utils/errors.ts
 *  Description: Frontend module for errors, exporting getLoadErrorMessage, getErrorMessage, getErrorStatus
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

interface ErrorResponseData {
    error?: unknown;
    message?: unknown;
}

interface HttpErrorLike {
    status?: number;
    data?: ErrorResponseData | string;
    response?: {
        status?: number;
        statusText?: string;
        data?: ErrorResponseData | string;
    };
    request?: unknown;
    message?: unknown;
}

function isRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === 'object' && value !== null;
}

function isHttpErrorLike(error: unknown): error is HttpErrorLike {
    return isRecord(error) && ('response' in error || 'request' in error || 'message' in error || 'status' in error || 'data' in error);
}

function responseMessage(data: ErrorResponseData | string | undefined): string | undefined {
    if (typeof data === 'string' && data.trim()) {
        return data;
    }

    if (!isRecord(data)) {
        return undefined;
    }

    if (typeof data.error === 'string' && data.error.trim()) {
        return data.error;
    }

    if (typeof data.message === 'string' && data.message.trim()) {
        return data.message;
    }

    return undefined;
}

export function getLoadErrorMessage(resource: string): string {
    return `${resource}加载失败，请确认后端服务可用`;
}

export function getErrorMessage(error: unknown, fallback: string): string {
    if (typeof error === 'string' && error.trim()) {
        return error;
    }

    if (!isHttpErrorLike(error)) {
        return fallback;
    }

    return responseMessage(error.response?.data)
        || responseMessage(error.data)
        || (typeof error.message === 'string' && error.message.trim() ? error.message : fallback);
}

export function getErrorStatus(error: unknown): number | undefined {
    return isHttpErrorLike(error) ? error.response?.status ?? error.status : undefined;
}

export function formatHttpErrorResponse(error: unknown): string {
    if (!isHttpErrorLike(error)) {
        return JSON.stringify({
            error: '请求错误',
            message: getErrorMessage(error, '未知错误'),
        }, null, 2);
    }

    if (error.response) {
        return JSON.stringify({
            status: error.response.status,
            statusText: error.response.statusText,
            data: error.response.data,
        }, null, 2);
    }

    if (error.request) {
        return JSON.stringify({
            error: '网络错误',
            message: '无法连接到服务器，请检查后端服务是否运行',
        }, null, 2);
    }

    return JSON.stringify({
        error: '请求错误',
        message: getErrorMessage(error, '未知错误'),
    }, null, 2);
}
