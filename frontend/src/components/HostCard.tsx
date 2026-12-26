import React from 'react';
import type { HostMeta, HostMetrics } from '../types';
import { Icon, Tile } from './Icons';
import { cloudProviderLabel } from '../utils/cloudProviders';
import { useI18n } from '../i18n';

const Meter: React.FC<{ label: string; pct: number }> = ({ label, pct }) => (
  <div>
    <div className="flex justify-between text-[12px] mb-1.5">
      <span className="text-[var(--mut)]">{label}</span>
      <span className="num font-medium">{pct}%</span>
    </div>
    <div className="bar">
      <i style={{ width: `${Math.max(0, Math.min(100, pct))}%` }} />
    </div>
  </div>
);

/** Host overview card, same look as the old workbench host cards. */
export const HostCard: React.FC<{
  host: HostMeta;
  metrics?: HostMetrics;
  physName: string;
  onOpen: () => void;
  /** Shortcuts shown on remote hosts: open the file manager / a terminal. */
  onOpenFiles?: () => void;
  onOpenTerminal?: () => void;
  /** Omitted for the built-in local host, which cannot be edited or deleted. */
  onEdit?: () => void;
  onDelete?: () => void;
  draggable?: boolean;
  dragging?: boolean;
  onDragStart?: (e: React.DragEvent) => void;
  onDragEnd?: () => void;
}> = ({ host: h, metrics: m, physName, onOpen, onOpenFiles, onOpenTerminal, onEdit, onDelete, draggable, dragging, onDragStart, onDragEnd }) => {
  const { t } = useI18n();
  const online = m?.online ?? false;
  const hasMetrics = Boolean(m);
  // The card is a div (not a <button>) so it can hold the edit/delete buttons.
  const stop = (fn: () => void) => (e: React.MouseEvent) => {
    e.stopPropagation();
    fn();
  };
  return (
    <div
      role="button"
      tabIndex={0}
      onClick={onOpen}
      onKeyDown={(e) => {
        if (e.target !== e.currentTarget) return;
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          onOpen();
        }
      }}
      draggable={draggable}
      onDragStart={onDragStart}
      onDragEnd={onDragEnd}
      className={`panel lift text-left p-4 cursor-pointer ${dragging ? 'opacity-45' : ''}`}
    >
      <div className="flex items-center gap-3">
        <Tile icon={h.isLocal ? 'laptop' : 'server'} hue={h.hue} />
        <div className="flex-1 min-w-0">
          <div className="text-[14px] font-semibold truncate">{h.name}</div>
          <div className="text-[12px] text-[var(--mut)] truncate mt-0.5">
            {h.isLocal
              ? t('components.hostCard.localSub', { os: h.osName || t('components.hostCard.local') })
              : `${h.cloudProvider ? `${cloudProviderLabel(h.cloudProvider)} · ` : ''}${h.osName || h.host} · ${
                  h.bypassTun ? t('components.hostCard.direct', { iface: physName }) : t('components.hostCard.systemRoute')
                }`}
          </div>
        </div>
        <span className="flex items-center gap-1.5 text-[12px] text-[var(--mut)] num shrink-0">
          <span className={`dot ${h.isLocal ? 'dot-ok' : !hasMetrics ? 'dot-off' : online ? 'dot-ok' : 'dot-err'}`} />
          {h.isLocal ? t('components.hostCard.local') : !hasMetrics ? t('components.hostCard.pending') : online ? `${m!.latencyMs} ms` : t('common.offline')}
        </span>
        {(onEdit || onDelete || onOpenFiles || onOpenTerminal) && (
          <span className="flex items-center -mr-1.5 shrink-0">
            {onOpenFiles && (
              <button type="button" onClick={stop(onOpenFiles)} className="btn btn-ghost btn-sm btn-icon" title={t('components.hostCard.openFiles')}>
                <Icon name="folder" className="w-3.5 h-3.5" />
              </button>
            )}
            {onOpenTerminal && (
              <button type="button" onClick={stop(onOpenTerminal)} className="btn btn-ghost btn-sm btn-icon" title={t('components.hostCard.openTerminal')}>
                <Icon name="terminal" className="w-3.5 h-3.5" />
              </button>
            )}
            {onEdit && (
              <button type="button" onClick={stop(onEdit)} className="btn btn-ghost btn-sm btn-icon" title={t('components.hostCard.editHost')}>
                <Icon name="edit" className="w-3.5 h-3.5" />
              </button>
            )}
            {onDelete && (
              <button
                type="button"
                onClick={stop(onDelete)}
                className="btn btn-ghost btn-sm btn-icon hover:!text-[var(--error)]"
                title={t('components.hostCard.deleteHost')}
              >
                <Icon name="trash" className="w-3.5 h-3.5" />
              </button>
            )}
          </span>
        )}
      </div>
      <div className="mt-5 grid grid-cols-3 gap-4">
        <Meter label="CPU" pct={online ? m!.cpu : 0} />
        <Meter label={t('components.hostCard.mem')} pct={online ? m!.memPct : 0} />
        <Meter label={t('components.hostCard.disk')} pct={online ? m!.diskPct : 0} />
      </div>
    </div>
  );
};

export const HostGrid: React.FC<{ children: React.ReactNode }> = ({ children }) => (
  <div className="grid grid-cols-1 @3xl:grid-cols-2 @5xl:grid-cols-3 @7xl:grid-cols-4 gap-4">{children}</div>
);
