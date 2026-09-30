import { END_USER_MODE_LABELS, END_USER_STATUS_FILTERS, endUserDisplayName, type EndUserListItem, type EndUserMode, type EndUserState } from '@/types/endUser';

/** Mandatory messages are notices the identity cannot turn off; promo ones are marketing. */
export type PushPriority = 'mandatory' | 'promo';

export const PUSH_PRIORITY_LABELS: Record<PushPriority, string> = {
    mandatory: '通知',
    promo: '营销',
};

/** A filtered send takes the user list's statuses except the manual hold: held users cannot sign in. */
export type PushStatusFilter = '' | EndUserState;

export const PUSH_STATUS_FILTERS: ReadonlyArray<{ value: PushStatusFilter; label: string }> = END_USER_STATUS_FILTERS
    .filter(item => item.value !== 'held')
    .map(item => ({ value: item.value === 'all' ? '' : item.value as EndUserState, label: item.label }));

export const PUSH_MODE_FILTERS: ReadonlyArray<{ value: '' | EndUserMode; label: string }> = [
    { value: '', label: '全部方式' },
    ...(Object.keys(END_USER_MODE_LABELS) as EndUserMode[]).map(mode => ({ value: mode, label: END_USER_MODE_LABELS[mode] })),
];

/** What a send reached, or what a preview expects it to. */
export interface PushSendCounts {
    target_count: number;
    queued_count: number;
    skip_opt_out: number;
    skip_capped: number;
    skip_full: number;
    skip_held: number;
}

/** One owner send: to one identity (target) or to everyone a status and mode filter matched. */
export interface PushSend extends PushSendCounts {
    send_id: string;
    app_id: string;
    sender_account_id: string;
    // The console account that sent it; empty once that account is gone.
    sender_name?: string;
    priority: PushPriority;
    style_id: number;
    content: string;
    seen_count: number;
    created_at: string;
    end_user_id: string | null;
    filter: string;
    withdrawn_at: string | null;
    status: PushStatusFilter;
    mode: '' | EndUserMode;
    target?: EndUserListItem;
}

export function pushSkipTotal(counts: PushSendCounts): number {
    return counts.skip_opt_out + counts.skip_capped + counts.skip_full + counts.skip_held;
}

/** The skip reasons with their counts, in the order the page lists them. */
export function pushSkipReasons(counts: PushSendCounts): Array<{ key: string; label: string; count: number }> {
    return [
        { key: 'opt_out', label: '关了营销', count: counts.skip_opt_out },
        { key: 'capped', label: '24 小时内已收过营销', count: counts.skip_capped },
        { key: 'full', label: '挂满 20 条', count: counts.skip_full },
        { key: 'held', label: '人工冻结', count: counts.skip_held },
    ];
}

/** Who a send went to: the person's name, or the filter as "权益有效 · 账号", or the whole line. */
export function pushTargetText(send: PushSend): string {
    if (send.end_user_id) return send.target ? endUserDisplayName(send.target) : '已注销的用户';
    const parts: string[] = [];
    if (send.status) parts.push(PUSH_STATUS_FILTERS.find(item => item.value === send.status)?.label ?? send.status);
    if (send.mode) parts.push(END_USER_MODE_LABELS[send.mode] ?? send.mode);
    return parts.length > 0 ? parts.join(' · ') : '全部用户';
}

/** The scenes whose text an owner writes; the server writes those messages on its own. */
export type SceneKey = 'expiry_ahead' | 'freeze_ending';

export interface SceneText {
    text_id: string;
    app_id: string;
    scene: SceneKey;
    variant: string;
    enabled: boolean;
    style_id: number;
    content: string;
    updated_at: string;
}

export interface SceneDefinition {
    scene: SceneKey;
    title: string;
    rule: string;
    placeholders: readonly string[];
    example: string;
}

export const SCENE_DEFINITIONS: readonly SceneDefinition[] = [
    {
        scene: 'expiry_ahead',
        title: '到期前提醒',
        rule: '到期前 3 天生成',
        placeholders: ['{到期时间}', '{剩余天数}'],
        example: '你的时长将在 {到期时间} 到期，还剩 {剩余天数} 天，记得及时续费。',
    },
    {
        scene: 'freeze_ending',
        title: '冻结将满',
        rule: '恢复计时前 1 天生成',
        placeholders: ['{恢复计时时间}'],
        example: '暂停计时将在 {恢复计时时间} 结束，之后恢复计时；需要的话可以再次冻结。',
    },
];

/** The longest message body, matching the server's default limit. */
export const PUSH_CONTENT_MAX = 500;

function sampleMoment(daysAhead: number, now: Date): string {
    const moment = new Date(now.getTime() + daysAhead * 24 * 60 * 60 * 1000);
    const pad = (value: number) => String(value).padStart(2, '0');
    return `${moment.getFullYear()}-${pad(moment.getMonth() + 1)}-${pad(moment.getDate())} ${pad(moment.getHours())}:${pad(moment.getMinutes())}`;
}

/** Fills a scene text's placeholders with sample values, to show what goes out. */
export function renderSceneSample(scene: SceneKey, content: string, now = new Date()): string {
    const days = scene === 'expiry_ahead' ? 3 : 1;
    return content
        .split('{到期时间}').join(sampleMoment(days, now))
        .split('{恢复计时时间}').join(sampleMoment(days, now))
        .split('{剩余天数}').join(String(days));
}
