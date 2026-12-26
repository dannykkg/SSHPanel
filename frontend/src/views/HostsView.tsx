import React, { useMemo, useState } from 'react';
import type { HostGroup, HostMeta, HostMetrics, LocalNetStatus } from '../types';
import { Icon, Tile } from '../components/Icons';
import { HostCard, HostGrid } from '../components/HostCard';
import { HostPicker } from '../components/HostPicker';
import { cloudProviderLabel } from '../utils/cloudProviders';
import { useI18n, type TKey } from '../i18n';
import {
  EMPTY_HOST_FILTER,
  UNTAGGED_PROVIDER,
  hostGroupOf,
  hostHealth,
  hostInScope,
  hostNeedsAttention,
  isHostOnline,
  validScope,
  type HostFilter,
  type HostStatusFilter,
} from '../utils/scope';

const COLLAPSED_KEY = 'sshpanel.hosts.collapsedGroups';
const UNGROUPED = '__ungrouped__';
const DRAG_MIME = 'text/x-sshpanel-host';

const loadCollapsed = (): Set<string> => {
  try {
    const arr = JSON.parse(localStorage.getItem(COLLAPSED_KEY) || '[]');
    return new Set(Array.isArray(arr) ? arr.filter((x) => typeof x === 'string') : []);
  } catch {
    return new Set();
  }
};

const saveCollapsed = (set: Set<string>) => {
  try {
    localStorage.setItem(COLLAPSED_KEY, JSON.stringify([...set]));
  } catch {
    /* storage unavailable: collapse state resets next launch */
  }
};

const STATUS_TABS: [HostStatusFilter, TKey][] = [
  ['all', 'views.common.all'],
  ['online', 'common.online'],
  ['offline', 'common.offline'],
  ['hot', 'views.common.hot'],
];

export const HostsView: React.FC<{
  hosts: HostMeta[];
  hostGroups: HostGroup[];
  metricsMap: Record<string, HostMetrics>;
  netStatus: LocalNetStatus | null;
  filter: HostFilter;
  onFilterChange: (f: HostFilter) => void;
  onSelectHost: (hostId: string, tab?: 'files') => void;
  onOpenTerminal?: (hostId: string) => void;
  onImportSSH?: () => void;
  onOpenKeys?: () => void;
  onAddHost: () => void;
  onNewGroup: () => void;
  onRenameGroup: (g: HostGroup) => void;
  onDeleteGroup: (g: HostGroup) => void;
  onMoveHost: (hostId: string, groupId: string) => void;
  onEditHost: (h: HostMeta) => void;
  onDeleteHost: (h: HostMeta) => void;
}> = ({
  hosts,
  hostGroups,
  metricsMap,
  netStatus,
  filter,
  onFilterChange,
  onSelectHost,
  onOpenTerminal,
  onImportSSH,
  onOpenKeys,
  onAddHost,
  onNewGroup,
  onRenameGroup,
  onDeleteGroup,
  onMoveHost,
  onEditHost,
  onDeleteHost,
}) => {
  const { t, lang } = useI18n();
  const physName = netStatus?.physIface || t('views.hosts.physIface');
  const knownGroupIds = useMemo(() => new Set(hostGroups.map((g) => g.id)), [hostGroups]);
  const [collapsed, setCollapsed] = useState<Set<string>>(loadCollapsed);
  const [dragHostId, setDragHostId] = useState<string | null>(null);
  const [dropTarget, setDropTarget] = useState<string | null>(null);

  const scope = validScope(filter.scope, hosts, hostGroups);
  const q = filter.query.trim().toLowerCase();
  const set = (patch: Partial<HostFilter>) => onFilterChange({ ...filter, ...patch });

  // Provider options only list tags in use, so the filter never offers an empty bucket.
  const providerOptions = useMemo(() => {
    const counts = new Map<string, number>();
    let untagged = 0;
    for (const h of hosts) {
      if (h.isLocal) continue;
      if (h.cloudProvider) counts.set(h.cloudProvider, (counts.get(h.cloudProvider) || 0) + 1);
      else untagged++;
    }
    const opts = [...counts.entries()]
      .sort((a, b) => b[1] - a[1])
      .map(([key, count]) => ({ key, label: cloudProviderLabel(key), count }));
    if (opts.length > 0 && untagged > 0) opts.push({ key: UNTAGGED_PROVIDER, label: t('views.common.untagged'), count: untagged });
    return opts;
  }, [hosts, lang]);
  const provider =
    filter.provider === 'all' || providerOptions.some((o) => o.key === filter.provider) ? filter.provider : 'all';

  const matches = (h: HostMeta) => {
    const m = metricsMap[h.id];
    if (provider !== 'all') {
      if (h.isLocal) return false;
      if (provider === UNTAGGED_PROVIDER ? Boolean(h.cloudProvider) : h.cloudProvider !== provider) return false;
    }
    if (filter.status === 'online' && !isHostOnline(h, m)) return false;
    if (filter.status === 'offline' && hostHealth(h, m) !== 'offline') return false;
    if (filter.status === 'hot') {
      const st = hostHealth(h, m);
      if (st !== 'hot' && st !== 'crit') return false;
    }
    if (q) {
      const hay = `${h.name} ${h.alias} ${h.host} ${h.osName} ${cloudProviderLabel(h.cloudProvider)}`.toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  };
  const visible = hosts.filter((h) => hostInScope(h, scope, knownGroupIds) && matches(h));
  const filtering = scope.kind !== 'all' || provider !== 'all' || filter.status !== 'all' || q !== '';
  const canDrag = hostGroups.length > 0;

  const toggle = (key: string) =>
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      saveCollapsed(next);
      return next;
    });

  // "" is the ungrouped bucket.
  const dropProps = (groupId: string) => ({
    onDragOver: (e: React.DragEvent) => {
      if (!dragHostId) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = 'move';
      if (dropTarget !== groupId) setDropTarget(groupId);
    },
    onDragLeave: (e: React.DragEvent) => {
      if (!e.currentTarget.contains(e.relatedTarget as Node)) setDropTarget(null);
    },
    onDrop: (e: React.DragEvent) => {
      e.preventDefault();
      const hid = dragHostId || e.dataTransfer.getData(DRAG_MIME);
      setDropTarget(null);
      setDragHostId(null);
      if (hid) onMoveHost(hid, groupId);
    },
  });

  const card = (h: HostMeta) => (
    <HostCard
      key={h.id}
      host={h}
      metrics={metricsMap[h.id]}
      physName={physName}
      onOpen={() => onSelectHost(h.id)}
      onOpenFiles={h.isLocal ? undefined : () => onSelectHost(h.id, 'files')}
      onOpenTerminal={onOpenTerminal ? () => onOpenTerminal(h.id) : undefined}
      onEdit={h.isLocal ? undefined : () => onEditHost(h)}
      onDelete={h.isLocal ? undefined : () => onDeleteHost(h)}
      draggable={canDrag && !h.isLocal}
      dragging={dragHostId === h.id}
      onDragStart={(e) => {
        e.dataTransfer.effectAllowed = 'move';
        e.dataTransfer.setData(DRAG_MIME, h.id);
        setDragHostId(h.id);
      }}
      onDragEnd={() => {
        setDragHostId(null);
        setDropTarget(null);
      }}
    />
  );

  const localHosts = visible.filter((h) => h.isLocal);
  const buckets = [...hostGroups.map((g) => ({ group: g as HostGroup | null, id: g.id })), { group: null, id: '' }];

  const sections = buckets.map(({ group, id }) => {
    const all = hosts.filter((h) => !h.isLocal && hostGroupOf(h, knownGroupIds) === id);
    const shown = visible.filter((h) => !h.isLocal && hostGroupOf(h, knownGroupIds) === id);
    // Hide the ungrouped bucket when it is empty, and any bucket a filter emptied.
    if (filtering ? shown.length === 0 : !group && all.length === 0) return null;
    const key = group ? group.id : UNGROUPED;
    const open = !collapsed.has(key);
    const onlineN = all.filter((h) => metricsMap[h.id]?.online).length;
    const badN = all.filter((h) => hostNeedsAttention(h, metricsMap[h.id])).length;
    const name = group ? group.name : t('views.common.ungrouped');
    return (
      <section
        key={key}
        {...dropProps(id)}
        className={`space-y-3 rounded-[14px] p-1 -m-1 transition-colors ${
          dropTarget === id ? 'bg-[var(--acc)]/[0.07] ring-1 ring-[var(--acc)]/45' : ''
        }`}
      >
        <div className="group/sec flex items-center gap-2 px-1 pb-2 border-b hair">
          <button
            type="button"
            onClick={() => toggle(key)}
            className="flex-1 min-w-0 flex items-center gap-2 text-left cursor-pointer"
            title={open ? t('views.hosts.collapseGroup') : t('views.hosts.expandGroup')}
          >
            <Icon
              name="chevronRight"
              className={`w-3.5 h-3.5 shrink-0 text-[var(--mut)] transition-transform ${open ? 'rotate-90' : ''}`}
            />
            {group && <Icon name="folder" className="w-3.5 h-3.5 shrink-0 text-[var(--mut)]" />}
            <span className="text-[14px] font-semibold truncate">{name}</span>
            <span className="text-[12px] text-[var(--mut)] num whitespace-nowrap">
              {t('views.hosts.groupOnline', { online: onlineN, total: all.length })}
              {filtering ? t('views.hosts.groupShown', { n: shown.length }) : ''}
            </span>
            {badN > 0 && <span className="pill pill-err">{t('views.common.hostIssues', { n: badN })}</span>}
          </button>
          {group && (
            <span className="flex items-center opacity-0 group-hover/sec:opacity-100 focus-within:opacity-100 transition-opacity">
              <button onClick={() => onRenameGroup(group)} className="btn btn-ghost btn-sm btn-icon" title={t('views.hosts.renameGroup')}>
                <Icon name="edit" className="w-3.5 h-3.5" />
              </button>
              <button
                onClick={() => onDeleteGroup(group)}
                className="btn btn-ghost btn-sm btn-icon"
                title={t('views.hosts.deleteGroup')}
              >
                <Icon name="trash" className="w-3.5 h-3.5" />
              </button>
            </span>
          )}
        </div>
        {open &&
          (shown.length > 0 ? (
            <HostGrid>{shown.map(card)}</HostGrid>
          ) : (
            <div className="rounded-[12px] border border-dashed border-[var(--line-2)] p-4 text-center text-[12.5px] text-[var(--mut)]">
              {t('views.hosts.dropHint')}
            </div>
          ))}
      </section>
    );
  });
  const anySection = sections.some(Boolean);

  return (
    <div className="@container max-w-[1720px] mx-auto px-8 py-8 space-y-5 fade-in">
      <section className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-[22px] font-semibold tracking-tight m-0 flex items-baseline gap-2.5">
          {t('views.common.hosts')}
          <span className="text-[13px] font-normal text-[var(--mut)] num">{t('views.hosts.count', { n: hosts.length })}</span>
        </h1>
        <div className="flex items-center gap-1">
          {onOpenKeys && (
            <button onClick={onOpenKeys} className="btn btn-ghost btn-sm">
              <Icon name="key" className="w-3.5 h-3.5" />
              <span>{t('keys.manage')}</span>
            </button>
          )}
          {onImportSSH && (
            <button onClick={onImportSSH} className="btn btn-ghost btn-sm">
              <Icon name="download" className="w-3.5 h-3.5" />
              <span>{t('keys.import.open')}</span>
            </button>
          )}
          <button onClick={onNewGroup} className="btn btn-ghost btn-sm">
            <Icon name="folderPlus" className="w-3.5 h-3.5" />
            <span>{t('views.common.newGroup')}</span>
          </button>
          <button onClick={onAddHost} className="btn btn-primary btn-sm ml-1">
            <Icon name="plus" className="w-3.5 h-3.5" />
            <span>{t('views.common.addHost')}</span>
          </button>
        </div>
      </section>

      {hosts.filter((h) => !h.isLocal).length === 0 ? (
        <>
          {localHosts.length > 0 && <HostGrid>{localHosts.map(card)}</HostGrid>}
          <div className="panel p-12 text-center">
            <div className="mx-auto w-fit">
              <Tile icon="server" hue="#7c6cff" />
            </div>
            <div className="mt-4 text-[15px] font-semibold">{t('views.hosts.emptyTitle')}</div>
            <div className="mt-1 text-[13px] text-[var(--mut)]">{t('views.hosts.emptyDesc')}</div>
            <div className="mt-5 flex justify-center gap-2">
              <button onClick={onAddHost} className="btn btn-primary">
                <Icon name="plus" className="w-4 h-4" />
                <span>{t('views.hosts.addFirst')}</span>
              </button>
              {onImportSSH && (
                <button onClick={onImportSSH} className="btn btn-secondary">
                  <Icon name="download" className="w-4 h-4" />
                  <span>{t('keys.import.open')}</span>
                </button>
              )}
            </div>
          </div>
        </>
      ) : (
        <>
          <section className="sticky top-0 z-20 flex flex-wrap items-center gap-2 p-2 rounded-[14px] border hair bg-[var(--s1)]/90 backdrop-blur-md">
            <HostPicker
              hosts={hosts}
              hostGroups={hostGroups}
              metricsMap={metricsMap}
              value={scope}
              onChange={(s) => set({ scope: s })}
              countFor={(h) => (matches(h) ? 1 : 0)}
            />
            {providerOptions.length > 0 && (
              <>
                <label htmlFor="hosts-provider" className="text-[12px] text-[var(--mut)] pl-1">
                  {t('views.hosts.provider')}
                </label>
                <select
                  id="hosts-provider"
                  className="field"
                  style={{ width: 'auto', height: 32 }}
                  value={provider}
                  onChange={(e) => set({ provider: e.target.value })}
                >
                  <option value="all">{t('views.common.all')}</option>
                  {providerOptions.map((o) => (
                    <option key={o.key} value={o.key}>
                      {t('views.hosts.providerOption', { label: o.label, count: o.count })}
                    </option>
                  ))}
                </select>
              </>
            )}
            <div className="seg">
              {STATUS_TABS.map(([k, label]) => (
                <button key={k} className={filter.status === k ? 'on' : ''} onClick={() => set({ status: k })}>
                  {t(label)}
                </button>
              ))}
            </div>
            <div className="flex-1" />
            <span className="text-[12px] text-[var(--mut)] num px-1.5 whitespace-nowrap">
              {filtering
                ? t('views.common.filteredCount', { shown: visible.length, total: hosts.length })
                : t('views.common.totalCount', { total: hosts.length })}
            </span>
            <div className="relative">
              <Icon
                name="search"
                className="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--mut)] pointer-events-none"
              />
              <input
                className="field"
                style={{ height: 32, width: 200, paddingLeft: 30 }}
                value={filter.query}
                onChange={(e) => set({ query: e.target.value })}
                placeholder={t('views.hosts.searchPlaceholder')}
              />
            </div>
            {filtering && (
              <button onClick={() => onFilterChange(EMPTY_HOST_FILTER)} className="btn btn-ghost btn-sm">
                {t('views.common.clear')}
              </button>
            )}
          </section>

          {localHosts.length > 0 && <HostGrid>{localHosts.map(card)}</HostGrid>}

          {hostGroups.length === 0 ? (
            visible.some((h) => !h.isLocal) ? (
              <HostGrid>{visible.filter((h) => !h.isLocal).map(card)}</HostGrid>
            ) : (
              localHosts.length === 0 && (
                <div className="panel p-8 text-center text-[13px] text-[var(--mut)]">
                  {t('views.hosts.noMatch')}
                  <button onClick={() => onFilterChange(EMPTY_HOST_FILTER)} className="btn btn-ghost btn-sm ml-2">
                    {t('views.common.clearFilter')}
                  </button>
                </div>
              )
            )
          ) : anySection ? (
            <div className="space-y-6">{sections}</div>
          ) : (
            localHosts.length === 0 && (
              <div className="panel p-8 text-center text-[13px] text-[var(--mut)]">
                {t('views.hosts.noMatch')}
                <button onClick={() => onFilterChange(EMPTY_HOST_FILTER)} className="btn btn-ghost btn-sm ml-2">
                  {t('views.common.clearFilter')}
                </button>
              </div>
            )
          )}
        </>
      )}
    </div>
  );
};
