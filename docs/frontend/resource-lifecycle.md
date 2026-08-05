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
- `SessionMonitor.vue` owns the bind-device and session-list controllers.
  Bind-device requests use a sequence guard when the selected app changes;
  session requests use a sequence guard for filters, refreshes, and app changes.
  The refresh interval and resize listener are removed on unmount.

## Cancellation Rules

Axios receives the owner controller's `signal` together with the existing URL
and parameters. Abort errors (`ERR_CANCELED` or an aborted signal) return
silently: they do not toast, log browser errors, clear valid cached data, or
replace a view with an error state. Genuine request failures continue through
the existing error UI and logging paths.

## Validation

Run from `frontend/`:

```powershell
npm run test -- --run src/views/dashboard/DashboardOverview.test.ts src/views/system/SystemStatus.test.ts src/views/license/SessionMonitor.test.ts
npm run build
```

The focused tests assert URL/parameter contracts, Axios signals, unmount aborts,
late-response guards, silent cancellation, stale-data behavior, and genuine
failure behavior.
