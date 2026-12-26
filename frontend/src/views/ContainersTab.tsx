import React, { useEffect, useState } from 'react';
import { api } from '../api/backend';
import type {
  ComposeProject,
  DockerContainer,
  DockerContainerStats,
  DockerDiskUsage,
  DockerImage,
  DockerInspectInfo,
  HostMeta,
  ServiceKind,
  TunnelInfo,
  ToastLevel,
} from '../types';
import type { ConfirmActionSpec } from '../components/ConfirmActionModal';
import { isSudoRequiredError } from '../components/SudoPasswordModal';
import { Icon, Tile } from '../components/Icons';
import { useI18n } from '../i18n';
import { errorText } from '../i18n/errors';

interface Props {
  host: HostMeta;
  onQuickPin: (kind: ServiceKind, target: string, label: string, workdir: string) => void;
  onOpenStreamLog: (title: string, streamId: string) => void;
  onOpenExecTerminal: (hostId: string, cwd: string, initCmd: string, badge: string) => void;
  onNeedSudo: (actionDesc: string, retry: () => void | Promise<void>) => void;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}

export const ContainersTab: React.FC<Props> = ({
  host,
  onQuickPin,
  onOpenStreamLog,
  onOpenExecTerminal,
  onNeedSudo,
  onRequestConfirm,
  onToast,
}) => {
  const { t } = useI18n();
  const [subTab, setSubTab] = useState<'containers' | 'compose' | 'images'>('containers');
  const [containers, setContainers] = useState<DockerContainer[]>([]);
  const [statsMap, setStatsMap] = useState<Record<string, DockerContainerStats>>({});
  const [query, setQuery] = useState('');
  const [loading, setLoading] = useState(false);
  const [dockerErr, setDockerErr] = useState('');

  // Inspect drawer
  const [inspectInfo, setInspectInfo] = useState<DockerInspectInfo | null>(null);
  const [revealedEnv, setRevealedEnv] = useState<Record<string, boolean>>({});

  // Compose state
  const [projects, setProjects] = useState<ComposeProject[]>([]);
  const [bindOpen, setBindOpen] = useState(false);
  const [bindName, setBindName] = useState('');
  const [bindDir, setBindDir] = useState('');
  const [bindFile, setBindFile] = useState('');
  const [composeEditor, setComposeEditor] = useState<{
    proj: ComposeProject;
    isEnv: boolean;
    filePath: string;
    content: string;
    validMsg?: string;
    saving?: boolean;
  } | null>(null);

  // Images state
  const [images, setImages] = useState<DockerImage[]>([]);
  const [df, setDf] = useState<DockerDiskUsage | null>(null);
  const [pullRef, setPullRef] = useState('');

  // Active local port forwards for this host
  const [forwards, setForwards] = useState<TunnelInfo[]>([]);

  const loadForwards = async () => {
    try {
      const list = await api.listLocalForwards(host.id);
      setForwards(list || []);
    } catch {
      // non-fatal
    }
  };

  const handleErr = (err: any, desc: string, retry: () => void | Promise<void>) => {
    if (isSudoRequiredError(err)) {
      onNeedSudo(desc, retry);
      return true;
    }
    return false;
  };

  const loadContainers = async () => {
    setLoading(true);
    setDockerErr('');
    try {
      const list = await api.listDockerContainers(host.id);
      setContainers(list);
      // Async stats fetch (non-blocking)
      if (list.some((c) => c.state === 'running')) {
        api
          .collectDockerStats(host.id)
          .then((st) => {
            const m: Record<string, DockerContainerStats> = {};
            for (const s of st) {
              m[s.name] = s;
              m[s.id] = s;
            }
            setStatsMap(m);
          })
          .catch(() => {});
      }
    } catch (e: any) {
      if (!handleErr(e, t('containers.sudo.listContainers'), loadContainers)) {
        setDockerErr(errorText(e));
      }
    } finally {
      setLoading(false);
    }
  };

  const loadCompose = async () => {
    setLoading(true);
    try {
      const list = await api.listComposeProjects(host.id);
      setProjects(list);
    } catch (e: any) {
      if (!handleErr(e, t('containers.sudo.listCompose'), loadCompose)) {
        onToast(t('containers.toast.loadComposeFailed', { err: errorText(e) }), 'error');
      }
    } finally {
      setLoading(false);
    }
  };

  const loadImages = async () => {
    setLoading(true);
    try {
      const [imgs, usage] = await Promise.all([api.listDockerImages(host.id), api.dockerSystemDF(host.id)]);
      setImages(imgs);
      setDf(usage);
    } catch (e: any) {
      if (!handleErr(e, t('containers.sudo.listImages'), loadImages)) {
        onToast(t('containers.toast.loadImagesFailed', { err: errorText(e) }), 'error');
      }
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    setInspectInfo(null);
    loadForwards();
    if (subTab === 'containers') loadContainers();
    else if (subTab === 'compose') loadCompose();
    else loadImages();
  }, [host.id, subTab]);

  const controlContainer = async (c: DockerContainer, action: string) => {
    const exec = async () => {
      try {
        await api.controlDockerContainer(host.id, c.id, action);
        onToast(t('containers.toast.controlDone', { name: c.name, action }));
        loadContainers();
      } catch (e: any) {
        if (!handleErr(e, t('containers.sudo.control', { action }), exec)) {
          onToast(t('containers.toast.opFailed', { err: errorText(e) }), 'error');
        }
      }
    };
    if (action === 'rm' || action === 'rm-force') {
      onRequestConfirm({
        title: t('containers.confirm.deleteTitle', { name: c.name }),
        description: t('containers.confirm.deleteDesc', { name: c.name, image: c.image }),
        confirmLabel: t('containers.confirm.deleteLabel'),
        risk: 'danger',
        onConfirm: exec,
      });
    } else {
      await exec();
    }
  };

  const openContainerLogs = async (c: DockerContainer) => {
    const exec = async () => {
      try {
        const sid = await api.startDockerLogStream(host.id, c.id, 200);
        onOpenStreamLog(t('containers.logs.dockerTitle', { name: c.name }), sid);
      } catch (e: any) {
        if (!handleErr(e, t('containers.sudo.logs'), exec)) {
          onToast(t('containers.toast.openLogStreamFailed', { err: errorText(e) }), 'error');
        }
      }
    };
    await exec();
  };

  const openContainerShell = async (c: DockerContainer) => {
    const exec = async () => {
      try {
        const cmd = await api.getDockerExecCmd(host.id, c.id, 'bash');
        onOpenExecTerminal(host.id, '', cmd, `docker exec · ${c.name}`);
      } catch (e: any) {
        if (!handleErr(e, t('containers.sudo.shell'), exec)) {
          onToast(t('containers.toast.shellFailed', { err: errorText(e) }), 'error');
        }
      }
    };
    await exec();
  };

  const openInspect = async (c: DockerContainer) => {
    try {
      const info = await api.inspectDockerContainer(host.id, c.id);
      setRevealedEnv({});
      setInspectInfo(info);
    } catch (e: any) {
      if (!handleErr(e, t('containers.sudo.inspect'), () => openInspect(c))) {
        onToast(t('containers.toast.inspectFailed', { err: errorText(e) }), 'error');
      }
    }
  };

  const forwardPort = async (c: DockerContainer, remoteHost: string, remotePort: number) => {
    const targetHost = !remoteHost || remoteHost === '0.0.0.0' || remoteHost === '::' ? '127.0.0.1' : remoteHost;
    const remoteAddr = `${targetHost}:${remotePort}`;
    const existing = forwards.find((f) => f.remoteAddr === remoteAddr);
    if (existing) {
      navigator.clipboard?.writeText(existing.localAddr).catch(() => {});
      onToast(t('containers.toast.forwardExists', { addr: existing.localAddr }), 'warn');
      return;
    }
    try {
      const info = await api.startLocalForward(host.id, `${c.name}:${remotePort}`, remoteAddr, 0);
      navigator.clipboard?.writeText(info.localAddr).catch(() => {});
      onToast(t('containers.toast.forwardDone', { target: `${c.name}:${remotePort}`, addr: info.localAddr }));
      loadForwards();
    } catch (e: any) {
      onToast(t('containers.toast.forwardFailed', { err: errorText(e) }), 'error');
    }
  };

  const stopForward = async (fwd: TunnelInfo) => {
    try {
      await api.stopLocalForward(fwd.id);
      onToast(t('containers.toast.forwardStopped', { addr: fwd.localAddr }));
      loadForwards();
    } catch (e: any) {
      onToast(t('containers.toast.stopForwardFailed', { err: errorText(e) }), 'error');
    }
  };

  const openComposeEditor = async (proj: ComposeProject, isEnv: boolean) => {
    const filePath = isEnv
      ? `${proj.workDir}/.env`
      : proj.configFile || `${proj.workDir}/docker-compose.yml`;
    const exec = async () => {
      try {
        const res = await api.readComposeFile(host.id, filePath);
        const content = res.exists ? res.content : isEnv ? t('containers.compose.envFileHeader') + '\n' : '';
        setComposeEditor({ proj, isEnv, filePath, content });
      } catch (e: any) {
        if (!handleErr(e, t('containers.sudo.readFile', { path: filePath }), exec)) {
          onToast(t('containers.toast.readFileFailed', { err: errorText(e) }), 'error');
        }
      }
    };
    await exec();
  };

  const runComposeAct = async (proj: ComposeProject, action: string) => {
    const exec = async () => {
      try {
        onToast(t('containers.toast.composeRunning', { name: proj.name, action }));
        await api.runComposeAction(host.id, proj.workDir, proj.configFile, action);
        onToast(t('containers.toast.composeDone', { name: proj.name, action }));
        loadCompose();
      } catch (e: any) {
        if (!handleErr(e, `Compose ${action}`, exec)) {
          onToast(t('containers.toast.runFailed', { err: errorText(e) }), 'error');
        }
      }
    };
    if (action === 'down') {
      onRequestConfirm({
        title: t('containers.confirm.downTitle', { name: proj.name }),
        description: t('containers.confirm.downDesc'),
        confirmLabel: t('containers.confirm.downLabel'),
        risk: 'danger',
        onConfirm: exec,
      });
    } else {
      await exec();
    }
  };

  const filteredContainers = containers.filter((c) => {
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return (
      c.name.toLowerCase().includes(q) ||
      c.image.toLowerCase().includes(q) ||
      (c.composeProject || '').toLowerCase().includes(q)
    );
  });

  return (
    <div className="space-y-4">
      {/* Sub-navigation bar */}
      <div className="flex flex-wrap items-center gap-2.5">
        <div className="seg">
          <button type="button" className={subTab === 'containers' ? 'on' : ''} onClick={() => setSubTab('containers')}>
            {t('containers.tab.containers', { count: containers.length })}
          </button>
          <button type="button" className={subTab === 'compose' ? 'on' : ''} onClick={() => setSubTab('compose')}>
            {t('containers.tab.compose')}
          </button>
          <button type="button" className={subTab === 'images' ? 'on' : ''} onClick={() => setSubTab('images')}>
            {t('containers.tab.images')}
          </button>
        </div>

        {subTab === 'containers' && (
          <input
            className="field"
            style={{ width: 220, height: 32, fontSize: 12.5 }}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t('containers.list.searchPlaceholder')}
          />
        )}

        <div className="ml-auto flex items-center gap-2">
          {subTab === 'compose' && (
            <button type="button" className="btn btn-primary btn-sm" onClick={() => setBindOpen(true)}>
              <Icon name="plus" className="w-3.5 h-3.5" />
              {t('containers.compose.bindDir')}
            </button>
          )}
          <button
            type="button"
            className="btn btn-sm btn-icon"
            disabled={loading}
            onClick={() => {
              if (subTab === 'containers') loadContainers();
              else if (subTab === 'compose') loadCompose();
              else loadImages();
            }}
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      {dockerErr && (
        <div className="panel p-6 text-center space-y-2">
          <div className="text-[13.5px] font-medium text-[var(--warn)]">{dockerErr}</div>
          <div className="text-[12px] text-[var(--mut)]">
            {t('containers.list.dockerHint')}
          </div>
        </div>
      )}

      {/* Active local port forwards */}
      {subTab === 'containers' && forwards.length > 0 && (
        <div className="panel px-4 py-2.5 flex flex-wrap items-center gap-2 text-[12px]">
          <span className="text-[var(--mut)] font-medium shrink-0">{t('containers.forwards.active', { count: forwards.length })}</span>
          {forwards.map((f) => (
            <div
              key={f.id}
              className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-[var(--s2)] border hair mono"
            >
              <button
                type="button"
                className="hover:underline cursor-pointer"
                title={t('containers.forwards.copyTip')}
                onClick={() => {
                  navigator.clipboard?.writeText(f.localAddr).catch(() => {});
                  onToast(t('containers.toast.copied', { addr: f.localAddr }));
                }}
              >
                {f.label || f.remoteAddr} → {f.localAddr}
              </button>
              <button
                type="button"
                className="text-[var(--err)] hover:opacity-80 cursor-pointer ml-0.5"
                title={t('containers.forwards.stop')}
                onClick={() => stopForward(f)}
              >
                <Icon name="x" className="w-3 h-3" />
              </button>
            </div>
          ))}
        </div>
      )}

      {/* Containers List */}
      {subTab === 'containers' && !dockerErr && (
        <div className="panel divide-y hair">
          {filteredContainers.length === 0 ? (
            <div className="p-10 text-center text-[13px] text-[var(--mut)]">
              {loading ? t('containers.list.loading') : t('containers.list.empty')}
            </div>
          ) : (
            filteredContainers.map((c) => {
              const st = statsMap[c.name] || statsMap[c.id];
              const isRun = c.state === 'running';
              const isPaused = c.state === 'paused';
              return (
                <div key={c.id} className="px-4 py-3 flex flex-wrap items-center gap-3 row-hover group">
                  <Tile icon="box" hue={isRun ? '#0ea5e9' : isPaused ? '#f59e0b' : '#64748b'} sm />
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium text-[13.5px]">{c.name}</span>
                      <span
                        className={`pill ${
                          isRun ? 'pill-ok' : isPaused ? 'pill-warn' : ''
                        }`}
                      >
                        {c.state}
                      </span>
                      {c.composeProject && (
                        <span className="pill pill-acc">{c.composeProject}</span>
                      )}
                      {st && (
                        <span className="mono text-[11.5px] text-[var(--mut)] num">
                          {t('containers.list.stats', { cpu: st.cpuPerc, mem: st.memUsage })}
                        </span>
                      )}
                    </div>
                    <div className="mono text-[11.5px] text-[var(--mut)] mt-0.5 flex flex-wrap items-center gap-2">
                      <span className="truncate max-w-[300px]">{c.image}</span>
                      <span>·</span>
                      <span>{c.status}</span>
                      {c.portMappings.map((pm, idx) => (
                        <button
                          key={idx}
                          type="button"
                          onClick={() => forwardPort(c, pm.hostIp, pm.hostPort)}
                          className="chipbtn mono"
                          title={t('containers.list.forwardTip')}
                        >
                          :{pm.hostPort}→{pm.containerPort}
                        </button>
                      ))}
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5 shrink-0">
                    {isRun ? (
                      <>
                        <button type="button" className="btn btn-sm" onClick={() => openContainerLogs(c)}>
                          {t('containers.list.liveLogs')}
                        </button>
                        <button type="button" className="btn btn-sm" onClick={() => openContainerShell(c)}>
                          <Icon name="terminal" className="w-3.5 h-3.5" />
                          Shell
                        </button>
                        <button type="button" className="btn btn-sm" onClick={() => controlContainer(c, 'restart')}>
                          {t('common.restart')}
                        </button>
                        <button type="button" className="btn btn-sm" onClick={() => controlContainer(c, 'stop')}>
                          {t('common.stop')}
                        </button>
                      </>
                    ) : isPaused ? (
                      <button type="button" className="btn btn-primary btn-sm" onClick={() => controlContainer(c, 'unpause')}>
                        {t('containers.list.resume')}
                      </button>
                    ) : (
                      <button type="button" className="btn btn-primary btn-sm" onClick={() => controlContainer(c, 'start')}>
                        {t('common.start')}
                      </button>
                    )}

                    <button type="button" className="btn btn-ghost btn-sm" onClick={() => openInspect(c)}>
                      {t('containers.list.details')}
                    </button>
                    <button
                      type="button"
                      className="reveal btn btn-ghost btn-sm btn-icon"
                      title={t('containers.pinToWorkspace')}
                      onClick={() => onQuickPin('docker', c.name, c.name, '')}
                    >
                      <Icon name="star" className="w-3.5 h-3.5" />
                    </button>
                    <button
                      type="button"
                      className="reveal btn btn-ghost btn-sm btn-icon text-[var(--err)]"
                      title={t('containers.list.deleteContainer')}
                      onClick={() => controlContainer(c, isRun ? 'rm-force' : 'rm')}
                    >
                      <Icon name="trash" className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>
              );
            })
          )}
        </div>
      )}

      {/* Compose Projects */}
      {subTab === 'compose' && (
        <div className="panel divide-y hair">
          {projects.length === 0 ? (
            <div className="p-10 text-center text-[13px] text-[var(--mut)]">
              {loading ? t('containers.compose.discovering') : t('containers.compose.empty')}
            </div>
          ) : (
            projects.map((p) => (
              <div key={p.id} className="px-4 py-3.5 flex flex-wrap items-center gap-3 row-hover group">
                <Tile icon="layers" hue={p.running > 0 ? '#38bdf8' : '#64748b'} sm />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium text-[13.5px]">{p.name}</span>
                    <span className={`pill ${p.running > 0 ? 'pill-ok' : ''}`}>{p.status}</span>
                    <span className="pill">{p.source === 'auto' ? t('containers.compose.sourceAuto') : t('containers.compose.sourceManual')}</span>
                  </div>
                  <div className="mono text-[11.5px] text-[var(--mut)] mt-0.5 truncate">
                    {p.configFile || p.workDir || t('containers.compose.noFile')}
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-1.5 shrink-0">
                  <button
                    type="button"
                    className="btn btn-primary btn-sm"
                    disabled={!p.workDir && !p.configFile}
                    onClick={() => runComposeAct(p, 'up')}
                  >
                    up -d
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm"
                    disabled={!p.workDir && !p.configFile}
                    onClick={() => runComposeAct(p, 'restart')}
                  >
                    {t('common.restart')}
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm"
                    disabled={!p.workDir && !p.configFile}
                    onClick={() => runComposeAct(p, 'pull-up')}
                  >
                    {t('containers.compose.pullUp')}
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm"
                    disabled={!p.workDir && !p.configFile}
                    onClick={async () => {
                      const exec = async () => {
                        try {
                          const sid = await api.startComposeLogStream(host.id, p.workDir, p.configFile, '', 200);
                          onOpenStreamLog(t('containers.logs.composeTitle', { name: p.name }), sid);
                        } catch (e: any) {
                          if (!handleErr(e, t('containers.sudo.composeLogs', { name: p.name }), exec)) {
                            onToast(t('containers.toast.openLogsFailed', { err: errorText(e) }), 'error');
                          }
                        }
                      };
                      await exec();
                    }}
                  >
                    {t('containers.compose.logs')}
                  </button>
                  {p.workDir && (
                    <>
                      <button type="button" className="btn btn-sm" onClick={() => openComposeEditor(p, false)}>
                        YAML
                      </button>
                      <button type="button" className="btn btn-sm" onClick={() => openComposeEditor(p, true)}>
                        .env
                      </button>
                    </>
                  )}
                  <button
                    type="button"
                    className="btn btn-sm text-[var(--err)]"
                    disabled={!p.workDir && !p.configFile}
                    onClick={() => runComposeAct(p, 'down')}
                  >
                    down
                  </button>
                  <button
                    type="button"
                    className="reveal btn btn-ghost btn-sm btn-icon"
                    title={t('containers.pinToWorkspace')}
                    onClick={() => onQuickPin('compose', p.configFile || p.name, p.name, p.workDir)}
                  >
                    <Icon name="star" className="w-3.5 h-3.5" />
                  </button>
                  {p.savedId && (
                    <button
                      type="button"
                      className="reveal btn btn-ghost btn-sm btn-icon text-[var(--err)]"
                      title={t('containers.compose.unbind')}
                      onClick={async () => {
                        await api.deleteComposeProjectMeta(p.savedId!);
                        loadCompose();
                      }}
                    >
                      <Icon name="trash" className="w-3.5 h-3.5" />
                    </button>
                  )}
                </div>
              </div>
            ))
          )}
        </div>
      )}

      {/* Images & Disk Prune */}
      {subTab === 'images' && (
        <div className="space-y-4">
          <div className="panel p-4 flex flex-wrap items-center gap-3">
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                const ref = pullRef.trim();
                if (!ref) return;
                const exec = async () => {
                  try {
                    const sid = await api.startDockerPullStream(host.id, ref);
                    onOpenStreamLog(t('containers.images.pullTitle', { ref }), sid);
                    setPullRef('');
                  } catch (err: any) {
                    if (!handleErr(err, t('containers.sudo.pull'), exec)) {
                      onToast(t('containers.toast.pullFailed', { err: errorText(err) }), 'error');
                    }
                  }
                };
                await exec();
              }}
              className="flex items-center gap-2 flex-1 min-w-[260px]"
            >
              <input
                className="field mono flex-1"
                value={pullRef}
                onChange={(e) => setPullRef(e.target.value)}
                placeholder={t('containers.images.pullPlaceholder')}
              />
              <button type="submit" className="btn btn-primary btn-sm shrink-0">
                <Icon name="download" className="w-3.5 h-3.5" />
                {t('containers.images.pull')}
              </button>
            </form>

            <div className="flex flex-wrap items-center gap-1.5">
              {df && (
                <span className="pill text-[11.5px]">
                  {t('containers.images.dfSummary', { images: df.imagesSize || '-', cache: df.buildCacheSize || '-' })}
                </span>
              )}
              <button
                type="button"
                className="btn btn-sm text-[var(--warn)]"
                onClick={() =>
                  onRequestConfirm({
                    title: t('containers.confirm.pruneTitle'),
                    description: t('containers.confirm.pruneDesc'),
                    confirmLabel: t('containers.confirm.pruneLabel'),
                    risk: 'warning',
                    onConfirm: async () => {
                      const exec = async () => {
                        try {
                          await api.pruneDocker(host.id, 'images');
                          const out = await api.pruneDocker(host.id, 'builder');
                          onToast(out || t('containers.toast.pruneDone'));
                          loadImages();
                        } catch (e: any) {
                          if (!handleErr(e, t('containers.sudo.prune'), exec)) {
                            throw e;
                          }
                        }
                      };
                      await exec();
                    },
                  })
                }
              >
                {t('containers.images.pruneButton')}
              </button>
            </div>
          </div>

          <div className="panel divide-y hair">
            {images.length === 0 ? (
              <div className="p-8 text-center text-[13px] text-[var(--mut)]">{t('containers.images.empty')}</div>
            ) : (
              images.map((img) => (
                <div key={`${img.id}-${img.repository}-${img.tag}`} className="px-4 py-2.5 flex items-center gap-3 row-hover group">
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="mono text-[13px] font-medium truncate">
                        {img.repository}:{img.tag}
                      </span>
                      {img.inUse && <span className="pill pill-ok">{t('containers.images.inUse')}</span>}
                    </div>
                    <div className="mono text-[11.5px] text-[var(--mut)]">
                      {img.id} · {img.size} · {img.createdSince}
                    </div>
                  </div>
                  <button
                    type="button"
                    className="reveal btn btn-ghost btn-sm text-[var(--err)]"
                    onClick={() =>
                      onRequestConfirm({
                        title: t('containers.images.deleteTitle', { ref: `${img.repository}:${img.tag}` }),
                        description: t('containers.confirm.deleteImageDesc'),
                        confirmLabel: t('common.delete'),
                        risk: 'danger',
                        onConfirm: async () => {
                          const exec = async () => {
                            try {
                              await api.removeDockerImage(host.id, img.id, false);
                              onToast(t('containers.toast.imageDeleted'));
                              loadImages();
                            } catch (e: any) {
                              if (!handleErr(e, t('containers.images.deleteTitle', { ref: `${img.repository}:${img.tag}` }), exec)) {
                                throw e;
                              }
                            }
                          };
                          await exec();
                        },
                      })
                    }
                  >
                    {t('common.delete')}
                  </button>
                </div>
              ))
            )}
          </div>
        </div>
      )}

      {/* Inspect Modal */}
      {inspectInfo && (
        <div
          className="fixed inset-0 z-50 overlay flex items-center justify-center p-4"
          onClick={(e) => {
            if (e.target === e.currentTarget) setInspectInfo(null);
          }}
        >
          <div className="sheet pop-in w-full max-w-[740px] max-h-[86vh] flex flex-col overflow-hidden">
            <div className="px-5 py-4 border-b hair flex items-center justify-between shrink-0">
              <div>
                <h3 className="text-[15.5px] font-semibold m-0">{t('containers.inspect.title', { name: inspectInfo.name })}</h3>
                <div className="mono text-[11.5px] text-[var(--mut)] mt-0.5">
                  {inspectInfo.id} · {inspectInfo.image} · {t('containers.inspect.restartPolicy', { policy: inspectInfo.restartPolicy || 'no' })}
                </div>
              </div>
              <button type="button" className="btn btn-ghost btn-sm btn-icon" onClick={() => setInspectInfo(null)}>
                <Icon name="x" className="w-4 h-4" />
              </button>
            </div>
            <div className="flex-1 overflow-auto scroll p-5 space-y-4 text-[12.5px]">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div className="panel p-3 space-y-1">
                  <div className="text-[11.5px] text-[var(--mut)]">{t('containers.inspect.networks')}</div>
                  <div className="mono">{inspectInfo.networks.join(', ') || inspectInfo.ipAddress || '-'}</div>
                </div>
                <div className="panel p-3 space-y-1">
                  <div className="text-[11.5px] text-[var(--mut)]">{t('containers.inspect.ports')}</div>
                  <div className="mono">{inspectInfo.ports.join(', ') || '-'}</div>
                </div>
              </div>

              {inspectInfo.mounts.length > 0 && (
                <div>
                  <div className="font-medium mb-1.5">{t('containers.inspect.mounts', { count: inspectInfo.mounts.length })}</div>
                  <div className="panel divide-y hair">
                    {inspectInfo.mounts.map((m, i) => (
                      <div key={i} className="px-3 py-2 mono text-[12px] flex items-center gap-2">
                        <span className="pill">{m.type}</span>
                        <span className="truncate flex-1" title={`${m.source} → ${m.destination}`}>
                          {m.source} → {m.destination}
                        </span>
                        <span className="text-[var(--mut)]">{m.rw ? 'rw' : 'ro'}</span>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              <div>
                <div className="font-medium mb-1.5">{t('containers.inspect.env', { count: inspectInfo.env.length })}</div>
                <div className="panel divide-y hair">
                  {inspectInfo.env.map((e, i) => {
                    const masked = e.sensitive && !revealedEnv[e.key];
                    return (
                      <div key={i} className="px-3 py-1.5 flex items-center gap-2 mono text-[12px]">
                        <span className="font-medium text-[var(--acc)] shrink-0">{e.key}=</span>
                        <span className="truncate flex-1 text-[var(--mut)]">
                          {masked ? '••••••••••••' : e.value}
                        </span>
                        {e.sensitive && (
                          <button
                            type="button"
                            className="btn btn-ghost btn-sm btn-icon"
                            onClick={() => setRevealedEnv((p) => ({ ...p, [e.key]: !p[e.key] }))}
                          >
                            <Icon name={masked ? 'eye' : 'eyeOff'} className="w-3.5 h-3.5" />
                          </button>
                        )}
                      </div>
                    );
                  })}
                </div>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Bind Compose Directory Modal */}
      {bindOpen && (
        <div
          className="fixed inset-0 z-50 overlay flex items-center justify-center p-4"
          onClick={(e) => {
            if (e.target === e.currentTarget) setBindOpen(false);
          }}
        >
          <div className="sheet pop-in w-full max-w-[460px] p-5 space-y-3.5">
            <h3 className="text-[15.5px] font-semibold m-0">{t('containers.bind.title')}</h3>
            <div className="space-y-2.5">
              <div>
                <label className="block text-[12px] text-[var(--mut)] mb-1">{t('containers.bind.name')}</label>
                <input className="field" value={bindName} onChange={(e) => setBindName(e.target.value)} placeholder={t('containers.bind.namePlaceholder')} />
              </div>
              <div>
                <label className="block text-[12px] text-[var(--mut)] mb-1">{t('containers.bind.workdir')}</label>
                <input className="field mono" value={bindDir} onChange={(e) => setBindDir(e.target.value)} placeholder="/srv/shop" />
              </div>
              <div>
                <label className="block text-[12px] text-[var(--mut)] mb-1">{t('containers.bind.file')}</label>
                <input className="field mono" value={bindFile} onChange={(e) => setBindFile(e.target.value)} placeholder="/srv/shop/docker-compose.yml" />
              </div>
            </div>
            <div className="flex justify-end gap-2">
              <button type="button" className="btn btn-sm" onClick={() => setBindOpen(false)}>{t('common.cancel')}</button>
              <button
                type="button"
                className="btn btn-primary btn-sm"
                disabled={!bindDir.trim()}
                onClick={async () => {
                  await api.saveComposeProjectMeta({
                    id: '',
                    hostId: host.id,
                    name: bindName.trim() || bindDir.trim().split('/').filter(Boolean).pop() || 'compose',
                    workdir: bindDir.trim(),
                    configPath: bindFile.trim() || `${bindDir.trim().replace(/\/$/, '')}/docker-compose.yml`,
                  });
                  setBindOpen(false);
                  setBindName('');
                  setBindDir('');
                  setBindFile('');
                  onToast(t('containers.toast.bound'));
                  loadCompose();
                }}
              >
                {t('containers.bind.save')}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Compose YAML / .env Editor Modal */}
      {composeEditor && (
        <div
          className="fixed inset-0 z-50 overlay flex items-center justify-center p-4"
          onClick={(e) => {
            if (e.target === e.currentTarget) setComposeEditor(null);
          }}
        >
          <div className="sheet pop-in w-full max-w-[760px] max-h-[86vh] flex flex-col overflow-hidden">
            <div className="px-5 py-4 border-b hair flex items-center justify-between shrink-0">
              <div>
                <h3 className="text-[15.5px] font-semibold m-0">
                  {t('containers.editor.title', { file: composeEditor.isEnv ? '.env' : 'Compose YAML', name: composeEditor.proj.name })}
                </h3>
                <div className="mono text-[11.5px] text-[var(--mut)]">{composeEditor.filePath}</div>
              </div>
              <button type="button" className="btn btn-ghost btn-sm btn-icon" onClick={() => setComposeEditor(null)}>
                <Icon name="x" className="w-4 h-4" />
              </button>
            </div>
            <div className="p-4 flex-1 flex flex-col gap-2.5 overflow-hidden">
              <textarea
                className="code flex-1 w-full p-3.5 rounded-lg border border-white/[.08] outline-none text-[12.5px] leading-relaxed"
                value={composeEditor.content}
                onChange={(e) => setComposeEditor({ ...composeEditor, content: e.target.value })}
              />
              {composeEditor.validMsg && (
                <div className="text-[12px] px-3 py-2 rounded-lg bg-[var(--s2)] mono">
                  {composeEditor.validMsg}
                </div>
              )}
            </div>
            <div className="px-5 py-3 border-t hair flex items-center justify-between shrink-0">
              {!composeEditor.isEnv ? (
                <button
                  type="button"
                  className="btn btn-sm"
                  onClick={async () => {
                    const exec = async () => {
                      try {
                        const res = await api.validateComposeFile(host.id, composeEditor.proj.workDir, composeEditor.content);
                        setComposeEditor((cur) => (cur ? { ...cur, validMsg: res.ok ? '✓ ' + res.output : '✗ ' + res.output } : cur));
                      } catch (e: any) {
                        if (!handleErr(e, t('containers.sudo.validate'), exec)) {
                          onToast(t('containers.toast.validateFailed', { err: errorText(e) }), 'error');
                        }
                      }
                    };
                    await exec();
                  }}
                >
                  {t('containers.editor.validate')}
                </button>
              ) : (
                <span />
              )}
              <div className="flex items-center gap-2">
                <button type="button" className="btn btn-sm" onClick={() => setComposeEditor(null)}>
                  {t('common.cancel')}
                </button>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  disabled={composeEditor.saving}
                  onClick={async () => {
                    const cur = composeEditor;
                    const exec = async () => {
                      setComposeEditor((prev) => (prev ? { ...prev, saving: true } : prev));
                      try {
                        const msg = await api.saveComposeFile(
                          host.id,
                          cur.proj.workDir,
                          cur.filePath,
                          cur.content,
                          cur.isEnv,
                        );
                        onToast(msg);
                        setComposeEditor(null);
                      } catch (e: any) {
                        setComposeEditor((prev) => (prev ? { ...prev, saving: false } : prev));
                        if (!handleErr(e, t('containers.sudo.save'), exec)) {
                          setComposeEditor((prev) => (prev ? { ...prev, saving: false, validMsg: '✗ ' + errorText(e) } : prev));
                        }
                      }
                    };
                    await exec();
                  }}
                >
                  {composeEditor.isEnv ? t('containers.editor.saveEnv') : t('containers.editor.validateSave')}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
