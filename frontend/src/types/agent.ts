// Agents as the owner keeps them (FD 三十一): a kind, an upline at most three levels deep, a rate
// ladder and, for a wholesaler, wholesale terms; plus the owner's agent program.
import { fenToYuanText, parseCount, parseYuanToFen } from './pricing';

export type AgentStatus = 'active' | 'inactive' | 'pending';

export type AgentKind = 'Promoter' | 'Wholesaler';

// What the owner lets an agent do for him (capability names).
export type AgentGrant = 'UserPwdReset' | 'DogSwap' | 'OAuthUnbind' | 'AppealIntake';

// The grant switches in the order the edit dialog shows them.
export const AGENT_GRANT_OPTIONS: ReadonlyArray<{ value: AgentGrant; label: string }> = [
    { value: 'UserPwdReset', label: '重置口令' },
    { value: 'DogSwap', label: '挂失补发' },
    { value: 'OAuthUnbind', label: '解绑第三方' },
    { value: 'AppealIntake', label: '受理申诉' },
];

// One tier of a rate ladder: amounts in fen, the rate in basis points.
export interface AgentRateStep {
    threshold_minor: number;
    rate_bps: number;
    keep_minor: number;
}

// A line the agent has a current store link on.
export interface AgentLinkLine {
    app_id: string;
    name: string;
}

export interface Agent {
    id: string;
    name: string;
    contact: string;
    phone: string;
    email: string;
    username: string;
    status: AgentStatus;
    kind: AgentKind;
    // Empty when he hangs directly under the owner.
    parent_agent_id: string | null;
    parent_name: string;
    child_count: number;
    rate_ladder: AgentRateStep[];
    // What a wholesaler pays of the list price, 8000 being 80%; empty means no wholesale order.
    wholesale_discount_bps: number | null;
    wholesale_min_qty: number | null;
    link_lines: AgentLinkLine[];
    authorized_apps: string[];
    granted_cfg: AgentGrant[];
    remark: string;
    last_active_at: string | null;
    created_at: string;
    updated_at: string;
}

export interface AgentListResponse {
    items: Agent[];
    total: number;
}

export interface AgentProgram {
    renew_window_days: number;
    zero_streak_limit: number;
}

export interface AgentTermsPayload {
    rate_ladder: AgentRateStep[];
    wholesale_discount_bps: number | null;
    wholesale_min_qty: number | null;
}

export interface AgentSavePayload {
    name: string;
    contact: string;
    phone: string;
    email: string;
    username: string;
    password: string;
    status: AgentStatus;
    kind: AgentKind;
    parent_agent_id: string;
    terms: AgentTermsPayload;
    authorized_apps: string[];
    granted_cfg: AgentGrant[];
}

export const AGENT_CHAIN_MAX_DEPTH = 3;
export const AGENT_LADDER_MAX_STEPS = 5;
export const AGENT_RENEW_WINDOW_MAX = 365;
export const AGENT_ZERO_STREAK_MAX = 12;
export const AGENT_WHOLESALE_MIN_QTY_MAX = 100_000;
export const AGENT_NAME_MAX = 64;
// A ladder line caps at one hundred million yuan, as the server does.
const AGENT_LADDER_AMOUNT_MAX = 10_000_000_000;

export const AGENT_KIND_LABELS: Record<AgentKind, string> = {
    Promoter: '推广型',
    Wholesaler: '批发型',
};

export type AgentKindFilter = 'all' | AgentKind;
export const AGENT_KIND_FILTERS: ReadonlyArray<{ value: AgentKindFilter; label: string }> = [
    { value: 'all', label: '全部' },
    { value: 'Promoter', label: '推广型' },
    { value: 'Wholesaler', label: '批发型' },
];

export const AGENT_STATUS_LABELS: Record<AgentStatus, string> = {
    active: '正常',
    inactive: '停用',
    pending: '待审核',
};

export type AgentStatusFilter = 'all' | AgentStatus;
export const AGENT_STATUS_FILTERS: ReadonlyArray<{ value: AgentStatusFilter; label: string }> = [
    { value: 'all', label: '全部状态' },
    { value: 'active', label: '正常' },
    { value: 'inactive', label: '停用' },
    { value: 'pending', label: '待审核' },
];

// Badge tones: a working agent is green, one waiting for review warns, a stopped one is outlined.
export const AGENT_STATUS_CLASSES: Record<AgentStatus, string> = {
    active: 'border-transparent bg-success/10 text-success',
    pending: 'border-transparent bg-warning/10 text-warning',
    inactive: 'border-border/70 bg-transparent font-normal text-muted-foreground',
};

// bpsText writes basis points as a percentage number without trailing zeros: 1250 is "12.5".
export function bpsText(bps: number): string {
    const fraction = bps % 100;
    if (fraction === 0) return String(bps / 100);
    return `${Math.floor(bps / 100)}.${String(fraction).padStart(2, '0').replace(/0$/, '')}`;
}

// parsePercentToBps reads a percentage with at most two decimals, from 0 to 100.
export function parsePercentToBps(text: string): number | null {
    const match = /^(\d+)(?:\.(\d{1,2}))?$/.exec(text.trim());
    if (!match) return null;
    const bps = Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'));
    return Number.isSafeInteger(bps) && bps <= 10000 ? bps : null;
}

// ladderSummary sums a ladder up for a row: "3 档 · 5%–12%".
export function ladderSummary(ladder: AgentRateStep[]): string {
    if (ladder.length === 0) return '未设阶梯';
    const first = `${bpsText(ladder[0]!.rate_bps)}%`;
    if (ladder.length === 1) return `1 档 · ${first}`;
    return `${ladder.length} 档 · ${first}–${bpsText(ladder[ladder.length - 1]!.rate_bps)}%`;
}

const CHINESE_DIGITS = ['零', '一', '二', '三', '四', '五', '六', '七', '八', '九'];

// wholesaleDiscountWords reads a discount the way it is said: 8000 is 八折, 8500 八五折.
export function wholesaleDiscountWords(bps: number): string {
    if (bps >= 10000) return '原价';
    if (bps >= 1000 && bps % 100 === 0) {
        const tenths = bps / 100;
        const ones = tenths % 10;
        return `${CHINESE_DIGITS[Math.floor(tenths / 10)]}${ones === 0 ? '' : CHINESE_DIGITS[ones]}折`;
    }
    return `${(bps / 1000).toString()}折`;
}

// wholesaleSummary sums a wholesaler's terms up for a row: "批发八折 · 起订 10 张".
export function wholesaleSummary(agent: Pick<Agent, 'wholesale_discount_bps' | 'wholesale_min_qty'>): string {
    if (agent.wholesale_discount_bps === null) return '未设批发折扣';
    const words = `批发${wholesaleDiscountWords(agent.wholesale_discount_bps)}`;
    return agent.wholesale_min_qty === null ? words : `${words} · 起订 ${agent.wholesale_min_qty} 张`;
}

// agentDepth is how many levels below the owner an agent sits, one for a direct agent.
export function agentDepth(agents: Agent[], id: string): number {
    const byId = new Map(agents.map(agent => [agent.id, agent]));
    let depth = 0;
    let current: string | null = id;
    while (current && depth <= AGENT_CHAIN_MAX_DEPTH + 1) {
        depth += 1;
        current = byId.get(current)?.parent_agent_id ?? null;
    }
    return depth;
}

// agentDownline lists every agent below the given one.
export function agentDownline(agents: Agent[], id: string): Set<string> {
    const below = new Set<string>();
    let frontier = [id];
    while (frontier.length > 0) {
        const next = agents.filter(agent => agent.parent_agent_id !== null && frontier.includes(agent.parent_agent_id) && !below.has(agent.id)).map(agent => agent.id);
        next.forEach(child => below.add(child));
        frontier = next;
    }
    return below;
}

// agentBranchHeight is how many levels an agent's own branch spans, himself included.
export function agentBranchHeight(agents: Agent[], id: string): number {
    let height = 1;
    let frontier = [id];
    while (frontier.length > 0 && height <= AGENT_CHAIN_MAX_DEPTH + 1) {
        frontier = agents.filter(agent => agent.parent_agent_id !== null && frontier.includes(agent.parent_agent_id)).map(agent => agent.id);
        if (frontier.length > 0) height += 1;
    }
    return height;
}

export interface AgentUplineOption {
    id: string;
    name: string;
    // Hanging under him would make the chain deeper than three levels.
    full: boolean;
}

// agentUplineOptions lists who an agent may hang under: the owner's other agents, leaving out the
// agent himself and his downline. A new agent passes no id.
export function agentUplineOptions(agents: Agent[], id: string | null): AgentUplineOption[] {
    const below = id ? agentDownline(agents, id) : new Set<string>();
    const height = id ? agentBranchHeight(agents, id) : 1;
    return agents
        .filter(agent => agent.id !== id && !below.has(agent.id))
        .map(agent => ({ id: agent.id, name: agent.name, full: agentDepth(agents, agent.id) + height > AGENT_CHAIN_MAX_DEPTH }));
}

// One ladder row as the edit dialog holds it: yuan and percent typed as text.
export interface AgentLadderDraft {
    threshold: string;
    rate: string;
    keep: string;
}

export function ladderToDraft(ladder: AgentRateStep[]): AgentLadderDraft[] {
    return ladder.map((step, index) => ({
        threshold: index === 0 ? '0' : fenToYuanText(step.threshold_minor),
        rate: bpsText(step.rate_bps),
        keep: index === 0 ? '' : fenToYuanText(step.keep_minor),
    }));
}

function ladderAmount(text: string): number | null {
    const fen = parseYuanToFen(text);
    return fen !== null && fen <= AGENT_LADDER_AMOUNT_MAX ? fen : null;
}

// checkLadderDraft reads the rows the way the server checks them: the
// first tier starts at zero without a keep line, thresholds and rates rise tier by tier, and each
// later keep line is above zero and not above its own threshold. It answers the ladder, or one
// warning per row, empty for a row that is fine.
export function checkLadderDraft(rows: AgentLadderDraft[]): { ladder: AgentRateStep[] | null; errors: string[] } {
    const errors = rows.map(() => '');
    // One slot per row, empty where the row cannot be read, so each row meets its own predecessor.
    const steps: Array<AgentRateStep | null> = [];
    rows.forEach((row, index) => {
        const rate = parsePercentToBps(row.rate);
        if (index === 0) {
            if (rate === null) errors[index] = '费率填 0 到 100，最多两位小数';
            steps.push(rate === null ? null : { threshold_minor: 0, rate_bps: rate, keep_minor: 0 });
            return;
        }
        const threshold = ladderAmount(row.threshold);
        const keep = ladderAmount(row.keep);
        const previous = steps[index - 1];
        if (threshold === null) errors[index] = '门槛填元，最多两位小数';
        else if (rate === null) errors[index] = '费率填 0 到 100，最多两位小数';
        else if (previous && threshold <= previous.threshold_minor) errors[index] = '门槛要高于上一档';
        else if (previous && rate <= previous.rate_bps) errors[index] = '费率要高于上一档';
        else if (keep === null || keep <= 0 || keep > threshold) errors[index] = '保级线要高于零、不高于本档门槛';
        steps.push(threshold === null || rate === null ? null : { threshold_minor: threshold, rate_bps: rate, keep_minor: keep ?? 0 });
    });
    const ladder = steps.filter((step): step is AgentRateStep => step !== null);
    return { ladder: errors.some(Boolean) ? null : ladder, errors };
}

// parseWholesaleDiscount reads the share of the list price a wholesaler pays, 1% to 100%; empty is
// no discount set.
export function parseWholesaleDiscount(text: string): { bps: number | null; valid: boolean } {
    if (text.trim() === '') return { bps: null, valid: true };
    const bps = parsePercentToBps(text);
    return bps !== null && bps >= 100 ? { bps, valid: true } : { bps: null, valid: false };
}

// parseWholesaleMinQty reads the least cards a wholesale order takes; empty is no minimum.
export function parseWholesaleMinQty(text: string): { qty: number | null; valid: boolean } {
    if (text.trim() === '') return { qty: null, valid: true };
    const qty = parseCount(text, AGENT_WHOLESALE_MIN_QTY_MAX);
    return qty !== null ? { qty, valid: true } : { qty: null, valid: false };
}
