import zh, { type Dict } from './zh';
import en from './en';
import ja from './ja';
import ko from './ko';
import fr from './fr';
import es from './es';
import pt from './pt';
import ru from './ru';

export const locales = ['zh', 'en', 'ja', 'ko', 'fr', 'es', 'pt', 'ru'] as const;
export type Locale = (typeof locales)[number];
export const defaultLocale: Locale = 'zh';

export const dicts: Record<Locale, Dict> = { zh, en, ja, ko, fr, es, pt, ru };

const rawBase = import.meta.env.BASE_URL || '/';
const normalizedBase = rawBase.endsWith('/') ? rawBase : `${rawBase}/`;

export function withBase(path: string): string {
  return normalizedBase + path.replace(/^\/+/, '');
}

export function localePath(locale: Locale): string {
  return locale === defaultLocale ? normalizedBase : `${normalizedBase}${locale}/`;
}

export type { Dict };
