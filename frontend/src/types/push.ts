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
export type SceneKey = 'expiry_ahead' | 'freeze_ending' | 'enforce_notice' | 'appeal_result';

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

/** One of the texts of a scene that keeps a text per case, such as the appeal result per verdict. */
export interface SceneVariant {
    value: string;
    label: string;
    example: string;
    defaultText: string;
}

export interface SceneDefinition {
    scene: SceneKey;
    /** Set on a scene with a text per case; it must be said, and each case falls back to its own sentence. */
    variants?: readonly SceneVariant[];
    title: string;
    rule: string;
    /** The rule in words short enough for one line on a phone. */
    ruleShort: string;
    placeholders: readonly string[];
    example: string;
    /**
     * Set on scenes that must be said: they are always on and, without the owner's words, send this
     * neutral sentence. Marketing scenes leave it out and send nothing until written and turned on.
     */
    defaultText?: string;
}

export const SCENE_DEFINITIONS: readonly SceneDefinition[] = [
    {
        scene: 'expiry_ahead',
        title: '到期前提醒',
        rule: '营销类：本人关了营销收不到，每人每天至多 1 条，同一场景 7 天内不重复；到期前 3 天生成',
        ruleShort: '营销类，到期前 3 天生成',
        placeholders: ['{到期时间}', '{剩余天数}'],
        example: '你的时长将在 {到期时间} 到期，还剩 {剩余天数} 天，记得及时续费。',
    },
    {
        scene: 'freeze_ending',
        title: '冻结将满',
        rule: '营销类：本人关了营销收不到，每人每天至多 1 条，同一场景 7 天内不重复；恢复计时前 1 天生成',
        ruleShort: '营销类，恢复计时前 1 天生成',
        placeholders: ['{恢复计时时间}'],
        example: '暂停计时将在 {恢复计时时间} 结束，之后恢复计时；需要的话可以再次冻结。',
    },
    {
        scene: 'enforce_notice',
        title: '处置通知',
        rule: '风控处置生效时发给本人，处置结束即撤回',
        ruleShort: '风控处置时发给本人，结束即撤回',
        placeholders: ['{到期时间}', '{处置}'],
        example: '检测到异常使用，{到期时间} 之前账号{处置}，到期后自动恢复。',
        defaultText: '检测到异常使用，账号暂时{处置}，到期后自动恢复。',
    },
    {
        scene: 'appeal_result',
        title: '申诉结果',
        rule: '裁决后点了发送结果时发给本人，通过与驳回各一句',
        ruleShort: '发送申诉结果时发给本人',
        placeholders: ['{申诉号}'],
        example: '',
        variants: [
            { value: 'approved', label: '通过', example: '你的申诉 {申诉号} 已通过，相关限制已解除。', defaultText: '你的申诉已通过，相关限制已解除。' },
            { value: 'rejected', label: '驳回', example: '你的申诉 {申诉号} 未通过，原处置保持不变。', defaultText: '你的申诉未通过，原处置保持不变。' },
        ],
    },
];

/** The longest message body, matching the server's default limit. */
export const PUSH_CONTENT_MAX = 500;

function sampleMoment(daysAhead: number, now: Date): string {
    const moment = new Date(now.getTime() + daysAhead * 24 * 60 * 60 * 1000);
    const pad = (value: number) => String(value).padStart(2, '0');
    return `${moment.getFullYear()}-${pad(moment.getMonth() + 1)}-${pad(moment.getDate())} ${pad(moment.getHours())}:${pad(moment.getMinutes())}`;
}

/**
 * Fills a scene text's placeholders with sample values, to show what goes out: an expiry three days
 * out, and a day out for the end of a freeze or of a device restriction.
 */
export function renderSceneSample(scene: SceneKey, content: string, now = new Date()): string {
    const days = scene === 'expiry_ahead' ? 3 : 1;
    return content
        .split('{到期时间}').join(sampleMoment(days, now))
        .split('{恢复计时时间}').join(sampleMoment(days, now))
        .split('{剩余天数}').join(String(days))
        .split('{处置}').join('不能免费更换新设备')
        .split('{申诉号}').join('A7K2M9QX');
}
