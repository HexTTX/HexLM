/** One current store link of a line (`GET /lines/:sid/store-links`); the agent fields are empty on the owner's. */
export interface StoreLinkView {
    store_id: string;
    agent_id: string;
    agent_name: string;
    // A bare path while no public base URL is set.
    url: string;
    created_at: string;
}

/** An enabled agent of the owner who has no link on the line yet. */
export interface StoreLinkAgent {
    agent_id: string;
    name: string;
}

export interface StoreLinkList {
    items: StoreLinkView[];
    unlinked_agents: StoreLinkAgent[];
    // The line's store switch; links stay manageable while it is off.
    store_enabled: boolean;
}

/** A row of the links page: a current link, or an agent still without one. */
export type StoreLinkRow =
    | { kind: 'link'; key: string; name: string; link: StoreLinkView }
    | { kind: 'unlinked'; key: string; name: string; agent: StoreLinkAgent };

export const OWNER_LINK_NAME = '会长（我）';

export function isOwnerLink(link: StoreLinkView): boolean {
    return !link.agent_id;
}

export function storeLinkName(link: StoreLinkView): string {
    return isOwnerLink(link) ? OWNER_LINK_NAME : link.agent_name;
}

/** Puts the console's own origin in front of a bare path. */
export function storeLinkAddress(url: string, origin = window.location.origin): string {
    return url.startsWith('/') ? `${origin}${url}` : url;
}

/** The owner's link first, then the agents' links, then the agents still without one, as the server orders them. */
export function storeLinkRows(list: StoreLinkList): StoreLinkRow[] {
    return [
        ...list.items.map(link => ({ kind: 'link' as const, key: link.store_id, name: storeLinkName(link), link })),
        ...list.unlinked_agents.map(agent => ({ kind: 'unlinked' as const, key: `agent:${agent.agent_id}`, name: agent.name, agent })),
    ];
}
