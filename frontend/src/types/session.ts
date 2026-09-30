import type { EndUserListItem } from '@/types/endUser';

/** A session is online while it heartbeats; one that stopped has lost contact until it expires. */
export type SessionStatus = 'online' | 'lost';

export const SESSION_STATUS_LABELS: Record<SessionStatus, string> = {
    online: '在线',
    lost: '失联',
};

export const SESSION_STATUS_CLASSES: Record<SessionStatus, string> = {
    online: 'bg-success/10 text-success',
    lost: 'bg-warning/10 text-warning',
};

export type SessionIdentity = Pick<EndUserListItem, 'id' | 'mode' | 'user_name' | 'email_masked' | 'phone_masked' | 'dog_serial'>;

/** One row of the session monitor: one session, that is one device of an identity. */
export interface AdminSession {
    id: string;
    app_id: string;
    user: SessionIdentity;
    version_id: string;
    version_number: string;
    device_id: string;
    device_info: string;
    ip: string;
    location: string;
    carrier: string;
    status: SessionStatus;
    last_heartbeat_at: string;
    expires_at: string;
    created_at: string;
}

export interface AdminSessionPage {
    total: number;
    online_users: number;
    items: AdminSession[];
}

/** What the console calls a device: what the terminal reported, if anything. */
export function sessionDeviceLabel(session: Pick<AdminSession, 'device_info'>): string {
    return session.device_info || '未上报设备';
}

/** The version a session runs, by number when the version still exists. */
export function sessionVersionLabel(session: Pick<AdminSession, 'version_number' | 'version_id'>): string {
    return session.version_number || session.version_id || '—';
}

/** The hint on a lost session: how long its heartbeat has been silent and when it expires. */
export function lostSessionHint(session: Pick<AdminSession, 'last_heartbeat_at' | 'expires_at'>, now = Date.now()): string {
    const silent = Math.max(0, Math.floor((now - Date.parse(session.last_heartbeat_at)) / 60000));
    const left = Math.max(0, Math.ceil((Date.parse(session.expires_at) - now) / 60000));
    return `心跳停了 ${silent} 分钟，约 ${left} 分钟后过期`;
}
