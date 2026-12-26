import React, { useEffect, useRef, useState } from 'react';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { api, onEvent } from '../api/backend';
import type { HostMeta } from '../types';
import { Icon } from './Icons';
import { useI18n } from '../i18n';
import { errorText } from '../i18n/errors';

interface Props {
  open: boolean;
  hosts: HostMeta[];
  hostId: string;
  cwd: string;
  initCmd?: string;
  titleBadge?: string;
  connectNonce: number;
  fontSize?: number;
  onChangeHost: (hostId: string) => void;
  onClose: () => void;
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

export const TerminalDrawer: React.FC<Props> = ({
  open,
  hosts,
  hostId,
  cwd,
  initCmd,
  titleBadge,
  connectNonce,
  fontSize = 13,
  onChangeHost,
  onClose,
}) => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const termRef = useRef<Terminal | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const sessionIdRef = useRef<string>('');
  const hostsRef = useRef<HostMeta[]>(hosts);
  hostsRef.current = hosts;
  const [status, setStatus] = useState<'idle' | 'connecting' | 'connected' | 'error'>('idle');
  const [height, setHeight] = useState(280);
  const { t } = useI18n();

  // Mount a fresh xterm instance whenever the drawer opens, and cleanly dispose it + close PTY when closed
  useEffect(() => {
    if (!open || !containerRef.current) return;
    const term = new Terminal({
      cursorBlink: true,
      fontSize,
      lineHeight: 1.45,
      fontFamily: '"SF Mono", ui-monospace, Menlo, Monaco, Consolas, monospace',
      theme: {
        background: '#0b0d12',
        foreground: '#cfd6e4',
        cursor: '#7c6cff',
        selectionBackground: 'rgba(124, 108, 255, 0.3)',
      },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(containerRef.current);
    const fitTimer = window.setTimeout(() => {
      try {
        fit.fit();
      } catch {}
    }, 30);

    const dataDisp = term.onData((data) => {
      const sid = sessionIdRef.current;
      if (sid) {
        api.writeTerminal(sid, encodeBase64(data)).catch(() => {});
      }
    });

    termRef.current = term;
    fitRef.current = fit;

    const onResize = () => {
      if (!fitRef.current || !termRef.current) return;
      try {
        fitRef.current.fit();
        const sid = sessionIdRef.current;
        if (sid) {
          api.resizeTerminal(sid, termRef.current.cols, termRef.current.rows).catch(() => {});
        }
      } catch {}
    };
    window.addEventListener('resize', onResize);
    return () => {
      window.clearTimeout(fitTimer);
      window.removeEventListener('resize', onResize);
      dataDisp.dispose();
      if (sessionIdRef.current) {
        const old = sessionIdRef.current;
        sessionIdRef.current = '';
        api.closeTerminal(old).catch(() => {});
      }
      term.dispose();
      termRef.current = null;
      fitRef.current = null;
      setStatus('idle');
    };
  }, [open]);

  // Refit whenever height changes or drawer re-opens
  useEffect(() => {
    if (!open || !fitRef.current || !termRef.current) return;
    const t = setTimeout(() => {
      try {
        fitRef.current?.fit();
        const sid = sessionIdRef.current;
        if (sid && termRef.current) {
          api.resizeTerminal(sid, termRef.current.cols, termRef.current.rows).catch(() => {});
        }
      } catch {}
    }, 40);
    return () => clearTimeout(t);
  }, [open, height]);

  // Connect / reconnect PTY when hostId, cwd, or connectNonce changes while open
  useEffect(() => {
    if (!open || !hostId) return;
    let cancelled = false;
    let offOut = () => {};
    let offExit = () => {};

    const startSession = async () => {
      // Close any existing session
      if (sessionIdRef.current) {
        const old = sessionIdRef.current;
        sessionIdRef.current = '';
        api.closeTerminal(old).catch(() => {});
      }

      // Wait briefly if xterm is just mounting
      if (!termRef.current) {
        await new Promise((r) => setTimeout(r, 80));
      }
      if (cancelled || !termRef.current) return;

      const host = hostsRef.current.find((h) => h.id === hostId);
      termRef.current.reset();
      termRef.current.writeln(
        host?.isLocal
          ? `\x1b[38;5;110m→ ${cwd && cwd !== '/' ? t('hostDetail.term.startingLocalIn', { cwd }) : t('hostDetail.term.startingLocal')}\x1b[0m`
          : `\x1b[38;5;110m→ ${t('hostDetail.term.connecting', { name: host?.name || hostId, cwd: cwd || '/' })}\x1b[0m`,
      );
      setStatus('connecting');

      try {
        fitRef.current?.fit();
      } catch {}
      const cols = termRef.current.cols || 100;
      const rows = termRef.current.rows || 18;

      try {
        const sid = initCmd
          ? await api.openTerminalWithCmd(hostId, cwd, initCmd, cols, rows)
          : await api.openTerminal(hostId, cwd, cols, rows);
        if (cancelled) {
          api.closeTerminal(sid).catch(() => {});
          return;
        }
        sessionIdRef.current = sid;
        setStatus('connected');

        let attached = false;
        const queuedChunks: string[] = [];
        let queuedExit = false;

        const handleExit = () => {
          if (sessionIdRef.current === sid) {
            sessionIdRef.current = '';
            setStatus('idle');
            termRef.current?.writeln(`\r\n\x1b[38;5;245m[${t('hostDetail.term.sessionEnded')}]\x1b[0m`);
          }
        };

        offOut = onEvent<string>('terminal:output:' + sid, (b64) => {
          if (!b64) return;
          if (!attached) {
            queuedChunks.push(b64);
            return;
          }
          if (termRef.current) {
            termRef.current.write(decodeBase64ToBytes(b64));
          }
        });
        offExit = onEvent('terminal:exit:' + sid, () => {
          if (!attached) {
            queuedExit = true;
            return;
          }
          handleExit();
        });
        // Replay any early PTY bytes or instant-exit buffered before event handlers were bound
        try {
          const snap = await api.attachTerminal(sid);
          if (!cancelled && snap) {
            for (const b64 of snap.chunks || []) {
              if (termRef.current && b64) {
                termRef.current.write(decodeBase64ToBytes(b64));
              }
            }
            for (const b64 of queuedChunks) {
              if (termRef.current && b64) {
                termRef.current.write(decodeBase64ToBytes(b64));
              }
            }
            attached = true;
            if (snap.exited || queuedExit) {
              handleExit();
            }
          } else {
            attached = true;
          }
        } catch {
          attached = true;
          for (const b64 of queuedChunks) {
            if (termRef.current && b64) {
              termRef.current.write(decodeBase64ToBytes(b64));
            }
          }
          if (queuedExit) handleExit();
        }
        termRef.current?.focus();
      } catch (err: any) {
        if (!cancelled) {
          setStatus('error');
          termRef.current?.writeln(`\x1b[31m${t('hostDetail.term.connectFailed', { err: errorText(err) })}\x1b[0m`);
        }
      }
    };

    startSession();
    return () => {
      cancelled = true;
      offOut();
      offExit();
      if (sessionIdRef.current) {
        const old = sessionIdRef.current;
        sessionIdRef.current = '';
        api.closeTerminal(old).catch(() => {});
      }
    };
  }, [open, hostId, cwd, initCmd, connectNonce]);

  const sendQuick = (cmd: string) => {
    const sid = sessionIdRef.current;
    if (!sid) return;
    api.writeTerminal(sid, encodeBase64(cmd + '\n')).catch(() => {});
    termRef.current?.focus();
  };

  const handleDragStart = (e: React.MouseEvent) => {
    e.preventDefault();
    const startY = e.clientY;
    const startH = height;
    const onMove = (ev: MouseEvent) => {
      const next = Math.max(180, Math.min(560, startH + (startY - ev.clientY)));
      setHeight(next);
    };
    const onUp = () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  };

  if (!open) return null;

  const activeTermHost = hosts.find((h) => h.id === hostId);

  return (
    <section className="term shrink-0 flex flex-col" style={{ height }}>
      <div
        onMouseDown={handleDragStart}
        className="h-1 cursor-row-resize hover:bg-[var(--acc)]/50 transition-colors"
        title={t('hostDetail.term.dragResize')}
      />
      <div className="h-10 px-4 flex items-center gap-3 border-b border-white/[.06] shrink-0">
        <span className="flex items-center gap-2 text-[13px] font-medium text-white/90">
          <Icon name="terminal" className="w-4 h-4" />
          {t('hostDetail.term.title')}
          <span
            className={`dot dot-still ${
              status === 'connected' ? 'dot-ok' : status === 'error' ? 'dot-err' : 'dot-warn'
            }`}
          />
        </span>

        <select
          className="t-select"
          value={hostId}
          onChange={(e) => onChangeHost(e.target.value)}
        >
          {hosts.map((h) => (
            <option key={h.id} value={h.id}>
              {h.name}
            </option>
          ))}
        </select>

        <span className="mono text-[12px] text-white/40 truncate">
          {titleBadge ? titleBadge : activeTermHost?.isLocal ? (cwd && cwd !== '/' ? cwd : '~') : cwd || '/'}
        </span>

        <div className="ml-auto flex items-center gap-1.5">
          <button className="t-chip mono" onClick={() => sendQuick('ls -la')}>
            ls -la
          </button>
          <button className="t-chip mono" onClick={() => sendQuick('df -h')}>
            df -h
          </button>
          <button
            className="t-chip mono"
            onClick={() => sendQuick(activeTermHost?.isLocal ? 'lsof -nP -iTCP -sTCP:LISTEN' : 'ss -tulpn')}
          >
            {activeTermHost?.isLocal ? 'lsof LISTEN' : 'ss -tulpn'}
          </button>
          <button className="t-chip mono hidden lg:inline-flex" onClick={() => sendQuick('pm2 list')}>
            pm2 list
          </button>
          <button className="t-chip" onClick={() => termRef.current?.clear()}>
            {t('hostDetail.term.clear')}
          </button>
          <button className="t-chip" onClick={onClose} title={t('hostDetail.term.hide')}>
            <Icon name="x" className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      <div
        ref={containerRef}
        onClick={() => termRef.current?.focus()}
        className="flex-1 min-h-0 px-3 py-2 overflow-hidden"
      />
    </section>
  );
};
