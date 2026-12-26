import React, { useEffect, useState } from 'react';
import { api } from '../api/backend';
import type { DBConnMeta, DBEngine, DiscoveredDB, HostMeta, TunnelInfo, ToastLevel } from '../types';
import type { ConfirmActionSpec } from '../components/ConfirmActionModal';
import { Icon, Tile } from '../components/Icons';
import { SQLWorkbench } from '../components/db/SQLWorkbench';
import { RedisWorkbench } from '../components/db/RedisWorkbench';
import { MongoWorkbench } from '../components/db/MongoWorkbench';
import { useI18n } from '../i18n';
import { errorText } from '../i18n/errors';

interface Props {
  host: HostMeta;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}

const ENGINE_META: Record<DBEngine, { label: string; hue: string; defaultPort: number; defaultUser: string }> = {
  mysql: { label: 'MySQL', hue: '#0ea5e9', defaultPort: 3306, defaultUser: 'root' },
  redis: { label: 'Redis', hue: '#ef4444', defaultPort: 6379, defaultUser: '' },
  postgres: { label: 'PostgreSQL', hue: '#6366f1', defaultPort: 5432, defaultUser: 'postgres' },
  mongo: { label: 'MongoDB', hue: '#10b981', defaultPort: 27017, defaultUser: '' },
};

export const DatabaseTab: React.FC<Props> = ({ host, onRequestConfirm, onToast }) => {
  const { t } = useI18n();
  const [conns, setConns] = useState<DBConnMeta[]>([]);
  const [activeId, setActiveId] = useState('');
  const [discovered, setDiscovered] = useState<DiscoveredDB[]>([]);
  const [discovering, setDiscovering] = useState(false);
  const [tunnels, setTunnels] = useState<TunnelInfo[]>([]);
  const [activeConnIds, setActiveConnIds] = useState<string[]>([]);
  const [disconnectedIds, setDisconnectedIds] = useState<Record<string, boolean>>({});

  // Add/Edit Modal
  const [modalOpen, setModalOpen] = useState(false);
  const [draft, setDraft] = useState<DBConnMeta | null>(null);
  const [draftPwd, setDraftPwd] = useState('');
  const [showPwd, setShowPwd] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testMsg, setTestMsg] = useState('');

  const refreshActiveIds = async () => {
    try {
      const ids = await api.listActiveDBConns(host.id);
      setActiveConnIds(ids || []);
    } catch {}
  };

  const loadConns = async () => {
    const [list, tuns, actIds] = await Promise.all([
      api.listDBConns(host.id),
      api.listLocalForwards(host.id),
      api.listActiveDBConns(host.id).catch(() => [] as string[]),
    ]);
    setConns(list);
    setTunnels(tuns);
    setActiveConnIds(actIds || []);
    if (list.length > 0 && !list.some((c) => c.id === activeId)) {
      setActiveId(list[0].id);
    } else if (list.length === 0) {
      setActiveId('');
    }
  };

  useEffect(() => {
    setActiveId('');
    setDiscovered([]);
    setDisconnectedIds({});
    loadConns();
  }, [host.id]);

  useEffect(() => {
    const timer = window.setInterval(refreshActiveIds, 5000);
    return () => window.clearInterval(timer);
  }, [host.id]);

  const runDiscover = async () => {
    setDiscovering(true);
    try {
      const found = await api.discoverHostDBs(host.id);
      setDiscovered(found);
      if (found.length === 0) onToast(t('db.tab.noneDetected'));
    } catch (e: any) {
      onToast(t('db.tab.discoverFailed', { err: errorText(e) }), 'error');
    } finally {
      setDiscovering(false);
    }
  };

  const openNewConn = (preset?: Partial<DBConnMeta>) => {
    const eng = (preset?.engine || 'mysql') as DBEngine;
    const em = ENGINE_META[eng];
    setDraft({
      id: '',
      hostId: host.id,
      engine: eng,
      name: preset?.name || `${em.label} @ ${host.name}`,
      addr: preset?.addr || '127.0.0.1',
      port: preset?.port || em.defaultPort,
      username: preset?.username ?? em.defaultUser,
      defaultDb: preset?.defaultDb || (eng === 'redis' ? '0' : eng === 'postgres' ? 'postgres' : ''),
      source: preset?.source || 'host',
      containerName: preset?.containerName || '',
      tlsMode: '',
    });
    setDraftPwd('');
    setShowPwd(false);
    setTestMsg('');
    setModalOpen(true);
  };

  const openEditConn = (c: DBConnMeta) => {
    setDraft({ ...c });
    setDraftPwd('');
    setShowPwd(false);
    setTestMsg('');
    setModalOpen(true);
  };

  const saveDraft = async () => {
    if (!draft) return;
    try {
      const saved = await api.saveDBConn(draft, draftPwd);
      onToast(t('db.tab.connSaved', { name: saved.name }));
      setModalOpen(false);
      setDisconnectedIds((p) => ({ ...p, [saved.id]: false }));
      await loadConns();
      setActiveId(saved.id);
    } catch (e: any) {
      onToast(t('db.tab.saveFailed', { err: errorText(e) }), 'error');
    }
  };

  const testDraft = async () => {
    if (!draft) return;
    setTesting(true);
    setTestMsg('');
    try {
      const ver = await api.testDBConn(draft, draftPwd);
      setTestMsg(`✓ ${t('db.tab.testOk', { ver })}`);
    } catch (e: any) {
      setTestMsg(`✗ ${errorText(e)}`);
    } finally {
      setTesting(false);
    }
  };

  const deleteConn = (c: DBConnMeta) => {
    onRequestConfirm({
      title: t('db.tab.deleteTitle', { name: c.name }),
      description: t('db.tab.deleteDesc'),
      confirmLabel: t('db.tab.confirmDelete'),
      risk: 'danger',
      onConfirm: async () => {
        await api.deleteDBConn(c.id);
        onToast(t('db.tab.deleted', { name: c.name }));
        await loadConns();
      },
    });
  };

  const startForwardForConn = async (c: DBConnMeta) => {
    try {
      const info = await api.startLocalForward(host.id, c.name, `${c.addr}:${c.port}`, 0);
      setTunnels((p) => [...p, info]);
      navigator.clipboard?.writeText(info.localAddr).catch(() => {});
      onToast(t('db.tab.forwardStarted', { addr: info.localAddr }));
    } catch (e: any) {
      onToast(t('db.tab.forwardFailed', { err: errorText(e) }), 'error');
    }
  };

  const disconnectConn = async (c: DBConnMeta) => {
    try {
      await api.closeDBConn(c.id);
      setDisconnectedIds((p) => ({ ...p, [c.id]: true }));
      setActiveConnIds((p) => p.filter((id) => id !== c.id));
      onToast(t('db.tab.disconnected', { name: c.name }));
    } catch (e: any) {
      onToast(t('db.tab.disconnectFailed', { err: errorText(e) }), 'error');
    }
  };

  const reconnectConn = (c: DBConnMeta) => {
    setDisconnectedIds((p) => ({ ...p, [c.id]: false }));
    window.setTimeout(refreshActiveIds, 800);
  };

  const activeConn = conns.find((c) => c.id === activeId) || null;
  const activeIsConnected = !!(activeConn && activeConnIds.includes(activeConn.id) && !disconnectedIds[activeConn.id]);
  const activeIsManuallyDisconnected = !!(activeConn && disconnectedIds[activeConn.id]);

  return (
    <div className="space-y-4">
      {/* Top Connection Bar */}
      <div className="panel p-3.5 space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <div className="flex flex-wrap items-center gap-1.5 flex-1 min-w-0">
            {conns.map((c) => {
              const em = ENGINE_META[c.engine];
              const isAct = c.id === activeId;
              const isConnected = activeConnIds.includes(c.id) && !disconnectedIds[c.id];
              return (
                <div
                  key={c.id}
                  onClick={() => {
                    setActiveId(c.id);
                    if (disconnectedIds[c.id]) {
                      setDisconnectedIds((p) => ({ ...p, [c.id]: false }));
                    }
                    window.setTimeout(refreshActiveIds, 800);
                  }}
                  className={`px-3 py-1.5 rounded-lg border flex items-center gap-2 cursor-pointer transition-colors ${
                    isAct
                      ? 'bg-[var(--acc-s)] border-[var(--acc)]/40 text-[var(--txt)]'
                      : 'border-transparent bg-[var(--s2)]/60 hover:bg-[var(--s2)] text-[var(--mut)]'
                  }`}
                >
                  <Tile icon="db" hue={em.hue} sm />
                  <div className="leading-tight">
                    <div className="text-[12.5px] font-medium text-[var(--txt)] flex items-center gap-1.5">
                      <span>{c.name}</span>
                      <span
                        className={`dot dot-still ${isConnected ? 'dot-ok' : 'dot-off'}`}
                        title={isConnected ? t('db.tab.keptAlive') : t('db.tab.notConnected')}
                      />
                    </div>
                    <div className="mono text-[10.5px] text-[var(--mut)]">
                      {em.label} · {c.addr}:{c.port}
                    </div>
                  </div>
                </div>
              );
            })}
            {conns.length === 0 && (
              <span className="text-[13px] text-[var(--mut)]">
                {t('db.tab.emptyHint')}
              </span>
            )}
          </div>

          <div className="flex items-center gap-1.5 shrink-0">
            <button type="button" className="btn btn-sm" onClick={runDiscover} disabled={discovering}>
              <Icon name="sparkles" className="w-3.5 h-3.5" />
              {discovering ? t('db.tab.discovering') : t('db.tab.discover')}
            </button>
            <button type="button" className="btn btn-primary btn-sm" onClick={() => openNewConn()}>
              <Icon name="plus" className="w-3.5 h-3.5" />
              {t('db.tab.addConn')}
            </button>
          </div>
        </div>

        {/* Active connection quick actions & local tunnels */}
        {activeConn && (
          <div className="pt-2 border-t hair flex flex-wrap items-center gap-2 text-[12px]">
            <span className="mono text-[var(--mut)] flex items-center gap-2">
              <span className={`dot dot-still ${activeIsConnected ? 'dot-ok' : 'dot-off'}`} />
              <span>
                {host.isLocal ? t('db.tab.directLocal') : t('db.tab.directSsh')} {activeConn.addr}:{activeConn.port}
                {activeConn.source === 'docker' && activeConn.containerName
                  ? t('db.tab.containerSuffix', { name: activeConn.containerName })
                  : ''}
              </span>
              <span className="text-[11px] opacity-75">{t('db.tab.idleRelease')}</span>
            </span>
            <div className="ml-auto flex flex-wrap items-center gap-1.5">
              {activeIsManuallyDisconnected ? (
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  onClick={() => reconnectConn(activeConn)}
                >
                  <Icon name="refresh" className="w-3.5 h-3.5" />
                  {t('db.tab.reconnect')}
                </button>
              ) : (
                <button
                  type="button"
                  className="btn btn-sm text-[var(--warn)]"
                  onClick={() => disconnectConn(activeConn)}
                  title={host.isLocal ? t('db.tab.disconnectTipLocal') : t('db.tab.disconnectTipSsh')}
                >
                  <Icon name="stop" className="w-3.5 h-3.5" />
                  {t('db.tab.disconnect')}
                </button>
              )}
              {!host.isLocal && (
                <button type="button" className="btn btn-sm" onClick={() => startForwardForConn(activeConn)}>
                  <Icon name="link" className="w-3.5 h-3.5" />
                  {t('db.tab.forwardLocal')}
                </button>
              )}
              <button type="button" className="btn btn-sm" onClick={() => openEditConn(activeConn)}>
                <Icon name="edit" className="w-3.5 h-3.5" />
                {t('common.edit')}
              </button>
              <button
                type="button"
                className="btn btn-sm text-[var(--err)]"
                onClick={() => deleteConn(activeConn)}
              >
                <Icon name="trash" className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
        )}

        {/* Active local tunnels bar */}
        {tunnels.length > 0 && (
          <div className="pt-2 border-t hair flex flex-wrap items-center gap-2 text-[12px]">
            <span className="text-[var(--mut)]">{t('db.tab.activeForwards')}</span>
            {tunnels.map((tun) => (
              <span key={tun.id} className="pill pill-acc mono gap-1.5">
                {tun.label}: {tun.localAddr} → {tun.remoteAddr}
                <button
                  type="button"
                  className="hover:underline cursor-pointer"
                  onClick={() => {
                    navigator.clipboard?.writeText(tun.localAddr);
                    onToast(t('db.tab.copiedAddr', { addr: tun.localAddr }));
                  }}
                >
                  {t('common.copy')}
                </button>
                <button
                  type="button"
                  className="text-[var(--err)] cursor-pointer"
                  onClick={async () => {
                    await api.stopLocalForward(tun.id);
                    setTunnels((p) => p.filter((x) => x.id !== tun.id));
                  }}
                >
                  ×
                </button>
              </span>
            ))}
          </div>
        )}
      </div>

      {/* Auto-Discovered DBs */}
      {discovered.length > 0 && (
        <div className="panel p-4 space-y-2.5">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-medium">{t('db.tab.discovered', { count: discovered.length })}</span>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setDiscovered([])}>
              {t('db.tab.collapse')}
            </button>
          </div>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-2.5">
            {discovered.map((d, idx) => {
              const em = ENGINE_META[d.engine];
              return (
                <div key={idx} className="p-3 rounded-lg bg-[var(--s2)]/60 border hair flex items-center gap-3">
                  <Tile icon="db" hue={em.hue} sm />
                  <div className="min-w-0 flex-1">
                    <div className="text-[13px] font-medium truncate">{d.name}</div>
                    <div className="mono text-[11.5px] text-[var(--mut)] truncate">
                      {d.addr}:{d.port} · {d.detail}
                    </div>
                  </div>
                  <button
                    type="button"
                    className="btn btn-sm btn-primary shrink-0"
                    onClick={() =>
                      openNewConn({
                        engine: d.engine,
                        name: d.name,
                        addr: d.addr,
                        port: d.port,
                        source: d.source,
                        containerName: d.containerName,
                      })
                    }
                  >
                    {d.alreadySaved ? t('db.tab.addAgain') : t('db.tab.configure')}
                  </button>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* Active Engine Workbench */}
      {activeConn && activeIsManuallyDisconnected && (
        <div className="panel p-8 text-center space-y-3">
          <div className="text-[14px] font-medium">{t('db.tab.disconnectedTitle', { name: activeConn.name })}</div>
          <div className="text-[12.5px] text-[var(--mut)]">
            {t('db.tab.disconnectedDesc')}
          </div>
          <div>
            <button type="button" className="btn btn-primary btn-sm" onClick={() => reconnectConn(activeConn)}>
              <Icon name="refresh" className="w-3.5 h-3.5" />
              {t('db.tab.reconnect')}
            </button>
          </div>
        </div>
      )}
      {activeConn && !activeIsManuallyDisconnected && (
        <>
          {(activeConn.engine === 'mysql' || activeConn.engine === 'postgres') && (
            <SQLWorkbench conn={activeConn} onRequestConfirm={onRequestConfirm} onToast={onToast} />
          )}
          {activeConn.engine === 'redis' && (
            <RedisWorkbench conn={activeConn} onRequestConfirm={onRequestConfirm} onToast={onToast} />
          )}
          {activeConn.engine === 'mongo' && (
            <MongoWorkbench conn={activeConn} onRequestConfirm={onRequestConfirm} onToast={onToast} />
          )}
        </>
      )}

      {/* Add / Edit Connection Modal */}
      {modalOpen && draft && (
        <div
          className="fixed inset-0 z-50 overlay flex items-center justify-center p-4"
          onClick={(e) => {
            if (e.target === e.currentTarget) setModalOpen(false);
          }}
        >
          <div className="sheet pop-in w-full max-w-[480px] p-5 space-y-3.5">
            <div className="flex items-center justify-between">
              <h3 className="text-[15.5px] font-semibold m-0">
                {draft.id ? t('db.tab.editTitle') : t('db.tab.newTitle')}
              </h3>
              <button type="button" className="btn btn-ghost btn-sm btn-icon" onClick={() => setModalOpen(false)}>
                <Icon name="x" className="w-4 h-4" />
              </button>
            </div>

            <div className="space-y-2.5">
              <div className="grid grid-cols-2 gap-2.5">
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.tab.engine')}</label>
                  <select
                    className="field"
                    value={draft.engine}
                    disabled={Boolean(draft.id)}
                    onChange={(e) => {
                      const eng = e.target.value as DBEngine;
                      const em = ENGINE_META[eng];
                      setDraft({
                        ...draft,
                        engine: eng,
                        port: em.defaultPort,
                        username: em.defaultUser,
                        defaultDb: eng === 'redis' ? '0' : eng === 'postgres' ? 'postgres' : '',
                      });
                    }}
                  >
                    <option value="mysql">MySQL / MariaDB</option>
                    <option value="redis">Redis</option>
                    <option value="postgres">PostgreSQL</option>
                    <option value="mongo">MongoDB</option>
                  </select>
                </div>
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.tab.displayName')}</label>
                  <input
                    className="field"
                    value={draft.name}
                    onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                  />
                </div>
              </div>

              <div className="grid grid-cols-[1fr_100px] gap-2.5">
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">
                    {host.isLocal ? t('db.tab.addrLocal') : t('db.tab.addrRemote')}
                  </label>
                  <input
                    className="field mono"
                    value={draft.addr}
                    onChange={(e) => setDraft({ ...draft, addr: e.target.value })}
                    placeholder="127.0.0.1"
                  />
                </div>
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.tab.port')}</label>
                  <input
                    type="number"
                    className="field mono num"
                    value={draft.port}
                    onChange={(e) => setDraft({ ...draft, port: Number(e.target.value) || 0 })}
                  />
                </div>
              </div>

              <div className="grid grid-cols-2 gap-2.5">
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.tab.username')}</label>
                  <input
                    className="field mono"
                    value={draft.username}
                    onChange={(e) => setDraft({ ...draft, username: e.target.value })}
                  />
                </div>
                <div>
                  <label className="flex items-center justify-between text-[12px] text-[var(--mut)] mb-1">
                    <span>{draft.id ? t('db.tab.passwordKeep') : t('db.tab.passwordNone')}</span>
                    {draft.id && (
                      <button
                        type="button"
                        className="text-[11px] text-[var(--err)] hover:underline cursor-pointer"
                        onClick={async () => {
                          try {
                            await api.clearDBConnPassword(draft.id);
                            setDraftPwd('');
                            onToast(t('db.tab.pwdCleared'));
                          } catch (e: any) {
                            onToast(t('db.tab.pwdClearFailed', { err: errorText(e) }), 'error');
                          }
                        }}
                      >
                        {t('db.tab.clearPwd')}
                      </button>
                    )}
                  </label>
                  <div className="relative">
                    <input
                      type={showPwd ? 'text' : 'password'}
                      autoComplete="new-password"
                      className="field pr-9"
                      value={draftPwd}
                      onChange={(e) => setDraftPwd(e.target.value)}
                      placeholder={draft.id ? '••••••••' : t('db.tab.pwdPlaceholder')}
                    />
                    <button
                      type="button"
                      onClick={() => setShowPwd((v) => !v)}
                      className="absolute right-2 top-1/2 -translate-y-1/2 text-[var(--mut)] hover:text-[var(--txt)] p-1 cursor-pointer"
                      title={showPwd ? t('db.tab.hidePwd') : t('db.tab.showPwd')}
                    >
                      <Icon name={showPwd ? 'eyeOff' : 'eye'} className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>
              </div>

              <div className="grid grid-cols-3 gap-2.5">
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">
                    {draft.engine === 'redis' ? t('db.tab.defaultRedisDb') : t('db.tab.defaultDb')}
                  </label>
                  <input
                    className="field mono"
                    value={draft.defaultDb}
                    onChange={(e) => setDraft({ ...draft, defaultDb: e.target.value })}
                  />
                </div>
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.tab.tls')}</label>
                  <select
                    className="field"
                    value={draft.tlsMode || ''}
                    onChange={(e) =>
                      setDraft({ ...draft, tlsMode: e.target.value as '' | 'skip-verify' | 'required' })
                    }
                  >
                    <option value="">{t('db.tab.tlsOff')}</option>
                    <option value="skip-verify">{t('db.tab.tlsSkip')}</option>
                    <option value="required">{t('db.tab.tlsStrict')}</option>
                  </select>
                </div>
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.tab.backupVia')}</label>
                  <select
                    className="field"
                    value={draft.source}
                    onChange={(e) => setDraft({ ...draft, source: e.target.value as 'host' | 'docker' })}
                  >
                    <option value="host">{t('db.tab.backupHost')}</option>
                    <option value="docker">{t('db.tab.backupDocker')}</option>
                  </select>
                </div>
              </div>

              {draft.source === 'docker' && (
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.tab.containerName')}</label>
                  <input
                    className="field mono"
                    value={draft.containerName || ''}
                    onChange={(e) => setDraft({ ...draft, containerName: e.target.value })}
                    placeholder={t('db.tab.containerPh')}
                  />
                </div>
              )}

              {testMsg && (
                <div
                  className={`text-[12px] px-3 py-2 rounded-lg border ${
                    testMsg.startsWith('✓')
                      ? 'text-[var(--ok)] bg-[var(--ok)]/10 border-[var(--ok)]/25'
                      : 'text-[var(--err)] bg-[var(--err)]/10 border-[var(--err)]/25'
                  }`}
                >
                  {testMsg}
                </div>
              )}
            </div>

            <div className="flex items-center justify-between pt-1">
              <button type="button" className="btn btn-sm" disabled={testing} onClick={testDraft}>
                {testing ? t('db.tab.testing') : t('db.tab.test')}
              </button>
              <div className="flex items-center gap-2">
                <button type="button" className="btn btn-sm" onClick={() => setModalOpen(false)}>
                  {t('common.cancel')}
                </button>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  disabled={!draft.name.trim() || !draft.addr.trim()}
                  onClick={saveDraft}
                >
                  {t('db.tab.saveConn')}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
