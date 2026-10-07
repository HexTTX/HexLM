// Data hosting as the console sees it: the quota per person, the platform's bounds and who keeps
// what. File contents never reach the console.
import type { EndUserListItem } from '@/types/endUser';

export const MEGABYTE = 1024 * 1024;

export interface DataHostQuota {
    per_user_bytes: number;
    updated_at: string;
}

export interface DataHostLimits {
    max_file_bytes: number;
    max_user_bytes: number;
    max_user_objects: number;
    max_line_bytes: number;
}

export const DEFAULT_DATA_HOST_LIMITS: DataHostLimits = {
    max_file_bytes: 10 * MEGABYTE,
    max_user_bytes: 50 * MEGABYTE,
    max_user_objects: 100,
    max_line_bytes: 2048 * MEGABYTE,
};

export interface DataHostUsage {
    end_user_id: string;
    // Missing when the identity is gone but its files are still being cleaned up.
    user: EndUserListItem | null;
    used_bytes: number;
    object_count: number;
    last_uploaded_at: string;
}

export interface DataHostOverview {
    // Null while the line takes no uploads.
    config: DataHostQuota | null;
    limits: DataHostLimits;
    used_bytes: number;
    object_count: number;
    user_count: number;
    users: DataHostUsage[];
}

export interface DataHostObject {
    object_id: string;
    app_id: string;
    end_user_id: string;
    key: string;
    size_bytes: number;
    uploaded_at: string;
}

// formatHostedBytes writes a size the way the page counts against quotas: one decimal at most.
export function formatHostedBytes(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    const units = ['KB', 'MB', 'GB', 'TB'];
    let value = bytes / 1024;
    let unit = 0;
    while (value >= 1024 && unit < units.length - 1) {
        value /= 1024;
        unit++;
    }
    const rounded = Math.round(value * 10) / 10;
    return `${Number.isInteger(rounded) ? rounded : rounded.toFixed(1)} ${units[unit]}`;
}

// usageShare is how full a quota is, from 0 to 1.
export function usageShare(used: number, quota: number): number {
    if (quota <= 0) return 0;
    return Math.min(used / quota, 1);
}
