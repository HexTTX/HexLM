/******************************************************************************
 *  File: frontend/src/composables/useScrollbarContentAlignment.ts
 *  Description: Frontend module for useScrollbarContentAlignment, exporting ScrollbarContentAlignmentOptions, useScrollbarContentAlignment
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-01
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { nextTick, onBeforeUnmount, onMounted, ref, type ComponentPublicInstance } from 'vue'

export interface ScrollbarContentAlignmentOptions {
  /**
   * Keep content inside the scrollbar instead of extending beneath it.
   * Use when the trailing edge of each row carries meaningful content
   * (e.g. right-aligned values) that an overlay scrollbar would cover.
   */
  paddingMode?: boolean
}

export function useScrollbarContentAlignment(options: ScrollbarContentAlignmentOptions = {}) {
  const scrollContainer = ref<HTMLElement | null>(null)
  const contentContainer = ref<HTMLElement | null>(null)
  const scrollbarWidth = ref(0)
  let resizeObserver: ResizeObserver | null = null

  function syncScrollbarWidth() {
    const container = scrollContainer.value
    const content = contentContainer.value
    scrollbarWidth.value = container ? Math.max(0, container.offsetWidth - container.clientWidth) : 0
    if (!container || !content) return

    if (options.paddingMode) {
      content.style.paddingRight = scrollbarWidth.value > 0 ? `${scrollbarWidth.value}px` : ''
    } else {
      content.style.marginRight = scrollbarWidth.value > 0 ? `-${scrollbarWidth.value}px` : ''
    }
  }

  function observeContainers() {
    resizeObserver?.disconnect()
    resizeObserver = null
    if (typeof ResizeObserver === 'undefined') return

    resizeObserver = new ResizeObserver(syncScrollbarWidth)
    if (scrollContainer.value) resizeObserver.observe(scrollContainer.value)
    if (contentContainer.value) resizeObserver.observe(contentContainer.value)
  }

  function setScrollContainer(element: Element | ComponentPublicInstance | null) {
    const nextElement = element instanceof HTMLElement ? element : null
    if (scrollContainer.value === nextElement) return
    scrollContainer.value = nextElement
    syncScrollbarWidth()
    observeContainers()
  }

  function setContentContainer(element: Element | ComponentPublicInstance | null) {
    const nextElement = element instanceof HTMLElement ? element : null
    if (contentContainer.value === nextElement) return
    contentContainer.value = nextElement
    syncScrollbarWidth()
    observeContainers()
  }

  onMounted(() => {
    window.addEventListener('resize', syncScrollbarWidth)
    void nextTick(() => {
      syncScrollbarWidth()
      observeContainers()
    })
  })

  onBeforeUnmount(() => {
    window.removeEventListener('resize', syncScrollbarWidth)
    resizeObserver?.disconnect()
    resizeObserver = null
  })

  return {
    contentContainer,
    scrollContainer,
    scrollbarWidth,
    setContentContainer,
    setScrollContainer,
  }
}
