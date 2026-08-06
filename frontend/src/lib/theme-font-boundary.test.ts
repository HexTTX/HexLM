import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { THEME_PALETTES } from './theme-palettes';

const paletteSource = readFileSync(join(__dirname, '..', 'theme-palettes.css'), 'utf8');

function cssVarValue(selector: string, name: string): string | null {
  const escapedSelector = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const match = paletteSource.match(new RegExp(`${escapedSelector}\\s*\\{([\\s\\S]*?)\\n\\s*\\}`));
  if (!match) {
    return null;
  }
  const tokenMatch = match[1]?.match(new RegExp(`--${name}:\\s*([^;]+);`));
  return tokenMatch?.[1]?.trim() ?? null;
}

describe('theme font boundary', () => {
  it('defines --theme-font-family in both CSS blocks for every theme that declares a font', () => {
    for (const palette of THEME_PALETTES) {
      if (!palette.font) {
        continue;
      }
      expect(cssVarValue(`html.theme-${palette.id}`, 'theme-font-family'),
        `${palette.id} light block should define --theme-font-family`).toBe(palette.font.cssValue);
      expect(cssVarValue(`html.dark.theme-${palette.id}`, 'theme-font-family'),
        `${palette.id} dark block should define --theme-font-family`).toBe(palette.font.cssValue);
    }
  });

  it('keeps themes without a font free of --theme-font-family', () => {
    for (const palette of THEME_PALETTES) {
      if (palette.font) {
        continue;
      }
      expect(cssVarValue(`html.theme-${palette.id}`, 'theme-font-family'),
        `${palette.id} light block should not override the global font`).toBeNull();
      expect(cssVarValue(`html.dark.theme-${palette.id}`, 'theme-font-family'),
        `${palette.id} dark block should not override the global font`).toBeNull();
    }
  });

  it('gives every theme font at least one HTTPS stylesheet', () => {
    for (const palette of THEME_PALETTES) {
      if (!palette.font) {
        continue;
      }
      expect(palette.font.stylesheets.length).toBeGreaterThan(0);
      for (const url of palette.font.stylesheets) {
        expect(url).toMatch(/^https:\/\//);
      }
    }
  });
});
