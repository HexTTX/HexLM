export const dynamicImportRecoveryKey = 'hexlm:dynamic-import-recovery';

const dynamicImportErrorPattern = /(?:failed to fetch dynamically imported module|error loading dynamically imported module|importing a module script failed|chunkloaderror|loading chunk .* failed|dynamically imported module)/i;

export function isDynamicImportError(error: unknown): boolean {
  const message = error instanceof Error ? error.message : String(error ?? '');
  return dynamicImportErrorPattern.test(message);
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
