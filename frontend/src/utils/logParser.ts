export type LogLevel = 'error' | 'warn' | 'info' | 'debug' | 'other';

export interface ParsedLogEntry {
  index: number;
  raw: string;
  isJson: boolean;
  prefix?: string;
  timestamp?: string;
  level: LogLevel;
  levelLabel?: string;
  message: string;
  jsonObj?: Record<string, any>;
  extraPairs: [string, string][];
}

export interface ParsedLogDocument {
  entries: ParsedLogEntry[];
  jsonCount: number;
  totalCount: number;
  hasJson: boolean;
}

const TIME_KEYS = ['time', 'ts', 'timestamp', '@timestamp', 'datetime', 'date', 't'];
const LEVEL_KEYS = ['level', 'lvl', 'severity', 'log_level', 'log.level', 'levelname'];
const MSG_KEYS = ['msg', 'message', 'error', 'err', 'event', 'text'];

function normalizeLevel(raw: unknown): { level: LogLevel; label: string } {
  if (raw === undefined || raw === null) return { level: 'other', label: '' };
  if (typeof raw === 'number') {
    // Pino numeric levels (10 trace, 20 debug, 30 info, 40 warn, 50 error, 60 fatal)
    if (raw >= 50) return { level: 'error', label: raw >= 60 ? 'FATAL' : 'ERROR' };
    if (raw >= 40) return { level: 'warn', label: 'WARN' };
    if (raw >= 30) return { level: 'info', label: 'INFO' };
    return { level: 'debug', label: 'DEBUG' };
  }
  const s = String(raw).trim().toUpperCase();
  if (!s) return { level: 'other', label: '' };
  if (s.includes('ERR') || s.includes('FATAL') || s.includes('CRIT') || s.includes('PANIC')) {
    return { level: 'error', label: s };
  }
  if (s.includes('WARN')) {
    return { level: 'warn', label: 'WARN' };
  }
  if (s.includes('INFO') || s.includes('NOTICE')) {
    return { level: 'info', label: 'INFO' };
  }
  if (s.includes('DEBUG') || s.includes('TRACE')) {
    return { level: 'debug', label: s };
  }
  return { level: 'other', label: s };
}

function formatTimestamp(raw: unknown): string {
  if (raw === undefined || raw === null || raw === '') return '';
  if (typeof raw === 'number') {
    // Heuristic: > 1e12 is ms, > 1e9 is sec
    const ms = raw > 1e12 ? raw : raw > 1e9 ? raw * 1000 : NaN;
    if (!Number.isNaN(ms)) {
      return formatDateLocal(new Date(ms));
    }
    return String(raw);
  }
  const s = String(raw).trim();
  if (/^\d{10,13}(\.\d+)?$/.test(s)) {
    const num = Number(s);
    const ms = num > 1e12 ? num : num * 1000;
    return formatDateLocal(new Date(ms));
  }
  const d = Date.parse(s);
  if (!Number.isNaN(d) && (s.includes('T') || s.includes('-'))) {
    return formatDateLocal(new Date(d));
  }
  return s;
}

function formatDateLocal(d: Date): string {
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number, w = 2) => String(n).padStart(w, '0');
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

function pickKey(obj: Record<string, any>, candidates: string[]): [string, any] | null {
  for (const k of candidates) {
    if (Object.prototype.hasOwnProperty.call(obj, k) && obj[k] !== undefined && obj[k] !== null && obj[k] !== '') {
      return [k, obj[k]];
    }
  }
  // Case-insensitive fallback
  const keys = Object.keys(obj);
  for (const c of candidates) {
    const found = keys.find((k) => k.toLowerCase() === c);
    if (found && obj[found] !== undefined && obj[found] !== null && obj[found] !== '') {
      return [found, obj[found]];
    }
  }
  return null;
}

function briefValue(v: any): string {
  if (v === null) return 'null';
  if (typeof v === 'string') return v.length > 48 ? v.slice(0, 48) + '…' : v;
  if (typeof v === 'number' || typeof v === 'boolean') return String(v);
  try {
    const s = JSON.stringify(v);
    return s.length > 48 ? s.slice(0, 48) + '…' : s;
  } catch {
    return '[object]';
  }
}

function tryExtractJSON(line: string): { prefix: string; obj: Record<string, any> } | null {
  const trimmed = line.trim();
  if (!trimmed) return null;

  // 1. Direct JSON object line
  if (trimmed.startsWith('{') && trimmed.endsWith('}')) {
    try {
      const parsed = JSON.parse(trimmed);
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        return { prefix: '', obj: parsed };
      }
    } catch {}
  }

  // 2. Prefixed JSON line (e.g. journalctl `Dec 16 ... host app[12]: {...}` or pm2 `0|api | {...}`)
  const firstBrace = line.indexOf('{');
  const lastBrace = line.lastIndexOf('}');
  if (firstBrace > 0 && lastBrace > firstBrace) {
    const candidate = line.slice(firstBrace, lastBrace + 1);
    const trailing = line.slice(lastBrace + 1).trim();
    if (trailing === '') {
      try {
        const parsed = JSON.parse(candidate);
        if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
          return {
            prefix: line.slice(0, firstBrace).trim().replace(/[:|]+$/, '').trim(),
            obj: parsed,
          };
        }
      } catch {}
    }
  }
  return null;
}

function sniffPlainLevel(line: string): { level: LogLevel; label?: string } {
  const upper = line.toUpperCase();
  if (/\b(ERROR|ERR|FATAL|PANIC|CRITICAL|EXCEPTION)\b/.test(upper)) {
    return { level: 'error', label: 'ERR' };
  }
  if (/\b(WARN|WARNING)\b/.test(upper)) {
    return { level: 'warn', label: 'WARN' };
  }
  if (/\b(INFO)\b/.test(upper)) {
    return { level: 'info', label: 'INFO' };
  }
  if (/\b(DEBUG|TRACE)\b/.test(upper)) {
    return { level: 'debug', label: 'DEBUG' };
  }
  return { level: 'other' };
}

export function parseLogContent(raw: string, startLineOffset = 1): ParsedLogDocument {
  if (!raw) {
    return { entries: [], jsonCount: 0, totalCount: 0, hasJson: false };
  }
  const lines = raw.replace(/\r\n/g, '\n').split('\n');
  const entries: ParsedLogEntry[] = [];
  let jsonCount = 0;

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    if (i === lines.length - 1 && line === '') continue;
    const lineNo = startLineOffset + i;

    const extracted = tryExtractJSON(line);
    if (extracted) {
      jsonCount++;
      const { prefix, obj } = extracted;
      const usedKeys = new Set<string>();

      const timePair = pickKey(obj, TIME_KEYS);
      const timestamp = timePair ? formatTimestamp(timePair[1]) : '';
      if (timePair) usedKeys.add(timePair[0]);

      const levelPair = pickKey(obj, LEVEL_KEYS);
      const { level, label } = normalizeLevel(levelPair ? levelPair[1] : undefined);
      if (levelPair) usedKeys.add(levelPair[0]);

      const msgPair = pickKey(obj, MSG_KEYS);
      let message = msgPair ? String(msgPair[1]) : '';
      if (msgPair) usedKeys.add(msgPair[0]);

      const extraPairs: [string, string][] = [];
      for (const [k, v] of Object.entries(obj)) {
        if (usedKeys.has(k)) continue;
        extraPairs.push([k, briefValue(v)]);
      }

      if (!message && extraPairs.length > 0) {
        message = extraPairs
          .slice(0, 3)
          .map(([k, v]) => `${k}=${v}`)
          .join('  ');
      }

      entries.push({
        index: lineNo,
        raw: line,
        isJson: true,
        prefix,
        timestamp,
        level,
        levelLabel: label || undefined,
        message: message || '(JSON)',
        jsonObj: obj,
        extraPairs,
      });
    } else {
      const plain = sniffPlainLevel(line);
      entries.push({
        index: lineNo,
        raw: line,
        isJson: false,
        level: plain.level,
        levelLabel: plain.label,
        message: line,
        extraPairs: [],
      });
    }
  }

  return {
    entries,
    jsonCount,
    totalCount: entries.length,
    hasJson: jsonCount > 0,
  };
}
