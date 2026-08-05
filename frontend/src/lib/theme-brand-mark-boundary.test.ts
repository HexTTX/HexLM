import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const targetFiles = [
  'src/layout/MainLayout.vue',
  'src/layout/AgentLayout.vue',
  'src/views/Login.vue',
  'src/views/Welcome.vue',
  'src/views/Install.vue',
  'src/views/system/SystemAbout.vue',
]

describe('theme brand mark entry-point boundary', () => {
  it('uses the shared component instead of fixed green brand paths', () => {
    for (const relativePath of targetFiles) {
      const source = readFileSync(resolve(process.cwd(), relativePath), 'utf8')

      expect(source, relativePath).toContain('HexLMBrandMark')
      expect(source, relativePath).not.toContain('fill="#33A95B"')
    }
  })

  it('keeps public brand test ids on the shared component callers', () => {
    expect(readFileSync(resolve(process.cwd(), 'src/views/Login.vue'), 'utf8')).toContain('data-testid="login-brand-icon"')
    expect(readFileSync(resolve(process.cwd(), 'src/views/Welcome.vue'), 'utf8')).toContain('data-testid="welcome-brand-icon"')
    expect(readFileSync(resolve(process.cwd(), 'src/views/Install.vue'), 'utf8')).toContain('data-testid="install-brand-icon"')
  })
})
