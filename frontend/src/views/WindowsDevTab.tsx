import React, { useEffect, useMemo, useState } from 'react';
import { api } from '../api/backend';
import type { HostMeta, TmuxSession, WindowsService, WSLDistro } from '../types';
import { Icon } from '../components/Icons';

interface Props {
  host: HostMeta;
  onOpenExecTerminal: (hostId: string, cwd: string, initCmd: string, badge: string) => void;
  onToast: (msg: string) => void;
}

export const WindowsDevTab: React.FC<Props> = ({ host, onOpenExecTerminal, onToast }) => {
  const [distros, setDistros] = useState<WSLDistro[]>([]);
  const [loadingWsl, setLoadingWsl] = useState(false);
  const [selectedDistro, setSelectedDistro] = useState(host.defaultWslDistro || '');
  const [tmuxSessions, setTmuxSessions] = useState<TmuxSession[]>([]);
  const [loadingTmux, setLoadingTmux] = useState(false);
  const [newTmuxName, setNewTmuxName] = useState('');

  const [services, setServices] = useState<WindowsService[]>([]);
  const [loadingSvcs, setLoadingSvcs] = useState(false);
  const [svcQuery, setSvcQuery] = useState('');
  const [svcFilter, setSvcFilter] = useState<'all' | 'Running' | 'Stopped'>('all');
  const [busySvc, setBusySvc] = useState('');

  const loadWsl = async () => {
    setLoadingWsl(true);
    try {
      const list = (await api.listWSLDistros(host.id)) || [];
      setDistros(list);
      const preferred =
        list.find((d) => d.name === selectedDistro)?.name ||
        list.find((d) => d.name === host.defaultWslDistro)?.name ||
        list.find((d) => d.isDefault)?.name ||
        list[0]?.name ||
        '';
      setSelectedDistro(preferred);
      if (preferred) {
        await loadTmux(preferred);
      } else {
        setTmuxSessions([]);
      }
    } catch (err: any) {
      onToast(`读取 WSL 发行版失败：${err?.message || err}`);
    } finally {
      setLoadingWsl(false);
    }
  };

  const loadTmux = async (distro: string) => {
    if (!distro) return;
    setLoadingTmux(true);
    try {
      const list = (await api.listWSLTmuxSessions(host.id, distro)) || [];
      setTmuxSessions(list);
    } catch {
      setTmuxSessions([]);
    } finally {
      setLoadingTmux(false);
    }
  };

  const loadServices = async () => {
    setLoadingSvcs(true);
    try {
      const list = (await api.listWindowsServices(host.id)) || [];
      setServices(list);
    } catch (err: any) {
      onToast(`读取 Windows 服务失败：${err?.message || err}`);
    } finally {
      setLoadingSvcs(false);
    }
  };

  useEffect(() => {
    loadWsl();
    loadServices();
  }, [host.id]);

  const handleControlService = async (name: string, action: 'start' | 'stop' | 'restart') => {
    setBusySvc(`${name}:${action}`);
    try {
      await api.controlWindowsService(host.id, name, action);
      onToast(`服务 ${name} 已执行 ${action}`);
      await loadServices();
    } catch (err: any) {
      onToast(`操作失败：${err?.message || err}`);
    } finally {
      setBusySvc('');
    }
  };

  const handleCreateTmux = () => {
    if (!selectedDistro) return;
    const clean = newTmuxName.trim().replace(/[^a-zA-Z0-9._-]/g, '_') || 'train';
    setNewTmuxName('');
    onOpenExecTerminal(
      host.id,
      '/',
      `wsl.exe -d "${selectedDistro}" -- tmux new -As ${clean}`,
      `WSL · ${selectedDistro} · ${clean}`,
    );
  };

  const handleOpenRDP = async () => {
    try {
      await api.openExternalRDP(host.id);
      onToast('已拉起外部远程桌面客户端');
    } catch (err: any) {
      onToast(String(err?.message || err));
    }
  };

  const filteredServices = useMemo(() => {
    const q = svcQuery.trim().toLowerCase();
    return services.filter((s) => {
      if (svcFilter !== 'all' && s.status !== svcFilter) return false;
      if (!q) return true;
      return (
        s.name.toLowerCase().includes(q) ||
        s.displayName.toLowerCase().includes(q)
      );
    });
  }, [services, svcQuery, svcFilter]);

  return (
    <div className="space-y-6">
      {/* WSL 2 + tmux Training Section */}
      <section className="panel overflow-hidden">
        <div className="px-5 py-3.5 border-b hair flex flex-wrap items-center justify-between gap-3">
          <div>
            <div className="text-[14px] font-semibold flex items-center gap-2">
              <Icon name="terminal" className="w-4 h-4 text-[var(--acc)]" />
              <span>WSL 2 远程开发与 tmux 训练保活</span>
            </div>
            <div className="text-[12px] text-[var(--mut)] mt-0.5">
              SSH 连入 WSL 2 不会顶掉 Windows 桌面，配合 tmux 挂起训练任务断连不断训
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button onClick={loadWsl} disabled={loadingWsl} className="btn btn-secondary btn-sm">
              <Icon name="refresh" className="w-3.5 h-3.5" />
              <span>刷新 WSL</span>
            </button>
            <button
              onClick={handleOpenRDP}
              className="btn btn-ghost btn-sm"
              title="生成 .rdp 并拉起系统远程桌面客户端作为 GUI 兜底"
            >
              <Icon name="laptop" className="w-3.5 h-3.5" />
              <span>外部 RDP 兜底</span>
            </button>
          </div>
        </div>

        <div className="p-5 space-y-5">
          {loadingWsl && distros.length === 0 ? (
            <div className="py-6 text-center text-[13px] text-[var(--mut)]">正在探测 WSL 2 发行版…</div>
          ) : distros.length === 0 ? (
            <div className="py-6 text-center text-[13px] text-[var(--mut)]">
              未检测到已安装的 WSL 发行版（如仅使用原生 PowerShell / Windows Server 可忽略此项）
            </div>
          ) : (
            <>
              <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
                {distros.map((d) => {
                  const active = d.name === selectedDistro;
                  const running = d.state.toLowerCase() === 'running';
                  return (
                    <div
                      key={d.name}
                      onClick={() => {
                        setSelectedDistro(d.name);
                        loadTmux(d.name);
                      }}
                      className={`rounded-xl border p-3.5 cursor-pointer transition-colors ${
                        active
                          ? 'border-[var(--acc)] bg-[var(--acc-s)]'
                          : 'hair bg-[var(--s1)] hover:border-[var(--line-2)]'
                      }`}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <div className="flex items-center gap-2 min-w-0">
                          <span className={`dot dot-still ${running ? 'dot-ok' : 'dot-off'}`} />
                          <span className="font-medium text-[13.5px] truncate mono">{d.name}</span>
                        </div>
                        <div className="flex items-center gap-1.5 shrink-0">
                          {d.isDefault && <span className="pill text-[11px]">默认</span>}
                          <span className="pill text-[11px]">WSL {d.version}</span>
                        </div>
                      </div>
                      <div className="mt-3 flex items-center justify-between">
                        <span className="text-[12px] text-[var(--mut)]">{d.state}</span>
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            onOpenExecTerminal(
                              host.id,
                              '/',
                              `wsl.exe -d "${d.name}"`,
                              `WSL · ${d.name}`,
                            );
                          }}
                          className="btn btn-primary btn-sm"
                        >
                          <Icon name="terminal" className="w-3.5 h-3.5" />
                          <span>进入终端</span>
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>

              {selectedDistro && (
                <div className="rounded-xl border hair bg-[var(--s1)] p-4 space-y-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="text-[13px] font-medium flex items-center gap-2">
                      <span>活跃 tmux 会话</span>
                      <span className="mono text-[12px] text-[var(--mut)]">({selectedDistro})</span>
                    </div>
                    <div className="flex items-center gap-2">
                      <input
                        className="field mono h-8 text-[12.5px] w-36"
                        value={newTmuxName}
                        onChange={(e) => setNewTmuxName(e.target.value)}
                        placeholder="会话名如 train"
                        onKeyDown={(e) => e.key === 'Enter' && handleCreateTmux()}
                      />
                      <button type="button" onClick={handleCreateTmux} className="btn btn-primary btn-sm">
                        <Icon name="plus" className="w-3.5 h-3.5" />
                        <span>新建/进入 tmux</span>
                      </button>
                      <button
                        type="button"
                        onClick={() => loadTmux(selectedDistro)}
                        disabled={loadingTmux}
                        className="btn btn-ghost btn-sm btn-icon"
                        title="刷新 tmux 会话"
                      >
                        <Icon name="refresh" className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </div>

                  {loadingTmux ? (
                    <div className="text-[12.5px] text-[var(--mut)] py-2">正在查询 tmux 会话…</div>
                  ) : tmuxSessions.length === 0 ? (
                    <div className="text-[12.5px] text-[var(--mut)] py-2">
                      当前无运行中的 tmux 会话（点击右侧「新建/进入 tmux」即可创建持久化训练终端）
                    </div>
                  ) : (
                    <div className="divide-y divide-[var(--line)]">
                      {tmuxSessions.map((ts) => (
                        <div key={ts.name} className="py-2.5 flex items-center justify-between gap-3">
                          <div className="min-w-0">
                            <div className="flex items-center gap-2">
                              <span className="mono font-medium text-[13px]">{ts.name}</span>
                              <span className="pill text-[11px]">{ts.windows} 窗口</span>
                              {ts.attached && <span className="pill pill-ok text-[11px]">已附着</span>}
                            </div>
                            {ts.created && (
                              <div className="text-[11.5px] text-[var(--mut)] mt-0.5">创建于 {ts.created}</div>
                            )}
                          </div>
                          <button
                            type="button"
                            onClick={() =>
                              onOpenExecTerminal(
                                host.id,
                                '/',
                                `wsl.exe -d "${selectedDistro}" -- tmux attach -t ${ts.name}`,
                                `tmux · ${ts.name}`,
                              )
                            }
                            className="btn btn-secondary btn-sm"
                          >
                            <Icon name="terminal" className="w-3.5 h-3.5" />
                            <span>附着查看</span>
                          </button>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </>
          )}
        </div>
      </section>

      {/* Windows Services Section */}
      <section className="panel overflow-hidden">
        <div className="px-5 py-3.5 border-b hair flex flex-wrap items-center gap-3">
          <div className="text-[14px] font-semibold flex items-center gap-2">
            <Icon name="cog" className="w-4 h-4 text-[var(--acc)]" />
            <span>Windows 系统服务</span>
            <span className="text-[12px] font-normal text-[var(--mut)] num">({filteredServices.length})</span>
          </div>
          <div className="ml-auto flex flex-wrap items-center gap-2">
            <input
              className="field h-8 text-[12.5px] w-48"
              placeholder="搜索服务名或描述…"
              value={svcQuery}
              onChange={(e) => setSvcQuery(e.target.value)}
            />
            <div className="seg">
              {(['all', 'Running', 'Stopped'] as const).map((f) => (
                <button
                  key={f}
                  type="button"
                  className={svcFilter === f ? 'on' : ''}
                  onClick={() => setSvcFilter(f)}
                >
                  {f === 'all' ? '全部' : f === 'Running' ? '运行中' : '已停止'}
                </button>
              ))}
            </div>
            <button onClick={loadServices} disabled={loadingSvcs} className="btn btn-ghost btn-sm btn-icon" title="刷新服务">
              <Icon name="refresh" className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>

        <div className="max-h-[420px] overflow-y-auto scroll divide-y divide-[var(--line)]">
          {loadingSvcs && services.length === 0 ? (
            <div className="py-12 text-center text-[13px] text-[var(--mut)]">读取 Windows 服务列表中…</div>
          ) : filteredServices.length === 0 ? (
            <div className="py-12 text-center text-[13px] text-[var(--mut)]">没有匹配的服务</div>
          ) : (
            filteredServices.slice(0, 200).map((s) => {
              const running = s.status === 'Running';
              return (
                <div key={s.name} className="px-5 py-3 row-hover flex items-center justify-between gap-4">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className={`dot dot-still ${running ? 'dot-ok' : 'dot-off'}`} />
                      <span className="mono text-[13px] font-medium truncate">{s.name}</span>
                      <span className="text-[11px] px-1.5 py-0.5 rounded bg-[var(--s2)] text-[var(--mut)]">
                        {s.startType}
                      </span>
                    </div>
                    <div className="text-[12px] text-[var(--mut)] truncate mt-0.5">{s.displayName}</div>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    {!running ? (
                      <button
                        disabled={busySvc !== ''}
                        onClick={() => handleControlService(s.name, 'start')}
                        className="btn btn-secondary btn-sm"
                      >
                        启动
                      </button>
                    ) : (
                      <>
                        <button
                          disabled={busySvc !== ''}
                          onClick={() => handleControlService(s.name, 'restart')}
                          className="btn btn-secondary btn-sm"
                        >
                          重启
                        </button>
                        <button
                          disabled={busySvc !== ''}
                          onClick={() => handleControlService(s.name, 'stop')}
                          className="btn btn-ghost btn-sm"
                        >
                          停止
                        </button>
                      </>
                    )}
                  </div>
                </div>
              );
            })
          )}
        </div>
      </section>
    </div>
  );
};
