/******************************************************************************
 *  File: frontend/src/config/menu.test.ts
 *  Description: Frontend module for menu test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { describe, expect, it } from 'vitest'
import { menuItems } from './menu'

function flattenPaths() {
  return menuItems.flatMap(item => [
    item.path,
    ...(item.children ?? []).map(child => child.path)
  ])
}

describe('admin menu config', () => {
  it('keeps the top-level admin modules in the expected order', () => {
    expect(menuItems.map(item => [item.title, item.path])).toEqual([
      ['数据概况', '/dashboard'],
      ['授权体系', '/license'],
      ['云端服务', '/cloud'],
      ['营销商城', '/market'],
      ['渠道分销', '/agent'],
      ['财务审计', '/audit'],
      ['开发文档', '/docs'],
      ['系统维护', '/system']
    ])
  })

  it('keeps critical child routes grouped under their owning modules', () => {
    expect(menuItems.find(item => item.path === '/dashboard')?.children?.map(item => [item.title, item.path])).toEqual([
      ['运行概况', '/dashboard/overview'],
      ['经营看板', '/dashboard/business'],
      ['企业看板', '/dashboard/enterprise']
    ])
    expect(menuItems.find(item => item.path === '/license')?.children?.map(item => [item.title, item.path])).toEqual([
      ['用户档案', '/license/users'],
      ['卡密管理', '/license/cards'],
      ['企业用户', '/license/enterprises'],
      ['会话监控', '/license/monitor'],
      ['申诉处理', '/license/appeals']
    ])
    // The user/batch detail dialogs and enterprise org/tab selection live in the query, so changing them must not remount the page.
    for (const path of ['/license/users', '/license/cards', '/license/enterprises']) {
      expect(menuItems.find(item => item.path === '/license')?.children?.find(item => item.path === path)?.preserveQueryState).toBe(true)
    }
    // The refund page takes the order page's link from its query and drops it in place.
    expect(menuItems.find(item => item.path === '/market')?.children?.find(item => item.path === '/market/refunds')?.preserveQueryState).toBe(true)

    // Hosted links are the second tab of 动态配置, so the cloud module keeps five pages on one row.
    expect(menuItems.find(item => item.path === '/cloud')?.children?.map(item => [item.title, item.path])).toEqual([
      ['云端函数', '/cloud/functions'],
      ['动态配置', '/cloud/config'],
      ['消息推送', '/cloud/push'],
      ['云端存档', '/cloud/storage'],
      ['遥测查询', '/cloud/telemetry']
    ])
    expect(menuItems.find(item => item.path === '/cloud')?.children?.find(item => item.path === '/cloud/config')?.preserveQueryState).toBe(true)

    expect(menuItems.find(item => item.path === '/market')?.children?.map(item => [item.title, item.path])).toEqual([
      ['商品定价', '/market/products'],
      ['商城公告', '/market/notice'],
      ['优惠活动', '/market/promotions'],
      ['交易订单', '/market/orders'],
      ['退款审批', '/market/refunds']
    ])
    // Payment configs live only in 系统设置, not under the store.
    expect(menuItems.flatMap(item => item.children ?? []).some(child => child.path.startsWith('/market/payment'))).toBe(false)

    expect(menuItems.find(item => item.path === '/agent')?.children?.map(item => [item.title, item.path])).toEqual([
      ['游商管理', '/agent/list'],
      ['专属链接', '/agent/links'],
      ['批发进卡', '/agent/wholesale'],
      ['佣金结算', '/agent/ledger'],
      ['游商档位', '/agent/grades']
    ])

    expect(menuItems.find(item => item.path === '/system')?.children?.map(item => [item.title, item.path])).toEqual([
      ['系统状态', '/system/status'],
      ['系统设置', '/system/settings'],
      ['更新日志', '/system/changelog'],
      ['关于系统', '/system/about']
    ])
  })

  it('keeps menu paths unique and suitable for direct router navigation', () => {
    const paths = flattenPaths()

    expect(new Set(paths).size).toBe(paths.length)
    expect(paths.every(path => path.startsWith('/'))).toBe(true)
    expect(paths.every(path => !path.endsWith('/') || path === '/')).toBe(true)
    expect(menuItems.every(item => item.children && item.children.length > 0)).toBe(true)
  })

  it('does not duplicate agent ledger under financial audit', () => {
    const auditChildren = menuItems.find(item => item.path === '/audit')?.children ?? []

    expect(auditChildren.map(item => [item.title, item.path])).toEqual([
      ['销售流水', '/audit/sales'],
      ['对账差异', '/audit/pay-cases'],
      ['脚本错误', '/audit/script-errors'],
      ['发码记录', '/audit/code-logs'],
      ['操作日志', '/audit/logs']
    ])
    expect(auditChildren.some(item => item.path === '/agent/ledger')).toBe(false)
    expect(auditChildren.some(item => item.title === '资金明细')).toBe(false)
  })
})
