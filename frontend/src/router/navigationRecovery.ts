/******************************************************************************
 *  File: frontend/src/router/navigationRecovery.ts
 *  Description: Frontend module for navigationRecovery, exporting dynamicImportRecoveryKey, isDynamicImportError, markDynamicImportRecovery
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

export const dynamicImportRecoveryKey = 'hexlm:dynamic-import-recovery';

const dynamicImportErrorPattern = /(?:failed to fetch dynamically imported module|error loading dynamically imported module|importing a module script failed|chunkloaderror|loading chunk .* failed|dynamically imported module)/i;

function readErrorMessage(error: unknown): string {
  if (error instanceof Error) return error.message;
  if (typeof error === 'string') return error;
  if (typeof error === 'object' && error !== null && 'message' in error) {
    const message = (error as { message?: unknown }).message;
    return typeof message === 'string' ? message : '';
  }
  return '';
}

export function isDynamicImportError(error: unknown): boolean {
  return dynamicImportErrorPattern.test(readErrorMessage(error));
}

export function markDynamicImportRecovery(storage: Storage): boolean {
  try {
    if (storage.getItem(dynamicImportRecoveryKey) === '1') return false;
    storage.setItem(dynamicImportRecoveryKey, '1');
    return true;
  } catch {
    return false;
  }
}

export function clearDynamicImportRecovery(storage: Storage): void {
  try {
    storage.removeItem(dynamicImportRecoveryKey);
  } catch {
    // Storage can be unavailable in privacy-restricted browser contexts.
  }
}

export function recoverFromDynamicImportError(
  error: unknown,
  storage: Storage,
  reload: () => void,
): boolean {
  if (!isDynamicImportError(error) || !markDynamicImportRecovery(storage)) return false;
  reload();
  return true;
}
