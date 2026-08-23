/******************************************************************************
 *  File: frontend/src/lib/appearance-background-storage.ts
 *  Description: Frontend module for appearance-background-storage, exporting BackgroundAsset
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

export interface BackgroundAsset {
  assetId: string
  name: string
  type: string
  blob: Blob
}

const DATABASE_NAME = 'hexlm-appearance'
const STORE_NAME = 'background-assets'
const DATABASE_VERSION = 1
const memoryStore = new Map<string, BackgroundAsset>()
let fallbackAssetSequence = 0

function createAssetId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }

  fallbackAssetSequence += 1
  return `background-${Date.now()}-${fallbackAssetSequence}`
}

function cloneAsset(asset: BackgroundAsset): BackgroundAsset {
  return {
    ...asset,
    blob: asset.blob.slice(0, asset.blob.size, asset.blob.type),
  }
}

function canUseIndexedDB(): boolean {
  return typeof indexedDB !== 'undefined'
}

function openDatabase(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(DATABASE_NAME, DATABASE_VERSION)
    request.onupgradeneeded = () => {
      if (!request.result.objectStoreNames.contains(STORE_NAME)) {
        request.result.createObjectStore(STORE_NAME, { keyPath: 'assetId' })
      }
    }
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error ?? new Error('open appearance asset database failed'))
  })
}

function requestResult<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error ?? new Error('appearance asset request failed'))
  })
}

async function withStore<T>(mode: IDBTransactionMode, operation: (store: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const database = await openDatabase()
  try {
    const transaction = database.transaction(STORE_NAME, mode)
    return await requestResult(operation(transaction.objectStore(STORE_NAME)))
  } finally {
    database.close()
  }
}

export async function saveBackgroundAsset(file: File): Promise<BackgroundAsset> {
  const asset: BackgroundAsset = {
    assetId: createAssetId(),
    name: file.name,
    type: file.type || 'application/octet-stream',
    blob: file,
  }

  if (!canUseIndexedDB()) {
    memoryStore.set(asset.assetId, cloneAsset(asset))
    return asset
  }

  try {
    await withStore('readwrite', store => store.put(asset))
    return asset
  } catch {
    memoryStore.set(asset.assetId, cloneAsset(asset))
    return asset
  }
}

export async function readBackgroundAsset(assetId: string): Promise<BackgroundAsset | null> {
  if (!canUseIndexedDB()) {
    const asset = memoryStore.get(assetId)
    return asset ? cloneAsset(asset) : null
  }

  try {
    const asset = await withStore<BackgroundAsset | undefined>('readonly', store => store.get(assetId))
    return asset ? cloneAsset(asset) : null
  } catch {
    const asset = memoryStore.get(assetId)
    return asset ? cloneAsset(asset) : null
  }
}

export async function deleteBackgroundAsset(assetId: string): Promise<void> {
  memoryStore.delete(assetId)
  if (!canUseIndexedDB()) return

  try {
    await withStore('readwrite', store => store.delete(assetId))
  } catch {
    // A missing or unavailable browser database is equivalent to an empty asset store.
  }
}
