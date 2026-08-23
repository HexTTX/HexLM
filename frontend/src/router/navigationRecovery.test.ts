/******************************************************************************
 *  File: frontend/src/router/navigationRecovery.test.ts
 *  Description: Frontend module for navigationRecovery test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-17
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { describe, expect, it } from 'vitest';
import {
  clearDynamicImportRecovery,
  dynamicImportRecoveryKey,
  isDynamicImportError,
  markDynamicImportRecovery,
  recoverFromDynamicImportError,
} from './navigationRecovery';

describe('navigation recovery', () => {
  it('recognizes browser dynamic import failures', () => {
    expect(isDynamicImportError(new TypeError('Failed to fetch dynamically imported module'))).toBe(true);
    expect(isDynamicImportError(new Error('Loading chunk 7 failed.'))).toBe(true);
    expect(isDynamicImportError(new Error('request failed'))).toBe(false);
    expect(isDynamicImportError({ message: 'Loading chunk 8 failed.' })).toBe(true);
    expect(isDynamicImportError({ code: 'CHUNK_LOAD_FAILED' })).toBe(false);
  });

  it('allows one recovery per browser tab and clears it after success', () => {
    const values = new Map<string, string>();
    const sessionStorage = {
      get length() {
        return values.size;
      },
      key: (index: number) => Array.from(values.keys())[index] ?? null,
      getItem: (key: string) => values.get(key) ?? null,
      setItem: (key: string, value: string) => values.set(key, value),
      removeItem: (key: string) => values.delete(key),
      clear: () => values.clear(),
    } as Storage;

    expect(markDynamicImportRecovery(sessionStorage)).toBe(true);
    expect(sessionStorage.getItem(dynamicImportRecoveryKey)).toBe('1');
    expect(markDynamicImportRecovery(sessionStorage)).toBe(false);

    clearDynamicImportRecovery(sessionStorage);
    expect(sessionStorage.getItem(dynamicImportRecoveryKey)).toBeNull();
    expect(markDynamicImportRecovery(sessionStorage)).toBe(true);
  });

  it('reloads once for a dynamic import failure and ignores the second failure', () => {
    const values = new Map<string, string>();
    const sessionStorage = {
      get length() {
        return values.size;
      },
      key: (index: number) => Array.from(values.keys())[index] ?? null,
      getItem: (key: string) => values.get(key) ?? null,
      setItem: (key: string, value: string) => values.set(key, value),
      removeItem: (key: string) => values.delete(key),
      clear: () => values.clear(),
    } as Storage;
    let reloadCount = 0;
    const reload = () => {
      reloadCount += 1;
    };

    expect(recoverFromDynamicImportError(
      new TypeError('Failed to fetch dynamically imported module'),
      sessionStorage,
      reload,
    )).toBe(true);
    expect(recoverFromDynamicImportError(
      new TypeError('Failed to fetch dynamically imported module'),
      sessionStorage,
      reload,
    )).toBe(false);
    expect(reloadCount).toBe(1);
  });
});
