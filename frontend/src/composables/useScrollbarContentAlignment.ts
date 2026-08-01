import { nextTick, onBeforeUnmount, onMounted, ref, type ComponentPublicInstance } from 'vue'

export function useScrollbarContentAlignment() {
  const scrollContainer = ref<HTMLElement | null>(null)
  const contentContainer = ref<HTMLElement | null>(null)
  let resizeObserver: ResizeObserver | null = null

  function syncScrollbarWidth() {
    const container = scrollContainer.value
    const content = contentContainer.value
    if (!container || !content) return

    const scrollbarWidth = Math.max(0, container.offsetWidth - container.clientWidth)
    content.style.marginRight = scrollbarWidth > 0 ? `-${scrollbarWidth}px` : ''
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
    setContentContainer,
    setScrollContainer,
  }
}
