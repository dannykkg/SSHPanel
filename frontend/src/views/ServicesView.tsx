import React, { useEffect, useMemo } from 'react';
import type { HostGroup, HostMeta, HostMetrics, ServiceGroup, WorkbenchItem, WorkbenchLiveStatus } from '../types';
import { Icon, Tile } from '../components/Icons';
import { ServiceCard, ServiceGrid, serviceCardDomId, type ServiceCardActions } from '../components/ServiceCard';
import { HostPicker } from '../components/HostPicker';
import {
  EMPTY_SERVICE_FILTER,
  hostInScope,
  serviceStatus,
  validScope,
  type ServiceFilter,
  type ServiceStatusFilter,
} from '../utils/scope';
import { useI18n, type TKey } from '../i18n';

const STATUS_TABS: [ServiceStatusFilter, TKey][] = [
  ['all', 'views.services.allStatus'],
  ['running', 'views.common.stRunning'],
  ['attention', 'views.common.stAttention'],
  ['stopped', 'views.common.stStopped'],
  ['offline', 'common.offline'],
];

export const ServicesView: React.FC<{
  hosts: HostMeta[];
  hostGroups: HostGroup[];
  metricsMap: Record<string, HostMetrics>;
  groups: ServiceGroup[];
  activeGroupId: string;
  workbench: WorkbenchItem[];
  wbStatusMap: Record<string, WorkbenchLiveStatus>;
  filter: ServiceFilter;
  onFilterChange: (f: ServiceFilter) => void;
  /** Card to scroll to and flash once, e.g. from "最近使用". */
  focusId: string | null;
  onFocusDone: () => void;
  actions: ServiceCardActions;
  onSelectGroup: (gid: string) => void;
  onNewGroup: () => void;
  onDeleteGroup: (gid: string) => void;
  onAddService: () => void;
}> = ({
  hosts,
  hostGroups,
  metricsMap,
  groups,
  activeGroupId,
  workbench,
  wbStatusMap,
  filter,
  onFilterChange,
  focusId,
  onFocusDone,
  actions,
  onSelectGroup,
  onNewGroup,
  onDeleteGroup,
  onAddService,
}) => {
  const { t } = useI18n();
  const hostMap = useMemo(() => new Map(hosts.map((h) => [h.id, h])), [hosts]);
  const knownGroupIds = useMemo(() => new Set(hostGroups.map((g) => g.id)), [hostGroups]);
  const scope = validScope(filter.scope, hosts, hostGroups);
  const q = filter.query.trim().toLowerCase();
  const set = (patch: Partial<ServiceFilter>) => onFilterChange({ ...filter, ...patch });

  // Service group + search narrow everything; the host picker and status tabs
  // count against that base so their numbers match what clicking them shows.
  const inGroup = (w: WorkbenchItem) => activeGroupId === 'all' || w.groupId === activeGroupId;
  const matchesQuery = (w: WorkbenchItem) =>
    !q || w.title.toLowerCase().includes(q) || (hostMap.get(w.hostId)?.name || '').toLowerCase().includes(q);
  const base = workbench.filter((w) => inGroup(w) && matchesQuery(w));
  const inHostScope = (w: WorkbenchItem) => {
    const h = hostMap.get(w.hostId);
    return h ? hostInScope(h, scope, knownGroupIds) : scope.kind === 'all';
  };
  const scoped = base.filter(inHostScope);
  const statusOf = (w: WorkbenchItem) => serviceStatus(wbStatusMap[w.id]);
  const visible = scoped.filter((w) => filter.status === 'all' || statusOf(w) === filter.status);
  const filtering = scope.kind !== 'all' || filter.status !== 'all' || q !== '';

  useEffect(() => {
    if (!focusId) return;
    const el = document.getElementById(serviceCardDomId(focusId));
    if (el) {
      const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
      el.scrollIntoView({ block: 'center', behavior: reduce ? 'auto' : 'smooth' });
    }
    const timer = window.setTimeout(onFocusDone, 1600);
    return () => window.clearTimeout(timer);
  }, [focusId]); // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <div className="@container max-w-[1720px] mx-auto px-8 py-8 space-y-5 fade-in">
      <section className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-[22px] font-semibold tracking-tight m-0 flex items-baseline gap-2.5">
          {t('views.common.services')}
          <span className="text-[13px] font-normal text-[var(--mut)] num">{t('views.services.count', { n: workbench.length })}</span>
        </h1>
        <div className="flex items-center gap-1">
          {activeGroupId !== 'all' && (
            <button onClick={() => onDeleteGroup(activeGroupId)} className="btn btn-ghost btn-sm">
              <Icon name="trash" className="w-3.5 h-3.5" />
              <span>{t('views.services.deleteGroup')}</span>
            </button>
          )}
          <button onClick={onNewGroup} className="btn btn-ghost btn-sm">
            <Icon name="plus" className="w-3.5 h-3.5" />
            <span>{t('views.common.newGroup')}</span>
          </button>
          <button onClick={onAddService} className="btn btn-primary btn-sm ml-1">
            <Icon name="plus" className="w-3.5 h-3.5" />
            <span>{t('views.common.addService')}</span>
          </button>
        </div>
      </section>

      {workbench.length > 0 && (
        <>
          <div className="seg">
            <button className={activeGroupId === 'all' ? 'on' : ''} onClick={() => onSelectGroup('all')}>
              {t('views.common.all')}<span className="cnt">{workbench.length}</span>
            </button>
            {groups.map((g) => (
              <button key={g.id} className={activeGroupId === g.id ? 'on' : ''} onClick={() => onSelectGroup(g.id)}>
                {g.name}
                <span className="cnt">{workbench.filter((w) => w.groupId === g.id).length}</span>
              </button>
            ))}
          </div>

          <section className="sticky top-0 z-20 flex flex-wrap items-center gap-2 p-2 rounded-[14px] border hair bg-[var(--s1)]/90 backdrop-blur-md">
            <HostPicker
              hosts={hosts}
              hostGroups={hostGroups}
              metricsMap={metricsMap}
              value={scope}
              onChange={(s) => set({ scope: s })}
              countFor={(h) => base.filter((w) => w.hostId === h.id).length}
              dimEmpty
            />
            <div className="seg">
              {STATUS_TABS.map(([k, label]) => (
                <button key={k} className={filter.status === k ? 'on' : ''} onClick={() => set({ status: k })}>
                  {t(label)}
                  <span className="cnt">
                    {k === 'all' ? scoped.length : scoped.filter((w) => statusOf(w) === k).length}
                  </span>
                </button>
              ))}
            </div>
            <div className="flex-1" />
            <span className="text-[12px] text-[var(--mut)] num px-1.5 whitespace-nowrap">
              {filtering || activeGroupId !== 'all'
                ? t('views.common.filteredCount', { shown: visible.length, total: workbench.length })
                : t('views.common.totalCount', { total: workbench.length })}
            </span>
            <div className="relative">
              <Icon
                name="search"
                className="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--mut)] pointer-events-none"
              />
              <input
                className="field"
                style={{ height: 32, width: 220, paddingLeft: 30 }}
                value={filter.query}
                onChange={(e) => set({ query: e.target.value })}
                placeholder={t('views.services.searchPlaceholder')}
              />
            </div>
            {filtering && (
              <button onClick={() => onFilterChange(EMPTY_SERVICE_FILTER)} className="btn btn-ghost btn-sm">
                {t('views.common.clear')}
              </button>
            )}
          </section>
        </>
      )}

      {workbench.length === 0 || (base.length === 0 && !q) ? (
        <div className="panel p-12 text-center">
          <div className="mx-auto w-fit">
            <Tile icon="sparkles" hue="#7c6cff" />
          </div>
          <div className="mt-4 text-[15px] font-semibold">
            {workbench.length === 0 ? t('views.services.emptyTitle') : t('views.services.emptyGroup')}
          </div>
          <div className="mt-1 text-[13px] text-[var(--mut)]">{t('views.services.emptyDesc')}</div>
          <div className="mt-5">
            <button onClick={onAddService} className="btn btn-primary">
              <Icon name="plus" className="w-4 h-4" />
              <span>{t('views.common.addService')}</span>
            </button>
          </div>
        </div>
      ) : visible.length === 0 ? (
        <div className="panel p-8 text-center text-[13px] text-[var(--mut)]">
          {t('views.services.noMatch')}
          <button onClick={() => onFilterChange(EMPTY_SERVICE_FILTER)} className="btn btn-ghost btn-sm ml-2">
            {t('views.common.clearFilter')}
          </button>
        </div>
      ) : (
        <ServiceGrid>
          {visible.map((item) => (
            <ServiceCard
              key={item.id}
              item={item}
              host={hostMap.get(item.hostId)}
              live={wbStatusMap[item.id]}
              actions={actions}
              highlight={focusId === item.id}
            />
          ))}
        </ServiceGrid>
      )}
    </div>
  );
};
