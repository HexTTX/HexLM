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
  return mount(SceneTextCard, { props: { definition: expiry, appId: 'app-1', texts: text ? { '': text } : {} } })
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

    expect(mockedPut).toHaveBeenCalledWith('/cloud/scene-texts/expiry_ahead', { app_id: 'app-1', variant: '', enabled: true, content: '还剩 {剩余天数} 天' })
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

    expect(mockedPut).toHaveBeenCalledWith('/cloud/scene-texts/expiry_ahead', { app_id: 'app-1', variant: '', enabled: false, content: '' })
    expect(toast.success).toHaveBeenCalledWith('已删除到期前提醒的文案')
  })

  it('keeps the enforcement notice on and falls back to its neutral sentence', async () => {
    const notice = SCENE_DEFINITIONS.find(item => item.scene === 'enforce_notice')!
    mockedPut.mockResolvedValue({ data: { scene: 'enforce_notice', enabled: true, content: '' } })
    const wrapper = mount(SceneTextCard, {
      props: { definition: notice, appId: 'app-1', texts: { '': { text_id: 't-2', app_id: 'app-1', scene: 'enforce_notice', variant: '', enabled: true, style_id: 0, content: '{到期时间} 前不能免费换机', updated_at: '' } } },
    })

    // It must be said, so there is no switch to turn it off, only the badge.
    expect(wrapper.find('[data-testid="scene-text-enforce_notice-enabled"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="scene-text-enforce_notice-mandatory"]').text()).toBe('必发')
    expect(wrapper.get('[data-testid="scene-text-enforce_notice-rule"]').text()).toContain('风控处置生效时发给本人，处置结束即撤回')
    expect(wrapper.findAll('[data-testid="scene-text-enforce_notice-slot"]').map(slot => slot.text())).toEqual(['{到期时间}', '{处置}'])
    expect(wrapper.get('[data-testid="scene-text-enforce_notice-preview"]').text()).toMatch(/^发出去是这样：\d{4}-\d{2}-\d{2} \d{2}:\d{2} 前不能免费换机$/)

    // Cleared, the box shows the neutral sentence in grey and that is what goes out.
    await wrapper.get('[data-testid="scene-text-enforce_notice-content"]').setValue('')
    expect(wrapper.get('[data-testid="scene-text-enforce_notice-content"]').attributes('placeholder')).toBe(notice.defaultText)
    // The default names what was done, with a sample in the preview.
    expect(wrapper.get('[data-testid="scene-text-enforce_notice-preview"]').text()).toBe('发出去是这样：检测到异常使用，账号暂时不能免费更换新设备，到期后自动恢复。')
    await wrapper.get('[data-testid="scene-text-enforce_notice-save"]').trigger('click')
    await flushPromises()
    expect(mockedPut).toHaveBeenCalledWith('/cloud/scene-texts/enforce_notice', { app_id: 'app-1', variant: '', enabled: true, content: '' })
    expect(toast.success).toHaveBeenCalledWith('已恢复处置通知的默认文案')
  })

  it('keeps the appeal result in one card with a box per verdict and saves the box that changed', async () => {
    const result = SCENE_DEFINITIONS.find(item => item.scene === 'appeal_result')!
    mockedPut.mockResolvedValue({ data: { scene: 'appeal_result', variant: 'rejected', enabled: true, content: '申诉 {申诉号} 未通过' } })
    const approved: SceneText = { text_id: 't-3', app_id: 'app-1', scene: 'appeal_result', variant: 'approved', enabled: true, style_id: 0, content: '{申诉号} 通过了', updated_at: '' }
    const wrapper = mount(SceneTextCard, { props: { definition: result, appId: 'app-1', texts: { approved } } })

    expect(wrapper.get('[data-testid="scene-text-appeal_result-mandatory"]').text()).toBe('必发')
    expect(wrapper.findAll('label').map(label => label.text())).toEqual(['通过', '驳回'])
    expect((wrapper.get('[data-testid="scene-text-appeal_result-approved-content"]').element as HTMLTextAreaElement).value).toBe('{申诉号} 通过了')
    expect(wrapper.get('[data-testid="scene-text-appeal_result-approved-preview"]').text()).toBe('发出去是这样：A7K2M9QX 通过了')
    // Left blank, a verdict says its neutral sentence.
    expect(wrapper.get('[data-testid="scene-text-appeal_result-rejected-preview"]').text()).toBe('发出去是这样：你的申诉未通过，原处置保持不变。')

    // A placeholder goes into the box last focused.
    const rejected = wrapper.get('[data-testid="scene-text-appeal_result-rejected-content"]')
    await rejected.setValue('申诉  未通过')
    await rejected.trigger('focus');
    (rejected.element as HTMLTextAreaElement).setSelectionRange(3, 3)
    await wrapper.get('[data-testid="scene-text-appeal_result-slot"]').trigger('click')
    await flushPromises()
    expect((rejected.element as HTMLTextAreaElement).value).toBe('申诉 {申诉号} 未通过')

    await wrapper.get('[data-testid="scene-text-appeal_result-save"]').trigger('click')
    await flushPromises()
    expect(mockedPut).toHaveBeenCalledTimes(1)
    expect(mockedPut).toHaveBeenCalledWith('/cloud/scene-texts/appeal_result', { app_id: 'app-1', variant: 'rejected', enabled: true, content: '申诉 {申诉号} 未通过' })
    expect(toast.success).toHaveBeenCalledWith('已保存申诉结果')
    expect(wrapper.emitted('saved')).toHaveLength(1)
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
