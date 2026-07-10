import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import DialogFooter from './DialogFooter.vue'

describe('DialogFooter', () => {
  it('keeps mobile primary and cancel actions side by side', () => {
    const wrapper = mount(DialogFooter, {
      slots: {
        default: '<button>取消</button><button>保存</button>'
      }
    })

    expect(wrapper.classes()).toEqual(expect.arrayContaining([
      'flex-row-reverse',
      'justify-start',
      'gap-2',
      'sm:flex-row',
      'sm:justify-end'
    ]))
    expect(wrapper.classes()).not.toContain('flex-col-reverse')
  })
})
