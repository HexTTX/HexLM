/******************************************************************************
 *  File: frontend/src/lib/theme-token-boundary.test.ts
 *  Description: Frontend module for theme-token-boundary test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const styleSource = readFileSync(join(__dirname, '..', 'style.css'), 'utf8').replace(/\r\n/g, '\n');
const paletteSource = readFileSync(join(__dirname, '..', 'theme-palettes.css'), 'utf8');
const indexSource = readFileSync(join(__dirname, '..', '..', 'index.html'), 'utf8');

const expectedLightTokens = {
  background: '0 0% 100%',
  foreground: '222 38% 12%',
  card: '0 0% 97%',
  'card-foreground': '222 38% 12%',
  popover: '0 0% 97%',
  'popover-foreground': '222 38% 12%',
  primary: '160 84% 33%',
  'primary-foreground': '0 0% 0%',
  secondary: '0 0% 93%',
  'secondary-foreground': '222 26% 28%',
  muted: '0 0% 93%',
  'muted-foreground': '0 0% 45%',
  accent: '188 36% 90%',
  'accent-foreground': '222 38% 12%',
  destructive: '0 60% 48%',
  'destructive-foreground': '0 0% 100%',
  border: '0 0% 88%',
  input: '0 0% 88%',
  ring: '160 84% 33%',
};

const expectedDarkTokens = {
  background: '0 0% 13%',
  foreground: '215 16% 82%',
  card: '0 0% 9%',
  'card-foreground': '215 16% 82%',
  popover: '0 0% 9%',
  'popover-foreground': '215 16% 82%',
  primary: '160 84% 35%',
  'primary-foreground': '0 0% 0%',
  secondary: '0 0% 18%',
  'secondary-foreground': '215 13% 76%',
  muted: '0 0% 18%',
  'muted-foreground': '0 0% 60%',
  accent: '190 18% 24%',
  'accent-foreground': '215 16% 82%',
  destructive: '0 56% 50%',
  'destructive-foreground': '210 30% 98%',
  border: '0 0% 22%',
  input: '0 0% 22%',
  ring: '160 84% 35%',
};

const expectedSurfaceTokens = {
  'surface-card': 'hsl(var(--card))',
  'surface-opacity': '1',
  'surface-blur': '0px',
  'surface-backdrop-filter': 'none',
  'surface-border-opacity': '1',
};

const expectedBodyGradients = [
  'background: linear-gradient(180deg, hsl(var(--background)) 0%, color-mix(in oklab, hsl(var(--background)) 97%, black 3%) 100%);',
];

function blockTokens(selector: string): Record<string, string> {
  const match = styleSource.match(new RegExp(`${selector.replace('.', '\\.')}\\s*\\{([\\s\\S]*?)\\n\\s*\\}`));
  expect(match, `${selector} block should exist`).not.toBeNull();

  const tokens: Record<string, string> = {};
  const block = match?.[1] ?? '';
  for (const tokenMatch of block.matchAll(/--([a-z0-9-]+):\s*([^;]+);/g)) {
    const name = tokenMatch[1];
    const value = tokenMatch[2];
    if (!name || !value) {
      continue;
    }
    tokens[name] = value.trim();
  }
  return tokens;
}

function hslToRgb(token: string): [number, number, number] {
  const match = token.match(/^([\d.]+)\s+([\d.]+)%\s+([\d.]+)%$/);
  expect(match, `invalid hsl token: ${token}`).not.toBeNull();

  const hueValue = match?.[1];
  const saturationValue = match?.[2];
  const lightnessValue = match?.[3];
  if (!hueValue || !saturationValue || !lightnessValue) {
    throw new Error(`invalid hsl token: ${token}`);
  }

  const hue = Number(hueValue) / 360;
  const saturation = Number(saturationValue) / 100;
  const lightness = Number(lightnessValue) / 100;

  if (saturation === 0) {
    return [lightness, lightness, lightness];
  }

  const q = lightness < 0.5 ? lightness * (1 + saturation) : lightness + saturation - lightness * saturation;
  const p = 2 * lightness - q;
  return [hueToRgb(p, q, hue + 1 / 3), hueToRgb(p, q, hue), hueToRgb(p, q, hue - 1 / 3)];
}

function hueToRgb(p: number, q: number, t: number): number {
  let value = t;
  if (value < 0) value += 1;
  if (value > 1) value -= 1;
  if (value < 1 / 6) return p + (q - p) * 6 * value;
  if (value < 1 / 2) return q;
  if (value < 2 / 3) return p + (q - p) * (2 / 3 - value) * 6;
  return p;
}

function relativeLuminance([r, g, b]: [number, number, number]): number {
  const channels = [r, g, b].map(channel =>
    channel <= 0.03928 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4,
  );
  const [red, green, blue] = channels as [number, number, number];
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

function contrastRatio(a: string, b: string): number {
  const first = relativeLuminance(hslToRgb(a));
  const second = relativeLuminance(hslToRgb(b));
  const lighter = Math.max(first, second);
  const darker = Math.min(first, second);
  return (lighter + 0.05) / (darker + 0.05);
}

function requiredToken(tokens: Record<string, string>, name: string): string {
  const token = tokens[name];
  if (!token) {
    throw new Error(`missing theme token: ${name}`);
  }
  return token;
}

function cssBlock(source: string, selector: string): string {
  const escapedSelector = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const match = source.match(new RegExp(`${escapedSelector}\\s*\\{([\\s\\S]*?)\\n\\s*\\}`));
  expect(match, `${selector} block should exist`).not.toBeNull();
  return match?.[1] ?? '';
}

function cssVarNames(block: string): string[] {
  return Array.from(block.matchAll(/--([a-z0-9-]+):\s*([^;]+);/g))
    .map(match => match[1])
    .filter((name): name is string => Boolean(name));
}

function cssVars(block: string): Record<string, string> {
  const tokens: Record<string, string> = {};
  for (const match of block.matchAll(/--([a-z0-9-]+):\s*([^;]+);/g)) {
    const name = match[1];
    const value = match[2];
    if (name && value) {
      tokens[name] = value.trim();
    }
  }
  return tokens;
}

function hslHue(token: string): number {
  const match = token.match(/^([\d.]+)\s+[\d.]+%\s+[\d.]+%$/);
  expect(match, `invalid hsl token: ${token}`).not.toBeNull();
  return Number(match?.[1] ?? 0);
}

function hueDistance(a: number, b: number): number {
  const diff = Math.abs(a - b) % 360;
  return Math.min(diff, 360 - diff);
}

describe('theme color tokens', () => {
  it('defines the default Sage palette selectors', () => {
    expect(paletteSource).toContain('html.theme-default {')
    expect(paletteSource).toContain('html.dark.theme-default {')
    expect(paletteSource).not.toContain('theme-sage')
  })

  it('uses the approved light theme color hierarchy', () => {
    expect(blockTokens(':root')).toMatchObject(expectedLightTokens);
  });

  it('uses the approved soft neutral dark theme', () => {
    expect(blockTokens('.dark')).toMatchObject(expectedDarkTokens);
  });

  it('defines neutral appearance effect defaults for light and dark roots', () => {
    expect(blockTokens(':root')).toMatchObject(expectedSurfaceTokens);
    expect(blockTokens('.dark')).toMatchObject(expectedSurfaceTokens);
  });

  it('keeps shell panel effect tokens ahead of utility background overrides', () => {
    expect(styleSource).toContain('.app-shell .app-shell-panel');
    expect(styleSource).toContain('background-color: color-mix(in oklab, var(--surface-card)');
    expect(styleSource).toContain('backdrop-filter: var(--surface-backdrop-filter)');
    expect(styleSource).toContain('-webkit-backdrop-filter: var(--surface-backdrop-filter)');
  });

  it('defines the shared dynamic/simple visual layers', () => {
    expect(styleSource).toContain('.app-shell-visual-backdrop');
    expect(styleSource).toContain("html[data-appearance-style='simple'] .app-shell-visual-backdrop");
    expect(styleSource).toContain("html[data-appearance-style='simple'] .shop-visual-backdrop");
    expect(styleSource).toContain("html[data-appearance-style='simple'] .shop-visual-decorations");
    expect(styleSource).toContain('transition: opacity 300ms ease, visibility 300ms ease;');
  });

  it('scopes theme transitions to palette surfaces and explicit properties', () => {
    expect(styleSource).not.toContain('html.theme-transition *::before');
    expect(styleSource).not.toContain('html.theme-transition *::after');
    expect(styleSource).toContain('html.theme-transition .app-shell-panel');
    expect(styleSource).toContain('background-color 0.3s ease');
    expect(styleSource).toContain('border-color 0.3s ease');
    expect(styleSource).toContain('color 0.3s ease');
    expect(styleSource).not.toMatch(/html\.theme-transition[^{}]*\{[^}]*transition:\s*all/i);
  });

  it('defines the public viewport fallback order without changing app shells', () => {
    expect(styleSource).toContain('.public-entry-viewport {');
    expect(styleSource).toContain('min-height: 100vh;');
    expect(styleSource).toContain('min-height: 100svh;');
    expect(styleSource).toContain('min-height: 100dvh;');
    expect(styleSource).toContain('padding-bottom: env(safe-area-inset-bottom);');
  });

  it('applies the same effect layer to approved content panels', () => {
    expect(styleSource).toContain('.app-shell .app-content-panel');
    expect(styleSource).toContain('.app-shell .app-content-panel,');
    expect(styleSource).toContain('background-color: color-mix(in oklab, var(--surface-card)');
    expect(styleSource).toContain('backdrop-filter: var(--surface-backdrop-filter)');
    expect(styleSource).toContain('-webkit-backdrop-filter: var(--surface-backdrop-filter)');
    expect(styleSource).not.toContain('.app-content-panel {\n    opacity:');
  });

  it('applies theme-controlled effects to shared control panels', () => {
    expect(styleSource).toContain('.app-shell .app-control-panel');
    expect(styleSource).toContain('@supports not ((backdrop-filter: blur(0)) or (-webkit-backdrop-filter: blur(0)))');
  });

  it('keeps opaque surfaces when neither backdrop-filter spelling is supported', () => {
    const fallbackStart = styleSource.indexOf('@supports not ((backdrop-filter: blur(0)) or (-webkit-backdrop-filter: blur(0)))');
    const fallbackSource = styleSource.slice(fallbackStart);

    expect(fallbackStart).toBeGreaterThanOrEqual(0);
    expect(fallbackSource).toContain('backdrop-filter: none');
    expect(fallbackSource).toContain('-webkit-backdrop-filter: none');
    expect(fallbackSource).toContain('background-color: var(--surface-card) !important');
  });

  it('uses capability fallbacks instead of browser-specific rendering branches', () => {
    expect(indexSource).not.toContain('navigator.userAgent');
    expect(indexSource).not.toContain('is-firefox');
    expect(styleSource).not.toContain('is-firefox');
    expect(styleSource).toContain('@supports not ((backdrop-filter: blur(0)) or (-webkit-backdrop-filter: blur(0)))');
    expect(styleSource).toContain('.layout-glow {\n  filter: blur(28px);');
  });

  it('keeps themed form controls out of the dark opaque input fallback', () => {
    expect(styleSource).toContain('.dark input:not(.app-control-panel),');
    expect(styleSource).toContain('.dark textarea:not(.app-control-panel),');
    expect(styleSource).toContain('.dark select:not(.app-control-panel) {');
  });

  it('keeps surface overrides after Tailwind utility backgrounds', () => {
    const utilityLayerIndex = styleSource.indexOf('@tailwind utilities');
    const surfaceUtilityOverrideIndex = styleSource.indexOf('@layer utilities {\n  .app-shell .app-content-panel');

    expect(utilityLayerIndex).toBeGreaterThanOrEqual(0);
    expect(surfaceUtilityOverrideIndex).toBeGreaterThan(utilityLayerIndex);
  });

  it('keeps body theme gradients stable', () => {
    for (const gradient of expectedBodyGradients) {
      expect(styleSource).toContain(gradient);
    }
  });

  it('keeps light theme text contrast at WCAG AA level', () => {
    const tokens = blockTokens(':root');

    expect(contrastRatio(requiredToken(tokens, 'primary'), requiredToken(tokens, 'primary-foreground'))).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(requiredToken(tokens, 'background'), requiredToken(tokens, 'foreground'))).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(requiredToken(tokens, 'accent'), requiredToken(tokens, 'accent-foreground'))).toBeGreaterThanOrEqual(4.5);
  });

  it('keeps dark theme text contrast at WCAG AA level', () => {
    const tokens = blockTokens('.dark');

    expect(contrastRatio(requiredToken(tokens, 'primary'), requiredToken(tokens, 'primary-foreground'))).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(requiredToken(tokens, 'background'), requiredToken(tokens, 'foreground'))).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(requiredToken(tokens, 'accent'), requiredToken(tokens, 'accent-foreground'))).toBeGreaterThanOrEqual(4.5);
  });

  it('gives every non-default dark palette its own layered shell background tokens', () => {
    const darkPaletteSelectors = Array.from(
      paletteSource.matchAll(/html\.dark\.theme-([a-z0-9-]+)\s*\{/g),
      match => match[1],
    ).filter(Boolean);

    expect(darkPaletteSelectors.length).toBeGreaterThan(0);

    for (const themeId of darkPaletteSelectors) {
      const vars = cssVarNames(cssBlock(paletteSource, `html.dark.theme-${themeId}`));
      expect(vars).toEqual(expect.arrayContaining([
        'shell-bg-start',
        'shell-bg-mid',
        'shell-bg-end',
        'shell-surface',
        'shell-border',
        'shell-accent',
      ]));
    }
  });

  it('keeps dark palette shell backgrounds separate from the glow hue', () => {
    const darkPaletteSelectors = Array.from(
      paletteSource.matchAll(/html\.dark\.theme-([a-z0-9-]+)\s*\{/g),
      match => match[1],
    ).filter((themeId): themeId is string => Boolean(themeId));

    const sameHueAllowed = new Set(['cobalt', 'graphite', 'one-dark-pro', 'github-dimmed', 'tokyo-night', 'dracula', 'nord', 'mono']);

    for (const themeId of darkPaletteSelectors) {
      if (sameHueAllowed.has(themeId)) {
        continue;
      }

      const vars = cssVars(cssBlock(paletteSource, `html.dark.theme-${themeId}`));
      const accentHue = hslHue(requiredToken(vars, 'shell-accent'));
      const backgroundHues = [
        hslHue(requiredToken(vars, 'shell-bg-start')),
        hslHue(requiredToken(vars, 'shell-bg-mid')),
        hslHue(requiredToken(vars, 'shell-bg-end')),
      ];

      expect(
        backgroundHues.some(hue => hueDistance(hue, accentHue) >= 35),
        `${themeId} should use a distinct dark base hue instead of only tinting the glow color`,
      ).toBe(true);
    }
  });
});

// Rewritten pages color only through theme tokens: primary for decoration and emphasis, the semantic
// tokens (destructive, success, warning, muted) for states. Hard palette classes and hex colors do
// not follow the twenty themes, so these pages must not use them.
const rewrittenPageSources = [
  'views/license/EndUserList.vue',
  'views/license/EnterpriseList.vue',
  'views/license/components/EnterpriseAdminsTab.vue',
  'views/license/components/EnterpriseCredentialsTab.vue',
  'views/license/components/EnterpriseDetailPane.vue',
  'views/license/components/EnterpriseDevicesTab.vue',
  'views/license/components/EnterpriseFormDialog.vue',
  'views/license/components/EnterpriseSeatLogTab.vue',
  'views/license/components/EnterpriseSecretResult.vue',
  'views/license/components/EnterpriseSidebar.vue',
  'views/license/components/EnterpriseToolbar.vue',
  'views/license/components/enterprisePortal.ts',
  'views/license/OrgEnterprise.vue',
  'layout/OrgLayout.vue',
  'views/dashboard/EnterpriseDashboard.vue',
  'views/dashboard/components/EnterpriseTrailDialog.vue',
  'views/dashboard/components/EnterpriseUsageChart.vue',
  'views/dashboard/components/enterpriseTrail.ts',
  'views/audit/OrgOperationLog.vue',
  'views/cloud/CloudConfig.vue',
  'views/cloud/components/CloudVarPanel.vue',
  'views/cloud/components/CloudVarFormDialog.vue',
  'views/cloud/components/CloudVarRowItem.vue',
  'types/cloudVar.ts',
  'views/cloud/components/LinkHostPanel.vue',
  'views/cloud/components/LinkHostFormDialog.vue',
  'views/cloud/components/LinkHostRowItem.vue',
  'types/linkHost.ts',
  'views/cloud/CloudTelemetry.vue',
  'views/cloud/components/TelemetryEventRowItem.vue',
  'types/telemetry.ts',
  'views/cloud/CloudFunctions.vue',
  'views/cloud/components/FuncAccountCard.vue',
  'views/cloud/components/FuncFormDialog.vue',
  'views/cloud/components/FuncRotateDialog.vue',
  'views/cloud/components/FuncRowItem.vue',
  'types/cloudFunction.ts',
  'views/cloud/CloudStorage.vue',
  'views/cloud/components/DataHostQuotaCard.vue',
  'views/cloud/components/DataHostUserRow.vue',
  'views/cloud/components/DataHostFilesDialog.vue',
  'types/dataHost.ts',
  'types/enterprise.ts',
  'views/license/components/EndUserActionMenu.vue',
  'views/license/components/EndUserActions.vue',
  'views/license/components/EndUserCreateDialog.vue',
  'views/license/components/EndUserDetailDialog.vue',
  'views/license/components/EndUserListToolbar.vue',
  'views/license/components/EndUserRowItem.vue',
  'views/license/components/EndUserStatusBadges.vue',
  'views/license/components/endUserPortal.ts',
  'components/ListEmptyState.vue',
  'views/license/CardBatchList.vue',
  'views/license/components/CardBatchCounts.vue',
  'views/license/components/CardBatchDetailDialog.vue',
  'views/license/components/CardBatchListToolbar.vue',
  'views/license/components/CardBatchRowItem.vue',
  'views/license/components/CardBatchSourceBadge.vue',
  'views/license/components/CardLookupDialog.vue',
  'views/license/components/CardRevokeActions.vue',
  'views/license/components/TrialCardIssueDialog.vue',
  'views/license/components/detailDialogClass.ts',
  'views/license/components/cardBatchPortal.ts',
  'composables/useQueryDialog.ts',
  'components/DialogHeaderRow.vue',
  'types/version.ts',
  'views/apps/components/AppVersionListCard.vue',
  'views/apps/components/AppVersionManagementPanel.vue',
  'views/apps/components/AppVersionPublishCard.vue',
  'views/apps/components/AppVersionRowItem.vue',
  'views/apps/components/AppCodeSignCard.vue',
  'views/apps/components/CodeSignKeyDialog.vue',
  'views/apps/components/VersionManifestDialog.vue',
  'types/session.ts',
  'views/license/SessionMonitor.vue',
  'views/license/components/SessionDisconnectDialog.vue',
  'views/license/components/SessionMonitorToolbar.vue',
  'views/license/components/SessionRowItem.vue',
  'components/PausedPage.vue',
  'views/market/PricingList.vue',
  'views/market/components/PriceFormDialog.vue',
  'views/market/components/PriceRowItem.vue',
  'views/market/components/PriceTierDialog.vue',
  'types/pricing.ts',
  'views/system/SystemMerchantConfigs.vue',
  'views/system/SystemMerchantConfigForm.vue',
  'views/system/SystemPayRefs.vue',
  'views/system/MerchantConfigRowItem.vue',
  'views/system/MerchantSecretField.vue',
  'views/system/merchantDisplay.ts',
  'types/merchantConfig.ts',
  'views/agent/StoreLinks.vue',
  'views/agent/components/StoreLinkQrDialog.vue',
  'views/agent/components/StoreLinkRowItem.vue',
  'types/storeLink.ts',
  'components/MiddleEllipsis.vue',
  'views/store/StorePage.vue',
  'views/store/OrderPage.vue',
  'views/store/PayBackLapsed.vue',
  'views/store/components/StoreShell.vue',
  'views/store/components/StoreItemCard.vue',
  'views/store/components/StoreWalletPicker.vue',
  'views/store/components/StoreQrImage.vue',
  'views/store/components/StoreNoticeCard.vue',
  'views/store/components/StoreContactButton.vue',
  'views/store/components/StoreHumanDialog.vue',
  'types/store.ts',
  'views/market/StoreNotice.vue',
  'views/market/components/StoreNoticeEditor.vue',
  'types/storeNotice.ts',
];

const tailwindPalette = 'slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose';
const hardPaletteClass = new RegExp(String.raw`\b[a-z-]*(?:bg|text|border|ring|outline|fill|stroke|from|via|to|divide|shadow|decoration|accent|caret)-(?:${tailwindPalette})-\d{2,3}\b`, 'g');
const hexColor = /#[0-9a-fA-F]{3,8}\b/g;

describe('rewritten page colors', () => {
  it.each(rewrittenPageSources)('uses only theme tokens in %s', (relativePath) => {
    const source = readFileSync(join(__dirname, '..', relativePath), 'utf8');

    expect(source.match(hardPaletteClass) ?? []).toEqual([]);
    expect(source.match(hexColor) ?? []).toEqual([]);
  });
});
