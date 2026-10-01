import { Building2, ShieldCheck } from 'lucide-vue-next';
import type { MenuItem } from '@/config/menu';

/**
 * The enterprise admin's menu: only the pages of the one organization the account manages. The
 * enterprise dashboard and the operation log join it once they are built.
 */
export const orgMenuItems: MenuItem[] = [
    {
        title: '授权体系',
        icon: ShieldCheck,
        path: '/org-portal/enterprise',
        children: [
            { title: '企业用户', path: '/org-portal/enterprise', icon: Building2, preserveQueryState: true },
        ],
    },
];

/** The role of enterprise admin accounts, which only see their own organization's portal. */
export const ORG_ADMIN_ROLE = 'org_admin';

/** Where an enterprise admin lands after signing in. */
export const ORG_PORTAL_HOME = '/org-portal/enterprise';
