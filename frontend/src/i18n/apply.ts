import { api } from '../api/backend';
import { resolveLang, setLang, type Lang, type LangPref } from './index';

/** Show the UI in the language a preference resolves to, and tell the backend. Not persisted. */
export function applyLanguage(pref?: string | null): Lang {
  const lang = resolveLang(pref);
  setLang(lang);
  void api.setUILanguage(lang);
  return lang;
}

/** Apply and persist a language preference. Works while the vault is locked. */
export async function changeLanguage(pref: LangPref): Promise<void> {
  applyLanguage(pref);
  await api.setLanguage(pref);
}
