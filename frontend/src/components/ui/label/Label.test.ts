/******************************************************************************
 *  File: frontend/src/components/ui/label/Label.test.ts
 *  Description: Frontend module for Label test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-28
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

describe('Label', () => {
  it('forwards its explicit control association to the rendered label', () => {
    const source = readFileSync('src/components/ui/label/Label.vue', 'utf8')

    expect(source).toContain(':for="props.for"')
  })
})
