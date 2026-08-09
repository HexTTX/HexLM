import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import ShopOrderQueryDialog from './ShopOrderQueryDialog.vue'
import { publicApi } from '@/lib/axios'

const route = reactive<{ params: Record<string, string>; query: Record<string, string> }>({
  params: { shopKey: 'demo-shop' },
  query: {},
})
const push = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push }),
}))

vi.mock('@/lib/axios', () => ({
  publicApi: { post: vi.fn() },
}))

const mockedPost = vi.mocked(publicApi.post)

function mountDialog() {
  return mount(ShopOrderQueryDialog, {
    props: { open: true },
    global: {
      stubs: {
        Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
        DialogContent: { template: '<div><slot /></div>' },
        DialogDescription: { template: '<div><slot /></div>' },
        DialogFooter: { template: '<div><slot /></div>' },
        DialogHeader: { template: '<div><slot /></div>' },
        DialogTitle: { template: '<div><slot /></div>' },
      },
    },
  })
}

describe('ShopOrderQueryDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    route.params = { shopKey: 'demo-shop' }
    route.query = {}
  })

  afterEach(() => sessionStorage.clear())

  it('authorizes with a short-lived token and routes without placing secrets in the URL', async () => {
    mockedPost.mockResolvedValueOnce({ data: { order_no: 'ORDER-1', order_token: 'token-1' } })
    const wrapper = mountDialog()
    await wrapper.get('#shop-order-query-no').setValue('ORDER-1')
    await wrapper.get('#shop-order-query-password').setValue('query-pass-1')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(sessionStorage.getItem('hexlm-shop-order-token:ORDER-1')).toBe('token-1')
    expect(push).toHaveBeenCalledWith('/shop/demo-shop/orders/ORDER-1')
    expect(push.mock.calls[0]?.[0]).not.toContain('query-pass-1')
    expect(push.mock.calls[0]?.[0]).not.toContain('token-1')
  })

  it('moves from recovery request to verification reset and then back to authorization', async () => {
    mockedPost
      .mockResolvedValueOnce({ data: { recovery_id: 'generation-1' } })
      .mockResolvedValueOnce({ data: { message: '查询密码已更新' } })
    const wrapper = mountDialog()
    await wrapper.get('[data-testid="shop-order-forgot-password"]').trigger('click')
    await wrapper.get('#shop-order-recovery-no').setValue('ORDER-2')
    await wrapper.get('#shop-order-recovery-email').setValue('buyer@example.test')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('验证码')
    expect(wrapper.find('#shop-order-recovery-code').exists()).toBe(true)

    await wrapper.get('#shop-order-recovery-code').setValue('123456')
    await wrapper.get('#shop-order-new-password').setValue('new-pass-1')
    await wrapper.get('#shop-order-confirm-password').setValue('new-pass-1')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain('查询密码已更新')
    expect(wrapper.find('#shop-order-query-no').exists()).toBe(true)
    expect(mockedPost).toHaveBeenNthCalledWith(2, '/api/shop/orders/ORDER-2/reset-query-password', expect.objectContaining({
      recovery_id: 'generation-1', code: '123456', password: 'new-pass-1',
    }), expect.any(Object))
  })
})
