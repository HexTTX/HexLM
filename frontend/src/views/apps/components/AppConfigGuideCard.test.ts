/******************************************************************************
 *  File: frontend/src/views/apps/components/AppConfigGuideCard.test.ts
 *  Description: Frontend module for AppConfigGuideCard test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-06
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const componentPath = resolve(process.cwd(), 'src/views/apps/components/AppConfigGuideCard.vue')
const appInfoPath = resolve(process.cwd(), 'src/views/apps/AppInfo.vue')

describe('AppConfigGuideCard', () => {
  it('keeps tip slide transition styles inside the guide card component', () => {
    const source = readFileSync(componentPath, 'utf8')
    const parentSource = readFileSync(appInfoPath, 'utf8')

    expect(source).toContain('<Transition name="tip-slide" mode="out-in">')
    expect(source).not.toContain('<TransitionGroup name="tip-slide">')
    expect(source).toContain('.tip-slide-enter-active')
    expect(source).toContain('.tip-slide-leave-active')
    expect(source).toContain('@keyframes tip-in')
    expect(source).toContain('@keyframes tip-out')
    expect(source).toContain('app-content-panel')
    expect(parentSource).not.toContain('.tip-slide-enter-active')
  })
})
