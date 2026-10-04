// Agent grades (FD 三十四): where each agent stands this month, the ladder he climbs and the
// periods written when each month was over.
import type { AgentKind, AgentRateStep, AgentStatus } from './agent';
import { formatFen } from './pricing';

/** Where an agent stands now (`GET /agents/grades`, the current part of `GET /agent/grade`). */
export interface AgentGrade {
    agent_id: string;
    name: string;
    kind: AgentKind;
    status: AgentStatus;
    grade: number; // From 1; 0 without a ladder
    rate_bps: number;
    steps: number;
    net_minor: number; // This month so far, his downlines included
    own_minor: number;
    next_threshold_minor: number | null;
    keep_minor: number | null;
    low_streak: number;
    zero_streak: number;
    graded_period: string | null;
}

export interface AgentGradeList {
    items: AgentGrade[];
    period_start: string;
    zero_streak_limit: number;
}

/** One month of one agent, written when the month was over. */
export interface AgentPeriod {
    period_id: string;
    agent_id: string;
    currency: string;
    net_gmv_minor: number;
    grade: number;
    next_rate_bps: number;
    low_streak: number;
    zero_streak: number;
    period_start: string;
    created_at: string;
}

export interface AgentPeriodListResponse {
    items: AgentPeriod[];
}

/** An agent's own grade page (`GET /agent/grade`). */
export interface AgentGradeCard {
    current: AgentGrade;
    downline_minor: number;
    ladder: AgentRateStep[];
    periods: AgentPeriod[];
    period_start: string;
    zero_streak_limit: number;
}

// gradeKeepPeriods is how many months under the keep line take a grade down.
export const GRADE_KEEP_PERIODS = 2;

// A rate in basis points as a percentage: 800 is 8%, 825 is 8.25%.
export function ratePercent(bps: number): string {
    return `${Number((bps / 100).toFixed(2))}%`;
}

// The grade badge: 第 2 档 · 8%, or that there is no ladder.
export function gradeWords(item: Pick<AgentGrade, 'grade' | 'rate_bps' | 'steps'>): string {
    if (item.steps === 0 || item.grade === 0) return '未设阶梯';
    return `第 ${item.grade} 档 · ${ratePercent(item.rate_bps)}`;
}

// A signed amount: a month with more refunds than sales is written −¥1.50.
export function netFen(minor: number): string {
    return minor < 0 ? `−${formatFen(-minor)}` : formatFen(minor);
}

// How far this month's net is from the next threshold.
export function nextWords(item: Pick<AgentGrade, 'grade' | 'steps' | 'net_minor' | 'next_threshold_minor'>): string {
    if (item.steps === 0) return '';
    if (item.next_threshold_minor === null) return '已是最高档';
    const gap = item.next_threshold_minor - item.net_minor;
    return gap <= 0 ? `本期已够第 ${item.grade + 1} 档` : `离下一档还差 ${formatFen(gap)}`;
}

// How far this month's net is from the keep line, or how far under it; empty without one.
export function keepWords(item: Pick<AgentGrade, 'net_minor' | 'keep_minor'>): { words: string; under: boolean } | null {
    if (item.keep_minor === null) return null;
    const gap = item.keep_minor - item.net_minor;
    return gap > 0 ? { words: `低于保级线 ${formatFen(gap)}`, under: true } : { words: '已过保级线', under: false };
}

// A period's month: 2026 年 9 月.
export function periodMonth(periodStart: string): string {
    const date = new Date(periodStart);
    return `${date.getFullYear()} 年 ${date.getMonth() + 1} 月`;
}

// How a period moved the grade from the one before it: up, down or not at all.
export function periodMove(periods: AgentPeriod[], index: number): 'up' | 'down' | '' {
    const before = periods[index + 1];
    const period = periods[index];
    if (!before || !period || before.grade === 0 || period.grade === 0) return '';
    if (period.grade > before.grade) return 'up';
    if (period.grade < before.grade) return 'down';
    return '';
}
