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
      { title: '运行概况', path: '/dashboard/overview', icon: Activity },
      { title: '经营看板', path: '/dashboard/business', icon: ChartPie },
      { title: '企业看板', path: '/dashboard/enterprise', icon: BarChart3, preserveQueryState: true }
    ]
  },
  {
    title: '授权体系',
    icon: ShieldCheck,
    path: '/license',
    children: [
      { title: '用户档案', path: '/license/users', icon: UserCog, preserveQueryState: true },
      { title: '卡密管理', path: '/license/cards', icon: CreditCard, preserveQueryState: true },
      { title: '企业用户', path: '/license/enterprises', icon: Building2, preserveQueryState: true },
      { title: '会话监控', path: '/license/monitor', icon: MonitorPlay },
      { title: '申诉处理', path: '/license/appeals', icon: MessageSquareWarning, preserveQueryState: true }
    ]
  },
  {
    title: '云端服务',
    icon: Cloud,
    path: '/cloud',
    children: [
      { title: '云端函数', path: '/cloud/functions', icon: Code2 },
      // Line variables and hosted links share one page; the tab stays in the address.
      { title: '动态配置', path: '/cloud/config', icon: Sliders, preserveQueryState: true },
      { title: '消息推送', path: '/cloud/push', icon: Webhook, preserveQueryState: true },
      { title: '云端存档', path: '/cloud/storage', icon: Database },
      { title: '遥测查询', path: '/cloud/telemetry', icon: Radar }
    ]
  },
  {
    title: '营销商城',
    icon: ShoppingBag,
    path: '/market',
    children: [
      { title: '商品定价', path: '/market/products', icon: Package },
      { title: '商城公告', path: '/market/notice', icon: Megaphone },
      // Coupons and sales share one page; the tab stays in the address.
      { title: '优惠活动', path: '/market/promotions', icon: Ticket, preserveQueryState: true },
      { title: '交易订单', path: '/market/orders', icon: ShoppingCart },
      // The order page links here with the order to refund in the query; dropping it must not remount the page.
      { title: '退款审批', path: '/market/refunds', icon: Undo2, preserveQueryState: true }
    ]
  },
  {
    title: '渠道分销',
    icon: Users,
    path: '/agent',
    children: [
      { title: '游商管理', path: '/agent/list', icon: UserPlus },
      { title: '专属链接', path: '/agent/links', icon: Share2 },
      // Wholesale orders and card number fetches share one page; the tab stays in the address.
      { title: '批发进卡', path: '/agent/wholesale', icon: Truck, preserveQueryState: true },
      { title: '佣金结算', path: '/agent/ledger', icon: Wallet, preserveQueryState: true },
      { title: '游商档位', path: '/agent/grades', icon: Award }
    ]
  },
  {
    title: '财务审计',
    icon: FileText,
    path: '/audit',
    children: [
      { title: '销售流水', path: '/audit/sales', icon: History },
      { title: '对账差异', path: '/audit/pay-cases', icon: Scale },
      { title: '脚本错误', path: '/audit/script-errors', icon: Bug },
      { title: '发码记录', path: '/audit/code-logs', icon: MailCheck },
      { title: '操作日志', path: '/audit/logs', icon: FileText }
    ]
  },
  {
    title: '开发文档',
    icon: BookOpen,
    path: '/docs',
    children: [
      { title: '接入指南', path: '/docs/guide', icon: Book, preserveQueryState: true },
      { title: 'SDK 下载', path: '/docs/sdk', icon: Download },
      { title: '接口文档', path: '/docs/api', icon: Code2 },
      { title: '联调工具', path: '/docs/tools', icon: Wrench }
    ]
  },
  {
    title: '系统维护',
    icon: Settings,
    path: '/system',
    children: [
      { title: '系统状态', path: '/system/status', icon: Server },
      { title: '系统设置', path: '/system/settings', icon: Settings, preserveQueryState: true },
      { title: '更新日志', path: '/system/changelog', icon: History },
      { title: '关于系统', path: '/system/about', icon: Info }
    ]
  }
];
