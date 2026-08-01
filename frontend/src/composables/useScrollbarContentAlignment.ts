import { nextTick, onBeforeUnmount, onMounted, ref, type ComponentPublicInstance } from 'vue'

export function useScrollbarContentAlignment() {
  const scrollContainer = ref<HTMLElement | null>(null)
  const contentContainer = ref<HTMLElement | null>(null)
  let contentResizeObserver: ResizeObserver | null = null

  function syncScrollbarWidth() {
    const container = scrollContainer.value
    const content = contentContainer.value
    if (!container || !content) return

    const scrollbarWidth = Math.max(0, container.offsetWidth - container.clientWidth)
    content.style.marginRight = scrollbarWidth > 0 ? `-${scrollbarWidth}px` : ''
  }

  function setScrollContainer(element: Element | ComponentPublicInstance | null) {
    scrollContainer.value = element instanceof HTMLElement ? element : null
  }

  function setContentContainer(element: Element | ComponentPublicInstance | null) {
    contentContainer.value = element instanceof HTMLElement ? element : null
  }

  onMounted(() => {
    window.addEventListener('resize', syncScrollbarWidth)
    void nextTick(() => {
      syncScrollbarWidth()
      if (typeof ResizeObserver === 'undefined' || !contentContainer.value) return

      contentResizeObserver = new ResizeObserver(syncScrollbarWidth)
      contentResizeObserver.observe(contentContainer.value)
    })
  })

  onBeforeUnmount(() => {
    window.removeEventListener('resize', syncScrollbarWidth)
    contentResizeObserver?.disconnect()
  })

  return {
    contentContainer,
    scrollContainer,
    setContentContainer,
    setScrollContainer,
  }
}
