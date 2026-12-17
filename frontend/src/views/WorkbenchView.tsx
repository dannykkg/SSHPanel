import React from 'react';
import type {
  HostMeta,
  HostMetrics,
  LocalNetStatus,
  ServiceGroup,
  WorkbenchItem,
  WorkbenchLiveStatus,
} from '../types';
import { Icon, KIND_META, Tile } from '../components/Icons';

interface Props {
  hosts: HostMeta[];
  metricsMap: Record<string, HostMetrics>;
  groups: ServiceGroup[];
  activeGroupId: string;
  workbench: WorkbenchItem[];
  wbStatusMap: Record<string, WorkbenchLiveStatus>;
  netStatus: LocalNetStatus | null;
  onSelectGroup: (gid: string) => void;
  onNewGroup: () => void;
  onDeleteGroup: (gid: string) => void;
  onAddHost: () => void;
  onAddService: () => void;
  onSelectHost: (hostId: string, tab?: string) => void;
  onWorkbenchAction: (item: WorkbenchItem, action: string) => void;
  onEditItem: (item: WorkbenchItem) => void;
  onOpenConfig: (item: WorkbenchItem) => void;
  onOpenWebURL: (url: string) => void;
  onRunQuickAction: (item: WorkbenchItem, actionId: string, label: string) => void;
  onRemoveItem: (id: string) => void;
  onJumpDir: (hostId: string, dir: string) => void;
  onOpenTerminal: (hostId: string, cwd: string) => void;
  onRefreshAll: () => void;
}

const ST_LABEL: Record<string, [string, string]> = {
  running: ['ok', '运行中'],
  attention: ['warn', '需关注'],
  stopped: ['off', '已停止'],
  offline: ['err', '离线'],
  checking: ['off', '检测中'],
};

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

export const WorkbenchView: React.FC<Props> = ({
  hosts,
  metricsMap,
  groups,
  activeGroupId,
  workbench,
  wbStatusMap,
  netStatus,
  onSelectGroup,
  onNewGroup,
  onDeleteGroup,
  onAddHost,
  onAddService,
  onSelectHost,
  onWorkbenchAction,
  onEditItem,
  onOpenConfig,
  onOpenWebURL,
  onRunQuickAction,
  onRemoveItem,
  onJumpDir,
  onOpenTerminal,
  onRefreshAll,
}) => {
  const hr = new Date().getHours();
  const greet =
    hr < 5 ? '夜深了' : hr < 11 ? '早上好' : hr < 13 ? '中午好' : hr < 18 ? '下午好' : '晚上好';

  const runningCount = workbench.filter((w) => wbStatusMap[w.id]?.status === 'running').length;
  const attentionCount = workbench.filter((w) => wbStatusMap[w.id]?.status === 'attention').length;
  const onlineHosts = hosts.filter((h) => metricsMap[h.id]?.online).length;
  const physName = netStatus?.physIface || '物理网卡';

  const filtered =
    activeGroupId === 'all' ? workbench : workbench.filter((w) => w.groupId === activeGroupId);
  const hostMap = new Map(hosts.map((h) => [h.id, h]));

  return (
    <div className="max-w-[1200px] mx-auto px-8 py-9 space-y-9 fade-in">
      {/* Hero Greeting */}
      <section className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-[28px] font-semibold tracking-tight m-0">{greet}</h1>
          <p className="mt-2 text-[14px] text-[var(--mut)] m-0">
            <span className="text-[var(--foreground)] font-medium">{runningCount}</span> 个服务运行中
            {attentionCount > 0 && (
              <>
                {' '}
                · <span className="text-[var(--warning)] font-medium">{attentionCount} 项需要关注</span>
              </>
            )}
            {' · '}
            {onlineHosts}/{hosts.length} 台主机在线
          </p>
        </div>
        {hosts.length > 0 && (
          <button onClick={onRefreshAll} className="btn btn-ghost btn-sm">
            <Icon name="refresh" className="w-3.5 h-3.5" />
            <span>刷新状态</span>
          </button>
        )}
      </section>

      {/* Hosts Overview Cards */}
      <section>
        {hosts.length === 0 ? (
          <div className="panel p-12 text-center">
            <div className="mx-auto w-fit">
              <Tile icon="server" hue="#7c6cff" />
            </div>
            <div className="mt-4 text-[15px] font-semibold">还没有添加云主机</div>
            <div className="mt-1 text-[13px] text-[var(--mut)]">
              支持密码与 SSH 密钥独立加密管理，可一键绕过本机 TUN 直连。
            </div>
            <div className="mt-5">
              <button onClick={onAddHost} className="btn btn-primary">
                <Icon name="plus" className="w-4 h-4" />
                <span>添加第一台主机</span>
              </button>
            </div>
          </div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            {hosts.map((h) => {
              const m = metricsMap[h.id];
              const online = m?.online ?? false;
              const hasMetrics = Boolean(m);
              return (
                <button
                  key={h.id}
                  onClick={() => onSelectHost(h.id, h.isLocal ? 'database' : 'files')}
                  className="panel lift text-left p-4 cursor-pointer"
                >
                  <div className="flex items-center gap-3">
                    <Tile icon={h.isLocal ? 'laptop' : 'server'} hue={h.hue} />
                    <div className="flex-1 min-w-0">
                      <div className="text-[14px] font-semibold truncate">{h.name}</div>
                      <div className="text-[12px] text-[var(--mut)] truncate mt-0.5">
                        {h.isLocal
                          ? `${h.osName || '本机'} · 免 SSH 直连`
                          : `${h.osName || h.host} · ${h.bypassTun ? `${physName} 直连` : '系统路由'}`}
                      </div>
                    </div>
                    <span className="flex items-center gap-1.5 text-[12px] text-[var(--mut)] num shrink-0">
                      <span
                        className={`dot ${
                          h.isLocal ? 'dot-ok' : !hasMetrics ? 'dot-off' : online ? 'dot-ok' : 'dot-err'
                        }`}
                      />
                      {h.isLocal ? '本机' : !hasMetrics ? '待测' : online ? `${m.latencyMs} ms` : '离线'}
                    </span>
                  </div>
                  <div className="mt-5 grid grid-cols-3 gap-4">
                    <Meter label="CPU" pct={online ? m.cpu : 0} />
                    <Meter label="内存" pct={online ? m.memPct : 0} />
                    <Meter label="磁盘" pct={online ? m.diskPct : 0} />
                  </div>
                </button>
              );
            })}
          </div>
        )}
      </section>

      {/* Service Groups & Pinned Workbench Cards */}
      <section className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3 flex-wrap">
            <h2 className="text-[16px] font-semibold tracking-tight m-0">关注的服务</h2>
            <div className="seg">
              <button
                className={activeGroupId === 'all' ? 'on' : ''}
                onClick={() => onSelectGroup('all')}
              >
                全部<span className="cnt">{workbench.length}</span>
              </button>
              {groups.map((g) => (
                <button
                  key={g.id}
                  className={activeGroupId === g.id ? 'on' : ''}
                  onClick={() => onSelectGroup(g.id)}
                >
                  {g.name}
                  <span className="cnt">
                    {workbench.filter((w) => w.groupId === g.id).length}
                  </span>
                </button>
              ))}
            </div>
          </div>

          <div className="flex items-center gap-1">
            {activeGroupId !== 'all' && (
              <button
                onClick={() => onDeleteGroup(activeGroupId)}
                className="btn btn-ghost btn-sm"
              >
                <Icon name="trash" className="w-3.5 h-3.5" />
                <span>删除分组</span>
              </button>
            )}
            <button onClick={onNewGroup} className="btn btn-ghost btn-sm">
              <Icon name="plus" className="w-3.5 h-3.5" />
              <span>新建分组</span>
            </button>
          </div>
        </div>

        {filtered.length === 0 ? (
          <div className="panel p-12 text-center">
            <div className="mx-auto w-fit">
              <Tile icon="sparkles" hue="#7c6cff" />
            </div>
            <div className="mt-4 text-[15px] font-semibold">这个分组还是空的</div>
            <div className="mt-1 text-[13px] text-[var(--mut)]">
              选一台主机，挑个目录，启动脚本会被自动识别。
            </div>
            <div className="mt-5">
              <button onClick={onAddService} className="btn btn-primary">
                <Icon name="plus" className="w-4 h-4" />
                <span>添加服务</span>
              </button>
            </div>
          </div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
            {filtered.map((item) => {
              const host = hostMap.get(item.hostId);
              const km = KIND_META[item.kind];
              const live = wbStatusMap[item.id];
              const stKey = live?.status || 'checking';
              const [dotKind, stText] = ST_LABEL[stKey] || ST_LABEL.checking;
              const detail = live?.detail || item.note || km.label;

              return (
                <div key={item.id} className="panel lift p-4 flex flex-col gap-4 group">
                  <div className="flex items-start gap-3">
                    <Tile icon={km.icon} hue={km.hue} />
                    <div className="flex-1 min-w-0">
                      <h3
                        className="text-[14.5px] font-semibold tracking-tight truncate m-0"
                        title={item.note || ''}
                      >
                        {item.title}
                      </h3>
                      <div className="mt-0.5 text-[12px] text-[var(--mut)] truncate">
                        {host?.name || '未知主机'}
                      </div>
                    </div>
                    <div className="reveal flex items-center">
                      <button
                        onClick={() => onEditItem(item)}
                        className="btn btn-ghost btn-sm btn-icon"
                        title="编辑卡片（挂接网址、配置文件、快捷动作）"
                      >
                        <Icon name="edit" className="w-3.5 h-3.5" />
                      </button>
                      <button
                        onClick={() => onRemoveItem(item.id)}
                        className="btn btn-ghost btn-sm btn-icon"
                        title="从工作台移除"
                      >
                        <Icon name="x" className="w-3.5 h-3.5" />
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
                            onClick={() => onOpenWebURL(item.webUrl!)}
                            className="chipbtn"
                            style={{ height: 24, padding: '0 8px', fontSize: 12 }}
                            title={item.webUrl}
                          >
                            <Icon name="globe" className="w-3 h-3" />
                            <span>打开网页</span>
                          </button>
                        )}
                        {item.configPath && (
                          <button
                            onClick={() => onOpenConfig(item)}
                            className="chipbtn"
                            style={{ height: 24, padding: '0 8px', fontSize: 12 }}
                            title={item.configPath}
                          >
                            <Icon name="blocks" className="w-3 h-3" />
                            <span>改配置</span>
                          </button>
                        )}
                        {(item.quickActions || []).map((qa) => (
                          <button
                            key={qa.id}
                            onClick={() => onRunQuickAction(item, qa.id, qa.label)}
                            className="chipbtn"
                            style={{ height: 24, padding: '0 8px', fontSize: 12 }}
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
                        <button
                          onClick={() => onWorkbenchAction(item, 'pull')}
                          className="btn btn-primary btn-sm"
                        >
                          <Icon name="download" className="w-3.5 h-3.5" />
                          <span>拉取</span>
                        </button>
                        <button
                          onClick={() => host && onSelectHost(host.id, 'git')}
                          className="btn btn-ghost btn-sm"
                        >
                          仓库
                        </button>
                      </>
                    ) : item.kind === 'nginx' || item.kind === 'caddy' ? (
                      <>
                        <button
                          onClick={() => onWorkbenchAction(item, 'edit')}
                          className="btn btn-primary btn-sm"
                        >
                          <Icon name="blocks" className="w-3.5 h-3.5" />
                          <span>编辑配置</span>
                        </button>
                        <button
                          onClick={() => onWorkbenchAction(item, 'reload')}
                          className="btn btn-ghost btn-sm"
                        >
                          <Icon name="refresh" className="w-3.5 h-3.5" />
                          <span>重载</span>
                        </button>
                      </>
                    ) : stKey === 'running' ? (
                      <>
                        <button
                          onClick={() => onWorkbenchAction(item, 'restart')}
                          className="btn btn-secondary btn-sm"
                        >
                          <Icon name="refresh" className="w-3.5 h-3.5" />
                          <span>重启</span>
                        </button>
                        <button
                          onClick={() => onWorkbenchAction(item, 'stop')}
                          className="btn btn-ghost btn-sm"
                        >
                          停止
                        </button>
                        <button
                          onClick={() => onWorkbenchAction(item, 'log')}
                          className="btn btn-ghost btn-sm"
                        >
                          日志
                        </button>
                      </>
                    ) : (
                      <>
                        <button
                          onClick={() => onWorkbenchAction(item, 'start')}
                          className="btn btn-primary btn-sm"
                        >
                          <Icon name="play" className="w-3.5 h-3.5" />
                          <span>启动</span>
                        </button>
                        <button
                          onClick={() => onWorkbenchAction(item, 'log')}
                          className="btn btn-ghost btn-sm"
                        >
                          日志
                        </button>
                      </>
                    )}

                    <div className="ml-auto flex items-center">
                      {host && (
                        <>
                          <button
                            onClick={() => onJumpDir(host.id, item.workdir || '/')}
                            className="btn btn-ghost btn-sm btn-icon"
                            title="打开目录"
                          >
                            <Icon name="folder" className="w-3.5 h-3.5" />
                          </button>
                          <button
                            onClick={() => onOpenTerminal(host.id, item.workdir || '/')}
                            className="btn btn-ghost btn-sm btn-icon"
                            title="在此目录打开终端"
                          >
                            <Icon name="terminal" className="w-3.5 h-3.5" />
                          </button>
                        </>
                      )}
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
};
