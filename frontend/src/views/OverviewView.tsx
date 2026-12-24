import React, { useMemo } from 'react';
import type { HostGroup, HostMeta, HostMetrics, ServiceGroup, WorkbenchItem, WorkbenchLiveStatus } from '../types';
import { Icon, Tile } from '../components/Icons';
import { cloudProviderLabel } from '../utils/cloudProviders';
import { useI18n } from '../i18n';
import {
  CRIT_PCT,
  HOT_PCT,
  hostGroupOf,
  hostHealth,
  hostNeedsAttention,
  isHostOnline,
  serviceStatus,
  type HostStatusFilter,
  type ServiceStatusFilter,
} from '../utils/scope';

type Severity = 'err' | 'warn' | 'off';

interface AttentionItem {
  key: string;
  sev: Severity;
  title: string;
  sub: string;
  go: string;
  run: () => void;
}

const SEV_RANK: Record<Severity, number> = { err: 0, warn: 1, off: 2 };
const SEV_BAR: Record<Severity, string> = {
  err: 'bg-[var(--error)]',
  warn: 'bg-[var(--warning)]',
  off: 'bg-[var(--line-2)]',
};

type Tone = 'ok' | 'warn' | 'err' | 'off';

const TONE_TEXT: Record<Tone, string> = {
  ok: '',
  warn: 'text-[var(--warning)]',
  err: 'text-[var(--error)]',
  off: '',
};

const Stat: React.FC<{ value: number; label: string; tone: Tone; onClick: () => void }> = ({
  value,
  label,
  tone,
  onClick,
}) => (
  <button
    type="button"
    onClick={onClick}
    className="flex flex-col justify-between gap-4 p-4 min-h-[104px] rounded-[12px] bg-[var(--s1)] border hair text-left cursor-pointer hover:bg-[var(--s2)] hover:border-[var(--line-2)] transition-colors"
  >
    <span className="flex items-center gap-2 text-[13px] text-[var(--mut)]">
      <span className={`dot dot-still dot-${tone}`} />
      {label}
    </span>
    <span className={`text-[32px] leading-none font-semibold tracking-tight num ${value > 0 ? TONE_TEXT[tone] : ''}`}>
      {value}
    </span>
  </button>
);

/** One group: name, problem badge, count and a bar for the healthy share. */
const GroupRow: React.FC<{
  name: string;
  badge?: string;
  badgeTone: 'warn' | 'err';
  good: number;
  total: number;
  unit: string;
  onClick: () => void;
}> = ({ name, badge, badgeTone, good, total, unit, onClick }) => {
  const pct = total > 0 ? Math.round((good / total) * 100) : 0;
  return (
    <button
      type="button"
      onClick={onClick}
      className="w-full flex flex-col gap-2.5 px-3 py-3 rounded-[10px] text-left cursor-pointer hover:bg-[var(--s1)] transition-colors"
    >
      <span className="w-full flex items-center gap-2.5 min-w-0">
        <Icon name="folder" className="w-4 h-4 shrink-0 text-[var(--mut)]" />
        <span className="flex-1 min-w-0 truncate text-[14px] font-medium">{name}</span>
        {badge && <span className={`pill ${badgeTone === 'err' ? 'pill-err' : 'pill-warn'}`}>{badge}</span>}
        <span className="text-[13px] text-[var(--mut)] num whitespace-nowrap">
          <span className="text-[var(--foreground)] font-medium">{good}</span>/{total} {unit}
        </span>
        <Icon name="chevronRight" className="w-3.5 h-3.5 text-[var(--mut)] shrink-0" />
      </span>
      <span className="bar w-full block">
        <i style={{ width: `${pct}%`, ...(badge ? { background: 'var(--warning)' } : {}) }} />
      </span>
    </button>
  );
};

const CardHead: React.FC<{
  icon: string;
  hue: string;
  title: string;
  sub: string;
  action: React.ReactNode;
}> = ({ icon, hue, title, sub, action }) => (
  <div className="flex items-center gap-3">
    <Tile icon={icon} hue={hue} size={40} />
    <div className="flex-1 min-w-0">
      <div className="text-[17px] font-semibold tracking-tight">{title}</div>
      <div className="text-[13px] text-[var(--mut)] mt-0.5">{sub}</div>
    </div>
    {action}
  </div>
);

/** Render a template containing {n} with the number as a styled node. */
const splitN = (tmpl: string, node: React.ReactNode) => {
  const i = tmpl.indexOf('{n}');
  if (i < 0) return tmpl;
  return (
    <>
      {tmpl.slice(0, i)}
      {node}
      {tmpl.slice(i + 3)}
    </>
  );
};

const ListLabel: React.FC<{ children: React.ReactNode }> = ({ children }) => (
  <div className="px-3 pt-1 text-[12px] font-medium text-[var(--mut)]">{children}</div>
);

export const OverviewView: React.FC<{
  hosts: HostMeta[];
  hostGroups: HostGroup[];
  metricsMap: Record<string, HostMetrics>;
  groups: ServiceGroup[];
  workbench: WorkbenchItem[];
  wbStatusMap: Record<string, WorkbenchLiveStatus>;
  onOpenServices: (opts: { status?: ServiceStatusFilter; groupId?: string }) => void;
  onOpenHosts: (opts: { status?: HostStatusFilter; groupId?: string }) => void;
  onSelectHost: (hostId: string) => void;
  onFocusService: (itemId: string) => void;
  onWorkbenchAction: (item: WorkbenchItem, action: string) => void;
  onAddHost: () => void;
  onAddService: () => void;
  onRefreshAll: () => void;
}> = ({
  hosts,
  hostGroups,
  metricsMap,
  groups,
  workbench,
  wbStatusMap,
  onOpenServices,
  onOpenHosts,
  onSelectHost,
  onFocusService,
  onWorkbenchAction,
  onAddHost,
  onAddService,
  onRefreshAll,
}) => {
  const { t } = useI18n();
  const hr = new Date().getHours();
  const greet = t(
    hr < 5
      ? 'views.overview.greetLate'
      : hr < 11
      ? 'views.overview.greetMorning'
      : hr < 13
      ? 'views.overview.greetNoon'
      : hr < 18
      ? 'views.overview.greetAfternoon'
      : 'views.overview.greetEvening',
  );
  const hostMap = useMemo(() => new Map(hosts.map((h) => [h.id, h])), [hosts]);
  const knownGroupIds = useMemo(() => new Set(hostGroups.map((g) => g.id)), [hostGroups]);

  const statusOf = (w: WorkbenchItem) => serviceStatus(wbStatusMap[w.id]);
  const svcCount = (st: ServiceStatusFilter) => workbench.filter((w) => statusOf(w) === st).length;
  const onlineHosts = hosts.filter((h) => isHostOnline(h, metricsMap[h.id])).length;
  const offlineHosts = hosts.filter((h) => hostHealth(h, metricsMap[h.id]) === 'offline').length;
  const hotHosts = hosts.filter((h) => {
    const st = hostHealth(h, metricsMap[h.id]);
    return st === 'hot' || st === 'crit';
  }).length;

  // Services first (they get more attention), then hosts; each by severity.
  const items: AttentionItem[] = [];
  for (const w of workbench) {
    const st = statusOf(w);
    const hostName = hostMap.get(w.hostId)?.name || t('views.overview.unknownHost');
    const detail = wbStatusMap[w.id]?.detail;
    if (st === 'offline') {
      items.push({ key: `s-${w.id}`, sev: 'err', title: t('views.overview.isOffline', { name: w.title }), sub: t('views.overview.unreachable', { host: hostName }), go: t('views.overview.view'), run: () => onFocusService(w.id) });
    } else if (st === 'attention') {
      items.push({
        key: `s-${w.id}`,
        sev: 'warn',
        title: t('views.overview.needsAttention', { name: w.title }),
        sub: `${hostName}${detail ? ` · ${detail}` : ''}`,
        go: w.kind === 'git' ? t('views.overview.view') : t('views.overview.viewLogs'),
        run: () => (w.kind === 'git' ? onFocusService(w.id) : onWorkbenchAction(w, 'log')),
      });
    } else if (st === 'stopped') {
      items.push({
        key: `s-${w.id}`,
        sev: 'off',
        title: t('views.overview.isStopped', { name: w.title }),
        sub: `${hostName}${detail ? ` · ${detail}` : ''}`,
        go: t('views.overview.view'),
        run: () => onFocusService(w.id),
      });
    }
  }
  const svcItemCount = items.length;
  for (const h of hosts) {
    const m = metricsMap[h.id];
    const st = hostHealth(h, m);
    const where = `${h.cloudProvider ? cloudProviderLabel(h.cloudProvider) : t('views.common.untagged')} · ${h.host}`;
    if (st === 'offline') {
      items.push({ key: `h-${h.id}`, sev: 'err', title: t('views.overview.isOffline', { name: h.name }), sub: where, go: t('views.overview.viewHost'), run: () => onSelectHost(h.id) });
    } else if (m && (st === 'hot' || st === 'crit')) {
      const usage: [string, number][] = [
        [t('views.overview.disk'), m.diskPct],
        ['CPU', m.cpu],
        [t('views.overview.mem'), m.memPct],
      ];
      usage
        .filter(([, v]) => v >= HOT_PCT)
        .forEach(([k, v]) =>
          items.push({
            key: `h-${h.id}-${k}`,
            sev: v >= CRIT_PCT ? 'err' : 'warn',
            title: t('views.overview.usage', { name: h.name, metric: k, pct: v }),
            sub: `${h.cloudProvider ? cloudProviderLabel(h.cloudProvider) : t('views.common.untagged')} · ${h.osName || h.host}`,
            go: t('views.overview.viewHost'),
            run: () => onSelectHost(h.id),
          }),
        );
    }
  }
  const svcItems = items.slice(0, svcItemCount).sort((a, b) => SEV_RANK[a.sev] - SEV_RANK[b.sev]);
  const hostItems = items.slice(svcItemCount).sort((a, b) => SEV_RANK[a.sev] - SEV_RANK[b.sev]);
  const attention = [...svcItems, ...hostItems];

  // Only real service groups: the services page has no "未分组" tab to land on.
  const svcGroupRows = groups.map((g) => ({ id: g.id, name: g.name, ls: workbench.filter((w) => w.groupId === g.id) }));
  const hostGroupRows = [...hostGroups.map((g) => ({ id: g.id, name: g.name })), { id: '', name: t('views.common.ungrouped') }]
    .map((g) => ({ ...g, ls: hosts.filter((h) => !h.isLocal && hostGroupOf(h, knownGroupIds) === g.id) }))
    .filter((g) => g.ls.length > 0 || g.id !== '');

  return (
    <div className="@container max-w-[1720px] mx-auto px-8 py-8 space-y-6 fade-in">
      <section className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-[28px] font-semibold tracking-tight m-0">{greet}</h1>
          <p className="mt-2 text-[14px] text-[var(--mut)] m-0">
            {splitN(t('views.overview.svcRunning'), <span className="text-[var(--foreground)] font-medium num">{svcCount('running')}</span>)}
            {' · '}
            {splitN(
              t('views.overview.hostsOnline'),
              <span className="num">
                {onlineHosts}/{hosts.length}
              </span>,
            )}
          </p>
        </div>
        {hosts.length > 0 && (
          <button onClick={onRefreshAll} className="btn btn-ghost btn-sm">
            <Icon name="refresh" className="w-3.5 h-3.5" />
            <span>{t('views.overview.refreshStatus')}</span>
          </button>
        )}
      </section>

      {hosts.some((h) => !h.isLocal) || workbench.length > 0 ? (
        <section
          className={`rounded-[14px] border overflow-hidden ${
            attention.length
              ? 'border-[var(--warning)]/30 bg-[color-mix(in_srgb,var(--warning)_5%,var(--card))]'
              : 'border-[var(--success)]/25 bg-[color-mix(in_srgb,var(--success)_5%,var(--card))]'
          }`}
        >
          <div className="flex items-center gap-2 px-4 py-3.5 text-[14px] font-semibold">
            {attention.length ? (
              <>
                <Icon name="alert" className="w-3.5 h-3.5 text-[var(--warning)]" />
                {splitN(t('views.overview.needAction'), <span className="num">{attention.length}</span>)}
                <span className="font-normal text-[12.5px] text-[var(--mut)]">{t('views.overview.needActionHint')}</span>
              </>
            ) : (
              <>
                <Icon name="check" className="w-3.5 h-3.5 text-[var(--success)]" />
                {t('views.overview.allGood')}
                <span className="font-normal text-[12.5px] text-[var(--mut)]">{t('views.overview.allGoodHint')}</span>
              </>
            )}
          </div>
          {attention.length > 0 && (
            <div className="grid grid-cols-1 @3xl:grid-cols-2 @6xl:grid-cols-3 border-t hair">
              {attention.map((a) => (
                <button
                  key={a.key}
                  type="button"
                  onClick={a.run}
                  className="group/at flex items-center gap-3 px-4 py-3 -mt-px border-t hair text-left min-w-0 cursor-pointer hover:bg-[var(--s1)] transition-colors"
                >
                  <span className={`w-[3px] self-stretch rounded-full shrink-0 ${SEV_BAR[a.sev]}`} />
                  <span className="flex-1 min-w-0">
                    <span className="block text-[14px] font-medium truncate">{a.title}</span>
                    <span className="block text-[12.5px] text-[var(--mut)] truncate mt-0.5">{a.sub}</span>
                  </span>
                  <span className="flex items-center gap-1 text-[12.5px] text-[var(--mut)] whitespace-nowrap group-hover/at:text-[var(--foreground)]">
                    {a.go}
                    <Icon name="chevronRight" className="w-3 h-3" />
                  </span>
                </button>
              ))}
            </div>
          )}
        </section>
      ) : null}

      <section className="grid grid-cols-1 @4xl:grid-cols-2 gap-4 items-stretch">
        <div className="panel p-5 flex flex-col gap-5 min-w-0">
          <CardHead
            icon="layers"
            hue="#7c6cff"
            title={t('views.common.services')}
            sub={t('views.overview.svcSub', { n: workbench.length })}
            action={
              workbench.length > 0 ? (
                <button onClick={() => onOpenServices({})} className="btn btn-secondary btn-sm">
                  {t('views.overview.viewAll')}
                  <Icon name="chevronRight" className="w-3 h-3" />
                </button>
              ) : (
                <button onClick={onAddService} className="btn btn-primary btn-sm">
                  <Icon name="plus" className="w-3.5 h-3.5" />
                  {t('views.common.addService')}
                </button>
              )
            }
          />
          {workbench.length > 0 ? (
            <>
              <div className="grid grid-cols-2 @2xl:grid-cols-4 gap-3">
                <Stat value={svcCount('running')} label={t('views.common.stRunning')} tone="ok" onClick={() => onOpenServices({ status: 'running' })} />
                <Stat value={svcCount('attention')} label={t('views.common.stAttention')} tone="warn" onClick={() => onOpenServices({ status: 'attention' })} />
                <Stat value={svcCount('stopped')} label={t('views.common.stStopped')} tone="off" onClick={() => onOpenServices({ status: 'stopped' })} />
                <Stat value={svcCount('offline')} label={t('common.offline')} tone="err" onClick={() => onOpenServices({ status: 'offline' })} />
              </div>
              {svcGroupRows.length > 0 && (
                <div className="flex flex-col gap-1 -mx-2">
                  <ListLabel>{t('views.overview.byGroup', { n: svcGroupRows.length })}</ListLabel>
                  {svcGroupRows.map((g) => {
                    const bad = g.ls.filter((w) => statusOf(w) !== 'running' && statusOf(w) !== 'checking').length;
                    return (
                      <GroupRow
                        key={g.id}
                        name={g.name}
                        badge={bad ? t('views.overview.svcIssues', { n: bad }) : undefined}
                        badgeTone="warn"
                        good={g.ls.filter((w) => statusOf(w) === 'running').length}
                        total={g.ls.length}
                        unit={t('views.overview.unitRunning')}
                        onClick={() => onOpenServices({ groupId: g.id })}
                      />
                    );
                  })}
                </div>
              )}
            </>
          ) : (
            <div className="flex-1 grid place-items-center rounded-[12px] border border-dashed border-[var(--line-2)] p-8 text-[13px] text-[var(--mut)] text-center">
              {t('views.overview.svcEmpty')}
            </div>
          )}
        </div>

        <div className="panel p-5 flex flex-col gap-5 min-w-0">
          <CardHead
            icon="server"
            hue="#38bdf8"
            title={t('views.common.hosts')}
            sub={t('views.overview.hostSub', { n: hosts.length })}
            action={
              hosts.some((h) => !h.isLocal) ? (
                <button onClick={() => onOpenHosts({})} className="btn btn-secondary btn-sm">
                  {t('views.overview.viewAll')}
                  <Icon name="chevronRight" className="w-3 h-3" />
                </button>
              ) : (
                <button onClick={onAddHost} className="btn btn-primary btn-sm">
                  <Icon name="plus" className="w-3.5 h-3.5" />
                  {t('views.common.addHost')}
                </button>
              )
            }
          />
          <div className="grid grid-cols-3 gap-3">
            <Stat value={onlineHosts} label={t('common.online')} tone="ok" onClick={() => onOpenHosts({ status: 'online' })} />
            <Stat value={offlineHosts} label={t('common.offline')} tone="err" onClick={() => onOpenHosts({ status: 'offline' })} />
            <Stat value={hotHosts} label={t('views.common.hot')} tone="warn" onClick={() => onOpenHosts({ status: 'hot' })} />
          </div>
          {hostGroups.length > 0 && (
            <div className="flex flex-col gap-1 -mx-2">
              <ListLabel>{t('views.overview.byGroup', { n: hostGroupRows.length })}</ListLabel>
              {hostGroupRows.map((g) => {
                const bad = g.ls.filter((h) => hostNeedsAttention(h, metricsMap[h.id])).length;
                return (
                  <GroupRow
                    key={g.id || '__none'}
                    name={g.name}
                    badge={bad ? t('views.common.hostIssues', { n: bad }) : undefined}
                    badgeTone="err"
                    good={g.ls.filter((h) => metricsMap[h.id]?.online).length}
                    total={g.ls.length}
                    unit={t('views.overview.unitOnline')}
                    onClick={() => onOpenHosts({ groupId: g.id })}
                  />
                );
              })}
            </div>
          )}
        </div>
      </section>
    </div>
  );
};
