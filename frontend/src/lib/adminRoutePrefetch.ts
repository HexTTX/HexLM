/******************************************************************************
 *  File: frontend/src/lib/adminRoutePrefetch.ts
 *  Description: Frontend module for adminRoutePrefetch, exporting AdminRoutePrefetchPriority, AdminRoutePrefetch, preloadAdminRouteComponents
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-23
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import api from '@/lib/axios';
import { getAdminRouteLoader } from '@/router';

const PREFETCH_TTL_MS = 10_000;
const DEFERRED_PREFETCH_DELAY_MS = 100;
const DEFAULT_LIST_PARAMS = { page: 1, page_size: 20 };

export type AdminRoutePrefetchPriority = 'deferred' | 'immediate';

export type AdminRoutePrefetch = {
  list?: { items: unknown[]; total: number };
  appConfig?: { login_mode?: string };
};

interface PrefetchEntry {
  createdAt?: number;
  bundle?: AdminRoutePrefetch;
  timer?: ReturnType<typeof setTimeout>;
  controller?: AbortController;
}

interface PagedResponse {
  items?: unknown[];
  total?: number;
}

interface AppConfigResponse {
  login_mode?: string;
}

const prefetchedComponents = new Set<string>();
const prefetchEntries = new Map<string, PrefetchEntry>();

function getPrefetchKey(path: string, appId: string) {
  return `${path}\u0000${appId}`;
}

function isDataPrefetchPath(path: string) {
  return path === '/license/users' || path === '/license/cards';
}

function preloadComponent(path: string) {
  const loader = getAdminRouteLoader(path);
  if (!loader || prefetchedComponents.has(path)) return;

  prefetchedComponents.add(path);
  void loader().catch(() => {
    prefetchedComponents.delete(path);
  });
}

export function preloadAdminRouteComponents(paths: string[]): void {
  paths.forEach(preloadComponent);
}

async function fetchDefaultList(path: string, appId: string, signal: AbortSignal) {
  const response = await api.get<PagedResponse>(path, {
    params: { ...DEFAULT_LIST_PARAMS, app_id: appId },
    signal
  });

  return {
    items: Array.isArray(response.data.items) ? response.data.items : [],
    total: typeof response.data.total === 'number' ? response.data.total : 0
  };
}

async function fetchBundle(path: string, appId: string, signal: AbortSignal): Promise<AdminRoutePrefetch> {
  if (path === '/license/cards') {
    const [list, appConfig] = await Promise.all([
      fetchDefaultList(path, appId, signal),
      api.get<AppConfigResponse>(`/apps/${appId}`, { signal })
    ]);

    return {
      list,
      appConfig: { login_mode: appConfig.data.login_mode }
    };
  }

  return { list: await fetchDefaultList(path, appId, signal) };
}

function isEntryFresh(entry: PrefetchEntry) {
  return entry.createdAt !== undefined && Date.now() - entry.createdAt <= PREFETCH_TTL_MS;
}

function discardPrefetchEntry(entry: PrefetchEntry) {
  if (entry.timer) {
    clearTimeout(entry.timer);
  }
  entry.controller?.abort();
}

function startDataPrefetch(path: string, appId: string, key: string, entry: PrefetchEntry) {
  if (prefetchEntries.get(key) !== entry || entry.controller || entry.bundle) return;

  if (entry.timer) {
    clearTimeout(entry.timer);
    entry.timer = undefined;
  }

  entry.createdAt = Date.now();
  entry.controller = new AbortController();
  const { signal } = entry.controller;

  void fetchBundle(path, appId, signal)
    .then(bundle => {
      if (prefetchEntries.get(key) === entry && !signal.aborted) {
        entry.bundle = bundle;
        entry.controller = undefined;
      }
    })
    .catch(() => {
      if (prefetchEntries.get(key) === entry) {
        prefetchEntries.delete(key);
      }
    });
}

export function prefetchAdminRoute(
  path: string,
  appId: string | null,
  priority: AdminRoutePrefetchPriority = 'immediate'
): void {
  preloadComponent(path);

  if (!appId || !isDataPrefetchPath(path)) return;

  const key = getPrefetchKey(path, appId);
  const existing = prefetchEntries.get(key);
  if (existing) {
    if ((existing.bundle || existing.controller) && isEntryFresh(existing)) return;
    if (existing.timer) {
      if (priority === 'immediate') {
        startDataPrefetch(path, appId, key, existing);
      }
      return;
    }
    discardPrefetchEntry(existing);
    prefetchEntries.delete(key);
  }

  const entry: PrefetchEntry = {};
  prefetchEntries.set(key, entry);

  if (priority === 'deferred') {
    entry.timer = setTimeout(() => {
      entry.timer = undefined;
      startDataPrefetch(path, appId, key, entry);
    }, DEFERRED_PREFETCH_DELAY_MS);
    return;
  }

  startDataPrefetch(path, appId, key, entry);
}

export function cancelAdminRoutePrefetch(path: string, appId: string | null): void {
  if (!appId) return;

  const key = getPrefetchKey(path, appId);
  const entry = prefetchEntries.get(key);
  if (!entry?.timer) return;

  clearTimeout(entry.timer);
  prefetchEntries.delete(key);
}

export function takeAdminRoutePrefetch(path: string, appId: string | null): AdminRoutePrefetch | null {
  if (!appId) return null;

  const key = getPrefetchKey(path, appId);
  const entry = prefetchEntries.get(key);
  if (!entry) return null;

  if (!isEntryFresh(entry)) {
    discardPrefetchEntry(entry);
    prefetchEntries.delete(key);
    return null;
  }

  if (!entry.bundle) return null;

  prefetchEntries.delete(key);
  return entry.bundle;
}

export function clearAdminRoutePrefetch(): void {
  prefetchEntries.forEach(discardPrefetchEntry);
  prefetchEntries.clear();
}
