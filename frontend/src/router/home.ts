import { ORG_ADMIN_ROLE, ORG_PORTAL_HOME } from '@/config/org-menu';

/** Where each role lands: agents and enterprise admins on their own portals, everyone else on the console. */
export function homePathFor(role: string | undefined): string {
    if (role === 'agent') return '/agent-portal/dashboard';
    if (role === ORG_ADMIN_ROLE) return ORG_PORTAL_HOME;
    return '/dashboard/overview';
}
