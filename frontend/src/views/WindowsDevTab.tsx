import React, { useEffect, useMemo, useState } from 'react';
import { api } from '../api/backend';
import type { HostMeta, TmuxSession, WindowsService, WSLDistro, ToastLevel } from '../types';
import { Icon } from '../components/Icons';
import { useI18n } from '../i18n';
import { errorText } from '../i18n/errors';
import type { ConfirmActionSpec } from '../components/ConfirmActionModal';

interface Props {
  host: HostMeta;
  onOpenExecTerminal: (hostId: string, cwd: string, initCmd: string, badge: string) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
}

// Services whose stop/restart can cut the connection SSHPanel itself runs over.
const CRITICAL_WIN_SERVICES = new Set(['sshd', 'ssh-agent', 'termservice', 'winrm', 'lanmanserver', 'dnscache', 'dhcp', 'nlasvc', 'mpssvc']);

export const WindowsDevTab: React.FC<Props> = ({ host, onOpenExecTerminal, onToast, onRequestConfirm }) => {
  const { t } = useI18n();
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
      onToast(t('sysTools.win.loadWslFailed', { err: errorText(err) }), 'error');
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
      onToast(t('sysTools.win.loadSvcFailed', { err: errorText(err) }), 'error');
    } finally {
      setLoadingSvcs(false);
    }
  };

  useEffect(() => {
    loadWsl();
    loadServices();
  }, [host.id]);

  const handleControlService = (name: string, action: 'start' | 'stop' | 'restart') => {
    if (action === 'start') {
      void runControlService(name, action);
      return;
    }
    const critical = CRITICAL_WIN_SERVICES.has(name.toLowerCase());
    onRequestConfirm({
      title: t(action === 'stop' ? 'sysTools.win.confirmStopTitle' : 'sysTools.win.confirmRestartTitle', { name }),
      description: critical ? t('sysTools.win.confirmCriticalDesc', { name }) : t('sysTools.win.confirmDesc'),
      risk: critical || action === 'stop' ? 'danger' : 'warning',
      hostLabel: host.name,
      targetLabel: name,
      commandPreview: `${action === 'stop' ? 'Stop-Service' : 'Restart-Service'} -Name '${name}' -Force`,
      onConfirm: () => runControlService(name, action),
    });
  };

  const runControlService = async (name: string, action: 'start' | 'stop' | 'restart') => {
    setBusySvc(`${name}:${action}`);
    try {
      await api.controlWindowsService(host.id, name, action);
      onToast(t('sysTools.win.svcActionDone', { name, action }));
      await loadServices();
    } catch (err: any) {
      onToast(t('sysTools.opFailed', { err: errorText(err) }), 'error');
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
      onToast(t('sysTools.win.rdpLaunched'));
    } catch (err: any) {
      onToast(errorText(err), 'error');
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
              <span>{t('sysTools.win.wslTitle')}</span>
            </div>
            <div className="text-[12px] text-[var(--mut)] mt-0.5">
              {t('sysTools.win.wslDesc')}
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button onClick={loadWsl} disabled={loadingWsl} className="btn btn-secondary btn-sm">
              <Icon name="refresh" className="w-3.5 h-3.5" />
              <span>{t('sysTools.win.refreshWsl')}</span>
            </button>
            <button
              onClick={handleOpenRDP}
              className="btn btn-ghost btn-sm"
              title={t('sysTools.win.rdpTip')}
            >
              <Icon name="laptop" className="w-3.5 h-3.5" />
              <span>{t('sysTools.win.rdp')}</span>
            </button>
          </div>
        </div>

        <div className="p-5 space-y-5">
          {loadingWsl && distros.length === 0 ? (
            <div className="py-6 text-center text-[13px] text-[var(--mut)]">{t('sysTools.win.probing')}</div>
          ) : distros.length === 0 ? (
            <div className="py-6 text-center text-[13px] text-[var(--mut)]">
              {t('sysTools.win.noDistros')}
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
                          {d.isDefault && <span className="pill text-[11px]">{t('sysTools.win.default')}</span>}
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
                          <span>{t('sysTools.win.openTerminal')}</span>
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
                      <span>{t('sysTools.win.tmuxSessions')}</span>
                      <span className="mono text-[12px] text-[var(--mut)]">({selectedDistro})</span>
                    </div>
                    <div className="flex items-center gap-2">
                      <input
                        className="field mono h-8 text-[12.5px] w-36"
                        value={newTmuxName}
                        onChange={(e) => setNewTmuxName(e.target.value)}
                        placeholder={t('sysTools.win.tmuxPlaceholder')}
                        onKeyDown={(e) => e.key === 'Enter' && handleCreateTmux()}
                      />
                      <button type="button" onClick={handleCreateTmux} className="btn btn-primary btn-sm">
                        <Icon name="plus" className="w-3.5 h-3.5" />
                        <span>{t('sysTools.win.tmuxNew')}</span>
                      </button>
                      <button
                        type="button"
                        onClick={() => loadTmux(selectedDistro)}
                        disabled={loadingTmux}
                        className="btn btn-ghost btn-sm btn-icon"
                        title={t('sysTools.win.tmuxRefresh')}
                      >
                        <Icon name="refresh" className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </div>

                  {loadingTmux ? (
                    <div className="text-[12.5px] text-[var(--mut)] py-2">{t('sysTools.win.tmuxLoading')}</div>
                  ) : tmuxSessions.length === 0 ? (
                    <div className="text-[12.5px] text-[var(--mut)] py-2">
                      {t('sysTools.win.tmuxEmpty')}
                    </div>
                  ) : (
                    <div className="divide-y divide-[var(--line)]">
                      {tmuxSessions.map((ts) => (
                        <div key={ts.name} className="py-2.5 flex items-center justify-between gap-3">
                          <div className="min-w-0">
                            <div className="flex items-center gap-2">
                              <span className="mono font-medium text-[13px]">{ts.name}</span>
                              <span className="pill text-[11px]">{t('sysTools.win.windows', { count: ts.windows })}</span>
                              {ts.attached && <span className="pill pill-ok text-[11px]">{t('sysTools.win.attached')}</span>}
                            </div>
                            {ts.created && (
                              <div className="text-[11.5px] text-[var(--mut)] mt-0.5">{t('sysTools.win.created', { time: ts.created })}</div>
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
                            <span>{t('sysTools.win.attach')}</span>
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
            <span>{t('sysTools.win.services')}</span>
            <span className="text-[12px] font-normal text-[var(--mut)] num">({filteredServices.length})</span>
          </div>
          <div className="ml-auto flex flex-wrap items-center gap-2">
            <input
              className="field h-8 text-[12.5px] w-48"
              placeholder={t('sysTools.win.svcSearch')}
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
                  {f === 'all' ? t('sysTools.win.all') : f === 'Running' ? t('sysTools.win.running') : t('sysTools.win.stopped')}
                </button>
              ))}
            </div>
            <button onClick={loadServices} disabled={loadingSvcs} className="btn btn-ghost btn-sm btn-icon" title={t('sysTools.win.refreshSvcs')}>
              <Icon name="refresh" className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>

        <div className="max-h-[420px] overflow-y-auto scroll divide-y divide-[var(--line)]">
          {loadingSvcs && services.length === 0 ? (
            <div className="py-12 text-center text-[13px] text-[var(--mut)]">{t('sysTools.win.svcLoading')}</div>
          ) : filteredServices.length === 0 ? (
            <div className="py-12 text-center text-[13px] text-[var(--mut)]">{t('sysTools.win.svcEmpty')}</div>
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
                        {t('common.start')}
                      </button>
                    ) : (
                      <>
                        <button
                          disabled={busySvc !== ''}
                          onClick={() => handleControlService(s.name, 'restart')}
                          className="btn btn-secondary btn-sm"
                        >
                          {t('common.restart')}
                        </button>
                        <button
                          disabled={busySvc !== ''}
                          onClick={() => handleControlService(s.name, 'stop')}
                          className="btn btn-ghost btn-sm"
                        >
                          {t('common.stop')}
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
