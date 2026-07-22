import api from '@/lib/axios';
import { getAdminRouteLoader } from '@/router';

const PREFETCH_TTL_MS = 10_000;
const DEFAULT_LIST_PARAMS = { page: 1, page_size: 20 };

export type AdminRoutePrefetch = {
  list?: { items: unknown[]; total: number };
  appConfig?: { login_mode?: string };
};

interface PrefetchEntry {
  createdAt: number;
  bundle?: AdminRoutePrefetch;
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

async function fetchDefaultList(path: string, appId: string) {
  const response = await api.get<PagedResponse>(path, {
    params: { ...DEFAULT_LIST_PARAMS, app_id: appId }
  });

  return {
    items: Array.isArray(response.data.items) ? response.data.items : [],
    total: typeof response.data.total === 'number' ? response.data.total : 0
  };
}

async function fetchBundle(path: string, appId: string): Promise<AdminRoutePrefetch> {
  if (path === '/license/cards') {
    const [list, appConfig] = await Promise.all([
      fetchDefaultList(path, appId),
      api.get<AppConfigResponse>(`/apps/${appId}`)
    ]);

    return {
      list,
      appConfig: { login_mode: appConfig.data.login_mode }
    };
  }

  return { list: await fetchDefaultList(path, appId) };
}

export function prefetchAdminRoute(path: string, appId: string | null): void {
  preloadComponent(path);

  if (!appId || !isDataPrefetchPath(path)) return;

  const key = getPrefetchKey(path, appId);
  const existing = prefetchEntries.get(key);
  if (existing && Date.now() - existing.createdAt <= PREFETCH_TTL_MS) return;

  const entry: PrefetchEntry = { createdAt: Date.now() };
  prefetchEntries.set(key, entry);

  void fetchBundle(path, appId)
    .then(bundle => {
      if (prefetchEntries.get(key) === entry) {
        entry.bundle = bundle;
      }
    })
    .catch(() => {
      if (prefetchEntries.get(key) === entry) {
        prefetchEntries.delete(key);
      }
    });
}

export function takeAdminRoutePrefetch(path: string, appId: string | null): AdminRoutePrefetch | null {
  if (!appId) return null;

  const key = getPrefetchKey(path, appId);
  const entry = prefetchEntries.get(key);
  if (!entry) return null;

  if (Date.now() - entry.createdAt > PREFETCH_TTL_MS) {
    prefetchEntries.delete(key);
    return null;
  }

  if (!entry.bundle) return null;

  prefetchEntries.delete(key);
  return entry.bundle;
}

export function clearAdminRoutePrefetch(): void {
  prefetchEntries.clear();
}
