/******************************************************************************
 *  File: frontend/src/lib/overlay-layer-contract.test.ts
 *  Description: Frontend module for overlay-layer-contract test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-06
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

const frontendRoot = join(__dirname, '..', '..')

function source(relativePath: string): string {
  return readFileSync(join(frontendRoot, 'src', relativePath), 'utf8')
}

const tailwindSource = readFileSync(join(frontendRoot, 'tailwind.config.js'), 'utf8')
const agentLayoutSource = source('layout/AgentLayout.vue')
const mainLayoutSource = source('layout/MainLayout.vue')
const userListToolbarSource = source('views/license/components/UserListToolbar.vue')
const cardListSource = source('views/license/CardList.vue')
const dialogContentSource = source('components/ui/dialog/DialogContent.vue')
const dialogScrollContentSource = source('components/ui/dialog/DialogScrollContent.vue')
const dropdownContentSource = source('components/ui/dropdown-menu/DropdownMenuContent.vue')
const dropdownSubContentSource = source('components/ui/dropdown-menu/DropdownMenuSubContent.vue')
const selectContentSource = source('components/ui/select/SelectContent.vue')
const tooltipContentSource = source('components/ui/tooltip/TooltipContent.vue')
const stableTooltipButtonSource = source('components/ui/button/StableTooltipButton.vue')
const tooltipDropdownTriggerSource = source('components/ui/dropdown-menu/TooltipDropdownMenuTriggerButton.vue')
const toastSource = source('components/ui/toast/Toast.vue')

const expectedLayers = {
  background: 0,
  content: 10,
  navigation: 20,
  'page-action': 40,
  'modal-backdrop': 50,
  modal: 60,
  floating: 70,
  toast: 80,
} as const

describe('overlay layer contract', () => {
  it('defines the documented semantic layer aliases in order', () => {
    for (const [role, value] of Object.entries(expectedLayers)) {
      expect(tailwindSource).toMatch(new RegExp(`(?:${role}|['"]${role}['"]):\\s*['"]${value}['"]`))
    }
  })

  it('keeps page layers below modal, floating, and toast portal layers', () => {
    expect(agentLayoutSource).toContain('z-background')
    expect(agentLayoutSource).toContain('z-content')
    expect(agentLayoutSource).toContain('z-navigation')
    expect(mainLayoutSource).toContain('z-background')
    expect(mainLayoutSource).toContain('z-content')
    expect(mainLayoutSource).toContain('z-navigation')
    expect(userListToolbarSource).toContain('z-page-action')
    expect(cardListSource).toContain('z-page-action')

    expect(dialogContentSource).toContain('z-modal-backdrop')
    expect(dialogContentSource).toContain('z-modal grid')
    expect(dialogScrollContentSource).toContain('z-modal-backdrop')
    expect(dialogScrollContentSource).toContain('z-modal grid place-items-center overflow-y-auto')

    for (const floatingSource of [
      dropdownContentSource,
      dropdownSubContentSource,
      selectContentSource,
      tooltipContentSource,
      stableTooltipButtonSource,
      tooltipDropdownTriggerSource,
    ]) {
      expect(floatingSource).toContain('z-floating')
    }

    expect(toastSource).toContain('z-toast')
    expect(toastSource).toContain('pointer-events-none')
    expect(toastSource).not.toMatch(/z-\[\d+\]/)
    expect(tooltipDropdownTriggerSource).not.toMatch(/z-\[\d+\]/)
  })
})
