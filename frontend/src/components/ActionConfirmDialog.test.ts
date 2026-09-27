import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { Power } from 'lucide-vue-next'
import ActionConfirmDialog from './ActionConfirmDialog.vue'

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

function mountActionConfirmDialog(overrides?: Record<string, unknown>) {
  return mount(ActionConfirmDialog, {
    props: {
      open: true,
      title: '确认禁用',
      description: '确定要对 Demo 应用执行禁用操作',
      confirmText: '确认禁用',
      confirmVariant: 'destructive',
      icon: Power,
      iconClass: 'text-destructive',
      dataTestId: 'test-action-confirm',
      ...overrides
    }
  })
}

describe('ActionConfirmDialog', () => {
  it('renders the shared notice panel with the same responsive layout as the delete confirmation', () => {
    const wrapper = mountActionConfirmDialog({ notice: '禁用后在线用户会立即掉线' })

    const panel = wrapper.get('[data-testid="test-action-confirm-panel"]')
    expect(panel.text()).toContain('禁用后在线用户会立即掉线')
    expect(panel.text()).toContain('操作说明')
    // pt-9 leaves room for the phone-only corner badge so long notices never run under it.
    expect(panel.classes()).toEqual(expect.arrayContaining(['pt-9', 'sm:border-0', 'sm:bg-transparent']))
    expect(wrapper.get('[data-testid="test-action-confirm-actions"]').classes()).toEqual(expect.arrayContaining(['sm:ml-auto', 'sm:shrink-0']))
    expect(wrapper.get('[data-testid="test-action-confirm-title"]').classes()).toContain('text-destructive')
  })

  it('shows a shorter phone wording of the notice when one is given', () => {
    const wrapper = mountActionConfirmDialog({ notice: '禁用后在线用户会立即掉线，直到重新启用', noticeShort: '禁用后在线用户立即掉线' })

    const short = wrapper.get('[data-testid="test-action-confirm-notice-short"]')
    expect(short.text()).toBe('禁用后在线用户立即掉线')
    expect(short.classes()).toContain('sm:hidden')
    const full = wrapper.findAll('[data-testid="test-action-confirm-panel"] span').find(span => span.text() === '禁用后在线用户会立即掉线，直到重新启用')
    expect(full?.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:inline']))
  })

  it('omits the notice panel when no notice is given, keeping slot-only callers unchanged', () => {
    const wrapper = mountActionConfirmDialog()

    expect(wrapper.find('[data-testid="test-action-confirm-panel"]').exists()).toBe(false)
  })

  it('places the aside slot at the right end of the description row, stacking on phones', () => {
    const wrapper = mount(ActionConfirmDialog, {
      props: { open: true, title: 't', description: '确定要对「Demo」执行禁用操作', confirmText: 'ok', dataTestId: 'test-action-confirm' },
      slots: { aside: '当前在线 3 人' }
    })

    const row = wrapper.get('[data-testid="test-action-confirm-description-row"]')
    expect(row.text()).toContain('确定要对「Demo」执行禁用操作')
    expect(row.classes()).toEqual(expect.arrayContaining(['flex-col', 'sm:flex-row', 'sm:justify-between']))
    expect(wrapper.get('[data-testid="test-action-confirm-aside"]').text()).toBe('当前在线 3 人')
  })

  it('renders a plain description row when no aside slot is given', () => {
    const wrapper = mountActionConfirmDialog()

    expect(wrapper.find('[data-testid="test-action-confirm-description-row"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('确定要对 Demo 应用执行禁用操作')
  })

  it('renders the body slot above the action row and honours confirmDisabled', () => {
    const wrapper = mount(ActionConfirmDialog, {
      props: { open: true, title: 't', confirmText: '确认删除', confirmDisabled: true, dataTestId: 'test-action-confirm' },
      slots: { body: '<input id="type-to-confirm" />' }
    })

    expect(wrapper.get('[data-testid="test-action-confirm-body"]').find('#type-to-confirm').exists()).toBe(true)
    const confirmButton = wrapper.findAll('button').find(button => button.text().includes('确认删除'))
    expect(confirmButton?.attributes('disabled')).toBeDefined()
    const cancelButton = wrapper.findAll('button').find(button => button.text().includes('取消'))
    expect(cancelButton?.attributes('disabled')).toBeUndefined()
  })

  it('emits confirm, and disables both buttons while processing', async () => {
    const wrapper = mountActionConfirmDialog({ notice: 'n' })
    const confirmButton = wrapper.findAll('button').find(button => button.text().includes('确认禁用'))
    await confirmButton?.trigger('click')
    expect(wrapper.emitted('confirm')).toHaveLength(1)

    await wrapper.setProps({ isProcessing: true })
    for (const button of wrapper.findAll('button')) {
      expect(button.attributes('disabled')).toBeDefined()
    }
  })
})
