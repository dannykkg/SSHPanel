import React, { useEffect, useState } from 'react';
import { IS_MAC, IS_WINDOWS } from '../utils/platform';
import { api } from '../api/backend';
import type { AgentLog, HostMeta, SpStatus, ToastLevel } from '../types';
import { Icon, Tile } from '../components/Icons';
import { useI18n } from '../i18n';
import { errorText } from '../i18n/errors';

interface Props {
  enabled: boolean;
  hosts: HostMeta[];
  logs: AgentLog[];
  approvedHostIds: string[];
  onToggleGlobal: (v: boolean) => void;
  onToggleHost: (hostId: string, v: boolean) => void;
  onRevokeApproval: (hostId: string) => void;
  onSimulate: (alias: string) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}

export const AgentVaultView: React.FC<Props> = ({
  enabled,
  hosts,
  logs,
  approvedHostIds,
  onToggleGlobal,
  onToggleHost,
  onRevokeApproval,
  onSimulate,
  onToast,
}) => {
  const { t } = useI18n();
  const [installing, setInstalling] = useState(false);
  const [promptMode, setPromptMode] = useState<'full' | 'brief'>('full');

  const remoteHosts = hosts.filter((h) => !h.isLocal);
  const allowedHosts = remoteHosts.filter((h) => h.allowAgent);
  const sampleAlias = allowedHosts[0]?.alias || remoteHosts[0]?.alias || 'aliyun-main';

  const briefPrompt = t('agent.prompt.brief');

  const hostLines =
    allowedHosts.length > 0
      ? allowedHosts
          .map((h) => {
            const auth = h.authType === 'ssh_key' ? t('agent.prompt.hostAuthKey') : t('agent.prompt.hostAuthBuiltin');
            const net = IS_MAC && h.bypassTun ? t('agent.prompt.hostBypassTun') : t('agent.prompt.hostSysRoute');
            const fp = h.hostKeyPub ? '' : t('agent.prompt.hostFpPending');
            return t('agent.prompt.hostLine', { alias: h.alias, name: h.name, auth, net, fp });
          })
          .join('\n')
      : t('agent.prompt.noHosts');

  const fullPrompt = t('agent.prompt.full', { hosts: hostLines });

  const activePrompt = promptMode === 'full' ? fullPrompt : briefPrompt;

  const copyPrompt = (mode: 'full' | 'brief') => {
    const text = mode === 'full' ? fullPrompt : briefPrompt;
    navigator.clipboard?.writeText(text).catch(() => {});
    onToast(mode === 'full' ? t('agent.copiedFull') : t('agent.copiedBrief'));
  };

  const [spStatus, setSpStatus] = useState<SpStatus | null>(null);
  const refreshSp = () => api.getSpStatus().then(setSpStatus).catch(() => {});
  useEffect(() => {
    refreshSp();
  }, []);

  const installSp = async () => {
    setInstalling(true);
    try {
      const dst = await api.installSpCliSymlink();
      onToast(IS_WINDOWS ? t('agent.sp.installedWin', { dst }) : t('agent.quick.installed', { dst }));
      refreshSp();
    } catch (err: any) {
      onToast(t('agent.quick.installFailed', { err: errorText(err) }), 'error');
    } finally {
      setInstalling(false);
    }
  };

  return (
    <div className="@container max-w-[1720px] mx-auto px-8 py-8 space-y-5 fade-in">
      {/* Page header: title, one-line summary, the master switch */}
      <section className="flex flex-wrap items-center justify-between gap-4">
        <div className="min-w-0">
          <h1 className="text-[22px] font-semibold tracking-tight m-0 flex items-center gap-2.5 flex-wrap">
            {t('agent.title')}
            <span className="pill pill-acc">
              <Icon name="sparkles" className="w-3.5 h-3.5" />
              {t('agent.vaultOnly')}
            </span>
          </h1>
          <p className="mt-1.5 text-[13px] text-[var(--mut)] m-0 max-w-[72ch] leading-relaxed">
            {t('agent.summary')}
          </p>
        </div>
        <label className="flex items-center gap-4 pl-4 pr-3 py-2.5 rounded-[14px] bg-[var(--card)] border hair cursor-pointer">
          <div>
            <div className="text-[14px] font-semibold">{enabled ? t('agent.apiOn') : t('agent.apiOff')}</div>
            <div className="text-[12px] text-[var(--mut)] mt-0.5">{t('agent.autoDisconnect')}</div>
          </div>
          <input
            type="checkbox"
            className="swc"
            checked={enabled}
            onChange={(e) => onToggleGlobal(e.target.checked)}
          />
        </label>
      </section>

      <div className="grid grid-cols-1 @5xl:grid-cols-[minmax(0,1fr)_420px] gap-5 items-start">
        {/* Main column: what you check and change often */}
        <div className="space-y-5 min-w-0">
          {/* Host Authorization Matrix */}
          <section className="panel overflow-hidden">
            <div className="px-5 h-12 flex items-center justify-between border-b hair">
              <span className="text-[14px] font-semibold">{t('agent.hosts.title')}</span>
              <span className="text-[12px] text-[var(--mut)]">
                {t('agent.hosts.allowedCount', { allowed: allowedHosts.length, total: remoteHosts.length })}
              </span>
            </div>
            <div className="divide">
              {remoteHosts.length === 0 ? (
                <div className="py-10 text-center text-[13px] text-[var(--mut)]">{t('agent.hosts.empty')}</div>
              ) : (
                remoteHosts.map((h) => (
                  <div key={h.id} className="group row-hover flex items-center gap-4 px-5 py-3.5">
                    <Tile icon="server" hue={h.hue} sm />
                    <div className="flex-1 min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-[13.5px] font-medium truncate">{h.name}</span>
                        {approvedHostIds.includes(h.id) && (
                          <span className="pill pill-ok" title={t('agent.hosts.approvedTip')}>
                            {t('agent.hosts.approved')}
                          </span>
                        )}
                        {!h.hostKeyPub && (
                          <span className="pill pill-warn" title={t('agent.hosts.fpPendingTip')}>
                            {t('agent.hosts.fpPending')}
                          </span>
                        )}
                      </div>
                      <div className="flex items-center gap-2 mt-0.5 text-[12px] text-[var(--mut)]">
                        <span className="mono">sp ssh {h.alias}</span>
                        <span className="opacity-40">·</span>
                        <span>{h.authType === 'ssh_key' ? t('agent.hosts.authKey') : t('agent.hosts.authBuiltin')}</span>
                        {IS_MAC && h.bypassTun && (
                          <>
                            <span className="opacity-40">·</span>
                            <span>{t('agent.hosts.bypassTun')}</span>
                          </>
                        )}
                      </div>
                    </div>
                    {approvedHostIds.includes(h.id) && (
                      <button
                        onClick={() => onRevokeApproval(h.id)}
                        className="btn btn-ghost btn-sm text-[var(--mut)]"
                        title={t('agent.hosts.revokeTip')}
                      >
                        <span>{t('agent.hosts.revoke')}</span>
                      </button>
                    )}
                    <button
                      onClick={() => onSimulate(h.alias)}
                      className="btn btn-ghost btn-sm reveal"
                    >
                      <Icon name="play" className="w-3.5 h-3.5" />
                      <span>{t('agent.hosts.test')}</span>
                    </button>
                    <input
                      type="checkbox"
                      className="swc"
                      checked={h.allowAgent}
                      onChange={(e) => onToggleHost(h.id, e.target.checked)}
                    />
                  </div>
                ))
              )}
            </div>
          </section>

          {/* Recent Auth Logs */}
          <section className="panel overflow-hidden">
            <div className="px-5 h-12 flex items-center border-b hair">
              <span className="text-[14px] font-semibold">{t('agent.logs.title')}</span>
            </div>
            <div className="divide">
              {logs.length === 0 ? (
                <div className="py-10 text-center text-[13px] text-[var(--mut)]">
                  {t('agent.logs.empty')}
                </div>
              ) : (
                logs.map((l) => (
                  <div key={l.id} className="flex items-center gap-4 px-5 py-3">
                    <span className={`dot ${l.ok ? 'dot-ok dot-still' : 'dot-err'}`} />
                    <div className="flex-1 min-w-0">
                      <div className="mono text-[12.5px] truncate">{l.cmd}</div>
                      <div className="text-[12px] text-[var(--mut)] mt-0.5">{l.mech}</div>
                    </div>
                    <span className={`pill ${l.ok ? 'pill-ok' : 'pill-err'}`}>
                      {l.ok ? t('agent.logs.allowed') : t('agent.logs.blocked')}
                    </span>
                    <span className="text-[12px] text-[var(--mut)] num w-16 text-right">{l.time}</span>
                  </div>
                ))
              )}
            </div>
          </section>
        </div>

        {/* Side column: setup and reference; shown first when the page is a single column */}
        <div className="space-y-5 min-w-0 order-first @5xl:order-none">
          <section className="panel overflow-hidden">
            <div className="px-5 h-12 flex items-center border-b hair">
              <span className="text-[14px] font-semibold">{t('agent.quick.title')}</span>
            </div>
            <div className="p-4 space-y-3">
              <div className="code px-4 py-3 flex items-center gap-3">
                <span className="c-com">$</span>
                <span className="flex-1 truncate selectable">
                  <span className="c-key">sp</span> ssh {sampleAlias}{' '}
                  <span className="c-str">&quot;pm2 status&quot;</span>
                </span>
              </div>
              {spStatus && (
                <div className={`rounded-xl px-3 py-2 text-[12px] ${spStatus.installed ? 'bn-ok' : 'bn-warn'}`}>
                  {spStatus.installed
                    ? spStatus.pathPending
                      ? t('agent.sp.pathPending', { path: spStatus.onPath || '' })
                      : t('agent.sp.ok', { path: spStatus.onPath || '' })
                    : spStatus.onPath
                      ? t('agent.sp.other', { path: spStatus.onPath })
                      : spStatus.bundled
                        ? t('agent.sp.notInstalled')
                        : t('agent.sp.noBinary')}
                  <div className="mt-1 opacity-80">{t('agent.sp.check')}</div>
                </div>
              )}
              <div className="flex flex-wrap items-center gap-1.5">
                <button onClick={installSp} disabled={installing} className="btn btn-secondary btn-sm">
                  <Icon name="terminal" className="w-3.5 h-3.5" />
                  {installing ? t('agent.quick.installing') : t('agent.quick.install')}
                </button>
                <button
                  onClick={() => copyPrompt('brief')}
                  className="btn btn-ghost btn-sm"
                  title={t('agent.quick.copyBriefTip')}
                >
                  <Icon name="bot" className="w-3.5 h-3.5" />
                  {t('agent.quick.copyBrief')}
                </button>
                <button
                  onClick={() => copyPrompt('full')}
                  className="btn btn-ghost btn-sm"
                  title={t('agent.quick.copyFullTip')}
                >
                  <Icon name="copy" className="w-3.5 h-3.5" />
                  {t('agent.quick.copyFull')}
                </button>
              </div>
            </div>
          </section>

          {/* AI Prompt Preview & Copy Card */}
          <section className="panel overflow-hidden">
            <div className="px-5 py-3 flex flex-wrap items-center justify-between gap-2 border-b hair">
              <div className="min-w-0">
                <div className="text-[14px] font-semibold">{t('agent.prompt.cardTitle')}</div>
                <div className="text-[12px] text-[var(--mut)] mt-0.5">{t('agent.prompt.cardSub')}</div>
              </div>
              <button onClick={() => copyPrompt(promptMode)} className="btn btn-secondary btn-sm">
                <Icon name="copy" className="w-3.5 h-3.5" />
                <span>{t('common.copy')}</span>
              </button>
            </div>
            <div className="p-4 space-y-3">
              <div className="seg">
                <button className={promptMode === 'full' ? 'on' : ''} onClick={() => setPromptMode('full')}>
                  {t('agent.prompt.modeFull')}
                </button>
                <button className={promptMode === 'brief' ? 'on' : ''} onClick={() => setPromptMode('brief')}>
                  {t('agent.prompt.modeBrief')}
                </button>
              </div>
              <pre className="code p-3.5 m-0 whitespace-pre-wrap break-words selectable max-h-[300px] overflow-auto">
                {activePrompt}
              </pre>
            </div>
          </section>

          {/* Security mechanisms */}
          <section className="panel overflow-hidden">
            <div className="px-5 h-12 flex items-center border-b hair">
              <span className="text-[14px] font-semibold">{t('agent.sec.title')}</span>
            </div>
            <div className="divide">
              {[
                ['key', '#7c6cff', t('agent.sec.keyTitle'), t('agent.sec.keyDesc')],
                ['shield', '#10b981', t('agent.sec.pwdTitle'), t('agent.sec.pwdDesc')],
                ['zap', '#f59e0b', t('agent.sec.cfgTitle'), t('agent.sec.cfgDesc')],
              ].map(([ic, hue, title, d]) => (
                <div key={ic} className="flex gap-3 px-5 py-3.5">
                  <Tile icon={ic} hue={hue} sm />
                  <div className="min-w-0">
                    <div className="text-[13.5px] font-semibold">{title}</div>
                    <div className="text-[12.5px] text-[var(--mut)] mt-0.5 leading-relaxed">{d}</div>
                  </div>
                </div>
              ))}
            </div>
          </section>
        </div>
      </div>
    </div>
  );
};
