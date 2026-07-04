import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { DialogDescription, DialogRoot, DialogTitle } from 'reka-ui'
import DialogContent from './DialogContent.vue'

describe('DialogContent', () => {
  it('forwards non-prop attributes to the inner dialog content element', async () => {
    const wrapper = mount({
      components: { DialogRoot, DialogContent, DialogDescription, DialogTitle },
      template: `
        <DialogRoot :open="true">
          <DialogContent data-testid="dialog-content-probe" aria-label="Probe dialog">
            <DialogTitle>Probe title</DialogTitle>
            <DialogDescription>Probe description</DialogDescription>
            Probe
          </DialogContent>
        </DialogRoot>
      `
    }, {
      attachTo: document.body
    })

    await wrapper.vm.$nextTick()

    const content = document.querySelector('[data-testid="dialog-content-probe"]')
    expect(content).not.toBeNull()
    expect(content?.getAttribute('aria-label')).toBe('Probe dialog')
    expect(content?.textContent).toContain('Probe')

    wrapper.unmount()
  })
})
