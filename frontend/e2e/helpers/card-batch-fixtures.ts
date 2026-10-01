// Builds card batch rows in the shape GET /license/cards returns, and the trial allowance.
export interface CardBatchFixtureOverrides {
  id?: string
  app_id?: string
  order_no?: string
  source?: 'shop' | 'wholesale' | 'trial_issue' | 'direct'
  kind?: 'paid' | 'trial'
  item_type?: string
  item_code?: string
  grant?: { kind: 'time' | 'coin'; tier: string; minutes: number; permanent: boolean; coins: number } | null
  counts?: Partial<{ total: number; unused: number; redeemed: number; expired: number; revoked: number }>
  expires_at?: string | null
  handler_kind?: 'agent' | 'operator' | ''
  handler_name?: string
  remark?: string
  created_at?: string
}

export function cardBatchFixture(overrides: CardBatchFixtureOverrides = {}) {
  const { counts, ...rest } = overrides
  return {
    id: 'e2e-batch',
    app_id: 'e2e-app',
    order_no: 'ORD-E2E-0001',
    source: 'shop',
    kind: 'paid',
    item_type: 'TIME',
    item_code: 'Mont',
    grant: { kind: 'time', tier: 'Mont', minutes: 43200, permanent: false, coins: 0 },
    expires_at: '2026-12-27T00:00:00Z',
    handler_kind: '',
    handler_name: '',
    remark: '',
    created_at: '2026-09-27T00:00:00Z',
    ...rest,
    counts: { total: 1, unused: 1, redeemed: 0, expired: 0, revoked: 0, ...counts },
  }
}

export const trialAllowanceFixture = { live: 3, cards: 2, gifts: 1, cap: 200, remaining: 197, grant_kind: 'time', redeem_ttl_days: 7 }
