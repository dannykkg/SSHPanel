import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useEscape } from '../utils/useEscape';
import { api, onEvent } from '../api/backend';
import type { FileLogChunk, ToastLevel } from '../types';
import { parseLogContent, type LogLevel, type ParsedLogEntry } from '../utils/logParser';
import { Icon } from './Icons';
import { JsonTreeView } from './JsonTreeView';
import { useI18n } from '../i18n';
import { errorText } from '../i18n/errors';

const DEFAULT_LOG_LINES = 120;
const MAX_LOG_LINES = 1000;
const PRESET_LINES = [50, 120, 300, 500, 1000];
const MAX_STREAM_LINES = 2500;

interface Props {
  title: string;
  content: string;
  streamId?: string;
  onClose: () => void;
  onRefresh?: (lines: number) => Promise<string>;
  onFetchRange?: (startLine: number, endLine: number) => Promise<FileLogChunk>;
  onToast?: (msg: string, level?: ToastLevel) => void;
}

const LEVEL_PILL: Record<LogLevel, string> = {
  error: 'pill-err',
  warn: 'pill-warn',
  info: 'pill-acc',
  debug: '',
  other: '',
};

export const LogViewerModal: React.FC<Props> = ({
  title,
  content: initialContent,
  streamId,
  onClose,
  onRefresh,
  onFetchRange,
  onToast,
}) => {
  const { t } = useI18n();
  useEscape(onClose);
  const [content, setContent] = useState(initialContent);
  const [streamActive, setStreamActive] = useState(Boolean(streamId));
  const [autoScroll, setAutoScroll] = useState(true);
  const bodyScrollRef = useRef<HTMLDivElement | HTMLPreElement | null>(null);

  // Live streaming subscription when streamId is provided (e.g. docker logs -f / docker pull)
  useEffect(() => {
    if (!streamId) return;
    let cancelled = false;
    setStreamActive(true);
    const appendLines = (lines: string[]) => {
      if (!Array.isArray(lines) || lines.length === 0) return;
      setContent((prev) => {
        const next = prev ? prev + '\n' + lines.join('\n') : lines.join('\n');
        const arr = next.split('\n');
        if (arr.length > MAX_STREAM_LINES) {
          return arr.slice(arr.length - MAX_STREAM_LINES).join('\n');
        }
        return next;
      });
    };
    const handleDone = (errMsg?: string) => {
      setStreamActive(false);
      if (errMsg) {
        const line = t('logs.stream.ended', { err: errMsg });
        setContent((prev) => (prev ? prev + '\n' + line : line));
      }
    };
    let attached = false;
    const queuedLines: string[][] = [];
    let queuedDone: { done: boolean; errMsg?: string } = { done: false };
    const offLog = onEvent<string[]>('stream:log:' + streamId, (lines) => {
      if (!attached) {
        queuedLines.push(lines);
        return;
      }
      appendLines(lines);
    });
    const offDone = onEvent<string>('stream:done:' + streamId, (errMsg) => {
      if (!attached) {
        queuedDone = { done: true, errMsg };
        return;
      }
      handleDone(errMsg);
    });
    // Drain any early output/done buffered before this component mounted & subscribed
    api
      .attachStream(streamId)
      .then((snap) => {
        if (cancelled) return;
        if (snap?.lines && snap.lines.length > 0) appendLines(snap.lines);
        for (const batch of queuedLines) appendLines(batch);
        attached = true;
        if (snap?.done) handleDone(snap.errMsg);
        else if (queuedDone.done) handleDone(queuedDone.errMsg);
      })
      .catch(() => {
        if (cancelled) return;
        for (const batch of queuedLines) appendLines(batch);
        attached = true;
        if (queuedDone.done) handleDone(queuedDone.errMsg);
      });
    return () => {
      cancelled = true;
      offLog();
      offDone();
      api.stopStream(streamId).catch(() => {});
    };
  }, [streamId]);

  useEffect(() => {
    if (!streamId || !autoScroll || !bodyScrollRef.current) return;
    bodyScrollRef.current.scrollTop = bodyScrollRef.current.scrollHeight;
  }, [content, streamId, autoScroll]);
  const [rangeMode, setRangeMode] = useState<'tail' | 'range'>('tail');
  const [lineInput, setLineInput] = useState(String(DEFAULT_LOG_LINES));
  const [activeTailLines, setActiveTailLines] = useState(DEFAULT_LOG_LINES);

  // Line range state (1-based inclusive, span capped at MAX_LOG_LINES)
  const [startInput, setStartInput] = useState('1');
  const [endInput, setEndInput] = useState(String(DEFAULT_LOG_LINES));
  const [rangeMeta, setRangeMeta] = useState<{ start: number; end: number; total: number } | null>(null);
  const [loading, setLoading] = useState(false);

  const lineOffset = rangeMode === 'range' && rangeMeta ? rangeMeta.start : 1;
  const parsed = useMemo(() => parseLogContent(content, lineOffset), [content, lineOffset]);
  const [viewMode, setViewMode] = useState<'structured' | 'raw'>(() =>
    parsed.hasJson ? 'structured' : 'raw',
  );
  const [levelFilter, setLevelFilter] = useState<'all' | 'error' | 'warn' | 'info' | 'debug'>('all');
  const [query, setQuery] = useState('');
  const [expanded, setExpanded] = useState<Record<number, boolean>>({});

  const filteredEntries = useMemo(() => {
    const q = query.trim().toLowerCase();
    return parsed.entries.filter((e) => {
      if (levelFilter !== 'all' && e.level !== levelFilter) return false;
      if (!q) return true;
      return e.raw.toLowerCase().includes(q);
    });
  }, [parsed.entries, levelFilter, query]);

  // Raw mode: the search box filters lines (like grep) and highlights matches.
  const rawMatches = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return null;
    return content.split('\n').filter((line) => line.toLowerCase().includes(q));
  }, [content, query]);

  const highlight = (line: string, key: number) => {
    const q = query.trim().toLowerCase();
    const low = line.toLowerCase();
    const parts: React.ReactNode[] = [];
    let i = 0;
    for (let at = low.indexOf(q); q && at >= 0; at = low.indexOf(q, i)) {
      if (at > i) parts.push(line.slice(i, at));
      parts.push(
        <mark key={at} className="log-hit">
          {line.slice(at, at + q.length)}
        </mark>,
      );
      i = at + q.length;
    }
    parts.push(line.slice(i));
    return (
      <React.Fragment key={key}>
        {parts}
        {'\n'}
      </React.Fragment>
    );
  };

  const counts = useMemo(() => {
    const c = { error: 0, warn: 0, info: 0, debug: 0 };
    for (const e of parsed.entries) {
      if (e.level in c) c[e.level as keyof typeof c]++;
    }
    return c;
  }, [parsed.entries]);

  const fetchTail = async (rawVal?: number) => {
    if (!onRefresh) return;
    let n = rawVal !== undefined ? rawVal : Number.parseInt(lineInput, 10);
    if (!Number.isFinite(n) || n < 1) {
      n = DEFAULT_LOG_LINES;
    } else if (n > MAX_LOG_LINES) {
      n = MAX_LOG_LINES;
      onToast?.(t('logs.toast.maxLinesClamped', { max: MAX_LOG_LINES }));
    }
    setLineInput(String(n));
    setActiveTailLines(n);
    setRangeMode('tail');
    setRangeMeta(null);
    setLoading(true);
    try {
      const next = await onRefresh(n);
      setContent(next);
      setExpanded({});
      const nextParsed = parseLogContent(next, 1);
      if (nextParsed.hasJson && viewMode === 'raw' && !parsed.hasJson) {
        setViewMode('structured');
      }
    } catch (err: any) {
      onToast?.(t('logs.toast.loadFailed', { err: errorText(err) }), 'error');
    } finally {
      setLoading(false);
    }
  };

  const fetchLineRange = async (rawStart?: number, rawEnd?: number) => {
    if (!onFetchRange) return;
    const s = Math.max(1, rawStart !== undefined ? rawStart : Number.parseInt(startInput, 10) || 1);
    let e = rawEnd !== undefined ? rawEnd : Number.parseInt(endInput, 10) || s + DEFAULT_LOG_LINES - 1;
    if (e < s) {
      onToast?.(t('logs.toast.endBeforeStart'), 'warn');
      return;
    }
    if (e - s + 1 > MAX_LOG_LINES) {
      e = s + MAX_LOG_LINES - 1;
      onToast?.(t('logs.toast.rangeClamped', { max: MAX_LOG_LINES, start: s, end: e }));
    }
    setStartInput(String(s));
    setEndInput(String(e));
    setLoading(true);
    try {
      const chunk = await onFetchRange(s, e);
      setRangeMode('range');
      setRangeMeta({
        start: chunk.startLine || s,
        end: chunk.endLine || e,
        total: chunk.totalLines || 0,
      });
      setContent(chunk.content);
      setExpanded({});
      const nextParsed = parseLogContent(chunk.content, chunk.startLine || s);
      if (nextParsed.hasJson && viewMode === 'raw' && !parsed.hasJson) {
        setViewMode('structured');
      }
    } catch (err: any) {
      onToast?.(t('logs.toast.rangeFailed', { err: errorText(err) }), 'error');
    } finally {
      setLoading(false);
    }
  };

  const shiftRange = (direction: -1 | 1) => {
    const curS = Math.max(1, Number.parseInt(startInput, 10) || 1);
    const curE = Math.max(curS, Number.parseInt(endInput, 10) || curS + DEFAULT_LOG_LINES - 1);
    const span = Math.min(MAX_LOG_LINES, curE - curS + 1);
    if (direction < 0) {
      const nextS = Math.max(1, curS - span);
      const nextE = nextS + span - 1;
      fetchLineRange(nextS, nextE);
    } else {
      const nextS = curE + 1;
      if (rangeMeta?.total && nextS > rangeMeta.total) {
        onToast?.(t('logs.toast.endOfFile', { total: rangeMeta.total }));
        return;
      }
      const nextE = rangeMeta?.total
        ? Math.min(rangeMeta.total, nextS + span - 1)
        : nextS + span - 1;
      fetchLineRange(nextS, nextE);
    }
  };

  const copyText = (text: string, hint = t('common.copied')) => {
    navigator.clipboard?.writeText(text).then(() => onToast?.(hint)).catch(() => {});
  };

  const toggleExpand = (idx: number) => {
    setExpanded((p) => ({ ...p, [idx]: !p[idx] }));
  };

  const renderEntry = (e: ParsedLogEntry) => {
    const isExp = Boolean(expanded[e.index]);
    if (!e.isJson) {
      return (
        <div
          key={e.index}
          className="px-3 py-1.5 border-b border-white/[0.04] flex items-start gap-2.5 text-[12px] hover:bg-white/[0.02]"
        >
          <span className="w-10 text-right text-[#5c6478] select-none shrink-0 num">{e.index}</span>
          {e.levelLabel && (
            <span
              className={`pill shrink-0 ${LEVEL_PILL[e.level]}`}
              style={{ height: 18, fontSize: 10.5, padding: '0 6px' }}
            >
              {e.levelLabel}
            </span>
          )}
          <span className="mono whitespace-pre-wrap break-all text-[#c9d1e0] flex-1">
            {e.message}
          </span>
        </div>
      );
    }

    return (
      <div key={e.index} className="border-b border-white/[0.05]">
        <div
          onClick={() => toggleExpand(e.index)}
          className="px-3 py-2 flex items-start gap-2 text-[12px] cursor-pointer hover:bg-white/[0.03] transition-colors"
        >
          <span className="w-9 text-right text-[#5c6478] select-none shrink-0 num mt-0.5">
            {e.index}
          </span>
          <Icon
            name={isExp ? 'chevronDown' : 'chevronRight'}
            className="w-3.5 h-3.5 text-[#8a94a8] mt-0.5 shrink-0"
          />
          {e.timestamp && (
            <span className="mono text-[11.5px] text-[#7c88a1] shrink-0 mt-0.5 num">
              {e.timestamp}
            </span>
          )}
          {e.levelLabel && (
            <span
              className={`pill shrink-0 ${LEVEL_PILL[e.level]}`}
              style={{ height: 19, fontSize: 10.5, padding: '0 7px' }}
            >
              {e.levelLabel}
            </span>
          )}
          {e.prefix && (
            <span className="mono text-[11px] px-1.5 py-0.5 rounded bg-white/[0.05] text-[#8a94a8] shrink-0 max-w-[160px] truncate">
              {e.prefix}
            </span>
          )}
          <div className="flex-1 min-w-0">
            <div className="mono text-[#e5e9f0] break-all">{e.message}</div>
            {!isExp && e.extraPairs.length > 0 && (
              <div className="mt-1 flex flex-wrap gap-1.5">
                {e.extraPairs.slice(0, 6).map(([k, v]) => (
                  <span
                    key={k}
                    className="mono text-[11px] px-1.5 py-0.5 rounded bg-white/[0.04] text-[#9aa4b8] max-w-[240px] truncate"
                  >
                    <span className="c-key">{k}</span>={v}
                  </span>
                ))}
                {e.extraPairs.length > 6 && (
                  <span className="text-[11px] text-[#6d778c]">
                    {t('logs.entry.moreFields', { count: e.extraPairs.length - 6 })}
                  </span>
                )}
              </div>
            )}
          </div>
          <button
            type="button"
            onClick={(ev) => {
              ev.stopPropagation();
              copyText(JSON.stringify(e.jsonObj, null, 2), t('logs.entry.copiedJson'));
            }}
            className="btn btn-ghost btn-sm btn-icon shrink-0"
            title={t('logs.entry.copyJsonTip')}
          >
            <Icon name="copy" className="w-3 h-3" />
          </button>
        </div>
        {isExp && e.jsonObj && (
          <div className="px-12 pb-3 pt-1 bg-black/25 text-[12px] mono selectable">
            <JsonTreeView value={e.jsonObj} depth={0} onCopy={(v) => copyText(v, t('logs.entry.copiedField'))} />
          </div>
        )}
      </div>
    );
  };

  return (
    <div
      className="fixed inset-0 z-40 overlay flex items-center justify-center p-4"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="sheet pop-in w-full max-w-[960px] max-h-[88vh] flex flex-col overflow-hidden">
        {/* Header */}
        <div className="px-6 pt-5 pb-4 border-b hair flex items-start justify-between gap-4 shrink-0">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-[17px] font-semibold tracking-tight m-0 truncate">{title}</h3>
              <span className="pill num">
                {streamId
                  ? streamActive
                    ? t('logs.header.streaming', { count: parsed.totalCount })
                    : t('logs.header.streamEnded', { count: parsed.totalCount })
                  : rangeMode === 'range' && rangeMeta
                  ? `${t('logs.header.range', { start: rangeMeta.start, end: rangeMeta.end })}${
                      rangeMeta.total > 0 ? t('logs.header.rangeTotal', { total: rangeMeta.total }) : ''
                    }`
                  : t('logs.header.tail', { n: activeTailLines, count: parsed.totalCount })}
              </span>
              {streamId && (
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    className={`chipbtn ${autoScroll ? 'on' : ''}`}
                    onClick={() => setAutoScroll((p) => !p)}
                  >
                    {autoScroll ? t('logs.header.autoScrollOn') : t('logs.header.autoScrollPaused')}
                  </button>
                  <button
                    type="button"
                    className="chipbtn"
                    onClick={() => setContent('')}
                  >
                    {t('logs.header.clear')}
                  </button>
                  {streamActive && (
                    <button
                      type="button"
                      className="chipbtn text-[var(--err)]"
                      onClick={() => {
                        api.stopStream(streamId).catch(() => {});
                        setStreamActive(false);
                      }}
                    >
                      {t('logs.header.stopFollow')}
                    </button>
                  )}
                </div>
              )}
              {parsed.hasJson && (
                <span className="pill pill-acc num">
                  <Icon name="sparkles" className="w-3 h-3" />
                  {t('logs.header.jsonParsed', { count: parsed.jsonCount })}
                </span>
              )}
            </div>
          </div>
          <button type="button" onClick={onClose} className="btn btn-ghost btn-sm btn-icon">
            <Icon name="x" className="w-3.5 h-3.5" />
          </button>
        </div>

        {/* Range & View Toolbar */}
        <div className="px-6 py-3 border-b hair space-y-2.5 shrink-0 bg-[var(--s1)]">
          {/* Row 1: Range Controls (capped at 1000 lines per fetch) */}
          {(onRefresh || onFetchRange) && (
            <div className="flex flex-wrap items-center gap-2">
              {onFetchRange && (
                <div className="seg">
                  <button
                    type="button"
                    className={rangeMode === 'tail' ? 'on' : ''}
                    onClick={() => {
                      setRangeMode('tail');
                      fetchTail(activeTailLines);
                    }}
                  >
                    {t('logs.range.tailMode')}
                  </button>
                  <button
                    type="button"
                    className={rangeMode === 'range' ? 'on' : ''}
                    onClick={() => setRangeMode('range')}
                  >
                    {t('logs.range.rangeMode')}
                  </button>
                </div>
              )}

              {rangeMode === 'tail' && onRefresh ? (
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    fetchTail();
                  }}
                  className="flex flex-wrap items-center gap-1.5"
                >
                  <span className="text-[12px] text-[var(--mut)]">{t('logs.range.tailPrefix')}</span>
                  <input
                    type="number"
                    min={1}
                    max={MAX_LOG_LINES}
                    className="field mono num"
                    style={{ height: 28, width: 76, padding: '0 8px', fontSize: 12 }}
                    value={lineInput}
                    onChange={(e) => setLineInput(e.target.value)}
                  />
                  <span className="text-[12px] text-[var(--mut)]">{t('logs.range.tailSuffix', { max: MAX_LOG_LINES })}</span>
                  <div className="hidden sm:flex items-center gap-1 ml-1">
                    {PRESET_LINES.map((n) => (
                      <button
                        key={n}
                        type="button"
                        disabled={loading}
                        onClick={() => fetchTail(n)}
                        className={`chipbtn num ${activeTailLines === n ? 'on' : ''}`}
                        style={{ height: 26, padding: '0 8px', fontSize: 11.5 }}
                      >
                        {n}
                      </button>
                    ))}
                  </div>
                  <button type="submit" disabled={loading} className="btn btn-secondary btn-sm ml-1">
                    <Icon name="refresh" className="w-3.5 h-3.5" />
                    <span>{loading ? t('common.loading') : t('common.refresh')}</span>
                  </button>
                </form>
              ) : (
                onFetchRange && (
                  <form
                    onSubmit={(e) => {
                      e.preventDefault();
                      fetchLineRange();
                    }}
                    className="flex flex-wrap items-center gap-1.5"
                  >
                    <span className="text-[12px] text-[var(--mut)]">{t('logs.range.rangePrefix')}</span>
                    <input
                      type="number"
                      min={1}
                      className="field mono num"
                      style={{ height: 28, width: 84, padding: '0 8px', fontSize: 12 }}
                      value={startInput}
                      onChange={(e) => setStartInput(e.target.value)}
                      placeholder={t('logs.range.startPlaceholder')}
                    />
                    <span className="text-[12px] text-[var(--mut)]">~</span>
                    <input
                      type="number"
                      min={1}
                      className="field mono num"
                      style={{ height: 28, width: 84, padding: '0 8px', fontSize: 12 }}
                      value={endInput}
                      onChange={(e) => setEndInput(e.target.value)}
                      placeholder={t('logs.range.endPlaceholder')}
                    />
                    <span className="text-[12px] text-[var(--mut)]">
                      {t('logs.range.rangeSuffix', { max: MAX_LOG_LINES })}
                    </span>
                    <button type="submit" disabled={loading} className="btn btn-primary btn-sm ml-1">
                      {loading ? t('common.loading') : t('logs.range.load')}
                    </button>
                    <button
                      type="button"
                      disabled={loading || (Number.parseInt(startInput, 10) || 1) <= 1}
                      onClick={() => shiftRange(-1)}
                      className="btn btn-secondary btn-sm"
                    >
                      {t('logs.range.prev')}
                    </button>
                    <button
                      type="button"
                      disabled={loading}
                      onClick={() => shiftRange(1)}
                      className="btn btn-secondary btn-sm"
                    >
                      {t('logs.range.next')}
                    </button>
                  </form>
                )
              )}

              <button
                type="button"
                onClick={() => copyText(content, t('logs.toast.copiedShown'))}
                className="btn btn-ghost btn-sm btn-icon ml-auto"
                title={t('logs.view.copyShownTip')}
              >
                <Icon name="copy" className="w-3.5 h-3.5" />
              </button>
            </div>
          )}

          {/* Row 2: View mode + Level filter + Search */}
          <div className="flex flex-wrap items-center gap-2">
            <div className="seg">
              <button
                type="button"
                className={viewMode === 'structured' ? 'on' : ''}
                onClick={() => setViewMode('structured')}
              >
                <Icon name="list" className="w-3.5 h-3.5" />
                {t('logs.view.structured')}{parsed.hasJson ? ` (${parsed.jsonCount})` : ''}
              </button>
              <button
                type="button"
                className={viewMode === 'raw' ? 'on' : ''}
                onClick={() => setViewMode('raw')}
              >
                <Icon name="code" className="w-3.5 h-3.5" />
                {t('logs.view.raw')}
              </button>
            </div>

            {viewMode === 'structured' && (
              <div className="seg">
                {(
                  [
                    ['all', t('logs.level.all'), parsed.totalCount],
                    ['error', 'Error', counts.error],
                    ['warn', 'Warn', counts.warn],
                    ['info', 'Info', counts.info],
                    ['debug', 'Debug', counts.debug],
                  ] as const
                ).map(([k, lb, cnt]) => (
                  <button
                    key={k}
                    type="button"
                    className={levelFilter === k ? 'on' : ''}
                    onClick={() => setLevelFilter(k)}
                  >
                    {lb}
                    {cnt > 0 && <span className="cnt">{cnt}</span>}
                  </button>
                ))}
              </div>
            )}

            <div className="relative flex-1 min-w-[160px]">
              <span className="absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--mut)]">
                <Icon name="search" className="w-3.5 h-3.5" />
              </span>
              <input
                className="field"
                style={{ paddingLeft: 30, height: 30, fontSize: 12.5 }}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={t('logs.view.searchPlaceholder')}
              />
            </div>

            {!onRefresh && !onFetchRange && (
              <button
                type="button"
                onClick={() => copyText(content, t('logs.toast.copiedAll'))}
                className="btn btn-ghost btn-sm btn-icon"
                title={t('logs.view.copyAllTip')}
              >
                <Icon name="copy" className="w-3.5 h-3.5" />
              </button>
            )}
          </div>
        </div>

        {/* Body */}
        <div className="p-5 flex-1 min-h-0 overflow-hidden flex flex-col">
          {viewMode === 'raw' ? (
            <pre
              ref={(el) => {
                bodyScrollRef.current = el;
              }}
              className="code p-4 m-0 flex-1 overflow-auto whitespace-pre-wrap selectable"
            >
              {rawMatches
                ? rawMatches.length > 0
                  ? rawMatches.map(highlight)
                  : t('logs.body.noMatch')
                : content || (streamActive ? t('logs.body.waiting') : t('logs.body.noOutput'))}
            </pre>
          ) : filteredEntries.length === 0 ? (
            <div className="code p-10 text-center text-[13px] text-[#8a94a8] flex-1">
              {parsed.totalCount === 0
                ? streamActive
                  ? t('logs.body.waiting')
                  : t('logs.body.noOutput')
                : t('logs.body.noMatch')}
            </div>
          ) : (
            <div
              ref={(el) => {
                bodyScrollRef.current = el;
              }}
              className="code flex-1 overflow-auto scroll selectable"
            >
              {filteredEntries.map(renderEntry)}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
