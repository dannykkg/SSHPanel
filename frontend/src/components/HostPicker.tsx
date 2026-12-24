import React, { useEffect, useMemo, useRef, useState } from 'react';
import type { HostGroup, HostMeta, HostMetrics } from '../types';
import { Icon } from './Icons';
import { ALL_HOSTS, hostGroupOf, isHostOnline, type HostScope } from '../utils/scope';
import { useI18n } from '../i18n';

/**
 * Two-level host filter shared by the services and hosts pages:
 * all hosts → a whole group → a single host, with a search box.
 * countFor(h) says how many items the page would show for that host.
 */
export const HostPicker: React.FC<{
  hosts: HostMeta[];
  hostGroups: HostGroup[];
  metricsMap: Record<string, HostMetrics>;
  value: HostScope;
  onChange: (scope: HostScope) => void;
  countFor: (h: HostMeta) => number;
  /** Dim hosts whose count is 0 (services page: hosts with no services). */
  dimEmpty?: boolean;
}> = ({ hosts, hostGroups, metricsMap, value, onChange, countFor, dimEmpty }) => {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState('');
  const rootRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        setOpen(false);
      }
    };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey, true);
    inputRef.current?.focus();
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey, true);
    };
  }, [open]);

  const knownGroupIds = useMemo(() => new Set(hostGroups.map((g) => g.id)), [hostGroups]);
  const needle = q.trim().toLowerCase();
  const matches = (h: HostMeta) =>
    !needle || `${h.name} ${h.alias} ${h.host}`.toLowerCase().includes(needle);

  const pick = (scope: HostScope) => {
    onChange(scope);
    setOpen(false);
    setQ('');
  };

  const isOn = (scope: HostScope) =>
    scope.kind === value.kind && (scope.kind === 'all' || (value.kind !== 'all' && value.id === scope.id));

  const label =
    value.kind === 'all'
      ? t('modals.hostPicker.all')
      : value.kind === 'group'
        ? t('modals.hostPicker.groupLabel', { name: value.id === '' ? t('modals.hostPicker.ungrouped') : hostGroups.find((g) => g.id === value.id)?.name || t('modals.hostPicker.deletedGroup') })
        : hosts.find((h) => h.id === value.id)?.name || t('modals.hostPicker.deletedHost');

  const local = hosts.filter((h) => h.isLocal);
  const buckets = [...hostGroups.map((g) => ({ id: g.id, name: g.name })), { id: '', name: t('modals.hostPicker.ungrouped') }];

  const hostRow = (h: HostMeta, child: boolean) => {
    const c = countFor(h);
    return (
      <button
        key={h.id}
        type="button"
        onClick={() => pick({ kind: 'host', id: h.id })}
        className={`w-full flex items-center gap-2 min-h-[30px] rounded-[8px] text-[12.5px] text-left cursor-pointer hover:bg-[var(--s2)] ${
          child ? 'pl-7 pr-2' : 'px-2 font-semibold'
        } ${isOn({ kind: 'host', id: h.id }) ? 'bg-[var(--s3)]' : ''} ${dimEmpty && c === 0 ? 'opacity-45' : ''}`}
      >
        {h.isLocal ? (
          <Icon name="laptop" className="w-3 h-3 shrink-0" />
        ) : (
          <span className={`dot dot-still ${!metricsMap[h.id] ? 'dot-off' : isHostOnline(h, metricsMap[h.id]) ? 'dot-ok' : 'dot-err'}`} />
        )}
        <span className="flex-1 min-w-0 truncate">
          {h.name}
          {h.isLocal ? t('modals.hostPicker.local') : ''}
        </span>
        <span className="text-[11.5px] text-[var(--mut)] num">{c}</span>
      </button>
    );
  };

  const rows: React.ReactNode[] = [];
  if (!needle) {
    const total = hosts.reduce((n, h) => n + countFor(h), 0);
    rows.push(
      <button
        key="__all"
        type="button"
        onClick={() => pick(ALL_HOSTS)}
        className={`w-full flex items-center gap-2 min-h-[30px] px-2 rounded-[8px] text-[12.5px] text-left cursor-pointer hover:bg-[var(--s2)] ${
          isOn(ALL_HOSTS) ? 'bg-[var(--s3)]' : ''
        }`}
      >
        <span className="flex-1">{t('modals.hostPicker.all')}</span>
        <span className="text-[11.5px] text-[var(--mut)] num">{total}</span>
      </button>,
    );
  }
  local.filter(matches).forEach((h) => rows.push(hostRow(h, false)));
  for (const g of buckets) {
    const members = hosts.filter((h) => !h.isLocal && hostGroupOf(h, knownGroupIds) === g.id);
    if (members.length === 0 && g.id === '') continue;
    const shown = members.filter(matches);
    if (needle && shown.length === 0) continue;
    const gc = members.reduce((n, h) => n + countFor(h), 0);
    rows.push(
      <button
        key={`g-${g.id}`}
        type="button"
        onClick={() => pick({ kind: 'group', id: g.id })}
        className={`w-full flex items-center gap-2 min-h-[30px] px-2 mt-1 rounded-[8px] text-[12.5px] font-semibold text-left cursor-pointer hover:bg-[var(--s2)] ${
          isOn({ kind: 'group', id: g.id }) ? 'bg-[var(--s3)]' : ''
        }`}
      >
        <Icon name="folder" className="w-3 h-3 shrink-0" />
        <span className="flex-1 min-w-0 truncate">{g.name}</span>
        <span className="text-[11.5px] text-[var(--mut)] num font-normal">{gc}</span>
      </button>,
    );
    shown.forEach((h) => rows.push(hostRow(h, true)));
  }

  return (
    <div className="relative" ref={rootRef}>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className={`inline-flex items-center gap-2 h-8 px-2.5 rounded-[9px] border text-[12.5px] cursor-pointer max-w-[260px] transition-colors ${
          value.kind === 'all'
            ? 'bg-[var(--s1)] border-[var(--line)] hover:bg-[var(--s2)]'
            : 'bg-[var(--acc)]/10 border-[var(--acc)]/50'
        }`}
        title={t('modals.hostPicker.filter')}
      >
        <Icon name={value.kind === 'group' ? 'folder' : 'server'} className="w-3.5 h-3.5 shrink-0" />
        <span className="truncate">{label}</span>
        <Icon name="chevronDown" className="w-3 h-3 shrink-0 opacity-70" />
      </button>
      {open && (
        <div className="absolute left-0 top-[calc(100%+6px)] z-30 w-[290px] max-w-[calc(100vw-48px)] sheet p-2 pop-in">
          <input
            ref={inputRef}
            className="field mb-1.5"
            style={{ height: 30 }}
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={t('modals.hostPicker.searchPh')}
          />
          <div className="max-h-[340px] overflow-y-auto scroll space-y-px">
            {rows.length > 0 ? rows : <div className="px-2 py-3 text-[12px] text-[var(--mut)]">{t('modals.hostPicker.noMatch')}</div>}
          </div>
        </div>
      )}
    </div>
  );
};
