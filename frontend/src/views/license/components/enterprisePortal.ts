import type { EnterpriseTab } from '@/types/enterprise';

/**
 * What one organization's pane offers where it is mounted: the owner's enterprise page or the
 * enterprise admin's own portal. The server enforces the same limits; these flags only keep
 * unusable actions off the screen.
 */
export interface EnterprisePortal {
    /** True on the enterprise admin's portal, which only ever shows its own organization. */
    orgAdmin: boolean;
    /** Base path of one organization's API, without a trailing slash. */
    base: (organizationId: string) => string;
    /** Whether the organization itself is edited, disabled and deleted here. */
    manageOrganization: boolean;
    /** Whether shared credentials, or per-user members' accounts, are made and erased here; resetting a password is always offered. */
    manageCredentials: boolean;
    /** Whether the identity source is filled in here; without it only the secret can be rotated. */
    manageProvider: boolean;
    /** The tabs of the pane, in order. */
    tabs: readonly EnterpriseTab[];
}

export const OWNER_ENTERPRISE_PORTAL: EnterprisePortal = Object.freeze<EnterprisePortal>({
    orgAdmin: false,
    base: organizationId => `/license/enterprises/${encodeURIComponent(organizationId)}`,
    manageOrganization: true,
    manageCredentials: true,
    manageProvider: true,
    tabs: ['credentials', 'devices', 'members', 'provider', 'seats', 'admins'],
});

/**
 * The enterprise admin's view of the one organization the account manages: the list, old machines,
 * shared passwords, members, the identity source's secret and the seat trail, but not the
 * organization, its credentials or its admins.
 */
export const ORG_ADMIN_ENTERPRISE_PORTAL: EnterprisePortal = Object.freeze<EnterprisePortal>({
    orgAdmin: true,
    base: () => '/org/enterprise',
    manageOrganization: false,
    manageCredentials: false,
    manageProvider: false,
    tabs: ['credentials', 'devices', 'members', 'provider', 'seats'],
});
