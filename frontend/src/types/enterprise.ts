import type { EndUserDeviceStatus } from '@/types/endUser';

/** What the console shows an organization as: enabled, enabled past its end date, or disabled. */
export type EnterpriseState = 'active' | 'expired' | 'disabled';

export type EnterpriseStatusFilter = 'all' | EnterpriseState;

export const ENTERPRISE_STATUS_FILTERS: ReadonlyArray<{ value: EnterpriseStatusFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'active', label: '启用中' },
    { value: 'expired', label: '已到期' },
    { value: 'disabled', label: '已停用' },
];

export const ENTERPRISE_STATE_LABELS: Record<EnterpriseState, string> = {
    active: '启用',
    expired: '已到期',
    disabled: '已停用',
};

export const ENTERPRISE_STATE_CLASSES: Record<EnterpriseState, string> = {
    active: 'bg-success/10 text-success',
    expired: 'bg-warning/10 text-warning',
    disabled: 'bg-muted text-muted-foreground',
};

/** An organization with where its seats stand. */
export interface Enterprise {
    organization_id: string;
    name: string;
    seat_cap: number;
    member_mode: string;
    status: 'active' | 'disabled';
    expired: boolean;
    expires_at: string | null;
    seats_in_use: number;
    listed: number;
    registered: number;
    chain_cap: number;
    created_at: string;
}

export function enterpriseState(enterprise: Pick<Enterprise, 'status' | 'expired'>): EnterpriseState {
    if (enterprise.status === 'disabled') return 'disabled';
    return enterprise.expired ? 'expired' : 'active';
}

/** The ways a shared credential signs in. */
export type SharedCredentialMode = 'account' | 'onecard' | 'hardkey';

export const SHARED_CREDENTIAL_MODE_LABELS: Record<SharedCredentialMode, string> = {
    account: '账号',
    onecard: '卡号',
    hardkey: '硬件狗',
};

/** One shared credential of an organization; a card has no name, its number is shown only once. */
export interface SharedCredential {
    end_user_id: string;
    mode: SharedCredentialMode;
    name: string;
    created_at: string;
    registered: number;
    online: number;
}

/** How the console names a shared credential, and what has to be typed back to erase it. */
export function sharedCredentialName(credential: { end_user_id: string; mode: string; name: string }): string {
    if (credential.name) return credential.name;
    return `共用卡号 · ${credential.end_user_id.slice(0, 8)}`;
}

export function sharedCredentialConfirm(credential: { end_user_id: string; name: string }): string {
    return credential.name || credential.end_user_id.slice(0, 8);
}

/** One machine registered under an organization: a live chain of one of its shared credentials. */
export interface EnterpriseDevice {
    chain_id: string;
    device_info: string;
    end_user_id: string;
    credential_mode: SharedCredentialMode;
    credential_name: string;
    registered_at: string;
    listed: boolean;
    status: EndUserDeviceStatus;
    ip?: string;
    location?: string;
    carrier?: string;
    last_heartbeat_at: string | null;
    session_expires_at: string | null;
}

export interface EnterpriseDevices {
    summary: Enterprise;
    items: EnterpriseDevice[];
}

export type SeatOutcome = 'granted' | 'unassigned' | 'pool_full';

export type SeatOutcomeFilter = 'all' | SeatOutcome;

export const SEAT_OUTCOME_FILTERS: ReadonlyArray<{ value: SeatOutcomeFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'granted', label: '准入' },
    { value: 'unassigned', label: '未上名单' },
    { value: 'pool_full', label: '席位已满' },
];

export const SEAT_OUTCOME_LABELS: Record<SeatOutcome, string> = {
    granted: '准入',
    unassigned: '未上名单',
    pool_full: '席位已满',
};

export const SEAT_OUTCOME_CLASSES: Record<SeatOutcome, string> = {
    granted: 'bg-success/10 text-success',
    unassigned: 'bg-warning/10 text-warning',
    pool_full: 'bg-warning/10 text-warning',
};

/** One row of the seat trail; repeated refusals of one machine merge into one row. */
export interface SeatLogRow {
    seat_log_id: string;
    outcome: SeatOutcome;
    repeat: number;
    occurred_at: string;
    last_at: string | null;
    chain_id: string | null;
    device_info: string;
    // Empty when the machine's credential has been erased.
    end_user_id: string;
    credential_mode: string;
    credential_name: string;
}

export interface SeatLogPage {
    total: number;
    items: SeatLogRow[];
}

/** An enterprise admin account as the owner sees it. */
export interface EnterpriseAdmin {
    id: string;
    username: string;
    status: 'enabled' | 'disabled';
    created_at: string;
    last_login_at: string | null;
}

/** The tabs of an organization's detail, in order. */
export type EnterpriseTab = 'credentials' | 'devices' | 'seats' | 'admins';

export const ENTERPRISE_TABS: readonly EnterpriseTab[] = ['credentials', 'devices', 'seats', 'admins'];

/** The seat counts in one line: in use, on the list, registered against the chain cap. */
export function enterpriseSeatSummary(enterprise: Enterprise, short = false): string {
    if (short) {
        return `在用 ${enterprise.seats_in_use}/${enterprise.seat_cap} · 名单 ${enterprise.listed} · 登记 ${enterprise.registered}/${enterprise.chain_cap}`;
    }
    return `席位 在用 ${enterprise.seats_in_use} / ${enterprise.seat_cap} · 名单 ${enterprise.listed} 台 · 已登记 ${enterprise.registered} / ${enterprise.chain_cap} 台`;
}

/** One business day of seat gate decisions; merged refusals count every time, on their first day. */
export interface SeatUsageDay {
    date: string;
    granted: number;
    unassigned: number;
    pool_full: number;
}

/** The seat panel: thirty days, oldest first, and where seats stand today. */
export interface SeatUsage {
    days: SeatUsageDay[];
    in_use: number;
    seat_cap: number;
    refused_today: number;
}

/** One place given on the list: who gave it, to which machine, and when it ended. */
export interface SeatTrailRow {
    grant_id: string;
    granted_at: string;
    revoked_at: string | null;
    granted_by: string;
    chain_id: string | null;
    device_info: string;
    end_user_id: string;
    credential_mode: string;
    credential_name: string;
}

/** One device chain an organization's credentials have held, live or not. */
export interface DeviceTrailRow {
    chain_id: string;
    device_info: string;
    end_user_id: string;
    credential_mode: string;
    credential_name: string;
    registered_at: string;
    revoked_at: string | null;
    expires_at: string;
}

/** One console operation on an organization, without the operator's address. */
export interface AdminTrailRow {
    log_id: string;
    created_at: string;
    operator_name: string;
    operator_role: string;
    action: string;
    detail: string;
}

/** A trail row's machine: device and credential, or a note when its credential is gone. */
export function trailMachine(row: { device_info: string; end_user_id: string; credential_mode: string; credential_name: string }): string {
    if (!row.end_user_id) return '已删除的设备';
    return `${row.device_info || '未上报设备'} · ${sharedCredentialName({ end_user_id: row.end_user_id, mode: row.credential_mode, name: row.credential_name })}`;
}
