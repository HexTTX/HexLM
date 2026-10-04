import { describe, expect, it } from 'vitest'
import {
  deliveryResultWords,
  deliveryStatusWords,
  eventMomentWords,
  lineStateBadge,
  looksLikeHttpsEndpoint,
  prettyPayload,
  type WebhookDelivery,
  type WebhookLine,
} from './webhookEvent'

const now = new Date('2026-10-04T12:00:00Z')
const line: WebhookLine = {
  app_id: 'line-1', name: '绘图工坊', last_delivery: null,
  config: { endpoint_url: 'https://hooks.example.com/a', events: ['SessionOpened'], enabled: true, updated_at: '2026-10-04T08:00:00Z' },
}

describe('outbound event words', () => {
  it('tells a line endpoint on, off or paused, and none without one', () => {
    expect(lineStateBadge(line, now)?.label).toBe('启用')
    expect(lineStateBadge({ ...line, config: { ...line.config!, enabled: false } }, now)?.label).toBe('停用')
    expect(lineStateBadge({ ...line, config: { ...line.config!, paused_until: '2026-10-04T12:05:00Z' } }, now)?.label).toBe('暂停投递')
    // A pause that ended reads as on again.
    expect(lineStateBadge({ ...line, config: { ...line.config!, paused_until: '2026-10-04T11:55:00Z' } }, now)?.label).toBe('启用')
    expect(lineStateBadge({ ...line, config: null }, now)).toBeNull()
  })

  it('says when an event goes next, went, or that it is dead', () => {
    const local = (iso: string) => eventMomentWords(iso, new Date(iso).getFullYear())
    const base: WebhookDelivery = {
      event_id: 'evt_1', app_id: 'line-1', event_type: 'SessionOpened', status: 'Pending', attempts: 1,
      next_retry_at: '2026-10-04T12:01:00Z', last_attempt_at: '2026-10-04T12:00:00Z', last_result: '对方回了 502', created_at: '2026-10-04T12:00:00Z',
    }
    expect(deliveryStatusWords(base, 2026)).toBe(`${local(base.next_retry_at!)} 重投`)
    expect(deliveryStatusWords({ ...base, next_retry_at: undefined, attempts: 0 }, 2026)).toBe('排队中')
    expect(deliveryStatusWords({ ...base, status: 'Done', next_retry_at: undefined }, 2026)).toBe(`${local(base.last_attempt_at!)} 投完`)
    expect(deliveryStatusWords({ ...base, status: 'Dead', attempts: 8 }, 2026)).toBe('投了 8 次')
    expect(deliveryResultWords('200')).toBe('回了 200')
    expect(deliveryResultWords('连不上对方')).toBe('连不上对方')
    expect(eventMomentWords('2025-12-31T10:05:00', 2026)).toBe('2025-12-31 10:05')
  })

  it('indents a payload and takes only https addresses', () => {
    expect(prettyPayload('{"EndUserID":"u-1","SchemaVer":"1"}')).toBe('{\n  "EndUserID": "u-1",\n  "SchemaVer": "1"\n}')
    expect(prettyPayload('not json')).toBe('not json')
    expect(looksLikeHttpsEndpoint('https://hooks.example.com/a')).toBe(true)
    expect(looksLikeHttpsEndpoint('http://hooks.example.com/a')).toBe(false)
    expect(looksLikeHttpsEndpoint('hooks.example.com')).toBe(false)
  })
})
