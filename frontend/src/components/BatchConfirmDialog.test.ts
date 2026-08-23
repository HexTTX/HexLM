/******************************************************************************
 *  File: frontend/src/components/BatchConfirmDialog.test.ts
 *  Description: Frontend module for BatchConfirmDialog test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-23
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { AlertTriangle } from 'lucide-vue-next'
import BatchConfirmDialog from './BatchConfirmDialog.vue'

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

function mountBatchConfirmDialog(overrides?: Record<string, unknown>) {
  return mount(BatchConfirmDialog, {
    props: {
      open: true,
      selectedCount: 2,
      isProcessing: false,
      dataTestId: 'test-batch-confirm',
      action: {
        type: 'frozen',
        label: '冻结',
        description: '用户将被冻结，登录失败但时间不流逝',
        color: 'text-primary',
        icon: AlertTriangle
      },
      ...overrides
    }
  })
}

describe('BatchConfirmDialog', () => {
  it('uses the compact card-style confirmation layout', () => {
    const wrapper = mountBatchConfirmDialog()

    expect(wrapper.text()).toContain('确定要对 2 个用户执行冻结操作')
    expect(wrapper.text()).toContain('确认冻结')
    expect(wrapper.findAll('.sm\\:hidden')).toHaveLength(1)
    expect(wrapper.findAll('.sm\\:border-b')).toHaveLength(1)
    expect(wrapper.findAll('.sm\\:border-t')).toHaveLength(0)
    expect(wrapper.get('[data-testid="test-batch-confirm-panel"]').classes()).toContain('sm:border-0')
    expect(wrapper.get('[data-testid="test-batch-confirm-actions"]').classes()).toEqual(expect.arrayContaining(['sm:ml-auto', 'sm:shrink-0']))
  })

  it('renders custom object label in description', () => {
    const wrapper = mountBatchConfirmDialog({ objectLabel: '张卡密' })
    expect(wrapper.text()).toContain('确定要对 2 张卡密执行冻结操作')
  })

  it('uses default dataTestId when not provided', () => {
    const wrapper = mount(BatchConfirmDialog, {
      props: {
        open: true,
        selectedCount: 1,
        isProcessing: false,
        action: { type: 'delete', label: '删除', description: '不可恢复', color: 'text-red-600', icon: AlertTriangle }
      }
    })
    expect(wrapper.find('[data-testid="batch-confirm-dialog"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="batch-confirm-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="batch-confirm-actions"]').exists()).toBe(true)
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

  it('renders dynamic icon from action', () => {
    const wrapper = mountBatchConfirmDialog()
    // The action.icon (AlertTriangle) should be rendered via <component :is>
    expect(wrapper.findComponent(AlertTriangle).exists()).toBe(true)
  })
})
