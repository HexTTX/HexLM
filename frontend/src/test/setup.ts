const createMemoryStorage = (): Storage => {
  const items = new Map<string, string>()

  return {
    get length() {
      return items.size
    },
    clear() {
      items.clear()
    },
    getItem(key: string) {
      return items.get(key) ?? null
    },
    key(index: number) {
      return Array.from(items.keys())[index] ?? null
    },
    removeItem(key: string) {
      items.delete(key)
    },
    setItem(key: string, value: string) {
      items.set(key, String(value))
    },
  }
}

const installStorage = (name: 'localStorage' | 'sessionStorage', storage: Storage) => {
  Object.defineProperty(globalThis, name, {
    configurable: true,
    value: storage,
  })

  if (typeof window !== 'undefined') {
    Object.defineProperty(window, name, {
      configurable: true,
      value: storage,
    })
  }
}

installStorage('localStorage', createMemoryStorage())
installStorage('sessionStorage', createMemoryStorage())
