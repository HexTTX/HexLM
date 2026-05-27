import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const styleSource = readFileSync(join(__dirname, '..', 'style.css'), 'utf8');

const expectedLightTokens = {
  background: '220 20% 97%',
  foreground: '222 38% 12%',
  card: '0 0% 100%',
  'card-foreground': '222 38% 12%',
  popover: '0 0% 100%',
  'popover-foreground': '222 38% 12%',
  primary: '211 76% 45%',
  'primary-foreground': '0 0% 100%',
  secondary: '214 22% 92%',
  'secondary-foreground': '222 26% 28%',
  muted: '214 22% 92%',
  'muted-foreground': '220 9% 43%',
  accent: '188 36% 90%',
  'accent-foreground': '222 38% 12%',
  destructive: '0 60% 48%',
  'destructive-foreground': '0 0% 100%',
  border: '214 18% 86%',
  input: '214 18% 86%',
  ring: '211 76% 45%',
};

const expectedDarkTokens = {
  background: '222 16% 14%',
  foreground: '215 16% 82%',
  card: '222 14% 17%',
  'card-foreground': '215 16% 82%',
  popover: '222 14% 17%',
  'popover-foreground': '215 16% 82%',
  primary: '205 62% 42%',
  'primary-foreground': '210 30% 98%',
  secondary: '222 11% 24%',
  'secondary-foreground': '215 13% 76%',
  muted: '222 11% 24%',
  'muted-foreground': '216 9% 60%',
  accent: '190 18% 24%',
  'accent-foreground': '215 16% 82%',
  destructive: '0 56% 50%',
  'destructive-foreground': '210 30% 98%',
  border: '222 10% 28%',
  input: '222 10% 28%',
  ring: '205 62% 42%',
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

describe('theme color tokens', () => {
  it('uses the approved light theme color hierarchy', () => {
    expect(blockTokens(':root')).toMatchObject(expectedLightTokens);
  });

  it('uses the approved soft neutral dark theme', () => {
    expect(blockTokens('.dark')).toMatchObject(expectedDarkTokens);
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
});
