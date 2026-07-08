import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { DialogDescription, DialogRoot, DialogTitle } from 'reka-ui'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import DialogContent from './DialogContent.vue'

const scrollContentPath = resolve(process.cwd(), 'src/components/ui/dialog/DialogScrollContent.vue')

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
    expect(content?.className).toContain('w-[calc(100vw-1rem)]')
    expect(content?.className).toContain('max-h-[calc(100dvh-1rem)]')
    expect(content?.className).toContain('overflow-y-auto')
    expect(content?.className).toContain('p-4')
    expect(content?.className).toContain('sm:p-6')

    wrapper.unmount()
  })

  it('animates the scrollable dialog panel on open and close', () => {
    const source = readFileSync(scrollContentPath, 'utf8')

    expect(source).toContain('data-[state=open]:animate-in')
    expect(source).toContain('data-[state=closed]:animate-out')
    expect(source).toContain('data-[state=closed]:zoom-out-95')
    expect(source).toContain('data-[state=open]:zoom-in-95')
    expect(source).toContain('data-[state=closed]:slide-out-to-top-[2%]')
    expect(source).toContain('data-[state=open]:slide-in-from-top-[2%]')
  })
})
