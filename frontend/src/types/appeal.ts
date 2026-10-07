import type { EndUserListItem } from '@/types/endUser';

/** Where an appeal stands; it follows from which of its three steps have a time. */
export type AppealStage = 'accept' | 'resolve' | 'reply' | 'done';

export type AppealVerdict = 'approved' | 'rejected';

/** One row of the appeal list (`GET /license/appeals`). */
export interface AppealView {
    code: string;
    app_id: string;
    // Null once the identity was erased.
    user: EndUserListItem | null;
    // The enforcement appealed against.
    action: string;
    record_at: string | null;
    reason: string;
    submitted_at: string;
    stage: AppealStage;
    verdict: AppealVerdict | '';
}

/** One signal the enforcement was judged on, as of the enforcement. */
export interface AppealSignal {
    signal_id: string;
    type: string;
    occurred_at: string;
    deducted: number;
    overturned: boolean;
}

/** The appeal dialog (`GET /license/appeals/:code`). */
export interface AppealDetail extends AppealView {
    score_then: number;
    signals: AppealSignal[];
    accepted_at: string | null;
    accepted_by: string;
    resolved_at: string | null;
    resolved_by: string;
    replied_at: string | null;
    replied_by: string;
}

export interface AppealListResponse {
    items: AppealView[];
    total: number;
}

export const APPEAL_PAGE_SIZE = 20;

/** The list's stage tabs; every label is four characters (FD 11.10). */
export const APPEAL_STAGES: ReadonlyArray<{ value: AppealStage; label: string }> = [
    { value: 'accept', label: '等待受理' },
    { value: 'resolve', label: '等待裁决' },
    { value: 'reply', label: '等待回复' },
    { value: 'done', label: '办结归档' },
];

export const APPEAL_STAGE_LABELS: Record<AppealStage, string> = {
    accept: '等待受理',
    resolve: '等待裁决',
    reply: '等待回复',
    done: '已办结',
};

export const APPEAL_VERDICT_LABELS: Record<AppealVerdict, string> = {
    approved: '通过',
    rejected: '驳回',
};

/** The scored risk signals, by type. */
export const RISK_SIGNAL_LABELS: Record<string, string> = {
    concurrent_device: '并发设备',
    req_pattern: '请求节律',
    geo_jump: '异地跳变',
    link_density: '关联密度',
    payment_risk: '付款风险',
    fail_streak: '连击失败',
    pin_mismatch: '证书不符',
};

/** Where an appeals portal points: the owner's console, or an agent's, who only accepts and replies. */
export interface AppealPortal {
    apiBase: string;
    resolve: boolean;
    usersPath: string;
}

export const OWNER_APPEAL_PORTAL: AppealPortal = Object.freeze({ apiBase: '/license/appeals', resolve: true, usersPath: '/license/users' });
export const AGENT_APPEAL_PORTAL: AppealPortal = Object.freeze({ apiBase: '/agent/license/appeals', resolve: false, usersPath: '/agent-portal/users' });
