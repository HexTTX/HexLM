/******************************************************************************
 *  File: frontend/src/config/agent-menu.ts
 *  Description: Frontend module for agent-menu, exporting agentMenuItems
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
  ShieldCheck,
  ShoppingBag,
  FileText,
  Settings,
  // Sub-menu icons
  Activity,
  UserCog,
  CreditCard,
  Package,
  ShoppingCart,
  History,
  Wallet,
  Server,
  Award,
  ChartPie,
  MessageSquareWarning
} from 'lucide-vue-next';
import type { MenuItem } from '@/config/menu';

// 代理商菜单 - 与后台保持一致，但功能裁剪
export const agentMenuItems: MenuItem[] = [
  {
    title: '数据概况',
    icon: LayoutDashboard,
    path: '/agent-portal/dashboard',
    children: [
      { title: '运行概况', path: '/agent-portal/dashboard', icon: Activity },
      { title: '经营看板', path: '/agent-portal/business', icon: ChartPie }
    ]
  },
  {
    title: '授权体系',
    icon: ShieldCheck,
    path: '/agent-portal/users',
    children: [
      { title: '用户档案', path: '/agent-portal/users', icon: UserCog, preserveQueryState: true },
      { title: '卡密管理', path: '/agent-portal/cards', icon: CreditCard, preserveQueryState: true },
      { title: '申诉处理', path: '/agent-portal/appeals', icon: MessageSquareWarning, preserveQueryState: true, grant: 'AppealIntake' }
    ]
  },
  {
    title: '营销商城',
    icon: ShoppingBag,
    path: '/agent-portal/wholesale',
    children: [
      { title: '批发订单', path: '/agent-portal/wholesale', icon: ShoppingCart },
      { title: '批发价目', path: '/agent-portal/wholesale-prices', icon: Package, wholesalersOnly: true }
    ]
  },
  {
    title: '财务审计',
    icon: FileText,
    path: '/agent-portal/sales',
    children: [
      { title: '销售流水', path: '/agent-portal/sales', icon: History },
      { title: '我的佣金', path: '/agent-portal/commissions', icon: Wallet, preserveQueryState: true },
      { title: '我的档位', path: '/agent-portal/grade', icon: Award }
    ]
  },
  {
    title: '系统维护',
    icon: Settings,
    path: '/agent-portal/status',
    children: [
      { title: '系统状态', path: '/agent-portal/status', icon: Server }
    ]
  }
];
