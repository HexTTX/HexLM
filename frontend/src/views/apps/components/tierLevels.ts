// Tier count bounds shared by the user tier card and the product line card.
export const TIER_COUNT_MIN = 3;
export const TIER_COUNT_MAX = 10;
export const TIER_COUNT_DEFAULT = 5;

// Reads a tier count from an input value: falls back to the default when empty or invalid, then clamps to the range.
export const normalizeTierCount = (value: unknown): number => {
    const parsed = Math.trunc(Number(value));
    return Number.isFinite(parsed) && parsed > 0
        ? Math.min(Math.max(parsed, TIER_COUNT_MIN), TIER_COUNT_MAX)
        : TIER_COUNT_DEFAULT;
};
