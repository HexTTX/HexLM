import { BarChart3, Building2, FileText, LayoutDashboard, ScrollText, ShieldCheck } from 'lucide-vue-next';
import type { MenuItem } from '@/config/menu';

/**
 * The enterprise admin's menu: only the pages of the one organization the account manages.
 */
export const orgMenuItems: MenuItem[] = [
    {
        title: '数据概况',
        icon: LayoutDashboard,
        path: '/org-portal/dashboard',
        children: [
            { title: '企业看板', path: '/org-portal/dashboard', icon: BarChart3, preserveQueryState: true },
        ],
    },
    {
        title: '授权体系',
        icon: ShieldCheck,
        path: '/org-portal/enterprise',
        children: [
            { title: '企业用户', path: '/org-portal/enterprise', icon: Building2, preserveQueryState: true },
        ],
    },
    {
        title: '财务审计',
        icon: FileText,
        path: '/org-portal/logs',
        children: [
            { title: '操作日志', path: '/org-portal/logs', icon: ScrollText },
        ],
    },
];

/** The role of enterprise admin accounts, which only see their own organization's portal. */
export const ORG_ADMIN_ROLE = 'org_admin';

/** Where an enterprise admin lands after signing in. */
export const ORG_PORTAL_HOME = '/org-portal/enterprise';
