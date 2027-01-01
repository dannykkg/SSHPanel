import { getLang, interpolate, t } from './index';
import zhErrors from './errors/zh-CN';
import enErrors from './errors/en';

/** Shape the Go side rejects with (internal/apperr.Payload). */
export interface ErrorPayload {
  code?: string;
  message: string;
  params?: Record<string, unknown>;
  cause?: ErrorPayload;
}

const errorDicts = { 'zh-CN': zhErrors, en: enErrors } as const;

const isPayload = (v: unknown): v is ErrorPayload =>
  !!v && typeof v === 'object' && !(v instanceof Error) && typeof (v as ErrorPayload).message === 'string';

function parsePayloadString(s: string): ErrorPayload | null {
  const trimmed = s.trim();
  if (!trimmed.startsWith('{')) return null;
  try {
    const parsed = JSON.parse(trimmed);
    return isPayload(parsed) ? parsed : null;
  } catch {
    return null;
  }
}

/** Render a backend error payload (and its cause chain) in the current language. */
export function renderErrorPayload(p: ErrorPayload): string {
  const tmpl = p.code ? errorDicts[getLang()][p.code] : undefined;
  const msg = tmpl ? interpolate(tmpl, p.params) : p.message;
  return p.cause ? msg + t('common.errSep') + renderErrorPayload(p.cause) : msg;
}

/** Error whose message is already translated; code/params kept for callers that branch on them. */
export class AppError extends Error {
  code?: string;
  params?: Record<string, unknown>;
  payload: ErrorPayload;
  constructor(payload: ErrorPayload) {
    super(renderErrorPayload(payload));
    this.name = 'AppError';
    this.code = payload.code;
    this.params = payload.params;
    this.payload = payload;
  }
}

/** Normalize whatever a backend call rejected with into an Error with a translated message. */
export function toAppError(e: unknown): Error {
  if (e instanceof AppError) return e;
  if (e instanceof Error) {
    // Wails v2.17+ wraps ErrorFormatter output with `new Error(message.error)`.
    const parsed = parsePayloadString(e.message);
    return parsed ? new AppError(parsed) : e;
  }
  if (isPayload(e)) return new AppError(e);
  if (typeof e === 'string') {
    const parsed = parsePayloadString(e);
    return parsed ? new AppError(parsed) : new AppError({ message: e });
  }
  if (e && typeof e === 'object') {
    try {
      return new AppError({ message: JSON.stringify(e) });
    } catch {
      /* fall through */
    }
  }
  return new AppError({ message: String(e) });
}

/** Text for an unknown caught value; use in catch blocks: errorText(err, t('common.saveFailed')). */
export function errorText(e: unknown, fallback = ''): string {
  if (e === undefined || e === null || e === '') return fallback;
  const msg = toAppError(e).message;
  return msg || fallback;
}

/**
 * Untranslated text of the whole error chain (the Go messages). Use it only for
 * machine checks on marker strings the backend embeds, never for display.
 */
export function rawErrorText(e: unknown): string {
  const normalized = e instanceof AppError || isPayload(e) ? e : e != null ? toAppError(e) : e;
  if (normalized instanceof AppError) {
    const parts: string[] = [];
    for (let p: ErrorPayload | undefined = normalized.payload; p; p = p.cause) {
      if (p.code) parts.push(p.code);
      parts.push(p.message);
    }
    return parts.join(' ');
  }
  if (isPayload(normalized)) return rawErrorText(new AppError(normalized));
  return String((normalized as any)?.message || normalized || '');
}

/** True if any error in the chain (an Error or a raw payload) has the given backend code. */
export function hasErrorCode(e: unknown, code: string): boolean {
  const normalized = e instanceof AppError || isPayload(e) ? e : e != null ? toAppError(e) : undefined;
  let p: ErrorPayload | undefined =
    normalized instanceof AppError ? normalized.payload : isPayload(normalized) ? normalized : undefined;
  for (; p; p = p.cause) if (p.code === code) return true;
  return false;
}

/** True if the error chain carries a backend marker such as SUDO_PASSWORD_REQUIRED or TRANSFER_CANCELED. */
export const hasErrorMarker = (e: unknown, marker: string): boolean => rawErrorText(e).includes(marker);

/** Display text for a result field that carries a backend error: prefer the coded payload, else the raw string. */
export const payloadText = (info?: ErrorPayload | null, raw?: string | null): string =>
  info ? renderErrorPayload(info) : raw || '';
