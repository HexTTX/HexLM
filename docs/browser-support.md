# Browser Support

This document is the compatibility contract for the HexLM frontend. The
Browserslist queries in [`frontend/.browserslistrc`](../frontend/.browserslistrc)
are the source used by PostCSS and Autoprefixer when compatibility-sensitive
CSS is built.

## Supported Engines

HexLM supports the following browser engine families:

| Engine | Representative browsers |
| --- | --- |
| Blink | Chrome, Chromium-based Edge, Brave, and Opera |
| Gecko | Firefox and Zen |
| WebKit | Safari and iOS Safari |

The initial floor is the latest two stable major versions of Chrome, Edge,
Firefox, Safari, and iOS Safari. The `not dead` query removes browsers that no
longer receive meaningful support data. This is a policy floor, not a promise
that every browser in the wider ecosystem has identical behavior.

Blink-derived browsers use Chromium capabilities as their compatibility
baseline, Gecko-derived browsers use Firefox capabilities, and WebKit-derived
browsers use Safari capabilities. A browser-specific exception must be
justified by a capability gap and covered by a focused test; it must not be
implemented as a User-Agent or browser-name rendering branch.

## Explicitly Unsupported Legacy Browsers

The following are outside the support contract:

- Internet Explorer (all versions).
- Microsoft Edge Legacy / EdgeHTML (the pre-Chromium Edge).
- Opera Mini and other dead browsers excluded by Browserslist.
- Versions older than the latest two stable major versions of the supported
  Chrome, Edge, Firefox, Safari, or iOS Safari families.

Users may still reach the application from an unsupported browser, but fixes
for those browsers are not compatibility requirements unless this policy is
updated explicitly.

## Compatibility vs. Performance

Compatibility validation answers whether the supported browser floor can load,
render, and operate the application. CSS prefixing comes from Autoprefixer;
JavaScript APIs and behavior require capability checks such as `CSS.supports`,
media queries, or direct API checks. Autoprefixer does not polyfill JavaScript
APIs or emulate unsupported CSS behavior.

Performance validation is a separate, local measurement concern. The existing
Playwright baseline runs the same scenario in Chromium, Firefox, and WebKit to
compare route timing, rendering pressure, and supported metrics. Unsupported
metrics remain explicitly unsupported rather than being represented as zero.
Performance results are observations on the test machine, not a compatibility
certification or a production telemetry contract.

Playwright's WebKit project is useful for a repeatable WebKit signal, but it is
not a substitute for testing on physical iOS Safari. Device hardware, OS-level
WebKit behavior, viewport and input characteristics, and Safari release timing
can differ. Real iOS Safari checks remain a separate validation step when a
change affects those boundaries.

## Policy Changes

Changes to the browser floor or engine mapping must update this document and
the Browserslist inputs together. Compatibility fallbacks belong at the
capability boundary; adding a legacy bundle, runtime browser detection, or a
new polyfill requires separate evidence and an explicit reviewed change.
