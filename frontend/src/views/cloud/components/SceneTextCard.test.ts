import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SceneTextCard from './SceneTextCard.vue'
import api from '@/lib/axios'
import { SCENE_DEFINITIONS, type SceneText } from '@/types/push'

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }

vi.mock('@/lib/axios', () => ({ default: { put: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

vi.mock('@/components/ui/switch', () => ({
  Switch: {
    name: 'Switch',
    props: ['modelValue', 'disabled'],
    emits: ['update:modelValue'],
    template: '<button type="button" role="switch" :aria-checked="String(modelValue)" :disabled="disabled" @click="$emit(\'update:modelValue\', !modelValue)" />'
  }
}))

const mockedPut = vi.mocked(api.put)
const expiry = SCENE_DEFINITIONS[0]!

function mountCard(text: SceneText | null = null) {
  return mount(SceneTextCard, { props: { definition: expiry, appId: 'app-1', text } })
}

describe('SceneTextCard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('stays off until it has a body and fills the example', async () => {
    const wrapper = mountCard()

    const toggle = wrapper.get('[data-testid="scene-text-expiry_ahead-enabled"]')
    expect(toggle.attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="scene-text-expiry_ahead-preview"]').text()).toBe('还没写正文，这个场景不会发')
    expect(wrapper.get('[data-testid="scene-text-expiry_ahead-save"]').attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="scene-text-expiry_ahead-example"]').trigger('click')
    expect((wrapper.get('[data-testid="scene-text-expiry_ahead-content"]').element as HTMLTextAreaElement).value).toBe(expiry.example)
    expect(wrapper.get('[data-testid="scene-text-expiry_ahead-enabled"]').attributes('disabled')).toBeUndefined()
    // The preview fills the placeholders with sample values.
    const preview = wrapper.get('[data-testid="scene-text-expiry_ahead-preview"]').text()
    expect(preview).toMatch(/^发出去是这样：你的时长将在 \d{4}-\d{2}-\d{2} \d{2}:\d{2} 到期，还剩 3 天/)
  })

  it('inserts a placeholder and saves the text switched on', async () => {
    mockedPut.mockResolvedValue({ data: { scene: 'expiry_ahead', enabled: true, content: '还剩 {剩余天数} 天' } })
    const wrapper = mountCard()

    await wrapper.get('[data-testid="scene-text-expiry_ahead-content"]').setValue('还剩  天')
    const textarea = wrapper.get('[data-testid="scene-text-expiry_ahead-content"]').element as HTMLTextAreaElement
    textarea.setSelectionRange(3, 3)
    const [, daysLeft] = wrapper.findAll('[data-testid="scene-text-expiry_ahead-slot"]')
    await daysLeft!.trigger('click')
    await flushPromises()
    expect(textarea.value).toBe('还剩 {剩余天数} 天')
    // The caret lands right after the placeholder, so typing carries on from there.
    expect(textarea.selectionStart).toBe('还剩 {剩余天数}'.length)

    await wrapper.get('[data-testid="scene-text-expiry_ahead-enabled"]').trigger('click')
    await wrapper.get('[data-testid="scene-text-expiry_ahead-save"]').trigger('click')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('/cloud/scene-texts/expiry_ahead', { app_id: 'app-1', enabled: true, content: '还剩 {剩余天数} 天' })
    expect(toast.success).toHaveBeenCalledWith('已保存到期前提醒')
    expect(wrapper.emitted('saved')).toHaveLength(1)
  })

  it('turns off and deletes the text when the body is cleared', async () => {
    mockedPut.mockResolvedValue({ data: { scene: 'expiry_ahead', enabled: false, content: '' } })
    const wrapper = mountCard({ text_id: 't-1', app_id: 'app-1', scene: 'expiry_ahead', variant: '', enabled: true, style_id: 0, content: '快到期了', updated_at: '' })

    expect(wrapper.get('[data-testid="scene-text-expiry_ahead-enabled"]').attributes('aria-checked')).toBe('true')
    await wrapper.get('[data-testid="scene-text-expiry_ahead-content"]').setValue('')
    expect(wrapper.get('[data-testid="scene-text-expiry_ahead-enabled"]').attributes('aria-checked')).toBe('false')
    await wrapper.get('[data-testid="scene-text-expiry_ahead-save"]').trigger('click')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('/cloud/scene-texts/expiry_ahead', { app_id: 'app-1', enabled: false, content: '' })
    expect(toast.success).toHaveBeenCalledWith('已删除到期前提醒的文案')
  })

  it('says why a save was refused', async () => {
    mockedPut.mockRejectedValue({ status: 400, message: '不认识的占位符 {姓名}' })
    const wrapper = mountCard()
    await wrapper.get('[data-testid="scene-text-expiry_ahead-content"]').setValue('{姓名} 你好')
    await wrapper.get('[data-testid="scene-text-expiry_ahead-save"]').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('不认识的占位符 {姓名}')
  })
})
