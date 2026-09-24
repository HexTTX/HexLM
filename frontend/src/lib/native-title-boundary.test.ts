import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { describe, expect, it } from 'vitest'

const srcRoot = join(__dirname, '..')

const vueFiles = (dir: string): string[] => readdirSync(dir).flatMap(name => {
  const path = join(dir, name)
  return statSync(path).isDirectory() ? vueFiles(path) : name.endsWith('.vue') ? [path] : []
})

// Plain HTML tags and the Input primitive would render `title` as the browser's native tooltip;
// component props named `title` (CardTitle, dialogs, list states) are fine.
const NATIVE_TITLE = /<(?:[a-z][a-z0-9]*|Input)\b[^>]*\s:?title=/

describe('native title boundary', () => {
  it('shows hover text with HoverTooltip, never a native title attribute', () => {
    const offenders = vueFiles(srcRoot)
      .filter(path => {
        const source = readFileSync(path, 'utf8')
        return NATIVE_TITLE.test(source.slice(source.indexOf('<template')))
      })
      .map(path => relative(srcRoot, path).replace(/\\/g, '/'))

    expect(offenders).toEqual([])
  })
})
