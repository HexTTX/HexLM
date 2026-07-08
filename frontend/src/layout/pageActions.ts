export const pageHeaderControlsClass = 'flex w-full flex-wrap items-center justify-end gap-2 min-w-0 sm:w-auto';
export const pageHeaderActionsClass = 'flex flex-wrap items-center justify-end gap-2 min-w-0 max-sm:w-full max-sm:[&>*]:flex-1';

const pageTabsColumnClass: Record<number, string> = {
  2: 'grid-cols-2',
  3: 'grid-cols-3',
  4: 'grid-cols-4',
};

export const pageTabsTriggerClass = 'justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all';

export function pageTabsListClass(itemCount: number): string {
  const columnCount = Math.min(Math.max(itemCount, 2), 4);
  return [
    'grid h-10 w-full border sm:inline-flex sm:w-auto sm:min-w-max',
    pageTabsColumnClass[columnCount] || 'grid-cols-4',
  ].join(' ');
}
