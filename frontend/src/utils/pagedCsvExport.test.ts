/******************************************************************************
 *  File: frontend/src/utils/pagedCsvExport.test.ts
 *  Description: Frontend module for pagedCsvExport test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-07
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, describe, expect, it, vi } from 'vitest';
import { collectPagedCsvRows, downloadCsv, EXPORT_PAGE_SIZE } from './pagedCsvExport';

describe('pagedCsvExport', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it('collects csv rows through fixed-size pages until the reported total is reached', async () => {
    const fetchPage = vi.fn(async (page: number, pageSize: number) => ({
      total: 205,
      items: Array.from({ length: page < 3 ? pageSize : 5 }, (_, index) => ({
        id: (page - 1) * pageSize + index + 1,
      })),
    }));

    const result = await collectPagedCsvRows(fetchPage, (item) => [item.id]);

    expect(result.count).toBe(205);
    expect(result.rows[0]).toEqual([1]);
    expect(result.rows[result.rows.length - 1]).toEqual([205]);
    expect(fetchPage).toHaveBeenNthCalledWith(1, 1, EXPORT_PAGE_SIZE);
    expect(fetchPage).toHaveBeenNthCalledWith(2, 2, EXPORT_PAGE_SIZE);
    expect(fetchPage).toHaveBeenNthCalledWith(3, 3, EXPORT_PAGE_SIZE);
    expect(fetchPage).toHaveBeenCalledTimes(3);
  });

  it('stops collecting csv rows when a page returns fewer rows than the export page size', async () => {
    const fetchPage = vi.fn(async () => ({
      items: [{ id: 'only-row' }],
    }));

    const result = await collectPagedCsvRows(fetchPage, (item) => [item.id]);

    expect(result).toEqual({ rows: [['only-row']], count: 1 });
    expect(fetchPage).toHaveBeenCalledTimes(1);
  });

  it('downloads escaped csv content and revokes the generated object url', async () => {
    const blob = { kind: 'blob' };
    const BlobMock = vi.fn(() => blob);
    vi.stubGlobal('Blob', BlobMock);
    Object.defineProperty(URL, 'createObjectURL', {
      value: vi.fn(),
      writable: true,
    });
    Object.defineProperty(URL, 'revokeObjectURL', {
      value: vi.fn(),
      writable: true,
    });
    const createObjectURL = vi
      .spyOn(URL, 'createObjectURL')
      .mockImplementation((blobValue) => {
        expect(blobValue).toBe(blob);
        return 'blob:paged-csv-export';
      });
    const revokeObjectURL = vi
      .spyOn(URL, 'revokeObjectURL')
      .mockImplementation(() => undefined);
    const click = vi
      .spyOn(HTMLAnchorElement.prototype, 'click')
      .mockImplementation(() => undefined);

    downloadCsv('export.csv', ['Name', 'Note'], [['Alice "Admin"', null]]);

    expect(BlobMock).toHaveBeenCalledWith(['\uFEFF"Name","Note"\n"Alice ""Admin""",""'], {
      type: 'text/csv;charset=utf-8;',
    });
    expect(createObjectURL).toHaveBeenCalledWith(blob);
    expect(click).toHaveBeenCalledTimes(1);
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:paged-csv-export');
  });
});
