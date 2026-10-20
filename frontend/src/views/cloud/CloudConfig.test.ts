import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { useRoute, useRouter } from 'vue-router'
import CloudConfig from './CloudConfig.vue'

// The route is reactive and replace writes the query back, so switching a tab swaps the panel the
// way the real router does.
vi.mock('vue-router', async () => {
  const { reactive } = await import('vue')
  const route = reactive({ query: {} as Record<string, string> })
  const router = { replace: vi.fn(async (to: { query: Record<string, string> }) => { route.query = to.query }) }
  return { useRoute: () => route, useRouter: () => router }
})

// Each panel is stubbed down to the tabs slot it is handed; the panels have tests of their own.
vi.mock('./components/CloudVarPanel.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return { default: defineComponent({ setup: (_, { slots }) => () => h('div', { 'data-testid': 'cloud-var-panel' }, slots.tabs?.()) }) }
})
vi.mock('./components/LinkHostPanel.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return { default: defineComponent({ setup: (_, { slots }) => () => h('div', { 'data-testid': 'link-host-panel' }, slots.tabs?.()) }) }
})

const route = useRoute()
const router = useRouter()

async function mountPage() {
  const wrapper = mount(CloudConfig)
  await flushPromises()
  return wrapper
}

describe('CloudConfig', () => {
  beforeEach(() => {
    route.query = {}
    vi.mocked(router.replace).mockClear()
  })

  it('opens the line variables by default and hands the panel both tabs', async () => {
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="cloud-var-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="link-host-panel"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-testid^="cloud-config-tab-"]').map(tab => tab.text())).toEqual(['云端变量', '直链托管'])
    expect(wrapper.get('[data-testid="cloud-config-tab-vars"]').attributes('data-state')).toBe('active')
  })

  it('opens the hosted links when the address names them', async () => {
    route.query = { tab: 'links' }
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="link-host-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="cloud-var-panel"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="cloud-config-tab-links"]').attributes('data-state')).toBe('active')
  })

  it('keeps the tab in the address and swaps the panel when switching', async () => {
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="cloud-config-tab-links"]').trigger('mousedown')
    await flushPromises()
    expect(router.replace).toHaveBeenLastCalledWith({ query: { tab: 'links' } })
    expect(wrapper.find('[data-testid="link-host-panel"]').exists()).toBe(true)

    await wrapper.get('[data-testid="cloud-config-tab-vars"]').trigger('mousedown')
    await flushPromises()
    expect(router.replace).toHaveBeenLastCalledWith({ query: {} })
    expect(wrapper.find('[data-testid="cloud-var-panel"]').exists()).toBe(true)
  })

  it('does not touch the address when the open tab is chosen again', async () => {
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="cloud-config-tab-vars"]').trigger('mousedown')
    await flushPromises()
    expect(router.replace).not.toHaveBeenCalled()
  })
})
