import type { EndUserListItem, EndUserOAuthBinding } from '@/types/endUser';
import { OAUTH_ISSUER_LABELS } from '@/types/oauthApp';
import { formatDateTime } from '@/utils/formatters';

/** The platforms an identity holds keys of, as the profile names them: "微信、QQ", or "—". */
export function oauthBindingSummary(bindings: readonly EndUserOAuthBinding[] | undefined): string {
    return bindings?.length ? bindings.map(binding => OAUTH_ISSUER_LABELS[binding.issuer]).join('、') : '—';
}

/** One key with the day it was bound, for the tooltip: "微信 2026-10-01 绑定". */
export function oauthBindingLine(binding: EndUserOAuthBinding): string {
    return `${OAUTH_ISSUER_LABELS[binding.issuer]} ${formatDateTime(binding.bound_at, 'date')} 绑定`;
}

export function oauthBindingDetail(bindings: readonly EndUserOAuthBinding[] | undefined): string {
    return (bindings ?? []).map(oauthBindingLine).join(' · ');
}

/**
 * Whether removing this key would leave the identity no way to sign in: a pure third-party
 * identity has no credential of its own, so its only key is its last one.
 */
export function isLastOAuthKey(user: Pick<EndUserListItem, 'mode' | 'oauth_bindings'>): boolean {
    return user.mode === 'oauthid' && (user.oauth_bindings?.length ?? 0) <= 1;
}
