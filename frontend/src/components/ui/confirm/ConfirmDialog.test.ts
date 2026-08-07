import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ConfirmDialog from './ConfirmDialog.vue'
import { useConfirm } from '@/composables/useConfirm'

describe('ConfirmDialog', () => {
  it('uses constrained width and wraps multiline messages', async () => {
    const confirm = useConfirm()
    const wrapper = mount(ConfirmDialog, {
      global: {
        stubs: {
          Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
          DialogContent: { template: '<section :class="$attrs.class"><slot /></section>' },
          DialogHeader: { template: '<header><slot /></header>' },
          DialogTitle: { template: '<h2 :class="$attrs.class"><slot /></h2>' },
          DialogDescription: { template: '<p :class="$attrs.class"><slot /></p>' },
          DialogFooter: { template: '<footer :class="$attrs.class"><slot /></footer>' },
          Button: { template: '<button :class="$attrs.class" @click="$emit(\'click\')"><slot /></button>' }
        }
      }
    })

    void confirm.confirm({
      title: '删除收款渠道',
      message: '删除后将从列表中移除。\n现有配置与关联展示也会同步失效。',
      type: 'danger',
      confirmText: '确认删除'
    })
    await wrapper.vm.$nextTick()

    const content = wrapper.get('section')
    expect(content.classes()).toContain('w-[calc(100vw-2rem)]')
    expect(content.classes()).toContain('max-w-[420px]')

    const description = wrapper.get('p')
    expect(description.classes()).toContain('whitespace-pre-line')
    expect(description.classes()).toContain('break-words')
    expect(description.text()).toContain('现有配置与关联展示也会同步失效。')
  })
})
