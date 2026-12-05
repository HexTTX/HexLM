# Frontend Resource Lifecycle

The three long-lived route owners keep cancellation local to the component that
created the work. Abort is performed before the component's active/sequence
guards are invalidated, so a request that completes during route teardown
cannot update detached state.

## Ownership

- `DashboardOverview.vue` owns separate controllers for apps, trends, region
  distribution, user statistics, and the authenticated geo-map retry path.
  Existing request sequence checks remain after each response. Geo-map
  registration also checks the component guard before mutating the ECharts map
  registry or map state.
- `SystemStatus.vue` owns metrics, services, and profile hydration controllers.
  Each response checks the component-active guard before updating stores or
  status data. Its metrics and services intervals are stopped on unmount.
- `SessionMonitor.vue` guards session-list requests with `useLatestAppRequest`
  so late responses from previous apps, filters, or pages are ignored, and
  checks the active app ID when loading version filter options. Auto-refresh
  runs through `useSafeTimers().setSafeInterval` (automatically cleared on
  unmount), and responsive table/card switching uses VueUse `useMediaQuery`.

## Cancellation Rules

`DashboardOverview.vue` and `SystemStatus.vue` pass each owner controller's
`signal` to Axios alongside the URL and parameters. Abort errors (`ERR_CANCELED`
or an aborted signal) return silently: they do not toast, log browser errors,
clear valid cached data, or replace a view with an error state. `SessionMonitor.vue`
uses `useLatestAppRequest` sequence/app tokens and `useSafeTimers` cleanup
instead of Axios `AbortController` signals. Across all three views, genuine
request failures continue through the existing error UI and logging paths.

## Validation

Run from `frontend/`:

```powershell
npm run test -- --run src/views/dashboard/DashboardOverview.test.ts src/views/system/SystemStatus.test.ts src/views/license/SessionMonitor.test.ts
npm run build
```

The `DashboardOverview` and `SystemStatus` tests assert URL/parameter contracts,
Axios signals, unmount aborts, late-response guards, silent cancellation, and
genuine failure behavior; `SessionMonitor.test.ts` covers URL/parameter
contracts, stale-response ignoring on app/filter switches, stale-data banners,
auto-refresh timer lifecycle, and disconnect/error flows.
