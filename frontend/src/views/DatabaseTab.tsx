import React, { useEffect, useState } from 'react';
import { api } from '../api/backend';
import type { DBConnMeta, DBEngine, DiscoveredDB, HostMeta, TunnelInfo } from '../types';
import type { ConfirmActionSpec } from '../components/ConfirmActionModal';
import { Icon, Tile } from '../components/Icons';
import { SQLWorkbench } from '../components/db/SQLWorkbench';
import { RedisWorkbench } from '../components/db/RedisWorkbench';
import { MongoWorkbench } from '../components/db/MongoWorkbench';

interface Props {
  host: HostMeta;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
  onToast: (msg: string) => void;
}

const ENGINE_META: Record<DBEngine, { label: string; hue: string; defaultPort: number; defaultUser: string }> = {
  mysql: { label: 'MySQL', hue: '#0ea5e9', defaultPort: 3306, defaultUser: 'root' },
  redis: { label: 'Redis', hue: '#ef4444', defaultPort: 6379, defaultUser: '' },
  postgres: { label: 'PostgreSQL', hue: '#6366f1', defaultPort: 5432, defaultUser: 'postgres' },
  mongo: { label: 'MongoDB', hue: '#10b981', defaultPort: 27017, defaultUser: '' },
};

export const DatabaseTab: React.FC<Props> = ({ host, onRequestConfirm, onToast }) => {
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
      if (found.length === 0) onToast('未在当前主机检测到常见数据库监听端口');
    } catch (e: any) {
      onToast(`自动探测失败：${e?.message || e}`);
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
      onToast(`已保存数据库连接 ${saved.name}`);
      setModalOpen(false);
      setDisconnectedIds((p) => ({ ...p, [saved.id]: false }));
      await loadConns();
      setActiveId(saved.id);
    } catch (e: any) {
      onToast(`保存失败：${e?.message || e}`);
    }
  };

  const testDraft = async () => {
    if (!draft) return;
    setTesting(true);
    setTestMsg('');
    try {
      const ver = await api.testDBConn(draft, draftPwd);
      setTestMsg(`✓ 连接成功：${ver}`);
    } catch (e: any) {
      setTestMsg(`✗ ${e?.message || e}`);
    } finally {
      setTesting(false);
    }
  };

  const deleteConn = (c: DBConnMeta) => {
    onRequestConfirm({
      title: `删除数据库连接 ${c.name}`,
      description: '仅删除本地保存的连接配置与密码，不会影响远程数据库。',
      confirmLabel: '确认删除',
      risk: 'danger',
      onConfirm: async () => {
        await api.deleteDBConn(c.id);
        onToast(`已删除 ${c.name}`);
        await loadConns();
      },
    });
  };

  const startForwardForConn = async (c: DBConnMeta) => {
    try {
      const info = await api.startLocalForward(host.id, c.name, `${c.addr}:${c.port}`, 0);
      setTunnels((p) => [...p, info]);
      navigator.clipboard?.writeText(info.localAddr).catch(() => {});
      onToast(`已开启本地端口转发 ${info.localAddr}（已复制，可在 DataGrip / Navicat 直接连接）`);
    } catch (e: any) {
      onToast(`开启转发失败：${e?.message || e}`);
    }
  };

  const disconnectConn = async (c: DBConnMeta) => {
    try {
      await api.closeDBConn(c.id);
      setDisconnectedIds((p) => ({ ...p, [c.id]: true }));
      setActiveConnIds((p) => p.filter((id) => id !== c.id));
      onToast(`已断开「${c.name}」的数据库连接，底层资源已释放`);
    } catch (e: any) {
      onToast(`断开失败：${e?.message || e}`);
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
                        title={isConnected ? '已保持连接（45 分钟无操作自动断开）' : '未连接 / 已释放'}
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
                尚未添加数据库连接，可点击右侧「自动发现」或「添加连接」
              </span>
            )}
          </div>

          <div className="flex items-center gap-1.5 shrink-0">
            <button type="button" className="btn btn-sm" onClick={runDiscover} disabled={discovering}>
              <Icon name="sparkles" className="w-3.5 h-3.5" />
              {discovering ? '探测中…' : '自动发现'}
            </button>
            <button type="button" className="btn btn-primary btn-sm" onClick={() => openNewConn()}>
              <Icon name="plus" className="w-3.5 h-3.5" />
              添加连接
            </button>
          </div>
        </div>

        {/* Active connection quick actions & local tunnels */}
        {activeConn && (
          <div className="pt-2 border-t hair flex flex-wrap items-center gap-2 text-[12px]">
            <span className="mono text-[var(--mut)] flex items-center gap-2">
              <span className={`dot dot-still ${activeIsConnected ? 'dot-ok' : 'dot-off'}`} />
              <span>
                {host.isLocal ? '本机直连' : 'SSH 隧道直连'} {activeConn.addr}:{activeConn.port}
                {activeConn.source === 'docker' && activeConn.containerName
                  ? ` · 容器 ${activeConn.containerName}`
                  : ''}
              </span>
              <span className="text-[11px] opacity-75">· 空闲 45 分钟自动释放</span>
            </span>
            <div className="ml-auto flex flex-wrap items-center gap-1.5">
              {activeIsManuallyDisconnected ? (
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  onClick={() => reconnectConn(activeConn)}
                >
                  <Icon name="refresh" className="w-3.5 h-3.5" />
                  重新连接
                </button>
              ) : (
                <button
                  type="button"
                  className="btn btn-sm text-[var(--warn)]"
                  onClick={() => disconnectConn(activeConn)}
                  title={host.isLocal ? '立即关闭该数据库连接并释放连接池' : '立即关闭该数据库连接并释放底层 SSH 通道'}
                >
                  <Icon name="stop" className="w-3.5 h-3.5" />
                  断开连接
                </button>
              )}
              {!host.isLocal && (
                <button type="button" className="btn btn-sm" onClick={() => startForwardForConn(activeConn)}>
                  <Icon name="link" className="w-3.5 h-3.5" />
                  映射到本地端口
                </button>
              )}
              <button type="button" className="btn btn-sm" onClick={() => openEditConn(activeConn)}>
                <Icon name="edit" className="w-3.5 h-3.5" />
                编辑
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
            <span className="text-[var(--mut)]">活跃本地转发：</span>
            {tunnels.map((t) => (
              <span key={t.id} className="pill pill-acc mono gap-1.5">
                {t.label}: {t.localAddr} → {t.remoteAddr}
                <button
                  type="button"
                  className="hover:underline cursor-pointer"
                  onClick={() => {
                    navigator.clipboard?.writeText(t.localAddr);
                    onToast(`已复制 ${t.localAddr}`);
                  }}
                >
                  复制
                </button>
                <button
                  type="button"
                  className="text-[var(--err)] cursor-pointer"
                  onClick={async () => {
                    await api.stopLocalForward(t.id);
                    setTunnels((p) => p.filter((x) => x.id !== t.id));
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
            <span className="text-[13px] font-medium">发现的数据库实例 ({discovered.length})</span>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setDiscovered([])}>
              收起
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
                    {d.alreadySaved ? '再次添加' : '配置连接'}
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
          <div className="text-[14px] font-medium">已断开「{activeConn.name}」的数据库连接</div>
          <div className="text-[12.5px] text-[var(--mut)]">
            对应的数据库客户端连接池与 SSH 隧道子通道已立即释放。
          </div>
          <div>
            <button type="button" className="btn btn-primary btn-sm" onClick={() => reconnectConn(activeConn)}>
              <Icon name="refresh" className="w-3.5 h-3.5" />
              重新连接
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
                {draft.id ? '编辑数据库连接' : '新增数据库连接'}
              </h3>
              <button type="button" className="btn btn-ghost btn-sm btn-icon" onClick={() => setModalOpen(false)}>
                <Icon name="x" className="w-4 h-4" />
              </button>
            </div>

            <div className="space-y-2.5">
              <div className="grid grid-cols-2 gap-2.5">
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">数据库类型</label>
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
                  <label className="block text-[12px] text-[var(--mut)] mb-1">显示名称</label>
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
                    {host.isLocal ? '本机连接地址' : '远端内网地址（经 SSH 隧道访问）'}
                  </label>
                  <input
                    className="field mono"
                    value={draft.addr}
                    onChange={(e) => setDraft({ ...draft, addr: e.target.value })}
                    placeholder="127.0.0.1"
                  />
                </div>
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">端口</label>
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
                  <label className="block text-[12px] text-[var(--mut)] mb-1">用户名（Redis 可留空）</label>
                  <input
                    className="field mono"
                    value={draft.username}
                    onChange={(e) => setDraft({ ...draft, username: e.target.value })}
                  />
                </div>
                <div>
                  <label className="flex items-center justify-between text-[12px] text-[var(--mut)] mb-1">
                    <span>密码{draft.id ? '（留空保持不变）' : '（无密码请留空）'}</span>
                    {draft.id && (
                      <button
                        type="button"
                        className="text-[11px] text-[var(--err)] hover:underline cursor-pointer"
                        onClick={async () => {
                          try {
                            await api.clearDBConnPassword(draft.id);
                            setDraftPwd('');
                            onToast('已清空该连接在保险库中保存的密码');
                          } catch (e: any) {
                            onToast(`清空密码失败：${e?.message || e}`);
                          }
                        }}
                      >
                        清空已存密码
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
                      placeholder={draft.id ? '••••••••' : '可选，无密码留空'}
                    />
                    <button
                      type="button"
                      onClick={() => setShowPwd((v) => !v)}
                      className="absolute right-2 top-1/2 -translate-y-1/2 text-[var(--mut)] hover:text-[var(--txt)] p-1 cursor-pointer"
                      title={showPwd ? '隐藏密码' : '显示密码'}
                    >
                      <Icon name={showPwd ? 'eyeOff' : 'eye'} className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>
              </div>

              <div className="grid grid-cols-3 gap-2.5">
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">
                    {draft.engine === 'redis' ? '默认 DB 编号 (0-15)' : '默认库 / AuthDB'}
                  </label>
                  <input
                    className="field mono"
                    value={draft.defaultDb}
                    onChange={(e) => setDraft({ ...draft, defaultDb: e.target.value })}
                  />
                </div>
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">TLS 加密</label>
                  <select
                    className="field"
                    value={draft.tlsMode || ''}
                    onChange={(e) =>
                      setDraft({ ...draft, tlsMode: e.target.value as '' | 'skip-verify' | 'required' })
                    }
                  >
                    <option value="">不启用 (默认)</option>
                    <option value="skip-verify">TLS (跳过证书校验)</option>
                    <option value="required">TLS (严格校验)</option>
                  </select>
                </div>
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">备份方式</label>
                  <select
                    className="field"
                    value={draft.source}
                    onChange={(e) => setDraft({ ...draft, source: e.target.value as 'host' | 'docker' })}
                  >
                    <option value="host">宿主机直连</option>
                    <option value="docker">Docker 容器</option>
                  </select>
                </div>
              </div>

              {draft.source === 'docker' && (
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">容器名称（用于 docker exec 备份）</label>
                  <input
                    className="field mono"
                    value={draft.containerName || ''}
                    onChange={(e) => setDraft({ ...draft, containerName: e.target.value })}
                    placeholder="例如 mysql-prod"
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
                {testing ? '测试中…' : '测试连通性'}
              </button>
              <div className="flex items-center gap-2">
                <button type="button" className="btn btn-sm" onClick={() => setModalOpen(false)}>
                  取消
                </button>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  disabled={!draft.name.trim() || !draft.addr.trim()}
                  onClick={saveDraft}
                >
                  保存连接
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
