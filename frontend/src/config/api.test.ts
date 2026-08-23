/******************************************************************************
 *  File: frontend/src/config/api.test.ts
 *  Description: Frontend module for API, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { describe, expect, it } from 'vitest'
import {
  API_BASE_URL,
  API_PATHS,
  API_VERSION,
  getApiBaseUrl,
  getApiBaseUrlWithVersion
} from './api'

describe('api config', () => {
  it('keeps admin api version pinned to v1', () => {
    expect(API_VERSION).toBe('v1')
    expect(getApiBaseUrlWithVersion()).toBe('/api/v1')
  })

  it('keeps dev and production base URLs proxy-relative', () => {
    expect(API_BASE_URL).toEqual({
      development: '',
      production: ''
    })
    expect(getApiBaseUrl()).toBe('')
  })

  it('keeps special paths outside the versioned admin API prefix', () => {
    expect(API_PATHS).toEqual({
      auth: '/auth',
      docs: '/api/docs',
      client: '/client'
    })

    expect(Object.values(API_PATHS).every(path => !path.startsWith('/api/v1'))).toBe(true)
  })

  it('keeps exported paths normalized for request builders', () => {
    const paths = [getApiBaseUrlWithVersion(), ...Object.values(API_PATHS)]

    expect(paths.every(path => path.startsWith('/'))).toBe(true)
    expect(paths.every(path => !path.endsWith('/'))).toBe(true)
    expect(new Set(paths).size).toBe(paths.length)
  })
})
