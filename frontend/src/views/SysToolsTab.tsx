import React, { useEffect, useState } from 'react';
import { api } from '../api/backend';
import type {
  CaddyDoc,
  CaddySiteBlock,
  CronJob,
  CronTabDoc,
  FirewallRuleInput,
  FirewallStatus,
  HostMeta,
  ServiceKind,
  SupervisorConfFile,
  SupervisorProc,
  ToastLevel,
} from '../types';
import type { ConfirmActionSpec } from '../components/ConfirmActionModal';
import { isSudoRequiredError } from '../components/SudoPasswordModal';
import { Icon, Tile } from '../components/Icons';
import { useI18n, type TKey } from '../i18n';
import { errorText } from '../i18n/errors';

interface Props {
  host: HostMeta;
  onQuickPin: (kind: ServiceKind, target: string, label: string, workdir: string) => void;
  onOpenStreamLog: (title: string, streamId: string) => void;
  onOpenLogText: (title: string, content: string) => void;
  onOpenFileEditor: (hostId: string, path: string, content: string) => void;
  onNeedSudo: (actionDesc: string, retry: () => void | Promise<void>) => void;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}

const CRON_PRESETS: { labelKey: TKey; expr: string }[] = [
  { labelKey: 'sysTools.cron.preset.everyMinute', expr: '* * * * *' },
  { labelKey: 'sysTools.cron.preset.every5Min', expr: '*/5 * * * *' },
  { labelKey: 'sysTools.cron.preset.hourly', expr: '0 * * * *' },
  { labelKey: 'sysTools.cron.preset.daily3', expr: '0 3 * * *' },
  { labelKey: 'sysTools.cron.preset.sunday2', expr: '0 2 * * 0' },
  { labelKey: 'sysTools.cron.preset.reboot', expr: '@reboot' },
];

export const SysToolsTab: React.FC<Props> = ({
  host,
  onQuickPin,
  onOpenStreamLog,
  onOpenLogText,
  onOpenFileEditor,
  onNeedSudo,
  onRequestConfirm,
  onToast,
}) => {
  const { t } = useI18n();
  const [tool, setTool] = useState<'crontab' | 'firewall' | 'supervisor' | 'caddy'>('crontab');
  const [loading, setLoading] = useState(false);

  // Crontab state
  const [cronScope, setCronScope] = useState<'user' | 'root'>('user');
  const [cronDoc, setCronDoc] = useState<CronTabDoc | null>(null);
  const [cronRawMode, setCronRawMode] = useState(false);
  const [cronRawEdit, setCronRawEdit] = useState('');
  const [cronModal, setCronModal] = useState<{ idx: number | null; job: CronJob; nextRuns: string[]; err: string } | null>(null);

  // Firewall state
  const [fw, setFw] = useState<FirewallStatus | null>(null);
  const [fwView, setFwView] = useState<'rules' | 'ports'>('rules');
  const [fwAddOpen, setFwAddOpen] = useState(false);
  const [fwDraft, setFwDraft] = useState<FirewallRuleInput>({
    backend: 'ufw',
    port: '',
    proto: 'tcp',
    action: 'allow',
    from: '',
    comment: '',
  });

  // Supervisor state
  const [supProcs, setSupProcs] = useState<SupervisorProc[]>([]);
  const [supConfs, setSupConfs] = useState<SupervisorConfFile[]>([]);
  const [supErr, setSupErr] = useState('');

  // Caddy state
  const [caddy, setCaddy] = useState<CaddyDoc | null>(null);
  const [caddyMode, setCaddyMode] = useState<'blocks' | 'raw'>('blocks');
  const [caddyRaw, setCaddyRaw] = useState('');
  const [caddyBlocks, setCaddyBlocks] = useState<CaddySiteBlock[]>([]);
  const [caddyTextDrafts, setCaddyTextDrafts] = useState<Record<string, { addr?: string; upstreams?: string }>>({});
  const [caddyMsg, setCaddyMsg] = useState('');

  const handleErr = (err: any, desc: string, retry: () => void | Promise<void>) => {
    if (isSudoRequiredError(err)) {
      onNeedSudo(desc, retry);
      return true;
    }
    return false;
  };

  // --- Loaders ---
  const loadCrontab = async (scope = cronScope) => {
    setLoading(true);
    try {
      const doc = await api.listCrontab(host.id, scope);
      setCronDoc(doc);
      setCronRawEdit(doc.raw);
    } catch (e: any) {
      if (!handleErr(e, t('sysTools.cron.sudo.read', { scope }), () => loadCrontab(scope))) {
        onToast(t('sysTools.cron.loadFailed', { err: errorText(e) }), 'error');
      }
    } finally {
      setLoading(false);
    }
  };

  const loadFirewall = async () => {
    setLoading(true);
    try {
      const st = await api.getFirewallStatus(host.id);
      setFw(st);
      setFwDraft((d) => ({ ...d, backend: st.backend }));
    } catch (e: any) {
      if (!handleErr(e, t('sysTools.fw.sudo.read'), loadFirewall)) {
        onToast(t('sysTools.fw.loadFailed', { err: errorText(e) }), 'error');
      }
    } finally {
      setLoading(false);
    }
  };

  const loadSupervisor = async () => {
    setLoading(true);
    setSupErr('');
    try {
      const [procs, confs] = await Promise.all([
        api.listSupervisorProcs(host.id),
        api.listSupervisorConfs(host.id),
      ]);
      setSupProcs(procs);
      setSupConfs(confs);
    } catch (e: any) {
      if (!handleErr(e, t('sysTools.sup.sudo.read'), loadSupervisor)) {
        setSupErr(errorText(e));
      }
    } finally {
      setLoading(false);
    }
  };

  const loadCaddy = async () => {
    setLoading(true);
    setCaddyMsg('');
    try {
      const doc = await api.detectCaddy(host.id);
      setCaddy(doc);
      setCaddyRaw(doc.raw);
      setCaddyBlocks(doc.blocks);
      setCaddyTextDrafts({});
      setCaddyMode(doc.canStruct && doc.blocks.length > 0 ? 'blocks' : 'raw');
    } catch (e: any) {
      if (!handleErr(e, t('sysTools.caddy.sudo.read'), loadCaddy)) {
        onToast(t('sysTools.caddy.detectFailed', { err: errorText(e) }), 'error');
      }
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (host.isLocal) {
      setFwView('ports');
    }
    if (tool === 'crontab') loadCrontab(cronScope);
    else if (tool === 'firewall') loadFirewall();
    else if (tool === 'supervisor') loadSupervisor();
    else loadCaddy();
  }, [host.id, tool]);

  // --- Crontab Helpers ---
  const saveCronJobs = async (nextJobs: CronJob[]) => {
    if (!cronDoc) return;
    const nextDoc: CronTabDoc = { ...cronDoc, jobs: nextJobs };
    const exec = async () => {
      try {
        await api.saveCrontab(host.id, nextDoc, '');
        onToast(t('sysTools.cron.saved'));
        loadCrontab(cronScope);
      } catch (e: any) {
        if (!handleErr(e, t('sysTools.cron.save'), exec)) {
          onToast(t('sysTools.saveFailed', { err: errorText(e) }), 'error');
        }
      }
    };
    await exec();
  };

  const openCronEditModal = async (idx: number | null) => {
    const job: CronJob =
      idx !== null && cronDoc
        ? { ...cronDoc.jobs[idx] }
        : { id: '', schedule: '0 3 * * *', command: '', comment: '', enabled: true, lineNo: 0 };
    let nextRuns: string[] = [];
    try {
      nextRuns = await api.previewCronNextRuns(job.schedule);
    } catch {}
    setCronModal({ idx, job, nextRuns, err: '' });
  };

  const updateCronModalSchedule = async (expr: string) => {
    if (!cronModal) return;
    const nextJob = { ...cronModal.job, schedule: expr };
    try {
      const nextRuns = await api.previewCronNextRuns(expr);
      setCronModal({ ...cronModal, job: nextJob, nextRuns, err: '' });
    } catch (e: any) {
      setCronModal({ ...cronModal, job: nextJob, nextRuns: [], err: errorText(e) });
    }
  };

  // --- Caddy Helpers ---
  const getCaddyContentToSave = async (): Promise<string> => {
    if (caddyMode === 'raw') return caddyRaw;
    return api.compileCaddyPreview(caddyBlocks);
  };

  return (
    <div className="space-y-4">
      {/* Tool Switcher */}
      <div className="flex flex-wrap items-center gap-2.5">
        <div className="seg">
          <button type="button" className={tool === 'crontab' ? 'on' : ''} onClick={() => setTool('crontab')}>
            {t('sysTools.tool.crontab')}
          </button>
          <button type="button" className={tool === 'firewall' ? 'on' : ''} onClick={() => setTool('firewall')}>
            {host.isLocal ? t('sysTools.tool.ports') : t('sysTools.tool.firewall')}
          </button>
          <button type="button" className={tool === 'supervisor' ? 'on' : ''} onClick={() => setTool('supervisor')}>
            Supervisor
          </button>
          <button type="button" className={tool === 'caddy' ? 'on' : ''} onClick={() => setTool('caddy')}>
            Caddy
          </button>
        </div>

        <button
          type="button"
          className="btn btn-sm btn-icon ml-auto"
          disabled={loading}
          onClick={() => {
            if (tool === 'crontab') loadCrontab(cronScope);
            else if (tool === 'firewall') loadFirewall();
            else if (tool === 'supervisor') loadSupervisor();
            else loadCaddy();
          }}
        >
          <Icon name="refresh" className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
        </button>
      </div>

      {/* ===== 1. CRONTAB ===== */}
      {tool === 'crontab' && (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            <div className="seg">
              <button
                type="button"
                className={cronScope === 'user' ? 'on' : ''}
                onClick={() => {
                  setCronScope('user');
                  loadCrontab('user');
                }}
              >
                {t('sysTools.cron.userScope', { user: host.username })}
              </button>
              <button
                type="button"
                className={cronScope === 'root' ? 'on' : ''}
                onClick={() => {
                  setCronScope('root');
                  loadCrontab('root');
                }}
              >
                root
              </button>
            </div>
            <div className="seg">
              <button type="button" className={!cronRawMode ? 'on' : ''} onClick={() => setCronRawMode(false)}>
                {t('sysTools.cron.listMode')}
              </button>
              <button type="button" className={cronRawMode ? 'on' : ''} onClick={() => setCronRawMode(true)}>
                {t('sysTools.cron.rawMode')}
              </button>
            </div>
            {!cronRawMode && (
              <button type="button" className="btn btn-primary btn-sm ml-auto" onClick={() => openCronEditModal(null)}>
                <Icon name="plus" className="w-3.5 h-3.5" />
                {t('sysTools.cron.add')}
              </button>
            )}
          </div>

          {!cronRawMode ? (
            <div className="panel divide-y hair">
              {!cronDoc || cronDoc.jobs.length === 0 ? (
                <div className="p-10 text-center text-[13px] text-[var(--mut)]">{t('sysTools.cron.empty')}</div>
              ) : (
                cronDoc.jobs.map((job, idx) => (
                  <div
                    key={job.id || idx}
                    className={`px-4 py-3 flex flex-wrap items-center gap-3 row-hover group ${
                      !job.enabled ? 'opacity-55' : ''
                    }`}
                  >
                    <Tile icon="clock" hue={job.enabled ? '#f59e0b' : '#64748b'} sm />
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="pill pill-acc mono">{job.schedule}</span>
                        {job.comment && <span className="text-[13px] font-medium">{job.comment}</span>}
                        {!job.enabled && <span className="pill">{t('sysTools.cron.disabled')}</span>}
                      </div>
                      <div className="mono text-[12px] text-[var(--mut)] mt-1 break-all">{job.command}</div>
                      {job.enabled && job.nextRuns && job.nextRuns.length > 0 && (
                        <div className="text-[11px] text-[var(--mut)] mt-0.5">
                          {t('sysTools.cron.nextRun', { time: job.nextRuns[0] })}
                        </div>
                      )}
                    </div>
                    <div className="flex items-center gap-1.5 shrink-0">
                      <button
                        type="button"
                        className="btn btn-sm"
                        onClick={() => {
                          const next = cronDoc.jobs.map((j, i) => (i === idx ? { ...j, enabled: !j.enabled } : j));
                          saveCronJobs(next);
                        }}
                      >
                        {job.enabled ? t('sysTools.cron.pause') : t('common.enable')}
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm"
                        onClick={async () => {
                          const exec = async () => {
                            try {
                              onToast(t('sysTools.cron.runningNow'));
                              const out = await api.runCronJobNow(host.id, cronScope, cronDoc.envLines, job.command);
                              onOpenLogText(t('sysTools.cron.outputTitle', { name: job.comment || job.schedule }), out || t('sysTools.cron.noOutput'));
                            } catch (e: any) {
                              if (!handleErr(e, t('sysTools.cron.sudo.run'), exec)) {
                                onToast(t('sysTools.cron.runFailed', { err: errorText(e) }), 'error');
                              }
                            }
                          };
                          await exec();
                        }}
                      >
                        {t('sysTools.cron.runNow')}
                      </button>
                      <button type="button" className="btn btn-ghost btn-sm" onClick={() => openCronEditModal(idx)}>
                        {t('common.edit')}
                      </button>
                      <button
                        type="button"
                        className="reveal btn btn-ghost btn-sm btn-icon text-[var(--err)]"
                        onClick={() =>
                          onRequestConfirm({
                            title: t('sysTools.cron.deleteTitle'),
                            description: t('sysTools.cron.deleteDesc', { job: `${job.schedule} ${job.command}` }),
                            confirmLabel: t('common.delete'),
                            risk: 'danger',
                            onConfirm: () => saveCronJobs(cronDoc.jobs.filter((_, i) => i !== idx)),
                          })
                        }
                      >
                        <Icon name="trash" className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </div>
                ))
              )}
            </div>
          ) : (
            <div className="panel p-4 space-y-3">
              <textarea
                className="code w-full p-3.5 rounded-lg border border-white/[.08] outline-none text-[12.5px] leading-relaxed"
                rows={14}
                value={cronRawEdit}
                onChange={(e) => setCronRawEdit(e.target.value)}
              />
              <div className="flex justify-end">
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  onClick={async () => {
                    if (!cronDoc) return;
                    const docPayload: CronTabDoc = { ...cronDoc, useRaw: true };
                    const rawPayload = cronRawEdit;
                    const exec = async () => {
                      try {
                        await api.saveCrontab(host.id, docPayload, rawPayload);
                        onToast(t('sysTools.cron.rawSaved'));
                        loadCrontab(cronScope);
                      } catch (e: any) {
                        if (!handleErr(e, t('sysTools.cron.save'), exec)) {
                          onToast(t('sysTools.saveFailed', { err: errorText(e) }), 'error');
                        }
                      }
                    };
                    await exec();
                  }}
                >
                  {t('sysTools.cron.save')}
                </button>
              </div>
            </div>
          )}
        </div>
      )}

      {/* ===== 2. FIREWALL / LISTENING PORTS ===== */}
      {tool === 'firewall' && fw && (
        <div className="space-y-3">
          {!host.isLocal && (
            <>
              <div className="panel p-4 flex flex-wrap items-center gap-3">
                <Tile icon="shield" hue={fw.enabled ? '#10b981' : '#f59e0b'} />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold text-[14px] uppercase">
                      {fw.backend === 'none' ? t('sysTools.fw.none') : fw.backend}
                    </span>
                    {fw.backend !== 'none' && (
                      <span className={`pill ${fw.enabled ? 'pill-ok' : 'pill-warn'}`}>
                        {fw.enabled ? t('sysTools.fw.on') : t('sysTools.fw.off')}
                      </span>
                    )}
                    {fw.zone && <span className="pill">Zone: {fw.zone}</span>}
                    {fw.defaultIn && <span className="pill">{t('sysTools.fw.defaultIn', { policy: fw.defaultIn })}</span>}
                  </div>
                  <div className="text-[12px] text-[var(--mut)] mt-0.5">
                    {t('sysTools.fw.protectedPorts', { ports: fw.protectedPorts.join(', ') })}
                  </div>
                </div>

                {fw.backend !== 'none' && (
                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      className={`btn btn-sm ${fw.enabled ? '' : 'btn-primary'}`}
                      onClick={() =>
                        onRequestConfirm({
                          title: fw.enabled ? t('sysTools.fw.disable') : t('sysTools.fw.enable'),
                          description: fw.enabled
                            ? t('sysTools.fw.disableDesc', { backend: fw.backend })
                            : t('sysTools.fw.enableDesc', { ports: fw.protectedPorts.join(', ') }),
                          confirmLabel: fw.enabled ? t('sysTools.fw.confirmDisable') : t('sysTools.fw.confirmEnable'),
                          risk: fw.enabled ? 'danger' : 'warning',
                          onConfirm: async () => {
                            const nextEnable = !fw.enabled;
                            const exec = async () => {
                              try {
                                await api.toggleFirewall(host.id, fw.backend, nextEnable);
                                onToast(nextEnable ? t('sysTools.fw.enabled') : t('sysTools.fw.disabled'));
                                loadFirewall();
                              } catch (e: any) {
                                if (!handleErr(e, nextEnable ? t('sysTools.fw.enable') : t('sysTools.fw.disable'), exec)) {
                                  throw e;
                                }
                              }
                            };
                            await exec();
                          },
                        })
                      }
                    >
                      {fw.enabled ? t('sysTools.fw.disable') : t('sysTools.fw.enable')}
                    </button>
                    <button type="button" className="btn btn-primary btn-sm" onClick={() => setFwAddOpen(true)}>
                      <Icon name="plus" className="w-3.5 h-3.5" />
                      {t('sysTools.fw.addRule')}
                    </button>
                  </div>
                )}
              </div>

              <div className="seg">
                <button type="button" className={fwView === 'rules' ? 'on' : ''} onClick={() => setFwView('rules')}>
                  {t('sysTools.fw.rulesTab', { count: fw.rules.length })}
                </button>
                <button type="button" className={fwView === 'ports' ? 'on' : ''} onClick={() => setFwView('ports')}>
                  {t('sysTools.fw.portsTab', { count: fw.listeningPorts.length })}
                </button>
              </div>
            </>
          )}

          {!host.isLocal && fwView === 'rules' ? (
            <div className="panel divide-y hair">
              {fw.rules.length === 0 ? (
                <div className="p-8 text-center text-[13px] text-[var(--mut)]">{t('sysTools.fw.noRules')}</div>
              ) : (
                fw.rules.map((r) => (
                  <div key={`${r.id}-${r.port}-${r.v6}`} className="px-4 py-2.5 flex items-center gap-3 row-hover group">
                    <span className={`pill ${r.action === 'ALLOW' ? 'pill-ok' : 'pill-err'}`}>{r.action}</span>
                    <span className="mono text-[13px] font-medium">
                      {r.port}/{r.proto}
                    </span>
                    {r.v6 && <span className="pill">IPv6</span>}
                    {r.iface && <span className="pill mono">{r.iface}</span>}
                    {r.protected && <span className="pill pill-warn">{t('sysTools.fw.sshProtected')}</span>}
                    <span className="mono text-[12px] text-[var(--mut)]">{t('sysTools.fw.from', { from: r.from })}</span>
                    {r.comment && <span className="text-[12px] text-[var(--mut)]">· {r.comment}</span>}
                    {!r.protected && (
                      <button
                        type="button"
                        className="reveal ml-auto btn btn-ghost btn-sm text-[var(--err)]"
                        onClick={() =>
                          onRequestConfirm({
                            title: t('sysTools.fw.deleteTitle', { rule: `${r.port}/${r.proto}` }),
                            description: t('sysTools.fw.deleteDesc'),
                            confirmLabel: t('common.delete'),
                            risk: 'danger',
                            onConfirm: async () => {
                              const exec = async () => {
                                try {
                                  await api.deleteFirewallRule(host.id, fw.backend, r.id);
                                  onToast(t('sysTools.fw.deleted'));
                                  loadFirewall();
                                } catch (e: any) {
                                  if (!handleErr(e, t('sysTools.fw.sudo.delete'), exec)) {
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
                    )}
                  </div>
                ))
              )}
            </div>
          ) : (
            <div className="panel divide-y hair">
              {fw.listeningPorts.map((lp, idx) => (
                <div key={idx} className="px-4 py-2.5 flex flex-wrap items-center gap-3 row-hover">
                  <span className="pill uppercase mono">{lp.proto}</span>
                  <span className="mono text-[13px] font-medium">
                    {lp.addr}:{lp.port}
                  </span>
                  <span className="mono text-[12px] text-[var(--mut)]">{lp.process || '-'}</span>
                  <span className={`pill ${lp.publicBind ? 'pill-warn' : ''}`}>
                    {lp.publicBind ? (host.isLocal ? t('sysTools.fw.allInterfaces') : t('sysTools.fw.publicBind')) : t('sysTools.fw.localOnly')}
                  </span>
                  {!host.isLocal && (
                    <span className={`pill ${lp.firewallHas ? 'pill-ok' : ''}`}>
                      {lp.firewallHas ? t('sysTools.fw.allowed') : t('sysTools.fw.notAllowed')}
                    </span>
                  )}
                  {fw.backend !== 'none' && !lp.firewallHas && lp.publicBind && (
                    <button
                      type="button"
                      className="btn btn-sm ml-auto"
                      onClick={async () => {
                        const rule: FirewallRuleInput = {
                          backend: fw.backend,
                          port: String(lp.port),
                          proto: lp.proto.startsWith('udp') ? 'udp' : 'tcp',
                          action: 'allow',
                          from: '',
                          comment: lp.process || 'sshpanel',
                        };
                        const exec = async () => {
                          try {
                            await api.addFirewallRule(host.id, rule);
                            onToast(t('sysTools.fw.portAllowed', { port: lp.port }));
                            loadFirewall();
                          } catch (e: any) {
                            if (!handleErr(e, t('sysTools.fw.sudo.allowPort', { port: lp.port }), exec)) {
                              onToast(t('sysTools.fw.allowFailed', { err: errorText(e) }), 'error');
                            }
                          }
                        };
                        await exec();
                      }}
                    >
                      {t('sysTools.fw.allowNow')}
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* ===== 3. SUPERVISOR ===== */}
      {tool === 'supervisor' && (
        <div className="space-y-4">
          {supErr ? (
            <div className="panel p-6 text-center text-[13px] text-[var(--warn)]">{supErr}</div>
          ) : (
            <>
              <div className="flex items-center justify-between">
                <span className="text-[13px] text-[var(--mut)]">{t('sysTools.sup.procs', { count: supProcs.length })}</span>
                <button
                  type="button"
                  className="btn btn-sm"
                  onClick={async () => {
                    const exec = async () => {
                      try {
                        const out = await api.supervisorRereadUpdate(host.id);
                        onToast(out || t('sysTools.sup.rereadDone'));
                        loadSupervisor();
                      } catch (e: any) {
                        if (!handleErr(e, t('sysTools.sup.sudo.reload'), exec)) {
                          onToast(t('sysTools.sup.reloadFailed', { err: errorText(e) }), 'error');
                        }
                      }
                    };
                    await exec();
                  }}
                >
                  <Icon name="refresh" className="w-3.5 h-3.5" />
                  reread &amp; update
                </button>
              </div>

              <div className="panel divide-y hair">
                {supProcs.length === 0 ? (
                  <div className="p-8 text-center text-[13px] text-[var(--mut)]">{t('sysTools.sup.empty')}</div>
                ) : (
                  supProcs.map((p) => (
                    <div key={p.name} className="px-4 py-3 flex flex-wrap items-center gap-3 row-hover group">
                      <Tile icon="cog" hue={p.state === 'RUNNING' ? '#ec4899' : '#64748b'} sm />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <span className="font-medium text-[13.5px] mono">{p.name}</span>
                          <span
                            className={`pill ${
                              p.state === 'RUNNING'
                                ? 'pill-ok'
                                : p.state === 'FATAL'
                                ? 'pill-err'
                                : ''
                            }`}
                          >
                            {p.state}
                          </span>
                        </div>
                        <div className="mono text-[11.5px] text-[var(--mut)] mt-0.5">{p.detail}</div>
                      </div>
                      <div className="flex items-center gap-1.5">
                        {p.state === 'RUNNING' ? (
                          <>
                            <button
                              type="button"
                              className="btn btn-sm"
                              onClick={async () => {
                                const exec = async () => {
                                  try {
                                    await api.controlSupervisorProc(host.id, p.name, 'restart');
                                    onToast(t('sysTools.sup.restarted', { name: p.name }));
                                    loadSupervisor();
                                  } catch (e: any) {
                                    if (!handleErr(e, t('sysTools.sup.sudo.restart', { name: p.name }), exec)) {
                                      onToast(t('sysTools.sup.restartFailed', { err: errorText(e) }), 'error');
                                    }
                                  }
                                };
                                await exec();
                              }}
                            >
                              {t('common.restart')}
                            </button>
                            <button
                              type="button"
                              className="btn btn-sm"
                              onClick={async () => {
                                const exec = async () => {
                                  try {
                                    await api.controlSupervisorProc(host.id, p.name, 'stop');
                                    onToast(t('sysTools.sup.stopped', { name: p.name }));
                                    loadSupervisor();
                                  } catch (e: any) {
                                    if (!handleErr(e, t('sysTools.sup.sudo.stop', { name: p.name }), exec)) {
                                      onToast(t('sysTools.sup.stopFailed', { err: errorText(e) }), 'error');
                                    }
                                  }
                                };
                                await exec();
                              }}
                            >
                              {t('common.stop')}
                            </button>
                          </>
                        ) : (
                          <button
                            type="button"
                            className="btn btn-primary btn-sm"
                            onClick={async () => {
                              const exec = async () => {
                                try {
                                  await api.controlSupervisorProc(host.id, p.name, 'start');
                                  onToast(t('sysTools.sup.started', { name: p.name }));
                                  loadSupervisor();
                                } catch (e: any) {
                                  if (!handleErr(e, t('sysTools.sup.sudo.start', { name: p.name }), exec)) {
                                    onToast(t('sysTools.sup.startFailed', { err: errorText(e) }), 'error');
                                  }
                                }
                              };
                              await exec();
                            }}
                          >
                            {t('common.start')}
                          </button>
                        )}
                        <button
                          type="button"
                          className="btn btn-sm"
                          onClick={async () => {
                            const exec = async () => {
                              try {
                                const sid = await api.startSupervisorLogStream(host.id, p.name, false);
                                onOpenStreamLog(t('sysTools.sup.logTitle', { name: p.name }), sid);
                              } catch (e: any) {
                                if (!handleErr(e, t('sysTools.sup.sudo.log', { name: p.name }), exec)) {
                                  onToast(t('sysTools.sup.logFailed', { err: errorText(e) }), 'error');
                                }
                              }
                            };
                            await exec();
                          }}
                        >
                          {t('sysTools.sup.liveLog')}
                        </button>
                        <button
                          type="button"
                          className="reveal btn btn-ghost btn-sm btn-icon"
                          title={t('sysTools.pinToWorkspace')}
                          onClick={() => onQuickPin('supervisor', p.name, p.name, '/etc/supervisor/conf.d')}
                        >
                          <Icon name="star" className="w-3.5 h-3.5" />
                        </button>
                      </div>
                    </div>
                  ))
                )}
              </div>

              {supConfs.length > 0 && (
                <div className="space-y-2">
                  <div className="text-[12.5px] text-[var(--mut)]">{t('sysTools.sup.confs', { count: supConfs.length })}</div>
                  <div className="panel divide-y hair">
                    {supConfs.map((c) => (
                      <div key={c.path} className="px-4 py-2.5 flex items-center justify-between gap-2 row-hover">
                        <span className="mono text-[12.5px]">{c.path}</span>
                        <button
                          type="button"
                          className="btn btn-sm"
                          onClick={async () => {
                            try {
                              const raw = await api.readTextFile(host.id, c.path);
                              onOpenFileEditor(host.id, c.path, raw);
                            } catch (e: any) {
                              onToast(t('sysTools.readFailed', { err: errorText(e) }), 'error');
                            }
                          }}
                        >
                          {t('sysTools.sup.editConf')}
                        </button>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </>
          )}
        </div>
      )}

      {/* ===== 4. CADDY ===== */}
      {tool === 'caddy' && caddy && (
        <div className="space-y-3">
          {!caddy.installed ? (
            <div className="panel p-8 text-center text-[13px] text-[var(--mut)]">
              {t('sysTools.caddy.notInstalled')}
            </div>
          ) : (
            <>
              <div className="panel p-4 flex flex-wrap items-center gap-3">
                <Tile icon="globe" hue={caddy.running ? '#22c55e' : '#64748b'} />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold text-[14px]">Caddy</span>
                    <span className={`pill ${caddy.running ? 'pill-ok' : ''}`}>
                      {caddy.running ? t('sysTools.caddy.running') : t('sysTools.caddy.stopped')}
                    </span>
                    {caddy.version && <span className="pill mono">{caddy.version}</span>}
                  </div>
                  <div className="mono text-[11.5px] text-[var(--mut)] mt-0.5">{caddy.path}</div>
                </div>

                <div className="flex flex-wrap items-center gap-1.5">
                  <div className="seg">
                    <button
                      type="button"
                      className={caddyMode === 'blocks' ? 'on' : ''}
                      onClick={async () => {
                        if (caddyMode === 'blocks') return;
                        try {
                          const parsed = await api.parseCaddySource(caddy.path, caddyRaw);
                          if (!parsed.canStruct) {
                            onToast(
                              parsed.reason ||
                                t('sysTools.caddy.cannotStruct'), 'warn'
                            );
                            return;
                          }
                          setCaddy((prev) =>
                            prev ? { ...prev, canStruct: parsed.canStruct, reason: parsed.reason, blocks: parsed.blocks } : prev,
                          );
                          setCaddyBlocks(parsed.blocks || []);
                          setCaddyTextDrafts({});
                          setCaddyMode('blocks');
                        } catch (e: any) {
                          onToast(t('sysTools.caddy.parseFailed', { err: errorText(e) }), 'error');
                        }
                      }}
                    >
                      {t('sysTools.caddy.blocksTab', { count: caddyBlocks.length })}
                    </button>
                    <button
                      type="button"
                      className={caddyMode === 'raw' ? 'on' : ''}
                      onClick={async () => {
                        if (caddyMode === 'blocks') {
                          const compiled = await api.compileCaddyPreview(caddyBlocks);
                          setCaddyRaw(compiled);
                        }
                        setCaddyMode('raw');
                      }}
                    >
                      {t('sysTools.caddy.rawTab')}
                    </button>
                  </div>
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={async () => {
                      const exec = async () => {
                        try {
                          const content = await getCaddyContentToSave();
                          const res = await api.validateCaddyfile(host.id, caddy.path, content);
                          setCaddyMsg(res.ok ? '✓ ' + res.output : '✗ ' + res.output);
                        } catch (e: any) {
                          if (!handleErr(e, t('sysTools.caddy.sudo.validate'), exec)) {
                            setCaddyMsg('✗ ' + errorText(e));
                          }
                        }
                      };
                      await exec();
                    }}
                  >
                    {t('sysTools.caddy.validate')}
                  </button>
                  <button
                    type="button"
                    className="btn btn-primary btn-sm"
                    onClick={async () => {
                      const content = await getCaddyContentToSave();
                      const exec = async () => {
                        try {
                          const res = await api.saveAndReloadCaddy(host.id, caddy.path, content, true);
                          setCaddyMsg('✓ ' + res.output);
                          onToast(t('sysTools.caddy.reloaded'));
                          loadCaddy();
                        } catch (e: any) {
                          if (!handleErr(e, t('sysTools.caddy.sudo.saveReload'), exec)) {
                            setCaddyMsg('✗ ' + errorText(e));
                          }
                        }
                      };
                      await exec();
                    }}
                  >
                    {t('sysTools.caddy.saveReload')}
                  </button>
                  <button
                    type="button"
                    className="btn btn-ghost btn-sm btn-icon"
                    title={t('sysTools.pinToWorkspace')}
                    onClick={() => onQuickPin('caddy', caddy.path, 'Caddy Web', '/etc/caddy')}
                  >
                    <Icon name="star" className="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>

              {caddy.reason && (
                <div className="text-[12px] text-[var(--warn)] px-3 py-2 rounded-lg bg-[var(--warn)]/10 border border-[var(--warn)]/25">
                  {caddy.reason}
                </div>
              )}
              {caddyMsg && (
                <div className="text-[12px] mono px-3 py-2 rounded-lg bg-[var(--s2)]">{caddyMsg}</div>
              )}

              {caddyMode === 'blocks' ? (
                <div className="space-y-3">
                  {caddyBlocks.map((blk, idx) => {
                    const draftKey = blk.id || String(idx);
                    const draft = caddyTextDrafts[draftKey];
                    return (
                    <div key={draftKey} className="panel p-4 space-y-2.5">
                      <div className="flex items-center gap-2">
                        <input
                          className="field mono flex-1"
                          value={draft?.addr ?? blk.addresses.join(', ')}
                          onChange={(e) => {
                            const raw = e.target.value;
                            setCaddyTextDrafts((d) => ({ ...d, [draftKey]: { ...d[draftKey], addr: raw } }));
                            setCaddyBlocks((p) =>
                              p.map((b, i) =>
                                i === idx
                                  ? {
                                      ...b,
                                      addresses: raw
                                        .split(',')
                                        .map((s) => s.trim())
                                        .filter(Boolean),
                                    }
                                  : b,
                              ),
                            );
                          }}
                          onBlur={() =>
                            setCaddyTextDrafts((d) => {
                              const cur = d[draftKey];
                              if (!cur) return d;
                              return { ...d, [draftKey]: { ...cur, addr: undefined } };
                            })
                          }
                          placeholder={t('sysTools.caddy.addrPlaceholder')}
                        />
                        <button
                          type="button"
                          className="btn btn-ghost btn-sm btn-icon text-[var(--err)]"
                          onClick={() => setCaddyBlocks((p) => p.filter((_, i) => i !== idx))}
                        >
                          <Icon name="trash" className="w-3.5 h-3.5" />
                        </button>
                      </div>
                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                        <div>
                          <label className="block text-[11.5px] text-[var(--mut)] mb-1">{t('sysTools.caddy.reverseProxy')}</label>
                          <input
                            className="field mono"
                            value={draft?.upstreams ?? (blk.upstreams || []).join(', ')}
                            onChange={(e) => {
                              const raw = e.target.value;
                              setCaddyTextDrafts((d) => ({ ...d, [draftKey]: { ...d[draftKey], upstreams: raw } }));
                              setCaddyBlocks((p) =>
                                p.map((b, i) =>
                                  i === idx
                                    ? {
                                        ...b,
                                        upstreams: raw
                                          .split(',')
                                          .map((s) => s.trim())
                                          .filter(Boolean),
                                      }
                                    : b,
                                ),
                              );
                            }}
                            onBlur={() =>
                              setCaddyTextDrafts((d) => {
                                const cur = d[draftKey];
                                if (!cur) return d;
                                return { ...d, [draftKey]: { ...cur, upstreams: undefined } };
                              })
                            }
                            placeholder="127.0.0.1:8080"
                          />
                        </div>
                        <div>
                          <label className="block text-[11.5px] text-[var(--mut)] mb-1">{t('sysTools.caddy.root')}</label>
                          <input
                            className="field mono"
                            value={blk.root || ''}
                            onChange={(e) =>
                              setCaddyBlocks((p) => p.map((b, i) => (i === idx ? { ...b, root: e.target.value } : b)))
                            }
                            placeholder="* /var/www/site"
                          />
                        </div>
                      </div>
                      <div className="flex items-center gap-4 text-[12px]">
                        <label className="flex items-center gap-1.5">
                          <input
                            type="checkbox"
                            checked={Boolean(blk.fileServer)}
                            onChange={(e) =>
                              setCaddyBlocks((p) =>
                                p.map((b, i) => (i === idx ? { ...b, fileServer: e.target.checked } : b)),
                              )
                            }
                          />
                          {t('sysTools.caddy.fileServer')}
                        </label>
                        <label className="flex items-center gap-1.5">
                          <input
                            type="checkbox"
                            checked={Boolean(blk.encode)}
                            onChange={(e) =>
                              setCaddyBlocks((p) =>
                                p.map((b, i) => (i === idx ? { ...b, encode: e.target.checked ? 'gzip' : '' } : b)),
                              )
                            }
                          />
                          {t('sysTools.caddy.gzip')}
                        </label>
                      </div>
                    </div>
                    );
                  })}
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() =>
                      setCaddyBlocks((p) => [
                        ...p,
                        { id: `new-${Date.now()}`, addresses: ['example.com'], upstreams: ['127.0.0.1:8080'], encode: 'gzip', rawDirectives: [] },
                      ])
                    }
                  >
                    <Icon name="plus" className="w-3.5 h-3.5" />
                    {t('sysTools.caddy.addBlock')}
                  </button>
                </div>
              ) : (
                <textarea
                  className="code w-full p-4 rounded-lg border border-white/[.08] outline-none text-[12.5px] leading-relaxed"
                  rows={16}
                  value={caddyRaw}
                  onChange={(e) => setCaddyRaw(e.target.value)}
                />
              )}
            </>
          )}
        </div>
      )}

      {/* Crontab Add/Edit Modal */}
      {cronModal && cronDoc && (
        <div
          className="fixed inset-0 z-50 overlay flex items-center justify-center p-4"
          onClick={(e) => {
            if (e.target === e.currentTarget) setCronModal(null);
          }}
        >
          <div className="sheet pop-in w-full max-w-[520px] p-5 space-y-3.5">
            <h3 className="text-[15.5px] font-semibold m-0">
              {cronModal.idx === null ? t('sysTools.cron.add') : t('sysTools.cron.editTitle')}
            </h3>
            <div className="space-y-2.5">
              <div>
                <label className="block text-[12px] text-[var(--mut)] mb-1">{t('sysTools.cron.comment')}</label>
                <input
                  className="field"
                  value={cronModal.job.comment}
                  onChange={(e) => setCronModal({ ...cronModal, job: { ...cronModal.job, comment: e.target.value } })}
                  placeholder={t('sysTools.cron.commentPlaceholder')}
                />
              </div>
              <div>
                <label className="block text-[12px] text-[var(--mut)] mb-1">{t('sysTools.cron.schedule')}</label>
                <input
                  className="field mono"
                  value={cronModal.job.schedule}
                  onChange={(e) => updateCronModalSchedule(e.target.value)}
                />
                <div className="flex flex-wrap gap-1.5 mt-1.5">
                  {CRON_PRESETS.map((p) => (
                    <button
                      key={p.expr}
                      type="button"
                      className="chipbtn"
                      onClick={() => updateCronModalSchedule(p.expr)}
                    >
                      {t(p.labelKey)}
                    </button>
                  ))}
                </div>
              </div>
              {cronModal.err ? (
                <div className="text-[12px] text-[var(--err)]">{cronModal.err}</div>
              ) : (
                cronModal.nextRuns.length > 0 && (
                  <div className="text-[11.5px] text-[var(--mut)] bg-[var(--s2)]/70 rounded-lg px-3 py-2 space-y-0.5">
                    <div className="font-medium text-[var(--txt)]">{t('sysTools.cron.next5')}</div>
                    {cronModal.nextRuns.map((run, i) => (
                      <div key={i} className="mono">
                        {i + 1}. {run}
                      </div>
                    ))}
                  </div>
                )
              )}
              <div>
                <label className="block text-[12px] text-[var(--mut)] mb-1">{t('sysTools.cron.command')}</label>
                <textarea
                  className="field mono"
                  rows={3}
                  value={cronModal.job.command}
                  onChange={(e) => setCronModal({ ...cronModal, job: { ...cronModal.job, command: e.target.value } })}
                  placeholder="/usr/local/bin/backup.sh >> /var/log/backup.log 2>&1"
                />
              </div>
            </div>
            <div className="flex justify-end gap-2">
              <button type="button" className="btn btn-sm" onClick={() => setCronModal(null)}>
                {t('common.cancel')}
              </button>
              <button
                type="button"
                className="btn btn-primary btn-sm"
                disabled={Boolean(cronModal.err) || !cronModal.job.command.trim()}
                onClick={async () => {
                  const nextJobs =
                    cronModal.idx === null
                      ? [...cronDoc.jobs, cronModal.job]
                      : cronDoc.jobs.map((j, i) => (i === cronModal.idx ? cronModal.job : j));
                  setCronModal(null);
                  await saveCronJobs(nextJobs);
                }}
              >
                {t('sysTools.cron.saveJob')}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Firewall Add Rule Modal */}
      {fwAddOpen && fw && (
        <div
          className="fixed inset-0 z-50 overlay flex items-center justify-center p-4"
          onClick={(e) => {
            if (e.target === e.currentTarget) setFwAddOpen(false);
          }}
        >
          <div className="sheet pop-in w-full max-w-[440px] p-5 space-y-3.5">
            <h3 className="text-[15.5px] font-semibold m-0">{t('sysTools.fw.addTitle', { backend: fw.backend.toUpperCase() })}</h3>
            <div className="space-y-2.5">
              <div className="grid grid-cols-2 gap-2.5">
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('sysTools.fw.port')}</label>
                  <input
                    className="field mono"
                    value={fwDraft.port}
                    onChange={(e) => setFwDraft({ ...fwDraft, port: e.target.value })}
                    placeholder="8080"
                  />
                </div>
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('sysTools.fw.proto')}</label>
                  <select
                    className="field"
                    value={fwDraft.proto}
                    onChange={(e) => setFwDraft({ ...fwDraft, proto: e.target.value })}
                  >
                    <option value="tcp">TCP</option>
                    <option value="udp">UDP</option>
                    <option value="any">TCP+UDP</option>
                  </select>
                </div>
              </div>
              <div className="grid grid-cols-2 gap-2.5">
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('sysTools.fw.action')}</label>
                  <select
                    className="field"
                    value={fwDraft.action}
                    onChange={(e) => setFwDraft({ ...fwDraft, action: e.target.value })}
                  >
                    <option value="allow">{t('sysTools.fw.allow')}</option>
                    <option value="deny">{t('sysTools.fw.deny')}</option>
                  </select>
                </div>
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('sysTools.fw.source')}</label>
                  <input
                    className="field mono"
                    value={fwDraft.from}
                    onChange={(e) => setFwDraft({ ...fwDraft, from: e.target.value })}
                    placeholder="Anywhere"
                  />
                </div>
              </div>
              <div>
                <label className="block text-[12px] text-[var(--mut)] mb-1">{t('sysTools.fw.comment')}</label>
                <input
                  className="field"
                  value={fwDraft.comment}
                  onChange={(e) => setFwDraft({ ...fwDraft, comment: e.target.value })}
                  placeholder={t('sysTools.optional')}
                />
              </div>
            </div>
            <div className="flex justify-end gap-2">
              <button type="button" className="btn btn-sm" onClick={() => setFwAddOpen(false)}>
                {t('common.cancel')}
              </button>
              <button
                type="button"
                className="btn btn-primary btn-sm"
                disabled={!fwDraft.port.trim()}
                onClick={async () => {
                  const rulePayload: FirewallRuleInput = { ...fwDraft, backend: fw.backend };
                  const exec = async () => {
                    try {
                      await api.addFirewallRule(host.id, rulePayload);
                      setFwAddOpen(false);
                      setFwDraft({ ...fwDraft, port: '', comment: '' });
                      onToast(t('sysTools.fw.added'));
                      loadFirewall();
                    } catch (e: any) {
                      if (!handleErr(e, t('sysTools.fw.sudo.add'), exec)) {
                        onToast(t('sysTools.fw.addFailed', { err: errorText(e) }), 'error');
                      }
                    }
                  };
                  await exec();
                }}
              >
                {t('sysTools.fw.addRule')}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
