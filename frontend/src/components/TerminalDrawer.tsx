import React, { forwardRef, useEffect, useImperativeHandle, useRef, useState } from 'react';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { SearchAddon } from '@xterm/addon-search';
import { api, onEvent } from '../api/backend';
import type { HostMeta } from '../types';
import { Icon } from './Icons';
import { useI18n } from '../i18n';
import { errorText } from '../i18n/errors';
import { IS_MAC, IS_WINDOWS } from '../utils/platform';

/** A request from the app to open a terminal tab; a new nonce opens a new tab. */
export interface TerminalRequest {
  nonce: number;
  hostId: string;
  cwd: string;
  initCmd?: string;
  badge?: string;
}

interface Props {
  /** Drawer visible. Hiding keeps every tab and its PTY session alive. */
  open: boolean;
  hosts: HostMeta[];
  request: TerminalRequest | null;
  /** Bumped by the app (e.g. on vault lock) to close every tab. */
  resetNonce: number;
  fontSize?: number;
  scrollback?: number;
  onNewTab: (hostId: string) => void;
  onTabCountChange: (n: number) => void;
  onHide: () => void;
}

type Status = 'idle' | 'connecting' | 'connected' | 'error';

interface TabState {
  key: string;
  hostId: string;
  cwd: string;
  initCmd?: string;
  badge?: string;
  status: Status;
  connectNonce: number;
}

interface PaneHandle {
  send: (text: string) => void;
  clear: () => void;
  findNext: (q: string) => void;
  findPrev: (q: string) => void;
  clearSearch: () => void;
  focus: () => void;
}

function encodeBase64(str: string): string {
  const bytes = new TextEncoder().encode(str);
  let bin = '';
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return btoa(bin);
}

function decodeBase64ToBytes(b64: string): Uint8Array {
  const bin = atob(b64);
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return bytes;
}

export function isWindowsHost(h?: HostMeta): boolean {
  if (!h) return false;
  if (h.isLocal) return IS_WINDOWS;
  return h.osFamily === 'windows' || (!h.osFamily && (h.osName || '').toLowerCase().includes('windows'));
}

/** Quick command chips that match the host's shell. */
function quickCommands(h?: HostMeta): [string, string][] {
  if (isWindowsHost(h)) {
    return [
      ['dir', 'Get-ChildItem -Force'],
      ['drives', 'Get-PSDrive -PSProvider FileSystem'],
      ['listen', 'Get-NetTCPConnection -State Listen | Sort-Object LocalPort | Format-Table LocalAddress,LocalPort,OwningProcess'],
      ['top', 'Get-Process | Sort-Object CPU -Descending | Select-Object -First 15'],
    ];
  }
  if (h?.isLocal || h?.osFamily === 'darwin') {
    return [
      ['ls -la', 'ls -la'],
      ['df -h', 'df -h'],
      ['lsof LISTEN', 'lsof -nP -iTCP -sTCP:LISTEN'],
    ];
  }
  return [
    ['ls -la', 'ls -la'],
    ['df -h', 'df -h'],
    ['ss -tulpn', 'ss -tulpn'],
    ['pm2 list', 'pm2 list'],
  ];
}

export const TerminalDrawer: React.FC<Props> = ({
  open,
  hosts,
  request,
  resetNonce,
  fontSize = 13,
  scrollback = 5000,
  onNewTab,
  onTabCountChange,
  onHide,
}) => {
  const { t } = useI18n();
  const [tabs, setTabs] = useState<TabState[]>([]);
  const [activeKey, setActiveKey] = useState('');
  const [height, setHeight] = useState(300);
  const [searchOpen, setSearchOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [newMenu, setNewMenu] = useState(false);
  const panes = useRef<Record<string, PaneHandle | null>>({});
  const seenNonce = useRef(0);
  const keySeq = useRef(0);

  // Each new request opens a tab.
  useEffect(() => {
    if (!request || request.nonce === seenNonce.current) return;
    seenNonce.current = request.nonce;
    const key = `t${++keySeq.current}`;
    setTabs((prev) => [
      ...prev,
      { key, hostId: request.hostId, cwd: request.cwd, initCmd: request.initCmd, badge: request.badge, status: 'connecting', connectNonce: 0 },
    ]);
    setActiveKey(key);
  }, [request]);

  useEffect(() => {
    if (resetNonce === 0) return;
    setTabs([]);
    setActiveKey('');
  }, [resetNonce]);

  useEffect(() => {
    onTabCountChange(tabs.length);
  }, [tabs.length]);

  // Keep the active tab valid.
  useEffect(() => {
    if (tabs.length > 0 && !tabs.some((x) => x.key === activeKey)) setActiveKey(tabs[tabs.length - 1].key);
  }, [tabs, activeKey]);

  const patchTab = (key: string, patch: Partial<TabState>) =>
    setTabs((prev) => prev.map((x) => (x.key === key ? { ...x, ...patch } : x)));

  const closeTab = (key: string) => {
    setTabs((prev) => {
      const next = prev.filter((x) => x.key !== key);
      if (next.length === 0) onHide();
      return next;
    });
  };

  const active = tabs.find((x) => x.key === activeKey);
  const activeHost = hosts.find((h) => h.id === active?.hostId);
  const pane = active ? panes.current[active.key] : null;

  // Ctrl/Cmd+F opens the search bar while a terminal is focused or the drawer is visible.
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'f' && (e.target as HTMLElement)?.closest?.('.term')) {
        e.preventDefault();
        setSearchOpen(true);
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [open]);

  const handleDragStart = (e: React.MouseEvent) => {
    e.preventDefault();
    const startY = e.clientY;
    const startH = height;
    const onMove = (ev: MouseEvent) => setHeight(Math.max(180, Math.min(window.innerHeight - 160, startH + (startY - ev.clientY))));
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  if (tabs.length === 0) return null;

  const dotClass = (s: Status) => (s === 'connected' ? 'dot-ok' : s === 'error' ? 'dot-err' : s === 'idle' ? 'dot-off' : 'dot-warn');
  const hostName = (id: string) => hosts.find((h) => h.id === id)?.name || id;
  const remoteHosts = hosts.filter((h) => !h.isLocal || IS_MAC);

  return (
    <section className="term shrink-0 flex flex-col" style={{ height, display: open ? undefined : 'none' }}>
      <div onMouseDown={handleDragStart} className="h-1 cursor-row-resize hover:bg-[var(--acc)]/50 transition-colors" title={t('hostDetail.term.dragResize')} />

      {/* Tab strip */}
      <div className="h-9 px-2 flex items-center gap-1 border-b border-white/[.06] shrink-0 overflow-x-auto">
        {tabs.map((tab) => (
          <div
            key={tab.key}
            role="tab"
            aria-selected={tab.key === activeKey}
            onClick={() => setActiveKey(tab.key)}
            onAuxClick={(e) => e.button === 1 && closeTab(tab.key)}
            className={`group flex items-center gap-1.5 h-7 pl-2.5 pr-1 rounded-md text-[12.5px] cursor-pointer shrink-0 max-w-[220px] ${
              tab.key === activeKey ? 'bg-white/[.09] text-white' : 'text-white/55 hover:text-white/85 hover:bg-white/[.04]'
            }`}
            title={`${hostName(tab.hostId)} · ${tab.badge || tab.cwd}`}
          >
            <span className={`dot dot-still ${dotClass(tab.status)}`} />
            <span className="truncate">{hostName(tab.hostId)}</span>
            {(tab.badge || (tab.cwd && tab.cwd !== '/')) && <span className="mono text-white/35 truncate">{tab.badge || tab.cwd.split('/').pop()}</span>}
            <button
              type="button"
              className="w-5 h-5 grid place-items-center rounded opacity-50 hover:opacity-100 hover:bg-white/10"
              title={t('term.closeTab')}
              onClick={(e) => {
                e.stopPropagation();
                closeTab(tab.key);
              }}
            >
              <Icon name="x" className="w-3 h-3" />
            </button>
          </div>
        ))}
        <div className="relative shrink-0">
          <button type="button" className="t-chip" title={t('term.newTab')} onClick={() => setNewMenu((v) => !v)}>
            <Icon name="plus" className="w-3.5 h-3.5" />
          </button>
          {newMenu && (
            <div className="fixed z-50 sheet p-1 w-56 max-h-64 overflow-auto" style={{ bottom: height + 4 }} onMouseLeave={() => setNewMenu(false)}>
              {remoteHosts.map((h) => (
                <button
                  key={h.id}
                  className="nav w-full"
                  onClick={() => {
                    setNewMenu(false);
                    onNewTab(h.id);
                  }}
                >
                  <Icon name={h.isLocal ? 'laptop' : 'server'} className="w-3.5 h-3.5" />
                  <span className="truncate">{h.name}</span>
                </button>
              ))}
            </div>
          )}
        </div>
        <div className="ml-auto flex items-center gap-1 shrink-0 pl-2">
          <button className="t-chip" onClick={onHide} title={t('term.hideTip')}>
            <Icon name="chevronDown" className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      {/* Toolbar for the active tab */}
      <div className="h-9 px-3 flex items-center gap-2 border-b border-white/[.06] shrink-0">
        <span className="mono text-[12px] text-white/40 truncate">
          {active?.badge || (activeHost?.isLocal ? (active?.cwd && active.cwd !== '/' ? active.cwd : '~') : active?.cwd || '/')}
        </span>
        {active && (active.status === 'idle' || active.status === 'error') && (
          <button className="t-chip" onClick={() => patchTab(active.key, { connectNonce: active.connectNonce + 1, status: 'connecting' })}>
            <Icon name="refresh" className="w-3.5 h-3.5" />
            <span>{t('term.reconnect')}</span>
          </button>
        )}
        {searchOpen ? (
          <div className="ml-auto flex items-center gap-1">
            <input
              className="t-select mono"
              style={{ width: 200 }}
              autoFocus
              placeholder={t('term.searchPh')}
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                if (e.target.value) pane?.findNext(e.target.value);
              }}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  if (e.shiftKey) pane?.findPrev(query);
                  else pane?.findNext(query);
                }
                if (e.key === 'Escape') {
                  e.stopPropagation();
                  setSearchOpen(false);
                  pane?.clearSearch();
                  pane?.focus();
                }
              }}
            />
            <button className="t-chip" onClick={() => pane?.findPrev(query)} title={t('term.prev')}>↑</button>
            <button className="t-chip" onClick={() => pane?.findNext(query)} title={t('term.next')}>↓</button>
            <button
              className="t-chip"
              onClick={() => {
                setSearchOpen(false);
                pane?.clearSearch();
              }}
            >
              <Icon name="x" className="w-3.5 h-3.5" />
            </button>
          </div>
        ) : (
          <div className="ml-auto flex items-center gap-1.5">
            {quickCommands(activeHost).map(([label, cmd]) => (
              <button key={label} className="t-chip mono" onClick={() => pane?.send(cmd + (isWindowsHost(activeHost) ? '\r' : '\n'))} title={cmd}>
                {label}
              </button>
            ))}
            <button className="t-chip" onClick={() => setSearchOpen(true)} title={`${t('term.search')} (${IS_MAC ? '⌘' : 'Ctrl+'}F)`}>
              <Icon name="search" className="w-3.5 h-3.5" />
            </button>
            <button className="t-chip" onClick={() => pane?.clear()}>
              {t('hostDetail.term.clear')}
            </button>
          </div>
        )}
      </div>

      <div className="flex-1 min-h-0 relative">
        {tabs.map((tab) => (
          <TerminalPane
            key={tab.key}
            ref={(h) => {
              panes.current[tab.key] = h;
            }}
            tab={tab}
            host={hosts.find((h) => h.id === tab.hostId)}
            visible={open && tab.key === activeKey}
            height={height}
            fontSize={fontSize}
            scrollback={scrollback}
            onStatus={(s) => patchTab(tab.key, { status: s })}
          />
        ))}
      </div>
    </section>
  );
};

/** One xterm + PTY session. It stays mounted while hidden so output keeps flowing. */
const TerminalPane = forwardRef<
  PaneHandle,
  {
    tab: TabState;
    host?: HostMeta;
    visible: boolean;
    height: number;
    fontSize: number;
    scrollback: number;
    onStatus: (s: Status) => void;
  }
>(({ tab, host, visible, height, fontSize, scrollback, onStatus }, ref) => {
  const { t } = useI18n();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const termRef = useRef<Terminal | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const searchRef = useRef<SearchAddon | null>(null);
  const sidRef = useRef('');
  const statusCb = useRef(onStatus);
  statusCb.current = onStatus;
  const hostRef = useRef(host);
  hostRef.current = host;

  const refit = () => {
    try {
      fitRef.current?.fit();
      const sid = sidRef.current;
      if (sid && termRef.current) api.resizeTerminal(sid, termRef.current.cols, termRef.current.rows).catch(() => {});
    } catch {}
  };

  useImperativeHandle(ref, () => ({
    send: (text) => {
      if (sidRef.current) api.writeTerminal(sidRef.current, encodeBase64(text)).catch(() => {});
      termRef.current?.focus();
    },
    clear: () => termRef.current?.clear(),
    findNext: (q) => q && searchRef.current?.findNext(q, { caseSensitive: false, decorations: SEARCH_DECOR }),
    findPrev: (q) => q && searchRef.current?.findPrevious(q, { caseSensitive: false, decorations: SEARCH_DECOR }),
    clearSearch: () => searchRef.current?.clearDecorations(),
    focus: () => termRef.current?.focus(),
  }));

  // Mount xterm once per tab.
  useEffect(() => {
    if (!containerRef.current) return;
    const term = new Terminal({
      cursorBlink: true,
      fontSize,
      lineHeight: 1.45,
      scrollback,
      allowProposedApi: true,
      fontFamily: '"SF Mono", ui-monospace, Menlo, Monaco, Consolas, monospace',
      theme: { background: '#0b0d12', foreground: '#cfd6e4', cursor: '#7c6cff', selectionBackground: 'rgba(124, 108, 255, 0.3)' },
    });
    const fit = new FitAddon();
    const search = new SearchAddon();
    term.loadAddon(fit);
    term.loadAddon(search);
    term.open(containerRef.current);
    termRef.current = term;
    fitRef.current = fit;
    searchRef.current = search;
    const dataDisp = term.onData((data) => {
      if (sidRef.current) api.writeTerminal(sidRef.current, encodeBase64(data)).catch(() => {});
    });
    window.addEventListener('resize', refit);
    return () => {
      window.removeEventListener('resize', refit);
      dataDisp.dispose();
      if (sidRef.current) {
        api.closeTerminal(sidRef.current).catch(() => {});
        sidRef.current = '';
      }
      termRef.current = null;
      // xterm queues a viewport sync right after open(); disposing before it runs
      // throws "reading 'dimensions'" (seen with StrictMode remounts and quickly
      // closed tabs). Let pending timers run first.
      window.setTimeout(() => term.dispose(), 50);
    };
  }, []);

  useEffect(() => {
    if (termRef.current) termRef.current.options.fontSize = fontSize;
    if (visible) refit();
  }, [fontSize]);

  useEffect(() => {
    if (!visible) return;
    const id = window.setTimeout(() => {
      refit();
      termRef.current?.focus();
    }, 30);
    return () => window.clearTimeout(id);
  }, [visible, height]);

  // (Re)connect the PTY on mount and on each reconnect request.
  useEffect(() => {
    let cancelled = false;
    let offOut = () => {};
    let offExit = () => {};
    const start = async () => {
      const term = termRef.current;
      if (!term) return;
      if (sidRef.current) {
        api.closeTerminal(sidRef.current).catch(() => {});
        sidRef.current = '';
      }
      const h = hostRef.current;
      if (tab.connectNonce === 0) term.reset();
      term.writeln(
        h?.isLocal
          ? `\x1b[38;5;110m→ ${tab.cwd && tab.cwd !== '/' ? t('hostDetail.term.startingLocalIn', { cwd: tab.cwd }) : t('hostDetail.term.startingLocal')}\x1b[0m`
          : `\x1b[38;5;110m→ ${t('hostDetail.term.connecting', { name: h?.name || tab.hostId, cwd: tab.cwd || '/' })}\x1b[0m`,
      );
      statusCb.current('connecting');
      try {
        fitRef.current?.fit();
      } catch {}
      const cols = term.cols || 100;
      const rows = term.rows || 18;
      try {
        const sid = tab.initCmd
          ? await api.openTerminalWithCmd(tab.hostId, tab.cwd, tab.initCmd, cols, rows)
          : await api.openTerminal(tab.hostId, tab.cwd, cols, rows);
        if (cancelled) {
          api.closeTerminal(sid).catch(() => {});
          return;
        }
        sidRef.current = sid;
        statusCb.current('connected');
        let attached = false;
        const queued: string[] = [];
        let queuedExit = false;
        const handleExit = () => {
          if (sidRef.current !== sid) return;
          sidRef.current = '';
          statusCb.current('idle');
          termRef.current?.writeln(`\r\n\x1b[38;5;245m[${t('hostDetail.term.sessionEnded')}]\x1b[0m`);
        };
        offOut = onEvent<string>('terminal:output:' + sid, (b64) => {
          if (!b64) return;
          if (!attached) queued.push(b64);
          else termRef.current?.write(decodeBase64ToBytes(b64));
        });
        offExit = onEvent('terminal:exit:' + sid, () => {
          if (!attached) queuedExit = true;
          else handleExit();
        });
        try {
          const snap = await api.attachTerminal(sid);
          if (!cancelled && snap) for (const b64 of snap.chunks || []) if (b64) termRef.current?.write(decodeBase64ToBytes(b64));
          for (const b64 of queued) termRef.current?.write(decodeBase64ToBytes(b64));
          attached = true;
          if (snap?.exited || queuedExit) handleExit();
        } catch {
          attached = true;
          for (const b64 of queued) termRef.current?.write(decodeBase64ToBytes(b64));
          if (queuedExit) handleExit();
        }
        if (visible) termRef.current?.focus();
      } catch (err: any) {
        if (!cancelled) {
          statusCb.current('error');
          termRef.current?.writeln(`\x1b[31m${t('hostDetail.term.connectFailed', { err: errorText(err) })}\x1b[0m`);
        }
      }
    };
    void start();
    return () => {
      cancelled = true;
      offOut();
      offExit();
    };
  }, [tab.connectNonce]);

  return (
    <div
      ref={containerRef}
      onClick={() => termRef.current?.focus()}
      className="absolute inset-0 px-3 py-2 overflow-hidden"
      style={{ visibility: visible ? 'visible' : 'hidden' }}
    />
  );
});

const SEARCH_DECOR = {
  matchBackground: '#3b3566',
  activeMatchBackground: '#7c6cff',
  matchOverviewRuler: '#7c6cff',
  activeMatchColorOverviewRuler: '#ffffff',
};
