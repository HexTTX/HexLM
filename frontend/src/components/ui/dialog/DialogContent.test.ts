/******************************************************************************
 *  File: frontend/src/components/ui/dialog/DialogContent.test.ts
 *  Description: Frontend module for DialogContent test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-05
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { DialogDescription, DialogRoot, DialogTitle } from 'reka-ui'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import DialogContent from './DialogContent.vue'
import DialogScrollContent from './DialogScrollContent.vue'

const scrollContentPath = resolve(process.cwd(), 'src/components/ui/dialog/DialogScrollContent.vue')

describe('DialogContent', () => {
  async function mountProbe(dismissible: boolean | undefined) {
    const closes: boolean[] = []
    const wrapper = mount({
      components: { DialogRoot, DialogContent, DialogDescription, DialogTitle },
      setup: () => ({ dismissible, onUpdate: (open: boolean) => closes.push(open) }),
      template: `
        <DialogRoot :open="true" @update:open="onUpdate">
          <DialogContent data-testid="dismiss-probe" :dismissible="dismissible">
            <DialogTitle>Probe title</DialogTitle>
            <DialogDescription>Probe description</DialogDescription>
          </DialogContent>
        </DialogRoot>
      `
    }, { attachTo: document.body })
    await wrapper.vm.$nextTick()
    return { wrapper, closes }
  }

  it('closes on Escape and shows the close button by default', async () => {
    const { wrapper, closes } = await mountProbe(undefined)

    const probe = document.querySelector('[data-testid="dismiss-probe"]')
    expect(probe?.querySelector('.sr-only')?.textContent).toBe('Close')
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await wrapper.vm.$nextTick()
    expect(closes).toEqual([false])

    wrapper.unmount()
  })

  it('stays open on Escape without a close button when it is not dismissible', async () => {
    const { wrapper, closes } = await mountProbe(false)

    const probe = document.querySelector('[data-testid="dismiss-probe"]')
    expect(probe).not.toBeNull()
    expect(probe?.querySelector('.sr-only')).toBeNull()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await wrapper.vm.$nextTick()
    expect(closes).toEqual([])

    wrapper.unmount()
  })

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
    expect(content?.className).toContain('z-modal')
    expect(document.querySelector('.z-modal-backdrop')).not.toBeNull()

    wrapper.unmount()
  })

  it('animates the scrollable dialog panel on open and close', () => {
    const source = readFileSync(scrollContentPath, 'utf8').replace(/\r\n/g, '\n')

    expect(source).toContain('DialogOverlay\n      class="fixed inset-0 z-modal-backdrop')
    expect(source).toContain('<div class="pointer-events-none fixed inset-0 z-modal grid place-items-center overflow-y-auto">')
    expect(source).toContain('data-[state=open]:animate-in')
    expect(source).toContain('data-[state=closed]:animate-out')
    expect(source).toContain('data-[state=closed]:zoom-out-95')
    expect(source).toContain('data-[state=open]:zoom-in-95')
    expect(source).toContain('data-[state=closed]:slide-out-to-top-[2%]')
    expect(source).toContain('data-[state=open]:slide-in-from-top-[2%]')
  })

  it('keeps the closed scroll-dialog portal layer from intercepting page input', async () => {
    const wrapper = mount({
      components: { DialogRoot, DialogScrollContent, DialogDescription, DialogTitle },
      template: `
        <DialogRoot :open="false">
          <DialogScrollContent>
            <DialogTitle>Closed dialog</DialogTitle>
            <DialogDescription>Closed dialog description</DialogDescription>
          </DialogScrollContent>
        </DialogRoot>
      `
    }, {
      attachTo: document.body
    })

    await wrapper.vm.$nextTick()

    const portalLayer = document.querySelector('.fixed.inset-0.z-modal.grid.place-items-center')
    expect(portalLayer).not.toBeNull()
    expect(portalLayer?.className).toContain('pointer-events-none')
    expect(document.querySelector('[role="dialog"]')).toBeNull()

    wrapper.unmount()
  })

  it('applies close button classes supplied by scrollable dialog consumers', async () => {
    const wrapper = mount({
      components: { DialogRoot, DialogScrollContent, DialogDescription, DialogTitle },
      template: `
        <DialogRoot :open="true">
          <DialogScrollContent close-class="max-sm:top-2">
            <DialogTitle>Probe title</DialogTitle>
            <DialogDescription>Probe description</DialogDescription>
          </DialogScrollContent>
        </DialogRoot>
      `
    }, {
      attachTo: document.body
    })

    await wrapper.vm.$nextTick()

    const portalLayer = document.querySelector('.fixed.inset-0.z-modal.grid.place-items-center')
    const scrollDialog = document.querySelector('[role="dialog"]')
    const closeButton = Array.from(document.body.querySelectorAll('button')).find(button => button.textContent?.includes('Close'))
    expect(portalLayer?.className).toContain('pointer-events-none')
    expect(scrollDialog?.className).toContain('pointer-events-auto')
    expect(closeButton?.className).toContain('max-sm:top-2')

    wrapper.unmount()
  })
})
