// Builds identity rows in the shape GET /license/users returns.
export interface EndUserFixtureOverrides {
  id?: string
  app_id?: string
  mode?: 'account' | 'onecard' | 'hardkey' | 'oauthid'
  user_name?: string | null
  email_masked?: string
  phone_masked?: string
  dog_serial?: string | null
  level?: number
  created_at?: string
  last_seen_at?: string | null
  state?: 'active' | 'expired' | 'paused'
  held?: boolean
  oauth_bindings?: Array<{ issuer: 'wechat' | 'qq' | 'douyin'; bound_at: string }>
  account_login_open?: boolean
  entitlement?: Partial<{
    expires_at: string | null
    active_tier: string
    permanent: boolean
    coin_balance: number
    freeze_until: string | null
    trial_grant: boolean
    active_edition_id: string | null
  }>
}

export function endUserFixture(overrides: EndUserFixtureOverrides = {}) {
  const { entitlement, ...rest } = overrides
  return {
    id: 'e2e-user',
    app_id: 'e2e-app',
    mode: 'account',
    user_name: 'E2E User',
    email_masked: 'e***@example.com',
    phone_masked: '',
    dog_serial: null,
    level: 0,
    created_at: '2026-09-01T00:00:00Z',
    last_seen_at: '2026-09-20T12:00:00Z',
    state: 'active',
    held: false,
    oauth_bindings: [],
    account_login_open: true,
    ...rest,
    entitlement: {
      expires_at: '2026-12-31T00:00:00Z',
      active_tier: 'Mont',
      permanent: false,
      coin_balance: 0,
      freeze_until: null,
      trial_grant: false,
      active_edition_id: null,
      ...entitlement,
    },
  }
}
