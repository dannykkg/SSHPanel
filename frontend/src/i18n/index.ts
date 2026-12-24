import { useSyncExternalStore } from 'react';
import zh from './locales/zh-CN';
import en from './locales/en';

export type Lang = 'zh-CN' | 'en';
/** Stored preference: '' follows the system language. */
export type LangPref = '' | Lang;
export type TKey = keyof typeof zh;
export type TParams = Record<string, string | number | undefined | null>;

const dicts: Record<Lang, Record<TKey, string>> = { 'zh-CN': zh, en };

export const normalizeLang = (l?: string | null): Lang => (l && l.toLowerCase().startsWith('zh') ? 'zh-CN' : 'en');

export const systemLang = (): Lang => normalizeLang(typeof navigator !== 'undefined' ? navigator.language : 'zh-CN');

export const resolveLang = (pref?: string | null): Lang => (pref === 'zh-CN' || pref === 'en' ? pref : systemLang());

let current: Lang = systemLang();
const listeners = new Set<() => void>();

export const getLang = (): Lang => current;

export function setLang(lang: Lang) {
  if (lang === current) return;
  current = lang;
  document.documentElement.lang = lang;
  listeners.forEach((fn) => fn());
}

/**
 * Fill {name} placeholders. A count can pick a word form with {name|one|other},
 * e.g. '{n} {n|host|hosts}'; only the English dictionaries need it.
 */
export function interpolate(tmpl: string, params?: TParams | Record<string, unknown>): string {
  if (!params) return tmpl;
  return tmpl
    .replace(/\{(\w+)\|([^|{}]*)\|([^|{}]*)\}/g, (_m, k, one, other) =>
      Number((params as Record<string, unknown>)[k]) === 1 ? one : other,
    )
    .replace(/\{(\w+)\}/g, (m, k) => {
      const v = (params as Record<string, unknown>)[k];
      return v === undefined || v === null ? m : String(v);
    });
}

/**
 * Translate a key in the current language. Placeholders look like {name}.
 * Usable outside React (toasts, utils). Inside components prefer useI18n() so
 * the component re-renders when the language changes.
 */
export function t(key: TKey, params?: TParams): string {
  const tmpl = dicts[current][key] ?? dicts['zh-CN'][key] ?? key;
  return interpolate(tmpl, params);
}

const subscribe = (fn: () => void) => {
  listeners.add(fn);
  return () => listeners.delete(fn);
};

/** React hook: returns t and the current language; re-renders on language change. */
export function useI18n() {
  const lang = useSyncExternalStore(subscribe, getLang, getLang);
  return { t, lang };
}

/** BCP 47 tag for Intl / toLocaleString. */
export const localeTag = (): string => (current === 'zh-CN' ? 'zh-CN' : 'en-US');

document.documentElement.lang = current;
