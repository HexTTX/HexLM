/******************************************************************************
 *  File: frontend/src/config/menu.ts
 *  Description: Frontend module for menu, exporting MenuChildItem, MenuItem, menuItems
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import {
  LayoutDashboard,
  BarChart3,
  ShieldCheck,
  Cloud,
  ShoppingBag,
  Users,
  FileText,
  BookOpen,
  Settings,
  // Sub-menu icons
  Activity,
  Info,
  UserCog,
  CreditCard,
  Building2,
  MonitorPlay,
  Sliders,
  Code2,
  Webhook,
  Database,
  Radar,
  Package,
  Undo2,
  ShoppingCart,
  Ticket,
  UserPlus,
  Truck,
  History,
  Wallet,
  Book,
  Download,
  Wrench,
  Server,
  Bug,
  MailCheck,
  Scale,
  Share2,
  Megaphone,
  Award,
  ChartPie,
  MessageSquareWarning
} from 'lucide-vue-next';
import type { Component } from 'vue';

import { hasPermission } from '@/composables/usePermission';
import type { UserInfo } from '@/stores/user';

export interface MenuChildItem {
  title: string;
  path: string;
  icon: Component;
  // Keeps the page mounted when only its query changes, for tabs or a dialog kept in the URL.
  preserveQueryState?: boolean;
  // Shown to wholesalers only, in the agent portal.
  wholesalersOnly?: boolean;
  // Shown in the agent portal only to agents the owner granted this.
  grant?: string;
  // Required backend permission to see and open this page in the admin console.
  permission?: string;
}

export interface MenuItem {
  title: string;
  icon: Component;
  path: string;
  children?: MenuChildItem[];
}

export const menuItems: MenuItem[] = [
  {
    title: '数据概况',
    icon: LayoutDashboard,
    path: '/dashboard',
    children: [
      { title: '运行概况', path: '/dashboard/overview', icon: Activity, permission: 'dashboard:view' },
      { title: '经营看板', path: '/dashboard/business', icon: ChartPie, permission: 'dashboard:view' },
      { title: '企业看板', path: '/dashboard/enterprise', icon: BarChart3, preserveQueryState: true, permission: 'enterprise:view' }
    ]
  },
  {
    title: '授权体系',
    icon: ShieldCheck,
    path: '/license',
    children: [
      { title: '用户档案', path: '/license/users', icon: UserCog, preserveQueryState: true, permission: 'user:view' },
      { title: '卡密管理', path: '/license/cards', icon: CreditCard, preserveQueryState: true, permission: 'card:view' },
      { title: '企业用户', path: '/license/enterprises', icon: Building2, preserveQueryState: true, permission: 'enterprise:view' },
      { title: '会话监控', path: '/license/monitor', icon: MonitorPlay, permission: 'session:view' },
      { title: '申诉处理', path: '/license/appeals', icon: MessageSquareWarning, preserveQueryState: true, permission: 'user:view' }
    ]
  },
  {
    title: '云端服务',
    icon: Cloud,
    path: '/cloud',
    children: [
      { title: '云端函数', path: '/cloud/functions', icon: Code2, permission: 'cloud:function:view' },
      // Line variables and hosted links share one page; the tab stays in the address.
      { title: '动态配置', path: '/cloud/config', icon: Sliders, preserveQueryState: true, permission: 'cloud:var:view' },
      { title: '消息推送', path: '/cloud/push', icon: Webhook, preserveQueryState: true, permission: 'cloud:push:view' },
      { title: '云端存档', path: '/cloud/storage', icon: Database, permission: 'cloud:storage:view' },
      { title: '遥测查询', path: '/cloud/telemetry', icon: Radar, permission: 'cloud:telemetry:view' }
    ]
  },
  {
    title: '营销商城',
    icon: ShoppingBag,
    path: '/market',
    children: [
      { title: '商品定价', path: '/market/products', icon: Package, permission: 'pricing:view' },
      { title: '商城公告', path: '/market/notice', icon: Megaphone, permission: 'pricing:view' },
      // Coupons and sales share one page; the tab stays in the address.
      { title: '优惠活动', path: '/market/promotions', icon: Ticket, preserveQueryState: true, permission: 'pricing:view' },
      { title: '交易订单', path: '/market/orders', icon: ShoppingCart, permission: 'ledger:read' },
      // The order page links here with the order to refund in the query; dropping it must not remount the page.
      { title: '退款审批', path: '/market/refunds', icon: Undo2, preserveQueryState: true, permission: 'refund:view' }
    ]
  },
  {
    title: '渠道分销',
    icon: Users,
    path: '/agent',
    children: [
      { title: '游商管理', path: '/agent/list', icon: UserPlus, permission: 'agent:view' },
      { title: '专属链接', path: '/agent/links', icon: Share2, permission: 'agent:view' },
      // Wholesale orders and card number fetches share one page; the tab stays in the address.
      { title: '批发进卡', path: '/agent/wholesale', icon: Truck, preserveQueryState: true, permission: 'agent:view' },
      { title: '佣金结算', path: '/agent/ledger', icon: Wallet, preserveQueryState: true, permission: 'agent:view' },
      { title: '游商档位', path: '/agent/grades', icon: Award, permission: 'agent:view' }
    ]
  },
  {
    title: '财务审计',
    icon: FileText,
    path: '/audit',
    children: [
      { title: '销售流水', path: '/audit/sales', icon: History, permission: 'ledger:read' },
      { title: '对账差异', path: '/audit/pay-cases', icon: Scale, permission: 'ledger:read' },
      { title: '脚本错误', path: '/audit/script-errors', icon: Bug, permission: 'audit:view' },
      { title: '发码记录', path: '/audit/code-logs', icon: MailCheck, permission: 'audit:view' },
      { title: '操作日志', path: '/audit/logs', icon: FileText, permission: 'audit:view' }
    ]
  },
  {
    title: '开发文档',
    icon: BookOpen,
    path: '/docs',
    children: [
      { title: '接入指南', path: '/docs/guide', icon: Book, preserveQueryState: true, permission: 'admin:docs:read' },
      { title: 'SDK 下载', path: '/docs/sdk', icon: Download, permission: 'admin:docs:read' },
      { title: '接口文档', path: '/docs/api', icon: Code2, permission: 'admin:docs:read' },
      { title: '联调工具', path: '/docs/tools', icon: Wrench, permission: 'admin:docs:read' }
    ]
  },
  {
    title: '系统维护',
    icon: Settings,
    path: '/system',
    children: [
      { title: '系统状态', path: '/system/status', icon: Server, permission: 'system:view' },
      { title: '系统设置', path: '/system/settings', icon: Settings, preserveQueryState: true, permission: 'system:view' },
      { title: '更新日志', path: '/system/changelog', icon: History, permission: 'system:view' },
      { title: '关于系统', path: '/system/about', icon: Info, permission: 'system:view' }
    ]
  }
];

export function filterMenuItemsForUser(items: MenuItem[], user: UserInfo | null | undefined): MenuItem[] {
  if (!user) return items;
  return items
    .map((item) => {
      if (!item.children) return item;
      const children = item.children.filter((child) => hasPermission(user, child.permission));
      if (children.length === 0) return null;
      return { ...item, children };
    })
    .filter((item): item is MenuItem => item !== null);
}

export function requiredPermissionForAdminPath(path: string): string | undefined {
  if (path.startsWith('/apps/')) return 'app:view';
  if (path.startsWith('/profile/alerts') || path.startsWith('/me/alerts')) return 'system:view';
  for (const item of menuItems) {
    for (const child of item.children ?? []) {
      if (path === child.path || path.startsWith(child.path + '/')) {
        return child.permission;
      }
    }
  }
  return undefined;
}
