import { beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { useAppData, useAppWatch } from './useAppData'
import { useAppStore, type App } from '@/stores/app'
import { useToast } from '@/composables/useToast'

interface TestItem {
  id: string
  name: string
}

const activeApp: App = { app_id: 'app-1', name: 'App 1', status: 'active' }
const secondApp: App = { app_id: 'app-2', name: 'App 2', status: 'active' }

function seedApps() {
  const appStore = useAppStore()
  appStore.apps.push(activeApp, secondApp)
  appStore.setCurrentApp(activeApp.app_id)
  return appStore
}

async function flushWatchers() {
  await nextTick()
  await Promise.resolve()
}

describe('useAppData', () => {
  beforeEach(() => {
    localStorage.clear()
    setActivePinia(createPinia())
    const toast = useToast()
    toast.toasts.value.splice(0)
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
  })

  it('keeps initial data and skips immediate loading when disabled', async () => {
    seedApps()
    const fetchFn = vi.fn<(appId: string) => Promise<TestItem[]>>()
    const initialData = [{ id: 'cached', name: 'Cached Item' }]

    const result = useAppData<TestItem>({
      fetchFn,
      immediate: false,
      initialData
    })

    await flushWatchers()

    expect(fetchFn).not.toHaveBeenCalled()
    expect(result.data.value).toEqual(initialData)
    expect(result.loading.value).toBe(false)
    expect(result.error.value).toBeNull()
    expect(result.currentAppId.value).toBe(activeApp.app_id)
  })

  it('loads data immediately for current app and calls success callback', async () => {
    seedApps()
    const items = [{ id: 'item-1', name: 'Item 1' }]
    const fetchFn = vi.fn<(appId: string) => Promise<TestItem[]>>().mockResolvedValue(items)
    const onSuccess = vi.fn()

    const result = useAppData<TestItem>({
      fetchFn,
      onSuccess
    })

    await flushWatchers()

    expect(fetchFn).toHaveBeenCalledWith(activeApp.app_id)
    expect(result.data.value).toEqual(items)
    expect(result.loading.value).toBe(false)
    expect(result.error.value).toBeNull()
    expect(onSuccess).toHaveBeenCalledWith(items)
  })

  it('loads data when current app changes and refreshes manually', async () => {
    const appStore = seedApps()
    const fetchFn = vi.fn<(appId: string) => Promise<TestItem[]>>()
      .mockResolvedValueOnce([{ id: 'item-1', name: 'Item 1' }])
      .mockResolvedValueOnce([{ id: 'item-2', name: 'Item 2' }])
      .mockResolvedValueOnce([{ id: 'item-2-refresh', name: 'Item 2 Refresh' }])

    const result = useAppData<TestItem>({ fetchFn })
    await flushWatchers()

    appStore.setCurrentApp(secondApp.app_id)
    await flushWatchers()

    expect(fetchFn).toHaveBeenNthCalledWith(2, secondApp.app_id)
    expect(result.data.value).toEqual([{ id: 'item-2', name: 'Item 2' }])

    await result.refresh()

    expect(fetchFn).toHaveBeenNthCalledWith(3, secondApp.app_id)
    expect(result.data.value).toEqual([{ id: 'item-2-refresh', name: 'Item 2 Refresh' }])
  })

  it('records errors, calls error callback and shows toast when loading fails', async () => {
    seedApps()
    const error = new Error('load failed')
    const fetchFn = vi.fn<(appId: string) => Promise<TestItem[]>>().mockRejectedValue(error)
    const onError = vi.fn()
    const toast = useToast()

    const result = useAppData<TestItem>({
      fetchFn,
      onError
    })

    await flushWatchers()

    expect(result.error.value).toBe(error)
    expect(result.loading.value).toBe(false)
    expect(onError).toHaveBeenCalledWith(error)
    expect(toast.toasts.value).toHaveLength(1)
    expect(toast.toasts.value[0]).toMatchObject({
      message: '数据加载失败',
      type: 'error'
    })
    expect(console.error).toHaveBeenCalled()
  })

  it('does not refresh when current app is missing', async () => {
    const fetchFn = vi.fn<(appId: string) => Promise<TestItem[]>>()
    const result = useAppData<TestItem>({
      fetchFn,
      immediate: false
    })

    await result.refresh()

    expect(fetchFn).not.toHaveBeenCalled()
  })
})

describe('useAppWatch', () => {
  beforeEach(() => {
    localStorage.clear()
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('calls callback immediately and when current app changes', async () => {
    const appStore = seedApps()
    const callback = vi.fn()

    const result = useAppWatch(callback)
    await flushWatchers()

    appStore.setCurrentApp(secondApp.app_id)
    await flushWatchers()

    expect(callback).toHaveBeenNthCalledWith(1, activeApp.app_id)
    expect(callback).toHaveBeenNthCalledWith(2, secondApp.app_id)
    expect(result.currentAppId).toBe(activeApp.app_id)
    expect(result.currentApp).toEqual(activeApp)
  })

  it('supports disabling immediate callback', async () => {
    const appStore = seedApps()
    const callback = vi.fn()

    useAppWatch(callback, false)
    await flushWatchers()

    expect(callback).not.toHaveBeenCalled()

    appStore.setCurrentApp(secondApp.app_id)
    await flushWatchers()

    expect(callback).toHaveBeenCalledWith(secondApp.app_id)
  })
})
