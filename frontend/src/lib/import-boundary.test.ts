/******************************************************************************
 *  File: frontend/src/lib/import-boundary.test.ts
 *  Description: Frontend module for import-boundary test, with helpers and types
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

describe('import boundary', () => {
  it('uses aliases instead of relative source imports', () => {
    for (const file of sourceFiles(srcRoot)) {
      const rel = relative(srcRoot, file);
      const source = readFileSync(file, 'utf8');

      expect(source, `${rel} must not use parent-relative static imports`).not.toMatch(/from\s+['"]\.\.\//);
      expect(source, `${rel} must not use parent-relative dynamic imports`).not.toMatch(/import\(\s*['"]\.\.\//);
    }
  });
});
