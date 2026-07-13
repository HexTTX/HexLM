import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { AlertTriangle } from 'lucide-vue-next'
import UserBatchConfirmDialog from './UserBatchConfirmDialog.vue'

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

function mountBatchConfirmDialog() {
  return mount(UserBatchConfirmDialog, {
    props: {
      open: true,
      selectedCount: 2,
      isProcessing: false,
      action: {
        type: 'frozen',
        label: '冻结',
        description: '用户将被冻洁，登录失败但时间不流逝',
        color: 'text-primary',
        icon: AlertTriangle
      }
    }
  })
}

describe('UserBatchConfirmDialog', () => {
  it('uses the compact card-style confirmation layout', () => {
    const wrapper = mountBatchConfirmDialog()

    expect(wrapper.text()).toContain('确定要对 2 个用户执行冻结操作')
    expect(wrapper.text()).not.toContain('此操作将应用到所有已选用户。')
    expect(wrapper.text()).toContain('确认冻结')
    expect(wrapper.findAll('.sm\\:hidden')).toHaveLength(1)
    expect(wrapper.findAll('.sm\\:border-b')).toHaveLength(1)
    expect(wrapper.findAll('.sm\\:border-t')).toHaveLength(0)
    expect(wrapper.get('[data-testid="user-batch-confirm-panel"]').classes()).toContain('sm:border-0')
    expect(wrapper.get('[data-testid="user-batch-confirm-actions"]').classes()).toEqual(expect.arrayContaining(['sm:ml-auto', 'sm:shrink-0']))
  })

  it('emits confirmation and disables the primary action while processing', async () => {
    const wrapper = mountBatchConfirmDialog()
    const confirmButton = wrapper.findAll('button').find(button => button.text().trim() === '确认冻结')
    if (!confirmButton) throw new Error('Confirm button not found')

    await confirmButton.trigger('click')
    expect(wrapper.emitted('confirm')).toHaveLength(1)

    await wrapper.setProps({ isProcessing: true })
    expect(confirmButton.attributes('disabled')).toBeDefined()
  })
})
