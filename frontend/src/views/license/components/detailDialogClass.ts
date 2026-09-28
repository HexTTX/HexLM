// The frame shared by the license detail dialogs (user profile, card batch). Wide on desktop and
// anchored near the top, so a content change moves only the bottom edge; the whole screen on phones.
// The dialog lays out as a column: a fixed header on top and one scrolling body below it.
export const LICENSE_DETAIL_DIALOG_CLASS = [
    'flex flex-col gap-0 overflow-hidden p-0 outline-none sm:p-0',
    'max-w-[960px] sm:w-[calc(100vw-3rem)] sm:max-h-[85vh] sm:top-[7.5vh] sm:translate-y-0',
    'sm:data-[state=open]:slide-in-from-top-2 sm:data-[state=closed]:slide-out-to-top-2',
    'max-sm:inset-0 max-sm:h-dvh max-sm:max-h-none max-sm:w-full max-sm:max-w-none max-sm:translate-x-0 max-sm:translate-y-0 max-sm:rounded-none max-sm:border-0 max-sm:bg-popover',
    'max-sm:data-[state=open]:slide-in-from-left-0 max-sm:data-[state=open]:slide-in-from-top-0 max-sm:data-[state=closed]:slide-out-to-left-0 max-sm:data-[state=closed]:slide-out-to-top-0',
].join(' ');

// Focuses the dialog itself on open rather than its first button, whose tooltip would pop up.
export function focusDetailDialog(event: Event) {
    event.preventDefault();
    (event.target as HTMLElement | null)?.focus({ preventScroll: true });
}
