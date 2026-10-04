import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import SegmentedSlider from './SegmentedSlider.vue'

const options = [
  { value: 'relaxed', label: '宽松' },
  { value: 'standard', label: '标准' },
  { value: 'strict', label: '严格' }
]

function mountSlider(modelValue = 'standard') {
  return mount(SegmentedSlider, {
    props: { modelValue, options, dataTestId: 'risk' }
  })
}

describe('SegmentedSlider', () => {
  it('positions the pill over the selected option and sizes it to one tile', () => {
    const pill = mountSlider('strict').get('[data-testid="risk-pill"]')

    // jsdom normalises the calc() expression, so only check its ingredients.
    expect(pill.attributes('style')).toMatch(/width: calc\(.*100%.*0\.5rem/)
    expect(pill.attributes('style')).toContain('transform: translateX(200%)')
  })

  it('renders one bordered track with borderless text options', () => {
    const wrapper = mountSlider()

    expect(wrapper.get('[role="radiogroup"]').classes()).toEqual(expect.arrayContaining(['rounded-lg', 'border', 'p-1']))
    // Same height as an h-9 input so the slider lines up with inputs in a form row.
    expect(wrapper.get('[role="radiogroup"]').classes()).toContain('h-9')
    for (const value of ['relaxed', 'standard', 'strict']) {
      expect(wrapper.get(`[data-testid="risk-${value}"]`).classes().some(name => name.startsWith('border'))).toBe(false)
    }
    expect(wrapper.get('[data-testid="risk-relaxed"]').classes()).toContain('text-muted-foreground')
  })

  it('slides with the same 400ms curve as the page tabs and respects reduced motion', () => {
    const pill = mountSlider().get('[data-testid="risk-pill"]')

    expect(pill.classes()).toEqual(expect.arrayContaining([
      'transition-transform',
      'duration-[400ms]',
      'ease-[cubic-bezier(0.32,0.72,0,1)]',
      'motion-reduce:transition-none'
    ]))
  })

  it('styles the pill like a selected authorization tile', () => {
    const pill = mountSlider().get('[data-testid="risk-pill"]')

    expect(pill.classes()).toEqual(expect.arrayContaining(['border', 'border-primary', 'bg-primary/10']))
    expect(mountSlider().get('[data-testid="risk-standard"]').classes()).toContain('text-primary')
  })

  it('works as a radio group with roving focus', () => {
    const wrapper = mountSlider()

    expect(wrapper.find('[role="radiogroup"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="risk-standard"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-testid="risk-standard"]').attributes('tabindex')).toBe('0')
    expect(wrapper.get('[data-testid="risk-strict"]').attributes('tabindex')).toBe('-1')
  })

  it('emits on click and ignores clicks on the current option', async () => {
    const wrapper = mountSlider()

    await wrapper.get('[data-testid="risk-standard"]').trigger('click')
    await wrapper.get('[data-testid="risk-strict"]').trigger('click')

    expect(wrapper.emitted('update:modelValue')).toEqual([['strict']])
  })

  it('moves the selection with arrow keys and wraps around', async () => {
    const wrapper = mountSlider('strict')

    await wrapper.get('[role="radiogroup"]').trigger('keydown', { key: 'ArrowRight' })
    await wrapper.get('[role="radiogroup"]').trigger('keydown', { key: 'ArrowLeft' })

    expect(wrapper.emitted('update:modelValue')).toEqual([['relaxed'], ['standard']])
  })

  it('greys out a disabled option and steps over it with the arrow keys', async () => {
    const wrapper = mount(SegmentedSlider, {
      props: { modelValue: 'relaxed', options: options.map(option => ({ ...option, disabled: option.value === 'standard' })), dataTestId: 'risk' }
    })

    const standard = wrapper.get('[data-testid="risk-standard"]')
    expect(standard.attributes('disabled')).toBeDefined()
    expect(standard.classes()).toEqual(expect.arrayContaining(['cursor-not-allowed', 'opacity-50']))
    await wrapper.get('[role="radiogroup"]').trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.emitted('update:modelValue')).toEqual([['strict']])
  })
})
