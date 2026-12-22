export type ThemePref = 'system' | 'light' | 'dark';

export const normalizeTheme = (t?: string): ThemePref => (t === 'light' || t === 'dark' ? t : 'system');

/** style.css keys its palettes off data-theme on <html>; "system" follows prefers-color-scheme. */
export const applyTheme = (t?: string) => {
  document.documentElement.setAttribute('data-theme', normalizeTheme(t));
};
