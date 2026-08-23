/******************************************************************************
 *  File: frontend/src/lib/axios-boundary.test.ts
 *  Description: Frontend module for axios-boundary test, with helpers and types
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
const allowedAxiosModule = 'lib/axios.ts';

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

describe('axios boundary', () => {
  it('keeps axios instances centralized in lib/axios.ts', () => {
    for (const file of sourceFiles(srcRoot)) {
      const rel = relative(srcRoot, file).replace(/\\/g, '/');
      const source = readFileSync(file, 'utf8');

      if (rel === allowedAxiosModule) {
        expect(source).toContain('axios.create(');
        continue;
      }

      expect(source, `${rel} must not import axios directly`).not.toMatch(/import\s+axios\b/);
      expect(source, `${rel} must not create axios instances`).not.toContain('axios.create(');
    }
  });
});
