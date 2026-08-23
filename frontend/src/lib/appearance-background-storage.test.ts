/******************************************************************************
 *  File: frontend/src/lib/appearance-background-storage.test.ts
 *  Description: Frontend module for appearance-background-storage test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-01
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  deleteBackgroundAsset,
  readBackgroundAsset,
  saveBackgroundAsset,
} from './appearance-background-storage'

describe('appearance background storage', () => {
  beforeEach(() => {
    vi.stubGlobal('indexedDB', undefined)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('saves and reads a local image when IndexedDB is unavailable', async () => {
    const file = new File(['image-bytes'], 'wallpaper.png', { type: 'image/png' })

    const saved = await saveBackgroundAsset(file)
    const loaded = await readBackgroundAsset(saved.assetId)

    expect(saved.name).toBe('wallpaper.png')
    expect(loaded?.blob).toBeInstanceOf(Blob)
    expect(loaded?.blob.size).toBe(11)
    expect(loaded?.blob.type).toBe('image/png')
  })

  it('deletes a local image and returns null for a missing asset', async () => {
    const saved = await saveBackgroundAsset(new File(['x'], 'wallpaper.jpg', { type: 'image/jpeg' }))

    await deleteBackgroundAsset(saved.assetId)

    await expect(readBackgroundAsset(saved.assetId)).resolves.toBeNull()
  })

  it('keeps generating unique asset IDs when UUID support is unavailable', async () => {
    vi.stubGlobal('crypto', { randomUUID: undefined, getRandomValues: undefined })
    const random = vi.spyOn(Math, 'random').mockImplementation(() => {
      throw new Error('Math.random must not be used for asset IDs')
    })

    const first = await saveBackgroundAsset(new File(['a'], 'first.png', { type: 'image/png' }))
    const second = await saveBackgroundAsset(new File(['b'], 'second.png', { type: 'image/png' }))

    expect(first.assetId).not.toBe(second.assetId)
    random.mockRestore()
  })
})
