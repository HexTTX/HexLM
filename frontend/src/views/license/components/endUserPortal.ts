import { computed, type ComputedRef } from 'vue';
import { useUserStore } from '@/stores/user';
import type { AgentGrant } from '@/types/agent';

export type EndUserDetailTab = 'profile' | 'rights' | 'redemptions' | 'enforcements' | 'devices';

/**
 * What the user profile page offers where it is mounted: the owner's console or an agent's portal.
 * The server enforces the same limits; these flags only keep unusable actions off the screen.
 */
export interface EndUserPortal {
    agent: boolean;
    /** Base path of the identity API, without a trailing slash. */
    apiBase: string;
    create: boolean;
    resetPassword: boolean;
    /** Gives a pure third-party identity a user name and a password; the password grant covers it. */
    setAccount: boolean;
    /** Removes one third-party key of an identity. */
    unbindOAuth: boolean;
    reportLostDog: boolean;
    /** Binds a replacement dog; the same DogSwap grant covers it and reporting a dog lost. */
    swapDog: boolean;
    /** Sends the identity an in-client message; owners only. */
    sendMessage: boolean;
    hold: boolean;
    exportData: boolean;
    erase: boolean;
    /** The detail dialog's tabs, in order. */
    tabs: readonly EndUserDetailTab[];
    /** The card page a redemption row opens its batch on. */
    cardsPath: string;
}

export const OWNER_END_USER_PORTAL: EndUserPortal = Object.freeze<EndUserPortal>({
    agent: false,
    apiBase: '/license/users',
    create: true,
    resetPassword: true,
    setAccount: true,
    unbindOAuth: true,
    reportLostDog: true,
    swapDog: true,
    sendMessage: true,
    hold: true,
    exportData: true,
    erase: true,
    tabs: ['profile', 'rights', 'redemptions', 'enforcements', 'devices'],
    cardsPath: '/license/cards',
});

const AGENT_TABS: readonly EndUserDetailTab[] = ['profile', 'rights', 'redemptions'];

/**
 * The agent's view: read-only apart from the writes the owner granted. Enforcement records and
 * bound devices stay with the owner; redemptions open the batch on the agent's own card page.
 */
export function agentEndUserPortal(grants: readonly string[] = []): EndUserPortal {
    const granted = (grant: AgentGrant) => grants.includes(grant);
    return {
        agent: true,
        apiBase: '/agent/license/users',
        create: false,
        resetPassword: granted('UserPwdReset'),
        setAccount: granted('UserPwdReset'),
        unbindOAuth: granted('OAuthUnbind'),
        reportLostDog: granted('DogSwap'),
        swapDog: granted('DogSwap'),
        sendMessage: false,
        hold: false,
        exportData: false,
        erase: false,
        tabs: AGENT_TABS,
        cardsPath: '/agent-portal/cards',
    };
}

/** The portal of whoever is signed in: agents get their own view with their grants. */
export function useEndUserPortal(): ComputedRef<EndUserPortal> {
    const userStore = useUserStore();
    return computed(() => {
        const user = userStore.user;
        return user?.role === 'agent' ? agentEndUserPortal(user.granted_cfg ?? []) : OWNER_END_USER_PORTAL;
    });
}
