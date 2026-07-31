import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { h } from 'vue'
import Collapsible from './Collapsible.vue'
import CollapsibleContent from './CollapsibleContent.vue'
import CollapsibleTrigger from './CollapsibleTrigger.vue'

describe('Collapsible', () => {
  it('toggles content from the trigger', async () => {
    const wrapper = mount(Collapsible, {
      slots: {
        default: () => [
          h(CollapsibleTrigger, { asChild: true }, () => h('button', '背景图片')),
          h(CollapsibleContent, {}, () => h('div', { 'data-testid': 'background-editor' }, 'editor')),
        ],
      },
    })

    expect(wrapper.find('[data-testid="background-editor"]').exists()).toBe(false)
    await wrapper.get('button').trigger('click')
    expect(wrapper.find('[data-testid="background-editor"]').exists()).toBe(true)
  })
})
