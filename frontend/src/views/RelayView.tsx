import React, { useEffect, useState } from 'react';
import { api } from '../api/backend';
import type {
  HostMeta,
  JoinBundleResult,
  LocalNodeSetupResult,
  LocalSSHGuide,
  RelayNodeInfo,
  RelayProfile,
  RelayRuntimeState,
} from '../types';
import { Icon, Tile } from '../components/Icons';
import { ModalShell } from '../components/Modals';
import type { ConfirmActionSpec } from '../components/ConfirmActionModal';

interface Props {
  hosts: HostMeta[];
  relays: RelayProfile[];
  relayStates: Record<string, RelayRuntimeState>;
  localNode: LocalNodeSetupResult | null;
  onRelaysChanged: () => Promise<void>;
  onLocalNodeChanged: (next: LocalNodeSetupResult) => void;
  onAddHostFromNode: (relay: RelayProfile, node: RelayNodeInfo) => void;
  onOpenHost: (hostId: string) => void;
  onOpenLogs: (title: string, content: string) => void;
  onNeedSudo: (host: HostMeta, actionDesc: string, retry: () => void) => void;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
  onToast: (msg: string) => void;
}

const NODE_STATE_LABEL: Record<string, { text: string; dot: string }> = {
  connected: { text: '在线已连接', dot: 'dot-ok dot-still' },
  external: { text: '已由本机 sp-node 接管在线', dot: 'dot-ok dot-still' },
  connecting: { text: '正在连接…', dot: 'dot-warn' },
  reconnecting: { text: '断线重连中…', dot: 'dot-warn' },
  revoked: { text: '已被主控端吊销', dot: 'dot-err dot-still' },
  error: { text: '连接异常', dot: 'dot-err dot-still' },
  stopped: { text: '未开启', dot: 'dot-off dot-still' },
};

export const RelayView: React.FC<Props> = ({
  hosts,
  relays,
  relayStates,
  localNode,
  onRelaysChanged,
  onLocalNodeChanged,
  onAddHostFromNode,
  onOpenHost,
  onOpenLogs,
  onNeedSudo,
  onRequestConfirm,
  onToast,
}) => {
  const [section, setSection] = useState<'master' | 'node'>('master');

  // Modals
  const [showDeploy, setShowDeploy] = useState(false);
  const [editRelay, setEditRelay] = useState<RelayProfile | null | undefined>(undefined);
  const [pairTarget, setPairTarget] = useState<RelayProfile | null>(null);

  // Deploy self-hosted Relay form
  const deployableHosts = hosts.filter((h) => !h.isLocal && h.osFamily !== 'windows' && h.connMode !== 'relay');
  const [depHostId, setDepHostId] = useState('');
  const [depName, setDepName] = useState('');
  const [depPort, setDepPort] = useState('7443');
  const [depPublicHost, setDepPublicHost] = useState('');
  const [depNoTls, setDepNoTls] = useState(false);
  const [deploying, setDeploying] = useState(false);

  // Add / Edit Relay profile form
  const [rpImportStr, setRpImportStr] = useState('');
  const [rpName, setRpName] = useState('');
  const [rpKind, setRpKind] = useState<'official' | 'self_hosted'>('official');
  const [rpEndpoint, setRpEndpoint] = useState('');
  const [rpToken, setRpToken] = useState('');
  const [rpFp, setRpFp] = useState('');
  const [rpBypassTun, setRpBypassTun] = useState(false);
  const [rpEnabled, setRpEnabled] = useState(true);
  const [rpTesting, setRpTesting] = useState(false);
  const [rpSaving, setRpSaving] = useState(false);
  const [rpBanner, setRpBanner] = useState<{ ok: boolean; msg: string } | null>(null);

  // Join bundle modal state
  const [pairPostDeployNote, setPairPostDeployNote] = useState('');
  const [joinLabel, setJoinLabel] = useState('');
  const [joinTtl, setJoinTtl] = useState('30');
  const [joinMaxUses, setJoinMaxUses] = useState('1');
  const [joinBusy, setJoinBusy] = useState(false);
  const [joinResult, setJoinResult] = useState<JoinBundleResult | null>(null);

  // Local Desktop Controlled Node state
  const [sshGuide, setSshGuide] = useState<LocalSSHGuide | null>(null);
  const [pairMethod, setPairMethod] = useState<'bundle' | 'relay'>('bundle');
  const [pairRelayId, setPairRelayId] = useState('');
  const [pairBundle, setPairBundle] = useState('');
  const [localName, setLocalName] = useState('');
  const [localPort, setLocalPort] = useState('22');
  const [localAutoStart, setLocalAutoStart] = useState(true);
  const [localBypassTun, setLocalBypassTun] = useState(false);
  const [nodeBusy, setNodeBusy] = useState(false);
  const [remoteBusyId, setRemoteBusyId] = useState('');

  useEffect(() => {
    if (localNode) {
      setLocalName(localNode.config.nodeName || '');
      setLocalPort(String(localNode.config.localSshPort || 22));
      setLocalAutoStart(localNode.config.autoStart);
      setLocalBypassTun(localNode.config.bypassTun);
      api
        .getLocalSSHGuide(localNode.config.localSshPort || 22)
        .then(setSshGuide)
        .catch(() => {});
    }
  }, [localNode]);

  useEffect(() => {
    if (relays.length > 0 && !pairRelayId) {
      setPairRelayId(relays[0].id);
    }
  }, [relays, pairRelayId]);

  const openDeployModal = () => {
    const first = deployableHosts[0];
    setDepHostId(first?.id || '');
    setDepName(first ? `${first.name} · Relay` : '');
    setDepPublicHost(first?.host || '');
    setDepPort('7443');
    setDepNoTls(false);
    setShowDeploy(true);
  };

  const openEditModal = (rp: RelayProfile | null) => {
    setEditRelay(rp);
    setRpImportStr('');
    setRpName(rp?.name || '');
    setRpKind(rp?.kind === 'self_hosted' ? 'self_hosted' : 'official');
    setRpEndpoint(rp?.endpoint || '');
    setRpToken('');
    setRpFp(rp?.certFingerprint || '');
    setRpBypassTun(rp ? rp.bypassTun : false);
    setRpEnabled(rp ? rp.enabled : true);
    setRpBanner(null);
  };

  const openPairModal = async (rp: RelayProfile, postDeployNote = '') => {
    setPairTarget(rp);
    setPairPostDeployNote(postDeployNote);
    setJoinLabel('');
    setJoinTtl('30');
    setJoinMaxUses('1');
    setJoinResult(null);
    setJoinBusy(true);
    try {
      const res = await api.createRelayJoinBundle(rp.id, '', 30, 1);
      setJoinResult(res);
    } catch (err: any) {
      onToast(`生成配对串失败：${err?.message || err}`);
    } finally {
      setJoinBusy(false);
    }
  };

  const runDeploy = async () => {
    const target = deployableHosts.find((h) => h.id === depHostId);
    if (!target) {
      onToast('请先选择一台 Linux 公网主机');
      return;
    }
    setDeploying(true);
    try {
      const saved = await api.deploySelfHostedRelay({
        hostId: target.id,
        name: depName.trim() || `${target.name} · Relay`,
        publicHost: depPublicHost.trim() || target.host,
        listenPort: Number(depPort) || 7443,
        noTls: depNoTls,
      });
      await onRelaysChanged();
      setShowDeploy(false);
      onToast(`Relay「${saved.name}」部署成功！`);
      void openPairModal(
        saved,
        `已在「${target.name}」成功部署并启动 Relay（请确保云服务器安全组已放行 TCP 端口 ${depPort || 7443}）。下面已自动为你生成被控机配对串与安装命令：`,
      );
    } catch (err: any) {
      const msg = String(err?.message || err);
      if (msg.includes('SUDO_PASSWORD_REQUIRED')) {
        onNeedSudo(target, `在 ${target.name} 上安装并启动 sp-relay 服务`, () => {
          void runDeploy();
        });
      } else {
        onToast(`部署失败：${msg}`);
      }
    } finally {
      setDeploying(false);
    }
  };

  const handleTestRelay = async () => {
    setRpTesting(true);
    setRpBanner(null);
    try {
      const st = await api.testRelayConnection(rpEndpoint.trim(), rpFp.trim(), rpToken.trim(), rpBypassTun);
      if (!rpFp.trim() && st.certFingerprint) {
        setRpFp(st.certFingerprint);
      }
      setRpBanner({
        ok: true,
        msg: `连接成功 · 版本 v${st.version} · 空间 ${st.namespaceId} · 在线节点 ${st.onlineNodes}/${st.totalNodes}`,
      });
    } catch (err: any) {
      setRpBanner({ ok: false, msg: String(err?.message || err) });
    } finally {
      setRpTesting(false);
    }
  };

  const handleSaveRelay = async (e: React.FormEvent) => {
    e.preventDefault();
    setRpSaving(true);
    setRpBanner(null);
    try {
      await api.saveRelayProfile({
        id: editRelay?.id || '',
        name: rpName.trim(),
        kind: rpKind,
        endpoint: rpEndpoint.trim(),
        certFingerprint: rpFp.trim(),
        managedHostId: editRelay?.managedHostId || '',
        listenPort: editRelay?.listenPort || 0,
        bypassTun: rpBypassTun,
        enabled: rpEnabled,
        masterToken: rpToken.trim(),
      });
      await onRelaysChanged();
      setEditRelay(undefined);
      onToast(editRelay ? '已更新 Relay 配置' : '已添加 Relay 中转服务器');
    } catch (err: any) {
      setRpBanner({ ok: false, msg: String(err?.message || err) });
    } finally {
      setRpSaving(false);
    }
  };

  const handleManageRemote = async (rp: RelayProfile, action: 'restart' | 'logs' | 'uninstall') => {
    const run = async () => {
      setRemoteBusyId(rp.id);
      try {
        const res = await api.manageRemoteRelay(rp.id, action);
        if (action === 'logs') {
          onOpenLogs(`${rp.name} · sp-relay 服务日志`, res.logs || '(暂无日志输出)');
        } else if (action === 'restart') {
          onToast(`已重启 ${rp.name} (${res.serviceState})`);
          await onRelaysChanged();
        } else if (action === 'uninstall') {
          onToast(`已从远程主机卸载并移除 ${rp.name}`);
          await onRelaysChanged();
        }
      } catch (err: any) {
        const msg = String(err?.message || err);
        const target = hosts.find((h) => h.id === rp.managedHostId);
        if (msg.includes('SUDO_PASSWORD_REQUIRED') && target) {
          onNeedSudo(target, `管理 ${rp.name} 的 sp-relay 服务`, () => {
            void run();
          });
        } else {
          onToast(`操作失败：${msg}`);
        }
      } finally {
        setRemoteBusyId('');
      }
    };

    if (action === 'uninstall') {
      onRequestConfirm({
        title: `彻底卸载并清除自建 Relay「${rp.name}」？`,
        description:
          '将停止并彻底删除远端服务器上的 sp-relay 服务、二进制文件、/etc/sp-relay 配置与 /var/lib/sp-relay 证书/节点数据，同时移除本地配置与令牌。',
        risk: 'danger',
        confirmLabel: '确认卸载并清除',
        onConfirm: run,
      });
      return;
    }
    await run();
  };

  const handleToggleLocalNode = async (next: boolean) => {
    setNodeBusy(true);
    try {
      const res = await api.setLocalNodeEnabled(next);
      onLocalNodeChanged(res);
      onToast(next ? '本机已开启被控模式，正在连接 Relay…' : '已关闭本机被控模式');
    } catch (err: any) {
      onToast(String(err?.message || err));
    } finally {
      setNodeBusy(false);
    }
  };

  const handlePairLocalNode = async (e: React.FormEvent) => {
    e.preventDefault();
    setNodeBusy(true);
    try {
      const port = Number(localPort) || 22;
      let res: LocalNodeSetupResult;
      if (pairMethod === 'relay') {
        if (!pairRelayId) {
          throw new Error('请先选择一个 Relay 服务器');
        }
        res = await api.pairLocalNodeWithRelay(pairRelayId, localName.trim(), port);
      } else {
        if (!pairBundle.trim()) {
          throw new Error('请粘贴主控端生成的配对串 (spr1....)');
        }
        res = await api.pairLocalNodeWithBundle(pairBundle.trim(), localName.trim(), port, localBypassTun);
      }
      onLocalNodeChanged(res);
      setPairBundle('');
      onToast(`本机已完成配对并上线（${res.config.nodeName}）`);
      await onRelaysChanged();
    } catch (err: any) {
      onToast(`配对失败：${err?.message || err}`);
    } finally {
      setNodeBusy(false);
    }
  };

  const handleSaveLocalNodeSettings = async () => {
    setNodeBusy(true);
    try {
      const port = Number(localPort) || 22;
      const res = await api.updateLocalNodeSettings(localName.trim(), port, localAutoStart, localBypassTun);
      onLocalNodeChanged(res);
      const guide = await api.getLocalSSHGuide(port);
      setSshGuide(guide);
      onToast('已更新本机被控配置');
    } catch (err: any) {
      onToast(`保存失败：${err?.message || err}`);
    } finally {
      setNodeBusy(false);
    }
  };

  const copyText = (text: string, msg: string) => {
    navigator.clipboard?.writeText(text).catch(() => {});
    onToast(msg);
  };

  const totalOnlineNodes = Object.values(relayStates).reduce(
    (acc, st) => acc + (st.nodes || []).filter((n) => n.online).length,
    0,
  );
  const localPaired = Boolean(localNode?.config.nodeToken);
  const localStatusMeta = NODE_STATE_LABEL[localNode?.status.state || 'stopped'] || NODE_STATE_LABEL.stopped;

  return (
    <div className="max-w-[1040px] mx-auto px-8 py-9 space-y-6 fade-in">
      {/* Hero Banner */}
      <section className="panel relative overflow-hidden p-7">
        <div
          className="absolute inset-0 pointer-events-none"
          style={{
            background:
              'radial-gradient(520px 220px at 88% -10%, color-mix(in srgb, #10b981 18%, transparent), transparent 70%), radial-gradient(380px 200px at 60% 120%, color-mix(in srgb, var(--acc) 14%, transparent), transparent 70%)',
          }}
        />
        <div className="relative flex flex-wrap items-center justify-between gap-6">
          <div className="max-w-[580px]">
            <div className="flex items-center gap-2 flex-wrap">
              <span className="pill pill-acc">
                <Icon name="route" className="w-3.5 h-3.5" />
                端到端 SSH 加密 · 零端口暴露
              </span>
              {totalOnlineNodes > 0 && (
                <span className="pill">
                  <span className="dot dot-ok dot-still" />
                  {totalOnlineNodes} 台内网设备在线
                </span>
              )}
              {localNode?.status.running && (
                <span className="pill">
                  <span className={`dot ${localStatusMeta.dot}`} />
                  本机被控：{localStatusMeta.text}
                </span>
              )}
            </div>
            <h1 className="mt-4 text-[26px] leading-tight font-semibold tracking-tight m-0">
              中转网络与内网设备接入
            </h1>
            <p className="mt-2 text-[14px] text-[var(--mut)] m-0 leading-relaxed">
              支持连接统一官方 Relay 或将任意已有公网 Linux 主机一键部署为自建 Relay。被控机主动外连保持 TLS 加密通道、仅转发至本机回环 SSH，主控端选中设备即可无缝使用全部面板功能。
            </p>
          </div>
          <div className="flex items-center gap-2.5 flex-wrap">
            <button
              type="button"
              onClick={openDeployModal}
              className="btn btn-primary"
              disabled={deployableHosts.length === 0}
              title={deployableHosts.length === 0 ? '请先在左侧添加一台公网 Linux 主机' : '将已有公网 Linux 主机一键安装为自建 Relay'}
            >
              <Icon name="sparkles" className="w-4 h-4" />
              <span>一键部署自建 Relay</span>
            </button>
            <button type="button" onClick={() => openEditModal(null)} className="btn btn-secondary">
              <Icon name="plus" className="w-4 h-4" />
              <span>连接已有 / 官方 Relay</span>
            </button>
          </div>
        </div>
      </section>

      {/* Mode Switcher */}
      <div className="seg max-w-[440px]">
        <button
          type="button"
          className={section === 'master' ? 'on' : ''}
          onClick={() => setSection('master')}
        >
          <Icon name="globe" className="w-3.5 h-3.5" />
          Relay 服务器与在线设备 ({relays.length})
        </button>
        <button
          type="button"
          className={section === 'node' ? 'on' : ''}
          onClick={() => setSection('node')}
        >
          <Icon name="laptop" className="w-3.5 h-3.5" />
          本机作为被控端
        </button>
      </div>

      {/* SECTION 1: MASTER RELAY MANAGEMENT & ONLINE NODES */}
      {section === 'master' && (
        <div className="space-y-4">
          {relays.length === 0 ? (
            <div className="panel p-10 text-center space-y-4">
              <div className="inline-flex">
                <Tile icon="route" hue="#10b981" size={52} />
              </div>
              <div>
                <h3 className="text-[16px] font-semibold m-0">还没有配置任何 Relay 中转服务器</h3>
                <p className="text-[13px] text-[var(--mut)] mt-1.5 max-w-[460px] mx-auto m-0">
                  你可以把已添加到 SSHPanel 的公网云服务器一键安装为自建 Relay（内置证书与节点分发，无需配置域名），或者直接填入官方/已有 Relay 地址与令牌。
                </p>
              </div>
              <div className="flex items-center justify-center gap-2.5 pt-1">
                {deployableHosts.length > 0 && (
                  <button type="button" onClick={openDeployModal} className="btn btn-primary">
                    <Icon name="sparkles" className="w-4 h-4" />
                    <span>选择公网主机一键部署</span>
                  </button>
                )}
                <button type="button" onClick={() => openEditModal(null)} className="btn btn-secondary">
                  <Icon name="plus" className="w-4 h-4" />
                  <span>手动添加 Relay</span>
                </button>
              </div>
            </div>
          ) : (
            relays.map((rp) => {
              const st = relayStates[rp.id];
              const nodes = st?.nodes || [];
              const onlineCount = nodes.filter((n) => n.online).length;
              const managedHost = hosts.find((h) => h.id === rp.managedHostId);
              const busy = remoteBusyId === rp.id;

              return (
                <section key={rp.id} className="panel overflow-hidden">
                  {/* Relay Card Header */}
                  <div className="p-5 flex flex-wrap items-center justify-between gap-4 border-b hair">
                    <div className="flex items-center gap-3.5 min-w-0">
                      <Tile
                        icon={rp.kind === 'official' ? 'globe' : 'server'}
                        hue={rp.kind === 'official' ? '#6366f1' : '#10b981'}
                      />
                      <div className="min-w-0">
                        <div className="flex items-center gap-2 flex-wrap">
                          <h3 className="text-[15px] font-semibold m-0 truncate">{rp.name}</h3>
                          <span className="pill text-[11px]">
                            <span
                              className={`dot ${
                                !rp.enabled
                                  ? 'dot-off dot-still'
                                  : st?.connected
                                    ? 'dot-ok dot-still'
                                    : 'dot-err dot-still'
                              }`}
                            />
                            {!rp.enabled ? '已停用' : st?.connected ? '已连接' : '未连接'}
                          </span>
                          <span className="pill text-[11px]">
                            {rp.kind === 'official' ? '官方统一 Relay' : '自建 Relay'}
                          </span>
                          {rp.certFingerprint && (
                            <span className="pill text-[11px]" title={rp.certFingerprint}>
                              <Icon name="shield" className="w-3 h-3" />
                              TLS 指纹锁定
                            </span>
                          )}
                          {st?.version && (
                            <span className="text-[12px] text-[var(--mut)] mono">v{st.version}</span>
                          )}
                        </div>
                        <div className="mt-1 text-[12px] text-[var(--mut)] mono truncate">
                          {rp.endpoint}
                          {managedHost ? ` · 托管主机：${managedHost.name}` : ''}
                          {st?.lastError ? ` · 错误：${st.lastError}` : ''}
                        </div>
                      </div>
                    </div>

                    <div className="flex items-center gap-2 flex-wrap">
                      <button
                        type="button"
                        onClick={() => openPairModal(rp)}
                        className="btn btn-primary btn-sm"
                        disabled={!rp.enabled}
                      >
                        <Icon name="link" className="w-3.5 h-3.5" />
                        <span>获取配对串 / 安装命令</span>
                      </button>
                      <button
                        type="button"
                        onClick={async () => {
                          try {
                            const bundle = await api.exportRelayMasterBundle(rp.id);
                            copyText(bundle, '已复制主控连接串 (spm1...)，可在另一台主控电脑粘贴导入');
                          } catch (err: any) {
                            onToast(`导出失败：${err?.message || err}`);
                          }
                        }}
                        className="btn btn-secondary btn-sm"
                        title="复制主控一键导入串 (spm1...)，给另一台主控电脑使用"
                      >
                        <Icon name="copy" className="w-3.5 h-3.5" />
                        <span>主控连接串</span>
                      </button>
                      <button
                        type="button"
                        onClick={async () => {
                          try {
                            await api.refreshRelayNodes(rp.id);
                            onToast(`已刷新 ${rp.name} 的设备列表`);
                          } catch (err: any) {
                            onToast(`刷新失败：${err?.message || err}`);
                          }
                        }}
                        className="btn btn-secondary btn-sm btn-icon"
                        title="刷新节点列表"
                      >
                        <Icon name="refresh" className="w-3.5 h-3.5" />
                      </button>
                      {managedHost && (
                        <>
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => handleManageRemote(rp, 'restart')}
                            className="btn btn-secondary btn-sm"
                          >
                            重启服务
                          </button>
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => handleManageRemote(rp, 'logs')}
                            className="btn btn-secondary btn-sm"
                          >
                            日志
                          </button>
                        </>
                      )}
                      <button
                        type="button"
                        onClick={() => openEditModal(rp)}
                        className="btn btn-ghost btn-sm btn-icon"
                        title="编辑配置"
                      >
                        <Icon name="edit" className="w-3.5 h-3.5" />
                      </button>
                      {managedHost ? (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => handleManageRemote(rp, 'uninstall')}
                          className="btn btn-danger btn-sm"
                          title="停止服务并彻底清除远端 sp-relay 文件与本地配置"
                        >
                          <Icon name="trash" className="w-3.5 h-3.5" />
                          <span>卸载清除</span>
                        </button>
                      ) : (
                        <button
                          type="button"
                          onClick={() =>
                            onRequestConfirm({
                              title: `移除 Relay「${rp.name}」？`,
                              description: '仅从本地移除该中转服务器配置与 Master Token，不会影响远端服务。',
                              risk: 'danger',
                              confirmLabel: '确认移除',
                              onConfirm: async () => {
                                await api.deleteRelayProfile(rp.id);
                                await onRelaysChanged();
                                onToast(`已移除 ${rp.name}`);
                              },
                            })
                          }
                          className="btn btn-danger btn-sm"
                          title="从本地移除该 Relay 配置"
                        >
                          <Icon name="trash" className="w-3.5 h-3.5" />
                          <span>移除</span>
                        </button>
                      )}
                    </div>
                  </div>

                  {/* Nodes Table / List */}
                  <div className="p-4">
                    <div className="flex items-center justify-between mb-3 px-1">
                      <span className="text-[12px] font-medium text-[var(--mut)]">
                        已配对设备（在线 {onlineCount} / 总计 {nodes.length}）
                      </span>
                    </div>
                    {nodes.length === 0 ? (
                      <div className="rounded-[12px] bg-[var(--s2)] border hair px-4 py-5 text-[13px] text-[var(--mut)] flex items-center justify-between gap-4 flex-wrap">
                        <span>当前尚无接入该 Relay 的被控设备。点击上方「获取配对串 / 安装命令」（或在 Relay 服务器终端运行 <code className="mono">sp-relay invite</code>）即可接入被控机。</span>
                      </div>
                    ) : (
                      <div className="space-y-2">
                        {nodes.map((n) => {
                          const existingHost = hosts.find(
                            (h) => h.connMode === 'relay' && h.relayId === rp.id && h.relayNodeId === n.nodeId,
                          );
                          return (
                            <div
                              key={n.nodeId}
                              className="rounded-[12px] bg-[var(--s2)] border hair px-4 py-3 flex items-center justify-between gap-3 flex-wrap"
                            >
                              <div className="flex items-center gap-3 min-w-0">
                                <span
                                  className={`dot ${n.online ? 'dot-ok dot-still' : 'dot-off dot-still'}`}
                                />
                                <div className="min-w-0">
                                  <div className="flex items-center gap-2 flex-wrap">
                                    <span className="text-[14px] font-medium truncate">{n.name}</span>
                                    <span className="pill text-[11px]">
                                      {n.mode === 'desktop' ? 'Desktop' : 'CLI'}
                                    </span>
                                    <span className="pill text-[11px] mono">
                                      {n.osFamily || 'linux'}/{n.arch || 'amd64'}
                                    </span>
                                    {n.online && (
                                      <span
                                        className="pill text-[11px]"
                                        style={{
                                          color: n.sshReady ? 'var(--ok, #10b981)' : '#f59e0b',
                                        }}
                                      >
                                        {n.sshReady
                                          ? `SSH :${n.sshPort || 22} 就绪`
                                          : `本机 SSH :${n.sshPort || 22} 未开启`}
                                      </span>
                                    )}
                                  </div>
                                  <div className="text-[12px] text-[var(--mut)] mono mt-0.5 truncate">
                                    ID: {n.nodeId}
                                    {n.hostname ? ` · ${n.hostname}` : ''}
                                    {n.remoteIp ? ` · 来源 ${n.remoteIp}` : ''}
                                    {n.activeStreams > 0 ? ` · 活跃通道 ${n.activeStreams}` : ''}
                                  </div>
                                </div>
                              </div>

                              <div className="flex items-center gap-2">
                                {existingHost ? (
                                  <button
                                    type="button"
                                    onClick={() => onOpenHost(existingHost.id)}
                                    className="btn btn-secondary btn-sm"
                                  >
                                    <Icon name="terminal" className="w-3.5 h-3.5" />
                                    <span>打开主机</span>
                                  </button>
                                ) : (
                                  <button
                                    type="button"
                                    onClick={() => onAddHostFromNode(rp, n)}
                                    className="btn btn-primary btn-sm"
                                  >
                                    <Icon name="plus" className="w-3.5 h-3.5" />
                                    <span>添加到主机列表</span>
                                  </button>
                                )}
                                <button
                                  type="button"
                                  onClick={() =>
                                    onRequestConfirm({
                                      title: `吊销被控设备「${n.name}」？`,
                                      description: '将立即踢下线并永久吊销该设备的 Node Token，之后需要重新配对才能上线。',
                                      risk: 'danger',
                                      confirmLabel: '确认吊销',
                                      onConfirm: async () => {
                                        await api.revokeRelayNode(rp.id, n.nodeId);
                                        onToast(`已吊销设备 ${n.name}`);
                                      },
                                    })
                                  }
                                  className="btn btn-ghost btn-sm btn-icon text-[var(--mut)] hover:text-red-400"
                                  title="吊销并踢下线"
                                >
                                  <Icon name="trash" className="w-3.5 h-3.5" />
                                </button>
                              </div>
                            </div>
                          );
                        })}
                      </div>
                    )}
                  </div>
                </section>
              );
            })
          )}
        </div>
      )}

      {/* SECTION 2: DESKTOP UNIFIED CONTROLLED NODE MODE */}
      {section === 'node' && (
        <div className="space-y-5">
          {/* Status & Master Switch Card */}
          <section className="panel p-6 space-y-5">
            <div className="flex flex-wrap items-center justify-between gap-4">
              <div className="flex items-center gap-3.5">
                <Tile
                  icon="laptop"
                  hue={
                    localNode?.status.state === 'connected' || localNode?.status.state === 'external'
                      ? '#10b981'
                      : '#7c6cff'
                  }
                />
                <div>
                  <div className="flex items-center gap-2.5 flex-wrap">
                    <h2 className="text-[16px] font-semibold m-0">允许本机通过 Relay 被远程接入</h2>
                    <span className="pill text-[11px]">
                      <span className={`dot ${localStatusMeta.dot}`} />
                      {localStatusMeta.text}
                    </span>
                  </div>
                  <p className="text-[13px] text-[var(--mut)] mt-1 m-0">
                    配置独立于主控 Vault 存放；开启后，即使锁定 Vault 或关闭主窗口，本机仍会在后台维持加密通道在线（Cmd+Q 完全退出）。
                  </p>
                </div>
              </div>
              {localPaired && localNode?.status.state !== 'external' && (
                <button
                  type="button"
                  disabled={nodeBusy}
                  onClick={() => handleToggleLocalNode(!localNode?.config.enabled)}
                  className={localNode?.config.enabled ? 'btn btn-danger' : 'btn btn-primary'}
                >
                  <Icon name={localNode?.config.enabled ? 'stop' : 'play'} className="w-4 h-4" />
                  <span>{localNode?.config.enabled ? '停止被控在线' : '启动被控在线'}</span>
                </button>
              )}
              {localPaired && localNode?.status.state === 'external' && (
                <button
                  type="button"
                  disabled={nodeBusy}
                  onClick={async () => {
                    const res = await api.getLocalNodeState();
                    onLocalNodeChanged(res);
                    onToast(
                      res.status.state === 'external'
                        ? `仍由外部进程 (PID ${res.status.externalPid || '?'}) 接管中`
                        : '外部 sp-node 已停止，可点击「启动被控在线」由 Desktop 接管',
                    );
                  }}
                  className="btn btn-secondary"
                >
                  <Icon name="refresh" className="w-4 h-4" />
                  <span>刷新接管状态</span>
                </button>
              )}
            </div>

            {localNode?.status.state === 'external' && (
              <div className="rounded-[12px] px-4 py-3 text-[13px] bg-emerald-500/10 border border-emerald-500/25 text-emerald-300">
                已自动共享本机 <code className="mono">sp-node</code> 的配对配置。当前检测到本机后台进程（
                {localNode.status.externalOwner === 'cli' ? 'sp-node' : localNode.status.externalOwner || '外部节点进程'}
                {localNode.status.externalPid ? ` · PID ${localNode.status.externalPid}` : ''}
                ）正在维持 Relay 通道，SSHPanel Desktop 已自动避让以防同一 NodeID 冲突互踢；如需改由 Desktop 接管，停掉 <code className="mono">sp-node</code> 后刷新并点启动即可。
              </div>
            )}

            {localNode?.status.lastError && (
              <div className="rounded-[12px] px-4 py-3 text-[13px] bg-red-500/10 border border-red-500/25 text-red-300">
                {localNode.status.lastError}
              </div>
            )}

            {/* Local SSH Detection Banner */}
            {sshGuide && (
              <div
                className={`rounded-[14px] p-4 border flex flex-wrap items-center justify-between gap-4 ${
                  sshGuide.ready
                    ? 'bg-emerald-500/8 border-emerald-500/25'
                    : 'bg-amber-500/10 border-amber-500/30'
                }`}
              >
                <div className="flex items-start gap-3 min-w-0 flex-1">
                  <Icon
                    name={sshGuide.ready ? 'check' : 'alert'}
                    className={`w-4 h-4 mt-0.5 ${sshGuide.ready ? 'text-emerald-400' : 'text-amber-400'}`}
                  />
                  <div className="min-w-0">
                    <div className="text-[13px] font-medium">
                      {sshGuide.title} · {sshGuide.ready ? '已就绪' : '未检测到本地监听'}
                    </div>
                    <div className="text-[12px] text-[var(--mut)] mt-0.5">{sshGuide.description}</div>
                    {!sshGuide.ready && sshGuide.commandHint && (
                      <div className="mt-2 flex items-center gap-2">
                        <code className="text-[11px] mono px-2.5 py-1 rounded bg-black/25 truncate max-w-[520px]">
                          {sshGuide.commandHint}
                        </code>
                        <button
                          type="button"
                          onClick={() => copyText(sshGuide.commandHint!, '已复制开启命令')}
                          className="btn btn-ghost btn-sm"
                        >
                          复制
                        </button>
                      </div>
                    )}
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  {!sshGuide.ready && (
                    <button
                      type="button"
                      onClick={() => api.openLocalSSHSettings().catch(() => {})}
                      className="btn btn-primary btn-sm"
                    >
                      去开启远程登录
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={async () => {
                      const g = await api.getLocalSSHGuide(Number(localPort) || 22);
                      setSshGuide(g);
                      onToast(g.ready ? '检测通过：本机 SSH 已就绪' : '仍未检测到本机 SSH 端口监听');
                    }}
                    className="btn btn-secondary btn-sm"
                  >
                    重新检测
                  </button>
                </div>
              </div>
            )}
          </section>

          {/* Pairing / Configuration Card */}
          {!localPaired ? (
            <form onSubmit={handlePairLocalNode} className="panel p-6 space-y-5">
              <div>
                <h3 className="text-[15px] font-semibold m-0">将本机接入 Relay（成为被控机）</h3>
                <p className="text-[13px] text-[var(--mut)] mt-1 m-0">
                  在主控电脑的「Relay 服务器 → 获取配对串」或 Relay 服务器终端执行 <code className="mono">sp-relay invite</code> 拿到配对串后粘贴到下方即可上线。
                </p>
              </div>

              <div className="seg max-w-[460px]">
                <button
                  type="button"
                  className={pairMethod === 'bundle' ? 'on' : ''}
                  onClick={() => setPairMethod('bundle')}
                >
                  粘贴配对串 (spr1...)
                </button>
                <button
                  type="button"
                  className={pairMethod === 'relay' ? 'on' : ''}
                  onClick={() => setPairMethod('relay')}
                >
                  快捷接入本面板已配 Relay
                </button>
              </div>

              {pairMethod === 'relay' ? (
                <div>
                  <label className="label">选择目标 Relay</label>
                  {relays.length === 0 ? (
                    <div className="rounded-[10px] bg-[var(--s2)] border hair px-3.5 py-2.5 text-[13px] text-[var(--mut)]">
                      当前未配置任何 Relay，请先切换到「Relay 服务器」部署或添加，或改用「粘贴配对串」接入。
                    </div>
                  ) : (
                    <select
                      className="field"
                      value={pairRelayId}
                      onChange={(e) => setPairRelayId(e.target.value)}
                    >
                      {relays.map((r) => (
                        <option key={r.id} value={r.id}>
                          {r.name} ({r.endpoint})
                        </option>
                      ))}
                    </select>
                  )}
                </div>
              ) : (
                <div>
                  <label className="label">配对串</label>
                  <textarea
                    className="code"
                    rows={3}
                    spellCheck={false}
                    value={pairBundle}
                    onChange={(e) => setPairBundle(e.target.value)}
                    placeholder="粘贴主控端生成的 spr1.xxxx 配对串…"
                  />
                </div>
              )}

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="label">本机显示名称</label>
                  <input
                    className="field"
                    value={localName}
                    onChange={(e) => setLocalName(e.target.value)}
                    placeholder="例如：公司 MacBook Pro"
                  />
                </div>
                <div>
                  <label className="label">本机 SSH 监听端口</label>
                  <input
                    className="field mono"
                    type="number"
                    value={localPort}
                    onChange={(e) => setLocalPort(e.target.value)}
                  />
                </div>
              </div>

              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={nodeBusy || (pairMethod === 'relay' && relays.length === 0)}
                  className="btn btn-primary"
                >
                  {nodeBusy ? '正在配对上线…' : '配对并开启被控模式'}
                </button>
              </div>
            </form>
          ) : (
            <section className="panel p-6 space-y-4">
              <div className="flex items-center justify-between gap-4 flex-wrap">
                <div>
                  <h3 className="text-[15px] font-semibold m-0">当前已配对信息</h3>
                  <p className="text-[12px] text-[var(--mut)] mono mt-1 m-0">
                    NodeID: {localNode?.config.nodeId} · Relay: {localNode?.config.relayEndpoint}
                  </p>
                </div>
                <button
                  type="button"
                  disabled={nodeBusy}
                  onClick={() =>
                    onRequestConfirm({
                      title: '解除本机配对？',
                      description: '将停止后台被控连接并清空本地 NodeToken，如需再次上线请重新配对。',
                      risk: 'danger',
                      confirmLabel: '确认解除',
                      onConfirm: async () => {
                        const res = await api.unpairLocalNode();
                        onLocalNodeChanged(res);
                        onToast('已解除本机配对');
                      },
                    })
                  }
                  className="btn btn-danger btn-sm"
                >
                  解除配对
                </button>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="label">本机显示名称</label>
                  <input
                    className="field"
                    value={localName}
                    onChange={(e) => setLocalName(e.target.value)}
                  />
                </div>
                <div>
                  <label className="label">本机 SSH 端口</label>
                  <input
                    className="field mono"
                    type="number"
                    value={localPort}
                    onChange={(e) => setLocalPort(e.target.value)}
                  />
                </div>
              </div>

              <div className="flex items-center gap-6 flex-wrap text-[13px]">
                <label className="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={localAutoStart}
                    onChange={(e) => setLocalAutoStart(e.target.checked)}
                  />
                  <span>启动 SSHPanel 时自动连上 Relay</span>
                </label>
                <label className="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={localBypassTun}
                    onChange={(e) => setLocalBypassTun(e.target.checked)}
                  />
                  <span>绕过本机 TUN 物理网卡直连 Relay</span>
                </label>
              </div>

              <div className="flex justify-end">
                <button
                  type="button"
                  disabled={nodeBusy}
                  onClick={handleSaveLocalNodeSettings}
                  className="btn btn-primary btn-sm"
                >
                  保存配置并应用
                </button>
              </div>
            </section>
          )}
        </div>
      )}

      {/* MODAL 1: ONE-CLICK DEPLOY SELF-HOSTED RELAY */}
      {showDeploy && (
        <ModalShell
          title="一键部署自建 Relay"
          sub="自动上传随安装包内置的 sp-relay 与 sp-node 二进制、生成自签 TLS 证书并配置 systemd 开机自启。"
          closeOnBackdrop={false}
          onClose={() => !deploying && setShowDeploy(false)}
          footer={
            <>
              <button
                type="button"
                disabled={deploying}
                onClick={() => setShowDeploy(false)}
                className="btn btn-ghost"
              >
                取消
              </button>
              <button
                type="button"
                disabled={deploying || !depHostId}
                onClick={runDeploy}
                className="btn btn-primary"
              >
                {deploying ? '正在部署（上传并启动服务）…' : '开始一键部署'}
              </button>
            </>
          }
        >
          <div>
            <label className="label">选择目标公网 Linux 主机</label>
            <select
              className="field"
              value={depHostId}
              onChange={(e) => {
                const hid = e.target.value;
                setDepHostId(hid);
                const h = deployableHosts.find((x) => x.id === hid);
                if (h) {
                  setDepName(`${h.name} · Relay`);
                  setDepPublicHost(h.host);
                }
              }}
            >
              {deployableHosts.map((h) => (
                <option key={h.id} value={h.id}>
                  {h.name} ({h.host})
                </option>
              ))}
            </select>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="label">Relay 显示名称</label>
              <input
                className="field"
                value={depName}
                onChange={(e) => setDepName(e.target.value)}
                placeholder="阿里云中转节点"
              />
            </div>
            <div>
              <label className="label">监听端口（需在云服务器安全组放行 TCP）</label>
              <input
                className="field mono"
                type="number"
                value={depPort}
                onChange={(e) => setDepPort(e.target.value)}
              />
            </div>
          </div>
          <div>
            <label className="label">对外访问 IP 或域名</label>
            <input
              className="field mono"
              value={depPublicHost}
              onChange={(e) => setDepPublicHost(e.target.value)}
              placeholder="默认自动使用该主机的公网 IP"
            />
          </div>
          <label className="flex items-center gap-2 text-[13px] cursor-pointer">
            <input
              type="checkbox"
              checked={depNoTls}
              onChange={(e) => setDepNoTls(e.target.checked)}
            />
            <span>仅监听 HTTP/WS（仅当你在前端用 Nginx/Caddy 自行终结 HTTPS 时勾选）</span>
          </label>
        </ModalShell>
      )}

      {/* MODAL 2: ADD / EDIT RELAY PROFILE */}
      {editRelay !== undefined && (
        <form onSubmit={handleSaveRelay}>
          <ModalShell
            title={editRelay ? '编辑 Relay 配置' : '连接官方 / 已有 Relay'}
            closeOnBackdrop={false}
            onClose={() => setEditRelay(undefined)}
            footer={
              <div className="w-full flex items-center justify-between gap-2 flex-wrap">
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    disabled={rpTesting || !rpEndpoint}
                    onClick={handleTestRelay}
                    className="btn btn-secondary"
                  >
                    {rpTesting ? '测试中…' : '测试连接'}
                  </button>
                  {editRelay && (
                    <button
                      type="button"
                      onClick={() => {
                        const target = editRelay;
                        onRequestConfirm({
                          title: `仅从本地移除「${target.name}」？`,
                          description: '直接删除本地 Relay 配置与加密 Token（不操作远端服务器，适用于远端主机已释放或仅需断开连接的场景）。',
                          risk: 'danger',
                          confirmLabel: '仅本地移除',
                          onConfirm: async () => {
                            await api.deleteRelayProfile(target.id);
                            setEditRelay(undefined);
                            await onRelaysChanged();
                            onToast(`已从本地移除 ${target.name}`);
                          },
                        });
                      }}
                      className="btn btn-danger btn-sm"
                    >
                      仅本地移除
                    </button>
                  )}
                </div>
                <div className="flex items-center gap-2">
                  <button type="button" onClick={() => setEditRelay(undefined)} className="btn btn-ghost">
                    取消
                  </button>
                  <button type="submit" disabled={rpSaving} className="btn btn-primary">
                    {rpSaving ? '保存中…' : '保存'}
                  </button>
                </div>
              </div>
            }
          >
            {!editRelay && (
              <div className="rounded-[12px] bg-[var(--s2)] border hair p-3.5 space-y-2">
                <div className="text-[12px] font-medium text-[var(--mut)]">
                  快捷导入：粘贴另一台主控机复制的「主控连接串」或服务器 <code className="mono">sp-relay info</code> 输出的 <code className="mono">spm1...</code>
                </div>
                <div className="flex items-center gap-2">
                  <input
                    className="field mono flex-1"
                    value={rpImportStr}
                    onChange={(e) => setRpImportStr(e.target.value)}
                    placeholder="spm1.xxxx（可选，粘贴后点击解析填充）"
                  />
                  <button
                    type="button"
                    disabled={!rpImportStr.trim()}
                    onClick={async () => {
                      try {
                        const parsed = await api.decodeRelayMasterBundle(rpImportStr.trim());
                        setRpName(parsed.name || '');
                        setRpKind(parsed.kind === 'official' ? 'official' : 'self_hosted');
                        setRpEndpoint(parsed.endpoint || '');
                        setRpFp(parsed.certFingerprint || '');
                        setRpToken(parsed.masterToken || '');
                        setRpBanner({ ok: true, msg: '已从主控连接串自动填充地址、指纹与 Token，可直接测试或保存。' });
                      } catch (err: any) {
                        setRpBanner({ ok: false, msg: String(err?.message || err) });
                      }
                    }}
                    className="btn btn-secondary btn-sm shrink-0"
                  >
                    解析填充
                  </button>
                </div>
              </div>
            )}
            <div>
              <label className="label">Relay 类型</label>
              <div className="seg">
                <button
                  type="button"
                  className={rpKind === 'official' ? 'on' : ''}
                  onClick={() => setRpKind('official')}
                >
                  官方统一 Relay
                </button>
                <button
                  type="button"
                  className={rpKind === 'self_hosted' ? 'on' : ''}
                  onClick={() => setRpKind('self_hosted')}
                >
                  自建 Relay
                </button>
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label className="label">显示名称</label>
                <input
                  className="field"
                  required
                  value={rpName}
                  onChange={(e) => setRpName(e.target.value)}
                  placeholder={rpKind === 'official' ? '官方中转服务' : '自建新加坡中转'}
                />
              </div>
              <div>
                <label className="label">Relay 地址（wss:// 或 https://）</label>
                <input
                  className="field mono"
                  required
                  value={rpEndpoint}
                  onChange={(e) => setRpEndpoint(e.target.value)}
                  placeholder="wss://relay.example.com:7443"
                />
              </div>
            </div>
            <div>
              <label className="label">Master Token（加密存入 Vault）</label>
              <input
                type="password"
                className="field mono"
                required={!editRelay}
                value={rpToken}
                onChange={(e) => setRpToken(e.target.value)}
                placeholder={editRelay ? '留空则沿用已加密保存的 Token' : 'spm_...'}
              />
            </div>
            <div>
              <label className="label">TLS 证书指纹（自签证书纯 IP 必填，公网域名留空）</label>
              <input
                className="field mono"
                value={rpFp}
                onChange={(e) => setRpFp(e.target.value)}
                placeholder="sha256:..."
              />
            </div>
            <div className="flex items-center gap-6 text-[13px]">
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={rpEnabled}
                  onChange={(e) => setRpEnabled(e.target.checked)}
                />
                <span>启用此 Relay</span>
              </label>
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={rpBypassTun}
                  onChange={(e) => setRpBypassTun(e.target.checked)}
                />
                <span>绕过本机 TUN 直连</span>
              </label>
            </div>
            {rpBanner && (
              <div
                className={`rounded-[10px] px-3.5 py-2.5 text-[13px] border ${
                  rpBanner.ok
                    ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-300'
                    : 'bg-red-500/10 border-red-500/30 text-red-300'
                }`}
              >
                {rpBanner.msg}
              </div>
            )}
          </ModalShell>
        </form>
      )}

      {/* MODAL 3: GENERATE PAIR BUNDLE / HEADLESS CLI INSTALL COMMAND */}
      {pairTarget && (
        <ModalShell
          title={`获取「${pairTarget.name}」的被控机配对串与安装命令`}
          sub="复制到对面被控机使用；也可在 Relay 服务器终端随时运行 sp-relay invite 生成。"
          wide
          onClose={() => {
            setPairTarget(null);
            setPairPostDeployNote('');
          }}
          footer={
            <button
              type="button"
              onClick={() => {
                setPairTarget(null);
                setPairPostDeployNote('');
              }}
              className="btn btn-primary"
            >
              完成
            </button>
          }
        >
          {pairPostDeployNote && (
            <div className="rounded-[12px] px-4 py-3 text-[13px] bg-emerald-500/10 border border-emerald-500/30 text-emerald-300">
              {pairPostDeployNote}
            </div>
          )}
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 items-end">
            <div>
              <label className="label">设备备注名（可选）</label>
              <input
                className="field"
                value={joinLabel}
                onChange={(e) => setJoinLabel(e.target.value)}
                placeholder="例如：home-nas"
              />
            </div>
            <div>
              <label className="label">有效期（分钟）</label>
              <input
                className="field mono"
                type="number"
                value={joinTtl}
                onChange={(e) => setJoinTtl(e.target.value)}
              />
            </div>
            <div className="flex items-end gap-2">
              <div className="flex-1">
                <label className="label">可用次数</label>
                <input
                  className="field mono"
                  type="number"
                  value={joinMaxUses}
                  onChange={(e) => setJoinMaxUses(e.target.value)}
                />
              </div>
              <button
                type="button"
                disabled={joinBusy}
                onClick={async () => {
                  setJoinBusy(true);
                  try {
                    const res = await api.createRelayJoinBundle(
                      pairTarget.id,
                      joinLabel.trim(),
                      Number(joinTtl) || 30,
                      Number(joinMaxUses) || 1,
                    );
                    setJoinResult(res);
                  } catch (err: any) {
                    onToast(`重新生成失败：${err?.message || err}`);
                  } finally {
                    setJoinBusy(false);
                  }
                }}
                className="btn btn-secondary"
              >
                {joinBusy ? '生成中…' : '重新生成'}
              </button>
            </div>
          </div>

          {joinResult && (
            <div className="space-y-4">
              <div className="rounded-[12px] bg-[var(--s2)] border hair p-4 space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-[13px] font-medium">方式一：SSHPanel Desktop 被控端配对串</span>
                  <button
                    type="button"
                    onClick={() => copyText(joinResult.bundle, '已复制配对串')}
                    className="btn btn-secondary btn-sm"
                  >
                    <Icon name="copy" className="w-3.5 h-3.5" />
                    <span>复制配对串</span>
                  </button>
                </div>
                <textarea className="code text-[12px]" rows={2} readOnly value={joinResult.bundle} />
              </div>

              <div className="rounded-[12px] bg-[var(--s2)] border hair p-4 space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-[13px] font-medium">
                    方式二：无界面 Linux 主机一行安装命令（自动下载 sp-node + 注册 systemd 自启）
                  </span>
                  <button
                    type="button"
                    onClick={() => copyText(joinResult.installCommand, '已复制一行安装命令')}
                    className="btn btn-primary btn-sm"
                  >
                    <Icon name="copy" className="w-3.5 h-3.5" />
                    <span>复制命令</span>
                  </button>
                </div>
                <textarea className="code text-[12px]" rows={3} readOnly value={joinResult.installCommand} />
              </div>

              <div className="rounded-[12px] bg-[var(--s2)] border hair p-4 space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-[13px] font-medium">
                    方式三：已手动安装 sp-node 时直接执行配对命令
                  </span>
                  <button
                    type="button"
                    onClick={() =>
                      copyText(
                        `sp-node join --bundle "${joinResult.bundle}"${joinLabel.trim() ? ` --name "${joinLabel.trim()}"` : ''}`,
                        '已复制 sp-node join 命令',
                      )
                    }
                    className="btn btn-secondary btn-sm"
                  >
                    <Icon name="copy" className="w-3.5 h-3.5" />
                    <span>复制命令</span>
                  </button>
                </div>
                <textarea
                  className="code text-[12px]"
                  rows={2}
                  readOnly
                  value={`sp-node join --bundle "${joinResult.bundle}"${joinLabel.trim() ? ` --name "${joinLabel.trim()}"` : ''}`}
                />
              </div>
            </div>
          )}
        </ModalShell>
      )}
    </div>
  );
};
