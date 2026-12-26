import React, { useEffect, useMemo, useRef, useState } from 'react';
import { IS_MAC, MOD } from '../utils/platform';
import type { HostMeta, WorkbenchItem } from '../types';
import { Icon, KIND_META, Tile } from './Icons';
import { useI18n } from '../i18n';

export interface PaletteAction {
  group: string;
  label: string;
  hint?: string;
  icon: string;
  hue?: string;
  run: () => void;
}

interface Props {
  open: boolean;
  hosts: HostMeta[];
  workbench: WorkbenchItem[];
  onClose: () => void;
  onAddService: () => void;
  onAddHost: () => void;
  onOpenTerminal: (hostId?: string, cwd?: string) => void;
  onOpenAgent: () => void;
  onOpenSettings: () => void;
  onLockVault: () => void;
  onSelectHost: (hostId: string, tab?: string) => void;
  onOpenWorkbenchItem: (item: WorkbenchItem) => void;
}

export const CommandPalette: React.FC<Props> = ({
  open,
  hosts,
  workbench,
  onClose,
  onAddService,
  onAddHost,
  onOpenTerminal,
  onOpenAgent,
  onOpenSettings,
  onLockVault,
  onSelectHost,
  onOpenWorkbenchItem,
}) => {
  const { t, lang } = useI18n();
  const [query, setQuery] = useState('');
  const [idx, setIdx] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);
  // The action list is memoized on data only; actions call through this ref so
  // they always use the latest callbacks (and the app state they close over).
  const cb = useRef({ onAddService, onAddHost, onOpenTerminal, onOpenAgent, onOpenSettings, onLockVault, onSelectHost, onOpenWorkbenchItem });
  cb.current = { onAddService, onAddHost, onOpenTerminal, onOpenAgent, onOpenSettings, onLockVault, onSelectHost, onOpenWorkbenchItem };

  useEffect(() => {
    if (open) {
      setQuery('');
      setIdx(0);
      setTimeout(() => inputRef.current?.focus(), 20);
    }
  }, [open]);

  const items = useMemo<PaletteAction[]>(() => {
    const q = query.trim().toLowerCase();
    const hostMap = new Map(hosts.map((h) => [h.id, h]));
    const gAct = t('components.palette.groupActions');
    const gTerm = t('components.palette.groupTerminal');
    const gJump = t('components.palette.groupJump');
    const all: PaletteAction[] = [
      { group: gAct, label: t('components.palette.addService'), icon: 'plus', run: () => cb.current.onAddService() },
      { group: gAct, label: t('components.palette.addHost'), icon: 'server', run: () => cb.current.onAddHost() },
      { group: gAct, label: t('components.palette.openTerminal'), hint: IS_MAC ? '⌃`' : 'Ctrl+`', icon: 'terminal', run: () => cb.current.onOpenTerminal() },
      { group: gAct, label: t('components.palette.aiAuth'), icon: 'bot', run: () => cb.current.onOpenAgent() },
      { group: gAct, label: t('components.palette.settings'), hint: `${MOD},`, icon: 'cog', run: () => cb.current.onOpenSettings() },
      { group: gAct, label: t('components.palette.lockVault'), icon: 'lock', run: () => cb.current.onLockVault() },
      ...hosts.map((h) => ({
        group: t('components.palette.groupHosts'),
        label: h.name,
        hint: h.isLocal ? t('components.palette.localDirect') : h.host,
        icon: h.isLocal ? 'laptop' : 'server',
        hue: h.hue,
        run: () => cb.current.onSelectHost(h.id, h.isLocal ? 'database' : 'files'),
      })),
      ...workbench.map((w) => ({
        group: t('components.palette.groupWorkspace'),
        label: w.title,
        hint: hostMap.get(w.hostId)?.name || '',
        icon: KIND_META[w.kind].icon,
        hue: KIND_META[w.kind].hue,
        run: () => cb.current.onOpenWorkbenchItem(w),
      })),
      ...hosts.map((h) => ({
        group: gTerm,
        label: t('components.palette.openTerminalOn', { name: h.name }),
        hint: h.alias,
        icon: 'terminal',
        run: () => cb.current.onOpenTerminal(h.id),
      })),
      ...hosts.flatMap((h) => [
        {
          group: gJump,
          label: t('components.palette.jumpDb', { name: h.name }),
          hint: 'MySQL / Redis / PG / Mongo',
          icon: 'db',
          hue: '#0ea5e9',
          run: () => cb.current.onSelectHost(h.id, 'database'),
        },
        {
          group: gJump,
          label: t('components.palette.jumpContainers', { name: h.name }),
          hint: 'Docker / Compose',
          icon: 'box',
          hue: '#38bdf8',
          run: () => cb.current.onSelectHost(h.id, 'containers'),
        },
        {
          group: gJump,
          label: t('components.palette.jumpSysTools', { name: h.name }),
          hint: t('components.palette.sysToolsHint'),
          icon: 'shield',
          hue: '#f59e0b',
          run: () => cb.current.onSelectHost(h.id, 'systools'),
        },
      ]),
    ];
    if (!q) return all.filter((i) => i.group !== gTerm && i.group !== gJump);
    return all.filter((i) => (i.label + ' ' + (i.hint || '')).toLowerCase().includes(q));
  }, [query, hosts, workbench, lang]);

  if (!open) return null;

  const execAt = (i: number) => {
    const it = items[i];
    if (!it) return;
    onClose();
    it.run();
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setIdx((p) => Math.min(items.length - 1, p + 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setIdx((p) => Math.max(0, p - 1));
    } else if (e.key === 'Enter') {
      e.preventDefault();
      execAt(idx);
    } else if (e.key === 'Escape') {
      onClose();
    }
  };

  let lastGroup = '';

  return (
    <div
      className="fixed inset-0 z-50 overlay"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="sheet pop-in w-[min(620px,92vw)] mx-auto mt-[12vh] overflow-hidden">
        <div className="flex items-center gap-3 px-4 h-14 border-b hair">
          <span className="text-[var(--mut)]">
            <Icon name="search" className="w-[18px] h-[18px]" />
          </span>
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setIdx(0);
            }}
            onKeyDown={onKeyDown}
            className="flex-1 bg-transparent outline-none text-[15px] text-[var(--foreground)] placeholder:text-[var(--placeholder)]"
            placeholder={t('components.palette.placeholder')}
          />
          <span className="kbd">esc</span>
        </div>

        <div className="max-h-[52vh] overflow-y-auto scroll p-2">
          {items.length === 0 ? (
            <div className="py-10 text-center text-[13px] text-[var(--mut)]">
              {t('components.palette.noMatch', { query })}
            </div>
          ) : (
            items.map((it, i) => {
              const showHead = it.group !== lastGroup;
              lastGroup = it.group;
              return (
                <React.Fragment key={it.group + it.label + i}>
                  {showHead && (
                    <div className="px-2.5 pt-3 pb-1.5 text-[12px] font-medium text-[var(--mut)]">
                      {it.group}
                    </div>
                  )}
                  <button
                    className={`pal-item ${i === idx ? 'on' : ''}`}
                    onMouseEnter={() => setIdx(i)}
                    onClick={() => execAt(i)}
                  >
                    <Tile icon={it.icon} hue={it.hue || 'var(--muted-foreground)'} sm />
                    <span className="flex-1 truncate">{it.label}</span>
                    {it.hint && (
                      <span className="text-[12px] text-[var(--mut)] mono truncate max-w-[180px]">
                        {it.hint}
                      </span>
                    )}
                  </button>
                </React.Fragment>
              );
            })
          )}
        </div>

        <div className="h-10 px-4 flex items-center gap-4 border-t hair text-[12px] text-[var(--mut)]">
          <span className="flex items-center gap-1.5">
            <span className="kbd">↑↓</span>{t('components.palette.select')}
          </span>
          <span className="flex items-center gap-1.5">
            <span className="kbd">↵</span>{t('components.palette.open')}
          </span>
          <span className="ml-auto flex items-center gap-1.5">
            <span className="kbd">{MOD}K</span>{t('components.palette.summon')}
          </span>
        </div>
      </div>
    </div>
  );
};
