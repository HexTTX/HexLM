/******************************************************************************
 *  File: frontend/src/layout/pageActions.ts
 *  Description: Frontend module for pageActions, exporting pageHeaderControlsClass, pageHeaderActionsClass, pageTabsTriggerClass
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

export const pageHeaderControlsClass = 'flex w-full flex-wrap items-center justify-start gap-2 min-w-0 xl:w-auto xl:justify-end';
export const pageHeaderActionsClass = 'flex w-full flex-wrap items-center justify-start gap-2 min-w-0 max-sm:[&>*]:flex-1 sm:w-auto xl:w-auto xl:justify-end';

const pageTabsColumnClass: Record<number, string> = {
  2: 'grid-cols-2',
  3: 'grid-cols-3',
  4: 'grid-cols-4',
  5: 'grid-cols-5',
};

export const pageTabsTriggerClass = 'justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all';

// A tab list as tall as the header controls: 36px on phones, 32px above. On phones the tabs share
// the row in equal columns, one per tab, so a third tab never drops onto a second line.
export function compactTabsListClass(tabCount = 2): string {
  const columns = pageTabsColumnClass[Math.min(Math.max(tabCount, 2), 5)] || 'grid-cols-2';
  return `hexlm-compact-tabs-list grid h-9 w-full ${columns} border p-[3px] sm:h-8`;
}

// Its triggers fill the list's inner height, where a fixed 32px trigger would hang below the border.
export const compactTabsTriggerClass = `${pageTabsTriggerClass} h-full py-0`;

export function pageTabsListClass(itemCount: number): string {
  if (itemCount > 5) {
    // Six tabs are too narrow as columns below lg; they scroll sideways there instead, laid out from
    // the left so the first tab stays reachable.
    return 'flex h-10 w-full justify-start overflow-x-auto overflow-y-hidden border p-[3px] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden lg:grid lg:grid-cols-6 lg:overflow-visible xl:inline-flex xl:w-auto xl:min-w-max xl:justify-center';
  }
  const columnCount = Math.min(Math.max(itemCount, 2), 5);
  return [
    'grid h-10 w-full border p-[3px] sm:max-xl:grid sm:max-xl:w-full xl:inline-flex xl:w-auto xl:min-w-max',
    pageTabsColumnClass[columnCount] || 'grid-cols-5',
  ].join(' ');
}
