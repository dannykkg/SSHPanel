import type { HostGroup, HostMeta, HostMetrics, WorkbenchLiveStatus } from '../types';

/** Which hosts a page is narrowed to. A group id of '' means "未分组". */
export type HostScope =
  | { kind: 'all' }
  | { kind: 'group'; id: string }
  | { kind: 'host'; id: string };

export const ALL_HOSTS: HostScope = { kind: 'all' };

/** Usage at or above this percentage counts as "占用过高". */
export const HOT_PCT = 85;
/** Usage at or above this percentage is shown as critical (red). */
export const CRIT_PCT = 90;

/** Host's effective group id: '' when ungrouped or when its group was deleted. */
export const hostGroupOf = (h: HostMeta, knownGroupIds: Set<string>): string =>
  h.groupId && knownGroupIds.has(h.groupId) ? h.groupId : '';

export const hostInScope = (h: HostMeta, scope: HostScope, knownGroupIds: Set<string>): boolean => {
  if (scope.kind === 'all') return true;
  if (scope.kind === 'host') return h.id === scope.id;
  return !h.isLocal && hostGroupOf(h, knownGroupIds) === scope.id;
};

/** Falls back to "all" when the scoped group or host no longer exists. */
export const validScope = (scope: HostScope, hosts: HostMeta[], groups: HostGroup[]): HostScope => {
  if (scope.kind === 'group' && scope.id !== '' && !groups.some((g) => g.id === scope.id)) return ALL_HOSTS;
  if (scope.kind === 'host' && !hosts.some((h) => h.id === scope.id)) return ALL_HOSTS;
  return scope;
};

export type HostHealth = 'ok' | 'hot' | 'crit' | 'offline' | 'unknown';

export const hostPeakUsage = (m?: HostMetrics): number =>
  m && m.online ? Math.max(m.cpu || 0, m.memPct || 0, m.diskPct || 0) : 0;

export const hostHealth = (h: HostMeta, m?: HostMetrics): HostHealth => {
  if (h.isLocal) return 'ok';
  if (!m) return 'unknown';
  if (!m.online) return 'offline';
  const peak = hostPeakUsage(m);
  return peak >= CRIT_PCT ? 'crit' : peak >= HOT_PCT ? 'hot' : 'ok';
};

export const isHostOnline = (h: HostMeta, m?: HostMetrics): boolean => Boolean(h.isLocal || m?.online);

/** True when the host needs attention: offline or usage too high. */
export const hostNeedsAttention = (h: HostMeta, m?: HostMetrics): boolean => {
  const st = hostHealth(h, m);
  return st === 'offline' || st === 'hot' || st === 'crit';
};

export type HostStatusFilter = 'all' | 'online' | 'offline' | 'hot';

export interface HostFilter {
  scope: HostScope;
  /** 'all' | '__none__' (untagged) | provider key */
  provider: string;
  status: HostStatusFilter;
  query: string;
}

export const UNTAGGED_PROVIDER = '__none__';

export const EMPTY_HOST_FILTER: HostFilter = { scope: ALL_HOSTS, provider: 'all', status: 'all', query: '' };

export type ServiceStatus = 'running' | 'attention' | 'stopped' | 'offline' | 'checking';
export type ServiceStatusFilter = 'all' | 'running' | 'attention' | 'stopped' | 'offline';

export interface ServiceFilter {
  scope: HostScope;
  status: ServiceStatusFilter;
  query: string;
}

export const EMPTY_SERVICE_FILTER: ServiceFilter = { scope: ALL_HOSTS, status: 'all', query: '' };

export const serviceStatus = (live?: WorkbenchLiveStatus): ServiceStatus => {
  const s = live?.status;
  return s === 'running' || s === 'attention' || s === 'stopped' || s === 'offline' ? s : 'checking';
};

/** True for statuses the overview lists under "需要处理". */
export const serviceNeedsAttention = (st: ServiceStatus): boolean =>
  st === 'attention' || st === 'stopped' || st === 'offline';
