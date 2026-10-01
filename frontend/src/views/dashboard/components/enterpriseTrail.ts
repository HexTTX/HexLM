import type { AdminTrailRow, DeviceTrailRow, SeatTrailRow } from '@/types/enterprise';
import { formatDateTime } from '@/utils/formatters';

// Month and day, and the time when asked; the year only shows when it is not this year's.
function monthDay(value: string, withTime = false): string {
    const text = formatDateTime(value, withTime ? 'datetime' : 'date');
    return text.startsWith(`${new Date().getFullYear()}-`) ? text.slice(5) : text;
}

/** A seat trail row's second line: when and by whom the place was given, and when it ended. */
export function seatTrailMeta(row: SeatTrailRow): string {
    const given = `${monthDay(row.granted_at, true)} 由 ${row.granted_by || '已删除的账号'} 加入`;
    return row.revoked_at ? `${given} · ${monthDay(row.revoked_at)} 收回` : given;
}

/** A device trail row's second line: when the chain registered and how it stands now. */
export function deviceTrailMeta(row: DeviceTrailRow, now = Date.now()): string {
    const registered = `登记 ${monthDay(row.registered_at, true)}`;
    if (row.revoked_at) return `${registered} · 作废 ${monthDay(row.revoked_at)}`;
    if (Date.parse(row.expires_at) <= now) return `${registered} · 到期 ${monthDay(row.expires_at)}`;
    return `${registered} · 在用`;
}

/** An admin trail row's second line: when and by whom. */
export function adminTrailMeta(row: AdminTrailRow): string {
    return `${monthDay(row.created_at, true)} · ${row.operator_name || '已删除的账号'}`;
}
