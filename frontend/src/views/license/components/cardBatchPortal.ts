import { computed, type ComputedRef } from 'vue';
import { useUserStore } from '@/stores/user';
import { CARD_BATCH_SOURCE_FILTERS, type CardBatchSourceFilter } from '@/types/cardBatch';

/**
 * What the card page offers where it is mounted: the owner's console or an agent's portal. The
 * server enforces the same limits; these flags only keep unusable actions off the screen.
 */
export interface CardBatchPortal {
    agent: boolean;
    /** Base path of the card batch API, without a trailing slash. */
    apiBase: string;
    /** Whether batches and cards can be revoked here. */
    revoke: boolean;
    /** The source filters the page offers, in order. */
    sources: ReadonlyArray<{ value: CardBatchSourceFilter; label: string }>;
    /** Where a redeemer's profile opens. */
    usersPath: string;
    /** What a lookup says when the number finds no card. */
    lookupNotFound: string;
    /** The empty-state text when the page has no line to show. */
    noLines: string;
}

export const OWNER_CARD_BATCH_PORTAL: CardBatchPortal = Object.freeze<CardBatchPortal>({
    agent: false,
    apiBase: '/license/cards',
    revoke: true,
    sources: CARD_BATCH_SOURCE_FILTERS,
    usersPath: '/license/users',
    lookupNotFound: '这条软件线上没有这张卡，请核对卡号。',
    noLines: '还没有软件线，请先创建应用',
});

// An agent only has the batches he issued or bought, so the shop and in-app sources never apply to him.
const AGENT_SOURCES = CARD_BATCH_SOURCE_FILTERS.filter(option => option.value !== 'shop' && option.value !== 'in_app');
const SOURCE_ORDER: CardBatchSourceFilter[] = ['all', 'trial_issue', 'wholesale'];

/**
 * The agent's view: his own batches, issuing trial cards and looking cards up, but no revoking,
 * which stays with the owner.
 */
export const AGENT_CARD_BATCH_PORTAL: CardBatchPortal = Object.freeze<CardBatchPortal>({
    agent: true,
    apiBase: '/agent/license/cards',
    revoke: false,
    sources: SOURCE_ORDER.map(value => AGENT_SOURCES.find(option => option.value === value)!),
    usersPath: '/agent-portal/users',
    lookupNotFound: '没有这张卡，或者它不是你发出的。',
    noLines: '还没有授权的软件线，请联系会长',
});

/** The portal of whoever is signed in. */
export function useCardBatchPortal(): ComputedRef<CardBatchPortal> {
    const userStore = useUserStore();
    return computed(() => userStore.user?.role === 'agent' ? AGENT_CARD_BATCH_PORTAL : OWNER_CARD_BATCH_PORTAL);
}
