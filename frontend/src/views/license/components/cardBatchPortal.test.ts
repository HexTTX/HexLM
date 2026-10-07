import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useUserStore } from '@/stores/user'
import { AGENT_CARD_BATCH_PORTAL, OWNER_CARD_BATCH_PORTAL, useCardBatchPortal } from './cardBatchPortal'

describe('cardBatchPortal', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('gives the owner revoking and every source', () => {
    expect(OWNER_CARD_BATCH_PORTAL).toMatchObject({ agent: false, apiBase: '/license/cards', revoke: true, usersPath: '/license/users' })
    expect(OWNER_CARD_BATCH_PORTAL.sources.map(option => option.label)).toEqual(['全部批次', '商城订单', '端内购买', '后台开单', '游商批发', '发放试用', '邀请奖励'])
  })

  it('keeps the agent to his own batches without revoking', () => {
    expect(AGENT_CARD_BATCH_PORTAL).toMatchObject({
      agent: true, apiBase: '/agent/license/cards', revoke: false, usersPath: '/agent-portal/users',
      lookupNotFound: '没有这张卡，或者它不是你发出的。', noLines: '还没有授权的软件线，请联系会长',
    })
    expect(AGENT_CARD_BATCH_PORTAL.sources.map(option => option.value)).toEqual(['all', 'trial_issue', 'wholesale'])
    expect(AGENT_CARD_BATCH_PORTAL.sources.every(option => option.label.length === 4)).toBe(true)
  })

  it('follows the signed-in role', () => {
    const portal = useCardBatchPortal()
    expect(portal.value).toBe(OWNER_CARD_BATCH_PORTAL)
    useUserStore().setLogin('token', { username: 'agent', role: 'agent' })
    expect(portal.value).toBe(AGENT_CARD_BATCH_PORTAL)
  })
})
