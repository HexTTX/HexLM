import { formatMinutes } from '@/types/cardBatch';

// The price list of a line: one row per sellable item, keyed by item type, item code and edition.
// Rows change at once; purchases already made keep the amount and the grant they were sold with.

export type PriceItemType = 'TIME' | 'COIN' | 'ReBind' | 'Freeze' | 'FeatCode' | 'BizAd' | 'SeatPack';

export type PriceChannel = 'Store' | 'InApp' | 'Direct' | 'Wholesale';

export interface PriceRow {
    price_id: string;
    item_type: string;
    item_code: string;  // e.g. Mont, Time-Cstm:90, King:1000, ReBind:10, Freeze:15, Feat:export_pdf, Seat:365
    edition_id: string;  // Empty when the row sells to every edition
    amount_minor: number;  // Unit: fen
    currency: string;
    channels: string[];  // Empty when the row is not on sale anywhere
    updated_at: string;
}

// A sale edition a TIME or COIN row may be tied to; beta editions are never sold.
export interface PriceEdition {
    edition_id: string;
    code: string;
    name: string;
    rank: number;
}

export interface PriceListResponse {
    items: PriceRow[];
    max_rows: number;
    billing_mode: 'time' | 'points';
    item_types: string[];  // The types a new row may use, in display order
    editions: PriceEdition[];
    feat_codes: string[];
}

export interface TierFeaturesResponse {
    tiers: Record<string, string[]>;
    feat_codes: string[];
    max_codes_per_tier: number;
}

export const PRICE_LIST_MAX_ROWS = 100;
export const PRICE_AMOUNT_MAX_MINOR = 100_000_000;
export const PRICE_CUSTOM_MINUTES_MAX = 5_256_000;
export const PRICE_COINS_MAX = 1_000_000_000;
export const PRICE_REBIND_MAX = 100;
export const PRICE_FREEZE_DAYS_MAX = 365;
export const PRICE_AD_DAYS_MAX = 3650;
export const PRICE_SEAT_DAYS_MAX = 3650;
export const TIER_FEATURES_MAX = 20;

export const PRICE_ITEM_TYPE_LABELS: Record<PriceItemType, string> = {
    TIME: '时长',
    COIN: '点数',
    ReBind: '换机码',
    Freeze: '冻结',
    FeatCode: '功能买断',
    BizAd: '企业广告',
    SeatPack: '席位包',
};

// What a line may sell when the server has not said; mirrors its own rule. A line that takes
// enterprises also sells seat packs, which the server adds on its own.
export const DEFAULT_PRICE_ITEM_TYPES: Record<'time' | 'points', PriceItemType[]> = {
    time: ['TIME', 'ReBind', 'Freeze', 'FeatCode', 'BizAd'],
    points: ['COIN', 'ReBind', 'FeatCode', 'BizAd'],
};

// Ads and seat packs are booked on console orders only (decisions AdItemCode, SeatPeriodRows).
export const AD_PRICE_CHANNELS: PriceChannel[] = ['Direct'];

// Whether rows of this type sell on console orders only.
export function priceTypeDirectOnly(itemType: string): boolean {
    return itemType === 'BizAd' || itemType === 'SeatPack';
}

// The sale entries a row of this type may use.
export function priceChannelsFor(itemType: string): PriceChannel[] {
    return priceTypeDirectOnly(itemType) ? [...AD_PRICE_CHANNELS] : PRICE_CHANNELS.map(channel => channel.value);
}

// Sale entries in the order the server keeps them; the badge wording is the short one.
export const PRICE_CHANNELS: ReadonlyArray<{ value: PriceChannel; badge: string; label: string }> = [
    { value: 'Store', badge: '网店', label: '网店' },
    { value: 'InApp', badge: '端内', label: '端内' },
    { value: 'Direct', badge: '开单', label: '后台开单' },
    { value: 'Wholesale', badge: '批发', label: '批发' },
];

export const DEFAULT_PRICE_CHANNELS: PriceChannel[] = ['Store', 'InApp'];

export const TIME_CUSTOM_TIER = 'Time-Cstm';
export const TIME_LIFE_TIER = 'Life';
export const COIN_CUSTOM_TIER = 'Coin-Cstm';

// The seven TIME tiers in the order the tier feature dialog lists them.
export const TIME_TIERS: readonly string[] = [TIME_CUSTOM_TIER, 'Days', 'Week', 'Mont', 'Seas', 'Year', TIME_LIFE_TIER];

// The TIME tiers in the order the price form offers them, custom last.
export const PRICE_TIME_TIERS: readonly string[] = ['Days', 'Week', 'Mont', 'Seas', 'Year', TIME_LIFE_TIER, TIME_CUSTOM_TIER];

export const TIME_TIER_NAMES: Record<string, string> = {
    [TIME_CUSTOM_TIER]: '自定',
    Days: '天卡',
    Week: '周卡',
    Mont: '月卡',
    Seas: '季卡',
    Year: '年卡',
    [TIME_LIFE_TIER]: '永久',
};

// Length of each fixed TIME tier in minutes; Life has no length and sorts after all of them.
export const TIME_TIER_MINUTES: Record<string, number> = {
    Days: 1440,
    Week: 10080,
    Mont: 43200,
    Seas: 129600,
    Year: 525600,
};

// COIN tiers in the order the price form offers them.
export const COIN_TIERS: readonly string[] = [COIN_CUSTOM_TIER, 'King', 'Star', 'Diam', 'Plat', 'Gold', 'Silv'];

export const COIN_TIER_NAMES: Record<string, string> = {
    [COIN_CUSTOM_TIER]: '自定',
    King: '王者',
    Star: '星耀',
    Diam: '钻石',
    Plat: '铂金',
    Gold: '黄金',
    Silv: '白银',
};

// The shape of a feature code, the same everywhere a line names one.
const FEAT_CODE_PATTERN = /^[a-z][a-z0-9_-]{0,31}$/;

export function featCodeValid(code: string): boolean {
    return FEAT_CODE_PATTERN.test(code);
}

// What a row grants, in words and as a sort key within its type.
export interface PriceGrant {
    words: string;
    amount: number;  // Minutes, coins, codes or days; Infinity for permanent time
    text: string;  // Tie-breaking text, the feature code for FeatCode rows
}

function wholeNumber(text: string | undefined): number | null {
    if (text === undefined || !/^\d+$/.test(text)) return null;
    const value = Number(text);
    return Number.isSafeInteger(value) && value > 0 ? value : null;
}

// priceGrant reads an item code the way the server writes it; codes it cannot read show raw and
// sort last in their group.
export function priceGrant(itemType: string, itemCode: string): PriceGrant {
    const colon = itemCode.indexOf(':');
    const hasAmount = colon >= 0;
    const name = hasAmount ? itemCode.slice(0, colon) : itemCode;
    const amountText = hasAmount ? itemCode.slice(colon + 1) : undefined;
    const raw: PriceGrant = { words: itemCode, amount: Number.POSITIVE_INFINITY, text: itemCode };
    switch (itemType) {
        case 'TIME': {
            if (name === TIME_LIFE_TIER && !hasAmount) return { words: TIME_TIER_NAMES[TIME_LIFE_TIER] ?? '永久', amount: Number.POSITIVE_INFINITY, text: '' };
            if (name === TIME_CUSTOM_TIER) {
                const minutes = wholeNumber(amountText);
                return minutes ? { words: `${TIME_TIER_NAMES[TIME_CUSTOM_TIER]} · ${formatMinutes(minutes)}`, amount: minutes, text: itemCode } : raw;
            }
            const minutes = TIME_TIER_MINUTES[name];
            return minutes && !hasAmount ? { words: `${TIME_TIER_NAMES[name]} · ${formatMinutes(minutes)}`, amount: minutes, text: itemCode } : raw;
        }
        case 'COIN': {
            const coins = wholeNumber(amountText);
            return COIN_TIER_NAMES[name] && coins ? { words: `${COIN_TIER_NAMES[name]} · ${coins} 点`, amount: coins, text: itemCode } : raw;
        }
        case 'ReBind': {
            const count = hasAmount ? wholeNumber(amountText) : 1;
            return name === 'ReBind' && count ? { words: `换机码 · ${count} 张`, amount: count, text: itemCode } : raw;
        }
        case 'Freeze': {
            const days = wholeNumber(amountText);
            return name === 'Freeze' && days ? { words: `冻结 · ${days} 天`, amount: days, text: itemCode } : raw;
        }
        case 'FeatCode':
            return name === 'Feat' && amountText ? { words: `功能买断 · ${amountText}`, amount: 0, text: amountText } : raw;
        case 'BizAd': {
            const days = wholeNumber(amountText);
            return name === 'Ad' && days ? { words: `企业广告 · ${days} 天`, amount: days, text: itemCode } : raw;
        }
        case 'SeatPack': {
            const days = wholeNumber(amountText);
            return name === 'Seat' && days ? { words: `席位包 · ${days} 天`, amount: days, text: itemCode } : raw;
        }
        default:
            return raw;
    }
}

// A row with what the list shows for it.
export interface PriceListEntry {
    row: PriceRow;
    grant: PriceGrant;
    editionName: string;  // Empty when the row is not tied to an edition
}

export interface PriceGroup {
    type: string;
    label: string;
    entries: PriceListEntry[];
}

// The name of a row's edition; an edition that is no longer for sale still shows.
export function priceEditionName(editionId: string, editions: PriceEdition[]): string {
    if (!editionId) return '';
    return editions.find(edition => edition.edition_id === editionId)?.name || '已停售版本';
}

export function priceListEntry(row: PriceRow, editions: PriceEdition[]): PriceListEntry {
    return { row, grant: priceGrant(row.item_type, row.item_code), editionName: priceEditionName(row.edition_id, editions) };
}

// comparePriceEntries orders a group by grant amount, then rows without an edition before those
// with one, then by edition rank; the raw code settles anything left.
export function comparePriceEntries(a: PriceListEntry, b: PriceListEntry, editionRanks: Map<string, number>): number {
    if (a.grant.amount !== b.grant.amount) return a.grant.amount < b.grant.amount ? -1 : 1;
    if (a.grant.text !== b.grant.text && a.row.item_type === 'FeatCode') return a.grant.text < b.grant.text ? -1 : 1;
    const rank = (entry: PriceListEntry) => entry.row.edition_id ? editionRanks.get(entry.row.edition_id) ?? Number.MAX_SAFE_INTEGER : -1;
    const byEdition = rank(a) - rank(b);
    if (byEdition !== 0) return byEdition;
    if (a.row.item_code !== b.row.item_code) return a.row.item_code < b.row.item_code ? -1 : 1;
    return a.row.edition_id < b.row.edition_id ? -1 : a.row.edition_id > b.row.edition_id ? 1 : 0;
}

// groupPriceEntries groups rows by item type in the line's order; a type the line no longer sells
// still shows its rows, after the others.
export function groupPriceEntries(entries: PriceListEntry[], itemTypes: string[], editions: PriceEdition[]): PriceGroup[] {
    const editionRanks = new Map(editions.map(edition => [edition.edition_id, edition.rank]));
    const order = [...itemTypes];
    for (const entry of entries) {
        if (!order.includes(entry.row.item_type)) order.push(entry.row.item_type);
    }
    return order
        .map(type => ({
            type,
            label: PRICE_ITEM_TYPE_LABELS[type as PriceItemType] ?? type,
            entries: entries.filter(entry => entry.row.item_type === type).sort((a, b) => comparePriceEntries(a, b, editionRanks)),
        }))
        .filter(group => group.entries.length > 0);
}

// The search box matches the grant in words, the raw code and the edition name.
export function priceEntryMatches(entry: PriceListEntry, term: string): boolean {
    const needle = term.trim().toLowerCase();
    if (!needle) return true;
    return [entry.grant.words, entry.row.item_code, entry.editionName].some(text => text.toLowerCase().includes(needle));
}

// parseYuanToFen reads a price typed in yuan with at most two decimals and returns whole fen,
// working on the digits so no float rounding creeps in; anything else is null.
export function parseYuanToFen(text: string): number | null {
    const match = /^(\d+)(?:\.(\d{1,2}))?$/.exec(text.trim());
    if (!match) return null;
    const yuan = Number(match[1]);
    const fen = Number((match[2] ?? '').padEnd(2, '0'));
    const total = yuan * 100 + fen;
    return Number.isSafeInteger(total) ? total : null;
}

export function priceAmountValid(fen: number): boolean {
    return Number.isInteger(fen) && fen >= 1 && fen <= PRICE_AMOUNT_MAX_MINOR;
}

// formatFen shows an amount in fen as ¥29.90.
export function formatFen(fen: number): string {
    return `¥${Math.floor(fen / 100)}.${String(fen % 100).padStart(2, '0')}`;
}

// fenToYuanText fills the price field: whole yuan without decimals, otherwise both decimals.
export function fenToYuanText(fen: number): string {
    const cents = fen % 100;
    return cents === 0 ? String(fen / 100) : `${Math.floor(fen / 100)}.${String(cents).padStart(2, '0')}`;
}

// A whole number typed in a field, within 1..max.
export function parseCount(text: string, max: number): number | null {
    const value = wholeNumber(text.trim());
    return value !== null && value <= max ? value : null;
}

// What the new-row form holds for the grant, before it becomes an item code.
export interface PriceGrantDraft {
    timeTier: string;
    minutes: string;
    coinTier: string;
    coins: string;
    count: string;
    days: string;
    feat: string;
}

// buildPriceItemCode writes the item code the server expects for a new row, or says what is wrong.
export function buildPriceItemCode(itemType: string, draft: PriceGrantDraft): { code: string } | { error: string } {
    switch (itemType) {
        case 'TIME': {
            if (draft.timeTier !== TIME_CUSTOM_TIER) {
                return TIME_TIER_MINUTES[draft.timeTier] || draft.timeTier === TIME_LIFE_TIER ? { code: draft.timeTier } : { error: '请选择档位' };
            }
            const minutes = parseCount(draft.minutes, PRICE_CUSTOM_MINUTES_MAX);
            return minutes ? { code: `${TIME_CUSTOM_TIER}:${minutes}` } : { error: `分钟数要在 1 到 ${PRICE_CUSTOM_MINUTES_MAX} 之间` };
        }
        case 'COIN': {
            if (!COIN_TIER_NAMES[draft.coinTier]) return { error: '请选择档名' };
            const coins = parseCount(draft.coins, PRICE_COINS_MAX);
            return coins ? { code: `${draft.coinTier}:${coins}` } : { error: '点数要在 1 到 10 亿之间' };
        }
        case 'ReBind': {
            const count = parseCount(draft.count, PRICE_REBIND_MAX);
            if (!count) return { error: `张数要在 1 到 ${PRICE_REBIND_MAX} 之间` };
            return { code: count === 1 ? 'ReBind' : `ReBind:${count}` };
        }
        case 'Freeze': {
            const days = parseCount(draft.days, PRICE_FREEZE_DAYS_MAX);
            return days ? { code: `Freeze:${days}` } : { error: `天数要在 1 到 ${PRICE_FREEZE_DAYS_MAX} 之间` };
        }
        case 'FeatCode': {
            const code = draft.feat.trim();
            return featCodeValid(code) ? { code: `Feat:${code}` } : { error: '功能码小写字母开头，最多 32 位' };
        }
        case 'BizAd': {
            const days = parseCount(draft.days, PRICE_AD_DAYS_MAX);
            return days ? { code: `Ad:${days}` } : { error: `投放天数要在 1 到 ${PRICE_AD_DAYS_MAX} 之间` };
        }
        case 'SeatPack': {
            const days = parseCount(draft.days, PRICE_SEAT_DAYS_MAX);
            return days ? { code: `Seat:${days}` } : { error: `周期天数要在 1 到 ${PRICE_SEAT_DAYS_MAX} 之间` };
        }
        default:
            return { error: '这条线不卖这一类' };
    }
}

// Only TIME and COIN rows may be tied to an edition.
export function priceTypeTakesEdition(itemType: string): boolean {
    return itemType === 'TIME' || itemType === 'COIN';
}
