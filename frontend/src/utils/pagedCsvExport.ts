/******************************************************************************
 *  File: frontend/src/utils/pagedCsvExport.ts
 *  Description: Frontend module for pagedCsvExport, exporting CsvCell, EXPORT_PAGE_SIZE, collectPagedCsvRows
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

export type CsvCell = string | number | boolean | null | undefined;

export const EXPORT_PAGE_SIZE = 100;

interface PagedExportResult<T> {
    items: T[];
    total?: number;
}

export const collectPagedCsvRows = async <T>(
    fetchPage: (page: number, pageSize: number) => Promise<PagedExportResult<T>>,
    mapRow: (item: T) => CsvCell[],
) => {
    const rows: CsvCell[][] = [];
    let page = 1;
    let total = 0;

    for (;;) {
        const result = await fetchPage(page, EXPORT_PAGE_SIZE);
        const items = result.items || [];
        total = Number(result.total ?? total);
        rows.push(...items.map(mapRow));

        if (items.length === 0 || items.length < EXPORT_PAGE_SIZE) break;
        if (total > 0 && rows.length >= total) break;

        page += 1;
    }

    return { rows, count: rows.length };
};

const escapeCsvCell = (value: CsvCell) =>
    `"${String(value ?? "").replace(/"/g, '""')}"`;

export const downloadCsv = (
    filename: string,
    headers: string[],
    rows: CsvCell[][],
) => {
    const csv = [headers, ...rows]
        .map((row) => row.map(escapeCsvCell).join(","))
        .join("\n");
    const blob = new Blob(["\uFEFF" + csv], {
        type: "text/csv;charset=utf-8;",
    });
    const link = document.createElement("a");
    link.href = URL.createObjectURL(blob);
    link.download = filename;
    link.click();
    URL.revokeObjectURL(link.href);
};
