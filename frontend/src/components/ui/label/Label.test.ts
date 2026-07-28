import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

describe('Label', () => {
  it('forwards its explicit control association to the rendered label', () => {
    const source = readFileSync('src/components/ui/label/Label.vue', 'utf8')

    expect(source).toContain(':for="props.for"')
  })
})
