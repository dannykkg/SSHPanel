import React from 'react';
import type { HostMeta, WorkbenchItem, WorkbenchLiveStatus } from '../types';
import { Icon, KIND_META, Tile } from './Icons';
import { serviceStatus } from '../utils/scope';
import { useI18n, type TKey } from '../i18n';

/** Callbacks a service card needs; App.tsx builds this once and shares it. */
export interface ServiceCardActions {
  onSelectHost: (hostId: string, tab?: string) => void;
  onWorkbenchAction: (item: WorkbenchItem, action: string) => void;
  onEditItem: (item: WorkbenchItem) => void;
  onOpenConfig: (item: WorkbenchItem) => void;
  onOpenWebURL: (url: string) => void;
  onRunQuickAction: (item: WorkbenchItem, actionId: string, label: string) => void;
  onRemoveItem: (id: string) => void;
  onJumpDir: (hostId: string, dir: string) => void;
  onOpenTerminal: (hostId: string, cwd: string) => void;
  /** Called before any action except removal, to record "最近使用". */
  onUsed: (item: WorkbenchItem) => void;
}

const ST_LABEL: Record<string, [string, TKey]> = {
  running: ['ok', 'components.svcCard.stRunning'],
  attention: ['warn', 'components.svcCard.stAttention'],
  stopped: ['off', 'components.svcCard.stStopped'],
  offline: ['err', 'common.offline'],
  checking: ['off', 'components.svcCard.stChecking'],
};

export const serviceCardDomId = (itemId: string) => `svc-card-${itemId}`;

const CHIP_STYLE: React.CSSProperties = { height: 24, padding: '0 8px', fontSize: 12 };

export const ServiceCard: React.FC<{
  item: WorkbenchItem;
  host?: HostMeta;
  live?: WorkbenchLiveStatus;
  actions: ServiceCardActions;
  highlight?: boolean;
}> = ({ item, host, live, actions: a, highlight }) => {
  const { t } = useI18n();
  const km = KIND_META[item.kind];
  const stKey = serviceStatus(live);
  const [dotKind, stTextKey] = ST_LABEL[stKey] || ST_LABEL.checking;
  const stText = t(stTextKey);
  const detail = live?.detail || item.note || km.label;
  // Every action except "remove" counts as using the service.
  const use =
    <T extends unknown[]>(fn: (...args: T) => void) =>
    (...args: T) => {
      a.onUsed(item);
      fn(...args);
    };
  const act = (action: string) => use(() => a.onWorkbenchAction(item, action));

  return (
    <div
      id={serviceCardDomId(item.id)}
      className={`panel lift p-4 flex flex-col gap-4 group transition-shadow ${
        highlight ? 'ring-2 ring-[var(--acc)]/60 border-[var(--acc)]/70' : ''
      }`}
    >
      <div className="flex items-start gap-3">
        <Tile icon={km.icon} hue={km.hue} />
        <div className="flex-1 min-w-0">
          <h3 className="text-[14.5px] font-semibold tracking-tight truncate m-0" title={item.note || ''}>
            {item.title}
          </h3>
          <div className="mt-0.5 text-[12px] text-[var(--mut)] truncate">{host?.name || t('components.svcCard.unknownHost')}</div>
        </div>
        <div className="flex items-center -mr-1.5">
          <button
            onClick={use(() => a.onEditItem(item))}
            className="btn btn-ghost btn-sm btn-icon"
            title={t('components.svcCard.editCard')}
          >
            <Icon name="edit" className="w-3.5 h-3.5" />
          </button>
          <button
            onClick={() => a.onRemoveItem(item.id)}
            className="btn btn-ghost btn-sm btn-icon hover:!text-[var(--error)]"
            title={t('components.svcCard.deleteCard')}
          >
            <Icon name="trash" className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      <div className="space-y-1.5">
        <div className="flex items-center gap-2 text-[13px]">
          <span className={`dot dot-${dotKind}`} />
          <span className="font-medium shrink-0">{stText}</span>
          <span className="text-[var(--mut)] truncate">{detail}</span>
        </div>
        <div className="flex items-center gap-1.5 text-[12px] text-[var(--mut)] min-w-0">
          <Icon name="folder" className="w-3.5 h-3.5 opacity-70" />
          <span className="mono truncate">{item.workdir || '/'}</span>
          {item.endpoint && (
            <>
              <span className="opacity-40">·</span>
              <span className="mono truncate">{item.endpoint}</span>
            </>
          )}
        </div>
        {((item.quickActions && item.quickActions.length > 0) || item.configPath || item.webUrl) && (
          <div className="flex flex-wrap items-center gap-1.5 pt-1">
            {item.webUrl && (
              <button
                onClick={use(() => a.onOpenWebURL(item.webUrl!))}
                className="chipbtn"
                style={CHIP_STYLE}
                title={item.webUrl}
              >
                <Icon name="globe" className="w-3 h-3" />
                <span>{t('components.svcCard.openWeb')}</span>
              </button>
            )}
            {item.configPath && (
              <button
                onClick={use(() => a.onOpenConfig(item))}
                className="chipbtn"
                style={CHIP_STYLE}
                title={item.configPath}
              >
                <Icon name="blocks" className="w-3 h-3" />
                <span>{t('components.svcCard.editConfigShort')}</span>
              </button>
            )}
            {(item.quickActions || []).map((qa) => (
              <button
                key={qa.id}
                onClick={use(() => a.onRunQuickAction(item, qa.id, qa.label))}
                className="chipbtn"
                style={CHIP_STYLE}
                title={qa.cmd}
              >
                <Icon name="zap" className="w-3 h-3" />
                <span>{qa.label}</span>
              </button>
            ))}
          </div>
        )}
      </div>

      <div className="mt-auto pt-3 border-t hair flex items-center gap-1">
        {item.kind === 'git' ? (
          <>
            <button onClick={act('pull')} className="btn btn-primary btn-sm">
              <Icon name="download" className="w-3.5 h-3.5" />
              <span>{t('components.svcCard.pull')}</span>
            </button>
            <button onClick={use(() => host && a.onSelectHost(host.id, 'git'))} className="btn btn-ghost btn-sm">
              {t('components.svcCard.repo')}
            </button>
          </>
        ) : item.kind === 'nginx' || item.kind === 'caddy' ? (
          <>
            <button onClick={act('edit')} className="btn btn-primary btn-sm">
              <Icon name="blocks" className="w-3.5 h-3.5" />
              <span>{t('components.svcCard.editConfig')}</span>
            </button>
            <button onClick={act('reload')} className="btn btn-ghost btn-sm">
              <Icon name="refresh" className="w-3.5 h-3.5" />
              <span>{t('components.svcCard.reload')}</span>
            </button>
          </>
        ) : stKey === 'running' ? (
          <>
            <button onClick={act('restart')} className="btn btn-secondary btn-sm">
              <Icon name="refresh" className="w-3.5 h-3.5" />
              <span>{t('common.restart')}</span>
            </button>
            <button onClick={act('stop')} className="btn btn-ghost btn-sm">
              {t('common.stop')}
            </button>
            <button onClick={act('log')} className="btn btn-ghost btn-sm">
              {t('components.svcCard.log')}
            </button>
          </>
        ) : (
          <>
            <button onClick={act('start')} className="btn btn-primary btn-sm">
              <Icon name="play" className="w-3.5 h-3.5" />
              <span>{t('common.start')}</span>
            </button>
            <button onClick={act('log')} className="btn btn-ghost btn-sm">
              {t('components.svcCard.log')}
            </button>
          </>
        )}

        <div className="ml-auto flex items-center">
          {host && (
            <>
              <button
                onClick={use(() => a.onJumpDir(host.id, item.workdir || '/'))}
                className="btn btn-ghost btn-sm btn-icon"
                title={t('components.svcCard.openDir')}
              >
                <Icon name="folder" className="w-3.5 h-3.5" />
              </button>
              <button
                onClick={use(() => a.onOpenTerminal(host.id, item.workdir || '/'))}
                className="btn btn-ghost btn-sm btn-icon"
                title={t('components.svcCard.openTerminalHere')}
              >
                <Icon name="terminal" className="w-3.5 h-3.5" />
              </button>
            </>
          )}
        </div>
      </div>
    </div>
  );
};

/** Grid matching the old workbench service grid; columns follow the content width. */
export const ServiceGrid: React.FC<{ children: React.ReactNode }> = ({ children }) => (
  <div className="grid grid-cols-1 @3xl:grid-cols-2 @5xl:grid-cols-3 @7xl:grid-cols-4 gap-4">{children}</div>
);
