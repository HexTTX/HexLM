# Cross-Engine Visual Validation

The visual validation suite exercises the same capability-first UI contract in
the configured Chromium, Firefox, and WebKit Playwright projects. It is a local
release check. Screenshots are diagnostic artifacts only: they are written to
Playwright's ignored `test-results` directory and are never versioned in Git.

## Covered Scenarios

`frontend/e2e/cross-engine-visual-regression.spec.ts` covers:

- `/` and `/login` with both `simple` and `dynamic` appearance preferences.
- `/install?preview=1` with a non-default stored admin palette, asserting that
  installation still renders the default HexLM palette.
- `/license/users` and `/license/cards` on desktop and at `390x844`, including
  route switching and the mobile list rows.
- The same list transition with reduced motion enabled.
- Dashboard shell, region card, and a rendered trend chart on desktop and
  mobile viewports.

Each scenario checks the page-level horizontal overflow boundary, visible
primary action, and (for admin routes) exactly one `admin-route-layer`. The
shared visual fixture records console errors, page errors, failed script
responses, and non-benign failed requests; unknown API paths are aborted so a
fixture cannot silently hide an endpoint mismatch. Aborted requests caused by
a cancelled lazy route are ignored because they are expected during route
replacement.

## Viewports and Local Artifacts

The suite captures a desktop `1440x900` and phone `390x844` diagnostic image
for each covered surface in every Playwright engine. Dashboard captures scroll
the chart into the viewport and asserts non-empty canvas pixels. Artifacts are
stored under the individual test's `testInfo.outputPath()` in
`frontend/test-results/`, so they can be inspected locally without becoming
repository baselines.

Run the local visual validation from `frontend`:

```powershell
npx playwright test e2e/cross-engine-visual-regression.spec.ts --project=chromium --project=firefox --project=webkit --workers=1
```

Inspect the generated local artifacts when a visual assertion or browser-health
check fails. The suite deliberately uses layout, visibility, overflow,
route-layer, chart-pixel, and browser-failure assertions instead of committed
pixel baselines, which would be noisy across the three rendering engines.

The test uses deterministic API fixtures, seeded public-page geometry, reduced
animation during capture, and explicit capability/error assertions. It does
not add browser-name branches to production code or send screenshots and
performance data to CI or production telemetry.
