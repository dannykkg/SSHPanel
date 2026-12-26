/** Desktop platform of this app (not of the remote host). */
const ua = typeof navigator !== 'undefined' ? `${navigator.platform || ''} ${navigator.userAgent || ''}` : '';

export const IS_MAC = /Mac/i.test(ua);
export const IS_WINDOWS = /Win/i.test(ua);

/** Modifier shown in shortcut hints: ⌘ on macOS, Ctrl+ elsewhere. */
export const MOD = IS_MAC ? '⌘' : 'Ctrl+';
