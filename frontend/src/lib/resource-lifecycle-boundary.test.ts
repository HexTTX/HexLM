/******************************************************************************
 *  File: frontend/src/lib/resource-lifecycle-boundary.test.ts
 *  Description: Frontend module for resource-lifecycle-boundary test, with helpers and types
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
import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';

const srcRoot = join(__dirname, '..');

function sourceFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap(entry => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) {
      return sourceFiles(path);
    }
    if (
      entry.isFile() &&
      (entry.name.endsWith('.ts') || entry.name.endsWith('.vue')) &&
      !entry.name.endsWith('.test.ts')
    ) {
      return [path];
    }
    return [];
  });
}

function matchingFiles(pattern: RegExp): string[] {
  return sourceFiles(srcRoot)
    .filter(file => pattern.test(readFileSync(file, 'utf8')))
    .map(file => relative(srcRoot, file).replace(/\\/g, '/'))
    .sort();
}

describe('resource lifecycle boundary', () => {
  it('keeps public route shells and layouts out of router static imports', () => {
    const routerSource = readFileSync(join(srcRoot, 'router/index.ts'), 'utf8');

    expect(routerSource).not.toMatch(/import\s+\w+\s+from\s+['"]@\/layout\//);
    expect(routerSource).not.toMatch(/import\s+\w+\s+from\s+['"]@\/views\/(?:Login|Install|NotFound)\.vue['"]/);
    expect(routerSource).not.toMatch(/import\s+\w+\s+from\s+['"]@\/components\/PausedPage\.vue['"]/);
    expect(routerSource).toContain("component: () => import('@/layout/MainLayout.vue')");
  });

  it('keeps Vite output on the modern browser policy boundary', () => {
    const viteConfigSource = readFileSync(join(srcRoot, '..', 'vite.config.ts'), 'utf8');

    expect(viteConfigSource).not.toMatch(/@vitejs\/plugin-legacy/i);
    expect(viteConfigSource).not.toMatch(/\blegacy\b/i);
    expect(viteConfigSource).not.toMatch(/\b(?:navigator\s*\.\s*userAgent|navigator\s*\[\s*['"]userAgent['"]\s*\]|user[-_ ]?agent)\b/i);
  });

  it('keeps global overlay components out of the initial App import path', () => {
    const appSource = readFileSync(join(srcRoot, 'App.vue'), 'utf8');

    expect(appSource).not.toMatch(/import\s+\w+\s+from\s+['"]@\/components\/ui\/(?:toast|confirm)\//);
    expect(appSource).toContain("defineAsyncComponent(() => import('@/components/ui/toast/Toast.vue'))");
    expect(appSource).toContain("defineAsyncComponent(() => import('@/components/ui/confirm/ConfirmDialog.vue'))");
    expect(appSource).toContain('<Toast v-if="hasToasts" />');
    expect(appSource).toContain('<ConfirmDialog v-if="confirmOpen" />');
  });

  it('keeps public entry pages off VueUse color mode runtime', () => {
    const publicEntryPages = [
      'views/Login.vue',
      'views/Install.vue',
    ];

    for (const page of publicEntryPages) {
      const source = readFileSync(join(srcRoot, page), 'utf8');
      expect(source, `${page} must use the lightweight public entry theme helper`).not.toContain('useColorMode');
      expect(source, `${page} must not import @vueuse/core for theme switching`).not.toContain("from '@vueuse/core'");
      expect(source).toContain("from '@/composables/usePublicEntryTheme'");
    }
  });

  it('keeps dashboard chart libraries behind the async chart component boundary', () => {
    const dashboardSource = readFileSync(join(srcRoot, 'views/dashboard/DashboardOverview.vue'), 'utf8');
    const chartSource = readFileSync(join(srcRoot, 'views/dashboard/components/DashboardEChart.vue'), 'utf8');

    expect(dashboardSource).not.toMatch(/from\s+['"](?:echarts\/|vue-echarts)/);
    expect(dashboardSource).toContain("defineAsyncComponent(() => import('./components/DashboardEChart.vue'))");
    expect(chartSource).toMatch(/from\s+['"]echarts\//);
    expect(chartSource).toContain("from 'vue-echarts'");
  });

  it('installs dashboard geo support through the narrow lazy map boundary', () => {
    const dashboardSource = readFileSync(join(srcRoot, 'views/dashboard/DashboardOverview.vue'), 'utf8');
    const chartSource = readFileSync(join(srcRoot, 'views/dashboard/components/DashboardEChart.vue'), 'utf8');

    expect(dashboardSource).toContain("import('echarts/lib/component/geo')");
    expect(dashboardSource).not.toContain("import('echarts/components')");
    expect(chartSource).not.toContain('GeoComponent');
  });

  it('keeps dashboard map cache metadata-only after ECharts registration', () => {
    const dashboardSource = readFileSync(join(srcRoot, 'views/dashboard/DashboardOverview.vue'), 'utf8');

    expect(dashboardSource).not.toContain('new Map<string, GeoJsonData>()');
    expect(dashboardSource).not.toContain('mapCache.set');
    expect(dashboardSource).toContain('const registeredMapNames = new Set<string>()');
    expect(dashboardSource).toContain('const provinceCityNameCache = new Map<string, string[]>()');
  });

  it('keeps raw interval usage limited to audited lifecycle owners', () => {
    expect(matchingFiles(/\b(?:window\.)?setInterval\s*\(/)).toEqual([
      'composables/useSafeTimers.ts',
      'views/apps/AppInfo.vue',
      'views/system/SystemStatus.vue',
    ]);
  });

  it('keeps mutation observers limited to components with explicit disconnect handling', () => {
    expect(matchingFiles(/new\s+MutationObserver\s*\(/)).toEqual([
      'lib/theme-brand-mark.ts',
      'views/dashboard/DashboardOverview.vue',
    ]);
  });

  it('requires every object url producer to revoke object urls in the same file', () => {
    for (const file of sourceFiles(srcRoot)) {
      const source = readFileSync(file, 'utf8');
      const rel = relative(srcRoot, file).replace(/\\/g, '/');

      if (!source.includes('URL.createObjectURL')) {
        continue;
      }

      expect(source, `${rel} must revoke object URLs it creates`).toContain('URL.revokeObjectURL');
    }
  });

  it('keeps full-size frontend loads limited to audited export paths', () => {
    expect(matchingFiles(/page_size(?:\s*:|\s*=)\s*10000/)).toEqual([]);
  });

  it('keeps large page sizes limited to audited configuration paths', () => {
    expect(matchingFiles(/page_size:\s*500/)).toEqual([]);
  });

  it('keeps webhook advanced dialogs behind a single async open-state boundary', () => {
    const source = readFileSync(join(srcRoot, 'views/profile/alert/AlertChannels.vue'), 'utf8').replace(/\r\n/g, '\n');
    const advancedDialogs = [
      ['WebhookBarkAdvancedDialog', 'bark'],
      ['WebhookDingtalkAdvancedDialog', 'dingtalk'],
      ['WebhookDiscordAdvancedDialog', 'discord'],
      ['WebhookFeishuAdvancedDialog', 'feishu'],
      ['WebhookGenericAdvancedDialog', 'generic'],
      ['WebhookSlackAdvancedDialog', 'slack'],
      ['WebhookTelegramAdvancedDialog', 'telegram'],
    ];

    expect(source).toContain('const activeAdvancedWebhookChannel = ref<AdvancedWebhookChannel | null>(null);');
    expect(source).toContain('const defineAdvancedWebhookDialog');
    expect(source).toContain('const advancedWebhookDialogComponents = {');
    expect(source).toContain('satisfies Record<AdvancedWebhookChannel, Component>');

    for (const [componentName, channel] of advancedDialogs) {
      expect(source).not.toContain(`import ${componentName} from`);
      expect(source).toContain(`const ${componentName} = defineAdvancedWebhookDialog("${channel}", () => import("./${componentName}.vue"))`);
    }

    for (const legacyOpenState of [
      'barkAdvancedDialogOpen',
      'dingtalkAdvancedDialogOpen',
      'discordAdvancedDialogOpen',
      'feishuAdvancedDialogOpen',
      'genericAdvancedDialogOpen',
      'slackAdvancedDialogOpen',
      'telegramAdvancedDialogOpen',
    ]) {
      expect(source).not.toContain(legacyOpenState);
    }

    expect(source).toContain(`<component\n            :is="activeAdvancedWebhookDialog"\n            :key="activeAdvancedWebhookChannel"\n            v-if="activeAdvancedWebhookDialog"`);
    expect(source).toContain('const WebhookDeliveryDetailDialog = defineAsyncComponent(() => import("./WebhookDeliveryDetailDialog.vue"));');
    expect(source).toContain('<WebhookDeliveryDetailDialog\n            v-if="webhookDeliveryDetailOpen"');
  });

  it('keeps debounced functions outside watcher bodies', () => {
    for (const file of sourceFiles(srcRoot)) {
      const source = readFileSync(file, 'utf8');
      const rel = relative(srcRoot, file).replace(/\\/g, '/');
      const lines = source.split(/\r?\n/);

      for (let index = 0; index < lines.length; index += 1) {
        const line = lines[index] ?? '';
        if (!line.includes('watch(')) {
          continue;
        }

        const watchBody = lines.slice(index, index + 30);
        const endIndex = watchBody.findIndex(line => line.includes('});'));
        const scopedBody = endIndex >= 0 ? watchBody.slice(0, endIndex + 1) : watchBody;

        expect(scopedBody.join('\n'), `${rel} must not recreate debounce handlers inside watch callbacks`)
          .not.toContain('useDebounceFn(');
      }
    }
  });
});
