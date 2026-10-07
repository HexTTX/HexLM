/******************************************************************************
 *  File: frontend/src/config/agent-menu.test.ts
 *  Description: Frontend module for agent-menu test, with helpers and types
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
import { agentMenuItems } from './agent-menu'

function flattenPaths() {
  return agentMenuItems.flatMap(item => [
    item.path,
    ...(item.children ?? []).map(child => child.path)
  ])
}

describe('agent menu config', () => {
  it('keeps the top-level agent modules in the expected order', () => {
    expect(agentMenuItems.map(item => [item.title, item.path])).toEqual([
      ['数据概况', '/agent-portal/dashboard'],
      ['授权体系', '/agent-portal/users'],
      ['营销商城', '/agent-portal/wholesale'],
      ['财务审计', '/agent-portal/sales'],
      ['系统维护', '/agent-portal/status']
    ])
  })

  it('keeps the agent portal surface intentionally smaller than admin', () => {
    const allTitles = agentMenuItems.flatMap(item => [
      item.title,
      ...(item.children ?? []).map(child => child.title)
    ])

    expect(allTitles).toContain('用户档案')
    expect(allTitles).toContain('卡密管理')
    expect(allTitles).toContain('批发订单')
    expect(allTitles).toContain('批发价目')
    expect(allTitles).toContain('销售流水')
    expect(allTitles).toContain('我的佣金')
    expect(allTitles).not.toContain('资金明细')
    expect(allTitles).not.toContain('云端服务')
    expect(allTitles).not.toContain('收款渠道')
    expect(allTitles).not.toContain('渠道分销')
    expect(allTitles).not.toContain('系统通知')
  })

  it('keeps critical agent child routes grouped under their owning modules', () => {
    expect(agentMenuItems.find(item => item.path === '/agent-portal/dashboard')?.children?.map(item => [item.title, item.path])).toEqual([
      ['运行概况', '/agent-portal/dashboard'],
      ['经营看板', '/agent-portal/business']
    ])

    expect(agentMenuItems.find(item => item.path === '/agent-portal/users')?.children?.map(item => [item.title, item.path])).toEqual([
      ['用户档案', '/agent-portal/users'],
      ['卡密管理', '/agent-portal/cards'],
      ['申诉处理', '/agent-portal/appeals']
    ])

    expect(agentMenuItems.find(item => item.path === '/agent-portal/wholesale')?.children?.map(item => [item.title, item.path, item.wholesalersOnly ?? false])).toEqual([
      ['批发订单', '/agent-portal/wholesale', false],
      ['批发价目', '/agent-portal/wholesale-prices', true]
    ])

    expect(agentMenuItems.find(item => item.path === '/agent-portal/sales')?.children?.map(item => [item.title, item.path])).toEqual([
      ['销售流水', '/agent-portal/sales'],
      ['我的佣金', '/agent-portal/commissions'],
      ['我的档位', '/agent-portal/grade']
    ])
  })

  it('keeps agent paths scoped and uses each parent path as its default child route', () => {
    const paths = flattenPaths()
    const parentPaths = agentMenuItems.map(item => item.path)
    const childPaths = agentMenuItems.flatMap(item => item.children?.map(child => child.path) ?? [])

    expect(new Set(parentPaths).size).toBe(parentPaths.length)
    expect(new Set(childPaths).size).toBe(childPaths.length)
    expect(paths.every(path => path.startsWith('/agent-portal/'))).toBe(true)
    expect(paths.every(path => !path.endsWith('/'))).toBe(true)
    expect(agentMenuItems.every(item => item.children && item.children.length > 0)).toBe(true)
    expect(agentMenuItems.every(item => item.children?.[0]?.path === item.path)).toBe(true)
  })
})
