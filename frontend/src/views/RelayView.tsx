import React, { useEffect, useState } from 'react';
import { IS_MAC } from '../utils/platform';
import { api } from '../api/backend';
import type {
  HostMeta,
  JoinBundleResult,
  LocalNodeSetupResult,
  LocalSSHGuide,
  RelayNodeInfo,
  RelayProfile,
  RelayRuntimeState,
  ToastLevel,
} from '../types';
import { Icon, Tile } from '../components/Icons';
import { ModalShell } from '../components/Modals';
import type { ConfirmActionSpec } from '../components/ConfirmActionModal';
import { useI18n, type TKey } from '../i18n';
import { errorText, hasErrorMarker, payloadText } from '../i18n/errors';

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
  onToast: (msg: string, level?: ToastLevel) => void;
}

interface UnifiedRelayCard {
  key: string;
  endpoint: string;
  title: string;
  profile?: RelayProfile;
  hasMaster: boolean;
  hasNode: boolean;
}

const NODE_STATE_LABEL: Record<string, { textKey: TKey; dot: string; tone: 'ok' | 'warn' | 'err' | 'off' }> = {
  connected: { textKey: 'relay.nodeState.connected', dot: 'dot-ok', tone: 'ok' },
  external: { textKey: 'relay.nodeState.external', dot: 'dot-ok', tone: 'ok' },
  connecting: { textKey: 'relay.nodeState.connecting', dot: 'dot-warn', tone: 'warn' },
  reconnecting: { textKey: 'relay.nodeState.reconnecting', dot: 'dot-warn', tone: 'warn' },
  revoked: { textKey: 'relay.nodeState.revoked', dot: 'dot-err dot-still', tone: 'err' },
  error: { textKey: 'relay.nodeState.error', dot: 'dot-err dot-still', tone: 'err' },
  stopped: { textKey: 'relay.nodeState.stopped', dot: 'dot-off dot-still', tone: 'off' },
};

/** Fill {name} slots in a translated template with React nodes (for inline <b>/<code>). */
function richText(tmpl: string, parts: Record<string, React.ReactNode>): React.ReactNode[] {
  return tmpl.split(/(\{\w+\})/).map((seg, i) => {
    const m = /^\{(\w+)\}$/.exec(seg);
    return m && m[1] in parts ? <React.Fragment key={i}>{parts[m[1]]}</React.Fragment> : seg;
  });
}

function normEndpoint(raw?: string): string {
  return (raw || '').trim().replace(/\/+$/, '').toLowerCase();
}

function hostLabelFromEndpoint(ep: string): string {
  try {
    const normalized = ep.replace(/^wss:\/\//i, 'https://').replace(/^ws:\/\//i, 'http://');
    const u = new URL(normalized);
    return u.host || ep;
  } catch {
    return ep;
  }
}

function formatConnectedTime(unixSec?: number): string {
  if (!unixSec) return '';
  try {
    return new Date(unixSec * 1000).toLocaleTimeString([], {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
  } catch {
    return '';
  }
}

function toneBadgeStyle(tone: 'ok' | 'warn' | 'err' | 'off'): React.CSSProperties {
  if (tone === 'ok') {
    return {
      color: 'var(--ok)',
      background: 'color-mix(in srgb, var(--ok) 14%, transparent)',
      borderColor: 'color-mix(in srgb, var(--ok) 36%, transparent)',
    };
  }
  if (tone === 'warn') {
    return {
      color: 'var(--warn)',
      background: 'color-mix(in srgb, var(--warn) 14%, transparent)',
      borderColor: 'color-mix(in srgb, var(--warn) 36%, transparent)',
    };
  }
  if (tone === 'err') {
    return {
      color: 'var(--err)',
      background: 'color-mix(in srgb, var(--err) 14%, transparent)',
      borderColor: 'color-mix(in srgb, var(--err) 36%, transparent)',
    };
  }
  return {
    color: 'var(--mut)',
    background: 'var(--s2)',
    borderColor: 'var(--border)',
  };
}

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
  const { t } = useI18n();
  // Modals
  const [showDeploy, setShowDeploy] = useState(false);
  const [editRelay, setEditRelay] = useState<RelayProfile | null | undefined>(undefined);
  const [pairTarget, setPairTarget] = useState<RelayProfile | null>(null);
  const [showJoinAsNode, setShowJoinAsNode] = useState(false);

  // Deploy self-hosted Relay form
  const deployableHosts = hosts.filter((h) => !h.isLocal && h.osFamily !== 'windows' && h.connMode !== 'relay');
  const [depHostId, setDepHostId] = useState('');
  const [depName, setDepName] = useState('');
  const [depPort, setDepPort] = useState('7443');
  const [depPublicHost, setDepPublicHost] = useState('');
  const [depNoTls, setDepNoTls] = useState(false);
  const [deploying, setDeploying] = useState(false);

  // Add / Edit Relay profile (Master) form
  const [rpImportStr, setRpImportStr] = useState('');
  const [rpName, setRpName] = useState('');
  const [rpKind, setRpKind] = useState<'official' | 'self_hosted'>('self_hosted');
  const [rpEndpoint, setRpEndpoint] = useState('');
  const [rpToken, setRpToken] = useState('');
  const [rpFp, setRpFp] = useState('');
  const [rpBypassTun, setRpBypassTun] = useState(false);
  const [rpEnabled, setRpEnabled] = useState(true);
  const [rpTesting, setRpTesting] = useState(false);
  const [rpSaving, setRpSaving] = useState(false);
  const [rpBanner, setRpBanner] = useState<{ ok: boolean; msg: string } | null>(null);

  // Join bundle modal state (Master generating spr1... for targets)
  const [pairPostDeployNote, setPairPostDeployNote] = useState('');
  const [joinLabel, setJoinLabel] = useState('');
  const [joinTtl, setJoinTtl] = useState('30');
  const [joinMaxUses, setJoinMaxUses] = useState('1');
  const [joinBusy, setJoinBusy] = useState(false);
  const [joinResult, setJoinResult] = useState<JoinBundleResult | null>(null);

  // Local Desktop Controlled Node state
  const [sshGuide, setSshGuide] = useState<LocalSSHGuide | null>(null);
  const [showNodeSettings, setShowNodeSettings] = useState(false);
  const [pairBundle, setPairBundle] = useState('');
  const [localName, setLocalName] = useState('');
  const [localPort, setLocalPort] = useState('22');
  const [localAutoStart, setLocalAutoStart] = useState(true);
  const [localBypassTun, setLocalBypassTun] = useState(false);
  const [nodeBusy, setNodeBusy] = useState(false);
  const [remoteBusyId, setRemoteBusyId] = useState('');

  const localNodeSyncKey = localNode
    ? `${localNode.config.nodeId}|${localNode.config.relayEndpoint}|${localNode.config.nodeName}|${localNode.config.localSshPort}|${localNode.config.autoStart}|${localNode.config.bypassTun}`
    : '';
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
  }, [localNodeSyncKey]);

  const localPaired = Boolean(localNode?.config.nodeToken && localNode?.config.relayEndpoint);
  const localEndpointNorm = normEndpoint(localNode?.config.relayEndpoint);
  const localStatusMeta = NODE_STATE_LABEL[localNode?.status.state || 'stopped'] || NODE_STATE_LABEL.stopped;
  const localStatusText = t(localStatusMeta.textKey);
  const localOnline = localNode?.status.state === 'connected' || localNode?.status.state === 'external';

  // Build unified Relay card list: every Relay this machine participates in (Master, Controlled, or Full-Duplex Both)
  const unifiedCards: UnifiedRelayCard[] = [];
  let localMatchedMaster = false;

  for (const rp of relays) {
    const matchesLocal = localPaired && normEndpoint(rp.endpoint) === localEndpointNorm;
    if (matchesLocal) {
      localMatchedMaster = true;
    }
    unifiedCards.push({
      key: rp.id,
      endpoint: rp.endpoint,
      title: rp.name,
      profile: rp,
      hasMaster: true,
      hasNode: matchesLocal,
    });
  }

  if (localPaired && !localMatchedMaster && localNode) {
    unifiedCards.push({
      key: 'local-node-relay',
      endpoint: localNode.config.relayEndpoint,
      title: localNode.config.relayName || hostLabelFromEndpoint(localNode.config.relayEndpoint),
      hasMaster: false,
      hasNode: true,
    });
  }

  const totalOnlineNodes = Object.values(relayStates).reduce(
    (acc, st) => acc + (st.nodes || []).filter((n) => n.online).length,
    0,
  );

  const copyText = (text: string, msg: string) => {
    navigator.clipboard?.writeText(text).catch(() => {});
    onToast(msg);
  };

  const openDeployModal = () => {
    const first = deployableHosts[0];
    setDepHostId(first?.id || '');
    setDepName(first ? `${first.name} · Relay` : '');
    setDepPublicHost(first?.host || '');
    setDepPort('7443');
    setDepNoTls(false);
    setShowDeploy(true);
  };

  const openEditModal = (
    rp: RelayProfile | null,
    prefill?: { name?: string; endpoint?: string; certFingerprint?: string },
  ) => {
    setEditRelay(rp);
    setRpImportStr('');
    setRpName(rp?.name || prefill?.name || '');
    setRpKind(rp?.kind === 'official' ? 'official' : 'self_hosted');
    setRpEndpoint(rp?.endpoint || prefill?.endpoint || '');
    setRpToken('');
    setRpFp(rp?.certFingerprint || prefill?.certFingerprint || '');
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
      onToast(t('relay.pair.genFailed', { err: errorText(err) }), 'error');
    } finally {
      setJoinBusy(false);
    }
  };

  const runDeploy = async () => {
    const target = deployableHosts.find((h) => h.id === depHostId);
    if (!target) {
      onToast(t('relay.deploy.selectHost'), 'warn');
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
      onToast(t('relay.deploy.done', { name: saved.name }));
      void openPairModal(
        saved,
        t('relay.deploy.postNote', { host: target.name, port: depPort || 7443 }),
      );
    } catch (err: any) {
      if (hasErrorMarker(err, 'SUDO_PASSWORD_REQUIRED')) {
        onNeedSudo(target, t('relay.deploy.sudoAction', { host: target.name }), () => {
          void runDeploy();
        });
      } else {
        onToast(t('relay.deploy.failed', { err: errorText(err) }), 'error');
      }
    } finally {
      setDeploying(false);
    }
  };

  const handleTestRelay = async () => {
    setRpTesting(true);
    setRpBanner(null);
    try {
      const st = await api.testRelayConnectionByID(
        editRelay?.id || '',
        rpEndpoint.trim(),
        rpFp.trim(),
        rpToken.trim(),
        rpBypassTun,
      );
      if (!rpFp.trim() && st.certFingerprint) {
        setRpFp(st.certFingerprint);
      }
      setRpBanner({
        ok: true,
        msg: t('relay.edit.testOk', {
          version: st.version,
          ns: st.namespaceId,
          online: st.onlineNodes,
          total: st.totalNodes,
        }),
      });
    } catch (err: any) {
      setRpBanner({ ok: false, msg: errorText(err) });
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
      onToast(editRelay ? t('relay.edit.updated') : t('relay.edit.connected'));
    } catch (err: any) {
      setRpBanner({ ok: false, msg: errorText(err) });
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
          onOpenLogs(t('relay.remote.logsTitle', { name: rp.name }), res.logs || t('relay.remote.noLogs'));
        } else if (action === 'restart') {
          onToast(t('relay.remote.restarted', { name: rp.name, state: res.serviceState }));
          await onRelaysChanged();
        } else if (action === 'uninstall') {
          onToast(t('relay.remote.uninstalled', { name: rp.name }));
          await onRelaysChanged();
        }
      } catch (err: any) {
        const target = hosts.find((h) => h.id === rp.managedHostId);
        if (hasErrorMarker(err, 'SUDO_PASSWORD_REQUIRED') && target) {
          onNeedSudo(target, t('relay.remote.sudoAction', { name: rp.name }), () => {
            void run();
          });
        } else {
          onToast(t('relay.opFailed', { err: errorText(err) }), 'error');
        }
      } finally {
        setRemoteBusyId('');
      }
    };

    if (action === 'uninstall') {
      onRequestConfirm({
        title: t('relay.remote.uninstallTitle', { name: rp.name }),
        description: t('relay.remote.uninstallDesc'),
        risk: 'danger',
        confirmLabel: t('relay.remote.uninstallConfirm'),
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
      onToast(next ? t('relay.local.enabledToast') : t('relay.local.disabledToast'));
    } catch (err: any) {
      onToast(errorText(err), 'error');
    } finally {
      setNodeBusy(false);
    }
  };

  const handleJoinLocalToExistingRelay = async (rp: RelayProfile) => {
    setNodeBusy(true);
    try {
      const port = Number(localPort) || 22;
      const res = await api.pairLocalNodeWithRelay(rp.id, localName.trim(), port);
      onLocalNodeChanged(res);
      onToast(t('relay.local.joinedExisting', { name: rp.name }));
      await onRelaysChanged();
    } catch (err: any) {
      onToast(t('relay.local.joinFailed', { err: errorText(err) }), 'error');
    } finally {
      setNodeBusy(false);
    }
  };

  const handlePairWithBundleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!pairBundle.trim()) {
      onToast(t('relay.local.pasteBundle'), 'warn');
      return;
    }
    setNodeBusy(true);
    try {
      const port = Number(localPort) || 22;
      const res = await api.pairLocalNodeWithBundle(pairBundle.trim(), localName.trim(), port, localBypassTun);
      onLocalNodeChanged(res);
      setPairBundle('');
      setShowJoinAsNode(false);
      onToast(t('relay.local.paired', { name: res.config.nodeName }));
      await onRelaysChanged();
    } catch (err: any) {
      onToast(t('relay.local.pairFailed', { err: errorText(err) }), 'error');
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
      onToast(t('relay.local.settingsSaved'));
    } catch (err: any) {
      onToast(t('relay.saveFailed', { err: errorText(err) }), 'error');
    } finally {
      setNodeBusy(false);
    }
  };

  return (
    <div className="@container max-w-[1720px] mx-auto px-8 py-8 space-y-5 fade-in">
      {/* Page header: title + live badges, one-line summary, entry actions */}
      <section className="flex flex-wrap items-center justify-between gap-4">
        <div className="min-w-0">
          <div className="flex items-center gap-2.5 flex-wrap">
            <h1 className="text-[22px] font-semibold tracking-tight m-0">{t('relay.header.title')}</h1>
            <span className="pill pill-acc">
              <Icon name="route" className="w-3.5 h-3.5" />
              {t('relay.header.badge')}
            </span>
            {totalOnlineNodes > 0 && (
              <span className="pill">
                <span className="dot dot-ok dot-still" />
                {t('relay.header.onlineDevices', { count: totalOnlineNodes })}
              </span>
            )}
            {localPaired && (
              <span
                className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] border font-medium"
                style={toneBadgeStyle(localStatusMeta.tone)}
              >
                <span className={`dot ${localStatusMeta.dot}`} />
                {t('relay.header.localStatus', { status: localStatusText })}
              </span>
            )}
          </div>
          <p className="mt-1.5 text-[13px] text-[var(--mut)] m-0 max-w-[72ch] leading-relaxed">
            {richText(t('relay.header.summary'), {
              controller: <b>{t('relay.header.summaryController')}</b>,
              managed: <b>{t('relay.header.summaryManaged')}</b>,
              both: <b>{t('relay.header.summaryBoth')}</b>,
            })}
          </p>
        </div>
        <div className="flex items-center gap-1.5 flex-wrap">
          <button
            type="button"
            onClick={openDeployModal}
            className="btn btn-primary btn-sm"
            disabled={deployableHosts.length === 0}
            title={
              deployableHosts.length === 0
                ? t('relay.header.deployNoHostTip')
                : t('relay.header.deployTip')
            }
          >
            <Icon name="sparkles" className="w-3.5 h-3.5" />
            <span>{t('relay.header.deploy')}</span>
          </button>
          <button type="button" onClick={() => openEditModal(null)} className="btn btn-secondary btn-sm">
            <Icon name="globe" className="w-3.5 h-3.5" />
            <span>{t('relay.header.connectMaster')}</span>
          </button>
          <button type="button" onClick={() => setShowJoinAsNode(true)} className="btn btn-secondary btn-sm">
            <Icon name="laptop" className="w-3.5 h-3.5" />
            <span>{localPaired ? t('relay.header.changeNodeRelay') : t('relay.header.joinAsNode')}</span>
          </button>
        </div>
      </section>

      {/* Unified Relay Cards List: two columns once each card can keep ~690px */}
      <div
        className={
          unifiedCards.length >= 2
            ? 'grid grid-cols-1 @[1400px]:grid-cols-2 gap-5 items-start'
            : 'space-y-5'
        }
      >
        {unifiedCards.length === 0 ? (
          <div className="panel p-10 text-center space-y-4">
            <div className="inline-flex">
              <Tile icon="route" hue="#10b981" size={52} />
            </div>
            <div>
              <h3 className="text-[16px] font-semibold m-0">{t('relay.empty.title')}</h3>
              <p className="text-[13px] text-[var(--mut)] mt-1.5 max-w-[500px] mx-auto m-0">
                {richText(t('relay.empty.desc'), {
                  controllerMachine: <b>{t('relay.empty.controllerMachine')}</b>,
                  managedMachine: <b>{t('relay.empty.managedMachine')}</b>,
                  spm1: <code className="mono">spm1.</code>,
                  spr1: <code className="mono">spr1.</code>,
                })}
              </p>
            </div>
            <div className="flex items-center justify-center gap-2.5 pt-1 flex-wrap">
              {deployableHosts.length > 0 && (
                <button type="button" onClick={openDeployModal} className="btn btn-primary">
                  <Icon name="sparkles" className="w-4 h-4" />
                  <span>{t('relay.header.deploy')}</span>
                </button>
              )}
              <button type="button" onClick={() => openEditModal(null)} className="btn btn-secondary">
                <Icon name="globe" className="w-4 h-4" />
                <span>{t('relay.header.connectMaster')}</span>
              </button>
              <button type="button" onClick={() => setShowJoinAsNode(true)} className="btn btn-secondary">
                <Icon name="laptop" className="w-4 h-4" />
                <span>{t('relay.header.joinAsNode')}</span>
              </button>
            </div>
          </div>
        ) : (
          unifiedCards.map((card) => {
            const rp = card.profile;
            const st = rp ? relayStates[rp.id] : undefined;
            const nodes = st?.nodes || [];
            const onlineCount = nodes.filter((n) => n.online).length;
            const managedHost = rp ? hosts.find((h) => h.id === rp.managedHostId) : undefined;
            const busy = rp ? remoteBusyId === rp.id : false;

            return (
              <section key={card.key} className="panel overflow-hidden">
                {/* Unified Relay Card Header */}
                <div className="p-5 flex flex-wrap items-center justify-between gap-4 border-b hair">
                  <div className="flex items-center gap-3.5 min-w-0">
                    <Tile
                      icon={card.hasMaster ? (rp?.kind === 'official' ? 'globe' : 'server') : 'route'}
                      hue={card.hasMaster && card.hasNode ? '#6366f1' : '#10b981'}
                    />
                    <div className="min-w-0">
                      <div className="flex items-center gap-2 flex-wrap">
                        <h3 className="text-[16px] font-semibold m-0 truncate">{card.title}</h3>

                        {/* Role + Live Status Badges */}
                        {card.hasMaster && (
                          <span
                            className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] font-semibold border"
                            style={toneBadgeStyle(!rp?.enabled ? 'off' : st?.connected ? 'ok' : 'err')}
                          >
                            <span
                              className={`dot ${
                                !rp?.enabled
                                  ? 'dot-off dot-still'
                                  : st?.connected
                                    ? 'dot-ok dot-still'
                                    : 'dot-err dot-still'
                              }`}
                            />
                            {t('relay.card.masterBadge', {
                              state: !rp?.enabled
                                ? t('relay.card.masterDisabled')
                                : st?.connected
                                  ? t('relay.card.masterConnected')
                                  : t('relay.card.masterDisconnected'),
                            })}
                          </span>
                        )}

                        {card.hasNode && (
                          <span
                            className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] font-semibold border"
                            style={toneBadgeStyle(localStatusMeta.tone)}
                          >
                            <span className={`dot ${localStatusMeta.dot}`} />
                            {t('relay.card.localBadge', { status: localStatusText })}
                          </span>
                        )}

                        {rp?.certFingerprint && (
                          <span className="pill text-[11px]" title={rp.certFingerprint}>
                            <Icon name="shield" className="w-3 h-3" />
                            {t('relay.card.fpPinned')}
                          </span>
                        )}
                        {st?.version && (
                          <span className="text-[12px] text-[var(--mut)] mono">v{st.version}</span>
                        )}
                      </div>

                      <div className="mt-1 text-[12px] text-[var(--mut)] mono truncate">
                        {card.endpoint}
                        {managedHost ? t('relay.card.managedHost', { name: managedHost.name }) : ''}
                        {st?.lastError ? t('relay.card.masterError', { err: payloadText(st.lastErrorInfo, st.lastError) }) : ''}
                      </div>
                    </div>
                  </div>

                  {/* Card Header Actions */}
                  <div className="flex items-center gap-2 flex-wrap">
                    {rp ? (
                      <>
                        <button
                          type="button"
                          onClick={() => openPairModal(rp)}
                          className="btn btn-primary btn-sm"
                          disabled={!rp.enabled}
                        >
                          <Icon name="link" className="w-3.5 h-3.5" />
                          <span>{t('relay.card.getPairing')}</span>
                        </button>
                        <button
                          type="button"
                          onClick={async () => {
                            try {
                              const bundle = await api.exportRelayMasterBundle(rp.id);
                              copyText(bundle, t('relay.card.masterBundleCopied'));
                            } catch (err: any) {
                              onToast(t('relay.card.exportFailed', { err: errorText(err) }), 'error');
                            }
                          }}
                          className="btn btn-secondary btn-sm"
                          title={t('relay.card.masterBundleTip')}
                        >
                          <Icon name="copy" className="w-3.5 h-3.5" />
                          <span>{t('relay.card.masterBundle')}</span>
                        </button>
                        <button
                          type="button"
                          onClick={async () => {
                            try {
                              await api.refreshRelayNodes(rp.id);
                              onToast(t('relay.card.refreshed', { name: rp.name }));
                            } catch (err: any) {
                              onToast(t('relay.card.refreshFailed', { err: errorText(err) }), 'error');
                            }
                          }}
                          className="btn btn-secondary btn-sm btn-icon"
                          title={t('relay.card.refreshTip')}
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
                              {t('relay.card.restartService')}
                            </button>
                            <button
                              type="button"
                              disabled={busy}
                              onClick={() => handleManageRemote(rp, 'logs')}
                              className="btn btn-secondary btn-sm"
                            >
                              {t('relay.card.logs')}
                            </button>
                          </>
                        )}
                        <button
                          type="button"
                          onClick={() => openEditModal(rp)}
                          className="btn btn-ghost btn-sm btn-icon"
                          title={t('relay.card.editTip')}
                        >
                          <Icon name="edit" className="w-3.5 h-3.5" />
                        </button>
                        {managedHost ? (
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => handleManageRemote(rp, 'uninstall')}
                            className="btn btn-danger btn-sm"
                            title={t('relay.card.uninstallTip')}
                          >
                            <Icon name="trash" className="w-3.5 h-3.5" />
                            <span>{t('relay.card.uninstall')}</span>
                          </button>
                        ) : (
                          <button
                            type="button"
                            onClick={() =>
                              onRequestConfirm({
                                title: t('relay.card.removeTitle', { name: rp.name }),
                                description: t('relay.card.removeDesc'),
                                risk: 'danger',
                                confirmLabel: t('relay.card.removeConfirm'),
                                onConfirm: async () => {
                                  await api.deleteRelayProfile(rp.id);
                                  await onRelaysChanged();
                                  onToast(t('relay.card.removed', { name: rp.name }));
                                },
                              })
                            }
                            className="btn btn-danger btn-sm"
                            title={t('relay.card.removeTip')}
                          >
                            <Icon name="trash" className="w-3.5 h-3.5" />
                            <span>{t('relay.card.remove')}</span>
                          </button>
                        )}
                      </>
                    ) : (
                      /* Pure Controlled-Only Relay Card Actions */
                      <>
                        <button
                          type="button"
                          onClick={() =>
                            openEditModal(null, {
                              name: card.title,
                              endpoint: card.endpoint,
                              certFingerprint: localNode?.config.certFingerprint || '',
                            })
                          }
                          className="btn btn-secondary btn-sm"
                          title={t('relay.card.enableMasterTip')}
                        >
                          <Icon name="globe" className="w-3.5 h-3.5" />
                          <span>{t('relay.card.enableMaster')}</span>
                        </button>
                      </>
                    )}
                  </div>
                </div>

                {/* SECTION A (Inside Card): LOCAL CONTROLLED NODE STATUS & CONTROLS */}
                {card.hasNode && localNode && (
                  <div className={`p-5 space-y-3.5 ${card.hasMaster ? 'border-b hair' : ''}`}>
                    {/* Primary Live Connection Banner */}
                    <div
                      className="rounded-[14px] px-4 py-3.5 border flex flex-wrap items-center justify-between gap-3"
                      style={
                        localOnline
                          ? {
                              borderColor: 'color-mix(in srgb, var(--ok) 40%, transparent)',
                              background: 'color-mix(in srgb, var(--ok) 11%, transparent)',
                            }
                          : localStatusMeta.tone === 'warn'
                            ? {
                                borderColor: 'color-mix(in srgb, var(--warn) 40%, transparent)',
                                background: 'color-mix(in srgb, var(--warn) 11%, transparent)',
                              }
                            : localStatusMeta.tone === 'err'
                              ? {
                                  borderColor: 'color-mix(in srgb, var(--err) 40%, transparent)',
                                  background: 'color-mix(in srgb, var(--err) 10%, transparent)',
                                }
                              : {
                                  borderColor: 'var(--border)',
                                  background: 'var(--s2)',
                                }
                      }
                    >
                      <div className="flex items-center gap-3 min-w-0 flex-1">
                        <span className={`dot ${localStatusMeta.dot} shrink-0`} />
                        <div className="min-w-0">
                          <div
                            className="text-[14px] font-semibold flex items-center gap-2 flex-wrap"
                            style={{
                              color:
                                localOnline
                                  ? 'var(--ok)'
                                  : localStatusMeta.tone === 'warn'
                                    ? 'var(--warn)'
                                    : localStatusMeta.tone === 'err'
                                      ? 'var(--err)'
                                      : 'var(--foreground)',
                            }}
                          >
                            <span>
                              {localNode.status.state === 'connected'
                                ? t('relay.local.stateConnected', { name: localNode.config.nodeName })
                                : localNode.status.state === 'external'
                                  ? t('relay.local.stateExternal', { name: localNode.config.nodeName })
                                  : localNode.status.state === 'stopped'
                                    ? t('relay.local.stateStopped', { name: localNode.config.nodeName })
                                    : localNode.status.state === 'revoked'
                                      ? t('relay.local.stateRevoked', { name: localNode.config.nodeName })
                                      : t('relay.local.stateConnecting', { name: localNode.config.nodeName })}
                            </span>
                            {localOnline && (
                              <span
                                className="inline-flex items-center px-2 py-0.5 rounded-full text-[10px] font-bold text-white"
                                style={{ background: 'var(--ok)' }}
                              >
                                ONLINE
                              </span>
                            )}
                          </div>
                          <div className="text-[12px] text-[var(--mut)] mono mt-0.5 truncate">
                            NodeID: {localNode.config.nodeId}
                            {localNode.status.connectedSince
                              ? t('relay.local.onlineSince', { time: formatConnectedTime(localNode.status.connectedSince) })
                              : ''}
                            {localOnline ? t('relay.local.activeSessions', { count: localNode.status.activeStreams || 0 }) : ''}
                            {localNode.status.state === 'external' && localNode.status.externalPid
                              ? t('relay.local.pid', { pid: localNode.status.externalPid })
                              : ''}
                            {localNode.status.lastError
                              ? ` · ${payloadText(localNode.status.lastErrorInfo, localNode.status.lastError)}`
                              : ''}
                          </div>
                        </div>
                      </div>

                      <div className="flex items-center gap-2 flex-wrap">
                        {localNode.status.state === 'external' ? (
                          <button
                            type="button"
                            disabled={nodeBusy}
                            onClick={async () => {
                              const res = await api.getLocalNodeState();
                              onLocalNodeChanged(res);
                              onToast(
                                res.status.state === 'external'
                                  ? t('relay.local.stillExternal', { pid: res.status.externalPid || '?' })
                                  : t('relay.local.externalStopped'),
                              );
                            }}
                            className="btn btn-secondary btn-sm"
                          >
                            <Icon name="refresh" className="w-3.5 h-3.5" />
                            <span>{t('relay.local.refreshStatus')}</span>
                          </button>
                        ) : (
                          <button
                            type="button"
                            disabled={nodeBusy}
                            onClick={() => handleToggleLocalNode(!localNode.config.enabled)}
                            className={
                              localNode.config.enabled
                                ? 'btn btn-danger btn-sm border border-red-500/35 bg-red-500/10'
                                : 'btn btn-primary btn-sm'
                            }
                          >
                            <Icon name={localNode.config.enabled ? 'stop' : 'play'} className="w-3.5 h-3.5" />
                            <span>{localNode.config.enabled ? t('relay.local.disconnect') : t('relay.local.goOnline')}</span>
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => setShowNodeSettings((v) => !v)}
                          className="btn btn-secondary btn-sm"
                        >
                          <Icon name="cog" className="w-3.5 h-3.5" />
                          <span>{showNodeSettings ? t('relay.local.hideSettings') : t('relay.local.settings')}</span>
                        </button>
                      </div>
                    </div>

                    {/* Compact Local SSH Status Row */}
                    {sshGuide && (
                      <div
                        className="rounded-[12px] px-4 py-2.5 border flex flex-wrap items-center justify-between gap-3 text-[12px]"
                        style={
                          sshGuide.ready
                            ? {
                                borderColor: 'color-mix(in srgb, var(--ok) 25%, transparent)',
                                background: 'color-mix(in srgb, var(--ok) 5%, transparent)',
                              }
                            : {
                                borderColor: 'color-mix(in srgb, var(--warn) 35%, transparent)',
                                background: 'color-mix(in srgb, var(--warn) 10%, transparent)',
                              }
                        }
                      >
                        <div className="flex items-center gap-2.5 min-w-0 flex-1">
                          <Icon
                            name={sshGuide.ready ? 'check' : 'alert'}
                            className="w-4 h-4 shrink-0"
                          />
                          <div className="min-w-0">
                            <span className="font-medium">
                              {sshGuide.title} (127.0.0.1:{sshGuide.port}) ·{' '}
                              {sshGuide.ready ? t('relay.local.sshReady') : t('relay.local.sshNotListening')}
                            </span>
                            {!sshGuide.ready && (
                              <span className="text-[var(--mut)] ml-2">{sshGuide.description}</span>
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
                              {t('relay.local.enableSsh')}
                            </button>
                          )}
                          <button
                            type="button"
                            onClick={async () => {
                              const g = await api.getLocalSSHGuide(Number(localPort) || 22);
                              setSshGuide(g);
                              onToast(g.ready ? t('relay.local.sshCheckOk') : t('relay.local.sshCheckFail'), g.ready ? 'success' : 'error');
                            }}
                            className="btn btn-ghost btn-sm"
                          >
                            {t('relay.local.recheck')}
                          </button>
                        </div>
                      </div>
                    )}

                    {/* Collapsible Local Controlled Node Settings */}
                    {showNodeSettings && (
                      <div className="rounded-[12px] bg-[var(--s2)] border hair p-4 space-y-4">
                        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                          <div>
                            <label className="label">{t('relay.local.displayName')}</label>
                            <input
                              className="field"
                              value={localName}
                              onChange={(e) => setLocalName(e.target.value)}
                            />
                          </div>
                          <div>
                            <label className="label">{t('relay.local.sshPort')}</label>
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
                            <span>{t('relay.local.autoStart')}</span>
                          </label>
                          {IS_MAC && (
                          <label className="flex items-center gap-2 cursor-pointer">
                            <input
                              type="checkbox"
                              checked={localBypassTun}
                              onChange={(e) => setLocalBypassTun(e.target.checked)}
                            />
                            <span>{t('relay.local.bypassTun')}</span>
                          </label>
                          )}
                        </div>
                        <div className="flex items-center justify-between gap-2 pt-1 flex-wrap">
                          <button
                            type="button"
                            disabled={nodeBusy}
                            onClick={() =>
                              onRequestConfirm({
                                title: t('relay.local.unpairTitle'),
                                description: t('relay.local.unpairDesc'),
                                risk: 'danger',
                                confirmLabel: t('relay.local.unpairConfirm'),
                                onConfirm: async () => {
                                  const res = await api.unpairLocalNode();
                                  onLocalNodeChanged(res);
                                  setShowNodeSettings(false);
                                  onToast(t('relay.local.unpaired'));
                                },
                              })
                            }
                            className="btn btn-danger btn-sm"
                          >
                            {t('relay.local.unpair')}
                          </button>
                          <button
                            type="button"
                            disabled={nodeBusy}
                            onClick={handleSaveLocalNodeSettings}
                            className="btn btn-primary btn-sm"
                          >
                            {t('relay.local.saveSettings')}
                          </button>
                        </div>
                      </div>
                    )}
                  </div>
                )}

                {/* SECTION B (Inside Card): MASTER MANAGED NODES LIST */}
                {card.hasMaster && rp && (
                  <div className="p-5 space-y-3">
                    <div className="flex items-center justify-between flex-wrap gap-2">
                      <span className="text-[12px] font-medium text-[var(--mut)]">
                        {t('relay.nodes.heading', { online: onlineCount, total: nodes.length })}
                      </span>
                      {!localPaired && (
                        <button
                          type="button"
                          disabled={nodeBusy || !st?.connected}
                          onClick={() => handleJoinLocalToExistingRelay(rp)}
                          className="btn btn-ghost btn-sm text-[12px]"
                          title={t('relay.nodes.joinSelfTip')}
                        >
                          <Icon name="laptop" className="w-3.5 h-3.5" />
                          <span>{t('relay.nodes.joinSelf')}</span>
                        </button>
                      )}
                    </div>

                    {nodes.length === 0 ? (
                      <div className="rounded-[12px] bg-[var(--s2)] border hair px-4 py-4 text-[13px] text-[var(--mut)]">
                        {richText(t('relay.nodes.empty'), { cmd: <code className="mono">sp-relay invite</code> })}
                      </div>
                    ) : (
                      <div className="space-y-2">
                        {nodes.map((n) => {
                          const existingHost = hosts.find(
                            (h) => h.connMode === 'relay' && h.relayId === rp.id && h.relayNodeId === n.nodeId,
                          );
                          const isSelfNode = localPaired && localNode?.config.nodeId === n.nodeId;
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
                                    {isSelfNode && (
                                      <span className="pill pill-acc text-[11px]">{t('relay.nodes.self')}</span>
                                    )}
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
                                          color: n.sshReady ? 'var(--ok)' : 'var(--warn)',
                                        }}
                                      >
                                        {n.sshReady
                                          ? t('relay.nodes.sshReady', { port: n.sshPort || 22 })
                                          : t('relay.nodes.sshOff', { port: n.sshPort || 22 })}
                                      </span>
                                    )}
                                  </div>
                                  <div className="text-[12px] text-[var(--mut)] mono mt-0.5 truncate">
                                    ID: {n.nodeId}
                                    {n.hostname ? ` · ${n.hostname}` : ''}
                                    {n.remoteIp ? t('relay.nodes.from', { ip: n.remoteIp }) : ''}
                                    {n.activeStreams > 0 ? t('relay.nodes.activeStreams', { count: n.activeStreams }) : ''}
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
                                    <span>{t('relay.nodes.openHost')}</span>
                                  </button>
                                ) : (
                                  <button
                                    type="button"
                                    onClick={() => onAddHostFromNode(rp, n)}
                                    className="btn btn-primary btn-sm"
                                  >
                                    <Icon name="plus" className="w-3.5 h-3.5" />
                                    <span>{t('relay.nodes.addHost')}</span>
                                  </button>
                                )}
                                <button
                                  type="button"
                                  onClick={() =>
                                    onRequestConfirm({
                                      title: t('relay.nodes.revokeTitle', { name: n.name }),
                                      description: t('relay.nodes.revokeDesc'),
                                      risk: 'danger',
                                      confirmLabel: t('relay.nodes.revokeConfirm'),
                                      onConfirm: async () => {
                                        await api.revokeRelayNode(rp.id, n.nodeId);
                                        onToast(t('relay.nodes.revoked', { name: n.name }));
                                      },
                                    })
                                  }
                                  className="btn btn-ghost btn-sm btn-icon text-[var(--mut)] hover:text-red-400"
                                  title={t('relay.nodes.revokeTip')}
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
                )}
              </section>
            );
          })
        )}
      </div>

      {/* MODAL 1: ONE-CLICK DEPLOY SELF-HOSTED RELAY */}
      {showDeploy && (
        <ModalShell
          title={t('relay.header.deploy')}
          sub={t('relay.deploy.sub')}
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
                {t('common.cancel')}
              </button>
              <button
                type="button"
                disabled={deploying || !depHostId}
                onClick={runDeploy}
                className="btn btn-primary"
              >
                {deploying ? t('relay.deploy.deploying') : t('relay.deploy.start')}
              </button>
            </>
          }
        >
          <div>
            <label className="label">{t('relay.deploy.targetHost')}</label>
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
              <label className="label">{t('relay.deploy.name')}</label>
              <input
                className="field"
                value={depName}
                onChange={(e) => setDepName(e.target.value)}
                placeholder={t('relay.deploy.namePh')}
              />
            </div>
            <div>
              <label className="label">{t('relay.deploy.port')}</label>
              <input
                className="field mono"
                type="number"
                value={depPort}
                onChange={(e) => setDepPort(e.target.value)}
              />
            </div>
          </div>
          <div>
            <label className="label">{t('relay.deploy.publicHost')}</label>
            <input
              className="field mono"
              value={depPublicHost}
              onChange={(e) => setDepPublicHost(e.target.value)}
              placeholder={t('relay.deploy.publicHostPh')}
            />
          </div>
          <label className="flex items-center gap-2 text-[13px] cursor-pointer">
            <input
              type="checkbox"
              checked={depNoTls}
              onChange={(e) => setDepNoTls(e.target.checked)}
            />
            <span>{t('relay.deploy.noTls')}</span>
          </label>
        </ModalShell>
      )}

      {/* MODAL 2: CONNECT / EDIT RELAY AS MASTER */}
      {editRelay !== undefined && (
        <form onSubmit={handleSaveRelay}>
          <ModalShell
            title={editRelay ? t('relay.edit.titleEdit') : t('relay.edit.titleNew')}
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
                    {rpTesting ? t('relay.edit.testing') : t('relay.edit.test')}
                  </button>
                  {editRelay && (
                    <button
                      type="button"
                      onClick={() => {
                        const target = editRelay;
                        onRequestConfirm({
                          title: t('relay.edit.removeLocalTitle', { name: target.name }),
                          description: t('relay.edit.removeLocalDesc'),
                          risk: 'danger',
                          confirmLabel: t('relay.edit.removeLocal'),
                          onConfirm: async () => {
                            await api.deleteRelayProfile(target.id);
                            setEditRelay(undefined);
                            await onRelaysChanged();
                            onToast(t('relay.edit.removedLocal', { name: target.name }));
                          },
                        });
                      }}
                      className="btn btn-danger btn-sm"
                    >
                      {t('relay.edit.removeLocal')}
                    </button>
                  )}
                </div>
                <div className="flex items-center gap-2">
                  <button type="button" onClick={() => setEditRelay(undefined)} className="btn btn-ghost">
                    {t('common.cancel')}
                  </button>
                  <button type="submit" disabled={rpSaving} className="btn btn-primary">
                    {rpSaving ? t('common.saving') : t('common.save')}
                  </button>
                </div>
              </div>
            }
          >
            {!editRelay && (
              <div className="rounded-[12px] bg-[var(--s2)] border hair p-3.5 space-y-2">
                <div className="text-[12px] font-medium text-[var(--mut)]">
                  {richText(t('relay.edit.quickImport'), {
                    cmd: <code className="mono">sp-relay info</code>,
                    spm1: <code className="mono">spm1...</code>,
                  })}
                </div>
                <div className="flex items-center gap-2">
                  <input
                    className="field mono flex-1"
                    value={rpImportStr}
                    onChange={(e) => setRpImportStr(e.target.value)}
                    placeholder={t('relay.edit.importPh')}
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
                        setRpBanner({
                          ok: true,
                          msg: t('relay.edit.imported'),
                        });
                      } catch (err: any) {
                        setRpBanner({ ok: false, msg: errorText(err) });
                      }
                    }}
                    className="btn btn-secondary btn-sm shrink-0"
                  >
                    {t('relay.edit.parse')}
                  </button>
                </div>
              </div>
            )}
            <div>
              <label className="label">{t('relay.edit.kind')}</label>
              <div className="seg">
                <button
                  type="button"
                  className={rpKind === 'official' ? 'on' : ''}
                  onClick={() => setRpKind('official')}
                >
                  {t('relay.edit.kindOfficial')}
                </button>
                <button
                  type="button"
                  className={rpKind === 'self_hosted' ? 'on' : ''}
                  onClick={() => setRpKind('self_hosted')}
                >
                  {t('relay.edit.kindSelfHosted')}
                </button>
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label className="label">{t('relay.edit.name')}</label>
                <input
                  className="field"
                  required
                  value={rpName}
                  onChange={(e) => setRpName(e.target.value)}
                  placeholder={rpKind === 'official' ? t('relay.edit.namePhOfficial') : t('relay.edit.namePhSelfHosted')}
                />
              </div>
              <div>
                <label className="label">{t('relay.edit.endpoint')}</label>
                <input
                  className="field mono"
                  required
                  value={rpEndpoint}
                  onChange={(e) => setRpEndpoint(e.target.value)}
                  placeholder="wss://relay.example.com"
                />
              </div>
            </div>
            <div>
              <label className="label">{t('relay.edit.token')}</label>
              <input
                type="password"
                className="field mono"
                required={!editRelay}
                value={rpToken}
                onChange={(e) => setRpToken(e.target.value)}
                placeholder={editRelay ? t('relay.edit.tokenPhKeep') : 'spm_...'}
              />
            </div>
            <div>
              <label className="label">{t('relay.edit.fp')}</label>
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
                <span>{t('relay.edit.enabled')}</span>
              </label>
              {IS_MAC && (
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={rpBypassTun}
                  onChange={(e) => setRpBypassTun(e.target.checked)}
                />
                <span>{t('relay.edit.bypassTun')}</span>
              </label>
              )}
            </div>
            {rpBanner && (
              <div
                className="rounded-[10px] px-3.5 py-2.5 text-[13px] border"
                style={toneBadgeStyle(rpBanner.ok ? 'ok' : 'err')}
              >
                {rpBanner.msg}
              </div>
            )}
          </ModalShell>
        </form>
      )}

      {/* MODAL 3: JOIN RELAY AS LOCAL CONTROLLED NODE (spr1...) */}
      {showJoinAsNode && (
        <form onSubmit={handlePairWithBundleSubmit}>
          <ModalShell
            title={localPaired ? t('relay.join.titleChange') : t('relay.join.titleNew')}
            sub={t('relay.join.sub')}
            closeOnBackdrop={false}
            onClose={() => !nodeBusy && setShowJoinAsNode(false)}
            footer={
              <>
                <button
                  type="button"
                  disabled={nodeBusy}
                  onClick={() => setShowJoinAsNode(false)}
                  className="btn btn-ghost"
                >
                  {t('common.cancel')}
                </button>
                <button
                  type="submit"
                  disabled={nodeBusy || !pairBundle.trim()}
                  className="btn btn-primary"
                >
                  {nodeBusy ? t('relay.join.pairing') : t('relay.join.submit')}
                </button>
              </>
            }
          >
            <div>
              <label className="label">{t('relay.join.bundle')}</label>
              <textarea
                className="code"
                rows={3}
                spellCheck={false}
                required
                value={pairBundle}
                onChange={(e) => setPairBundle(e.target.value)}
                placeholder={t('relay.join.bundlePh')}
              />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label className="label">{t('relay.local.displayName')}</label>
                <input
                  className="field"
                  value={localName}
                  onChange={(e) => setLocalName(e.target.value)}
                  placeholder={t('relay.join.namePh')}
                />
              </div>
              <div>
                <label className="label">{t('relay.local.sshPort')}</label>
                <input
                  className="field mono"
                  type="number"
                  value={localPort}
                  onChange={(e) => setLocalPort(e.target.value)}
                />
              </div>
            </div>
            {IS_MAC && (
            <label className="flex items-center gap-2 text-[13px] cursor-pointer">
              <input
                type="checkbox"
                checked={localBypassTun}
                onChange={(e) => setLocalBypassTun(e.target.checked)}
              />
              <span>{t('relay.local.bypassTun')}</span>
            </label>
            )}
          </ModalShell>
        </form>
      )}

      {/* MODAL 4: GENERATE PAIR BUNDLE / HEADLESS CLI INSTALL COMMAND */}
      {pairTarget && (
        <ModalShell
          title={t('relay.pair.title', { name: pairTarget.name })}
          sub={t('relay.pair.sub')}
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
              {t('common.done')}
            </button>
          }
        >
          {pairPostDeployNote && (
            <div
              className="rounded-[12px] px-4 py-3 text-[13px] border"
              style={toneBadgeStyle('ok')}
            >
              {pairPostDeployNote}
            </div>
          )}
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 items-end">
            <div>
              <label className="label">{t('relay.pair.label')}</label>
              <input
                className="field"
                value={joinLabel}
                onChange={(e) => setJoinLabel(e.target.value)}
                placeholder={t('relay.pair.labelPh')}
              />
            </div>
            <div>
              <label className="label">{t('relay.pair.ttl')}</label>
              <input
                className="field mono"
                type="number"
                value={joinTtl}
                onChange={(e) => setJoinTtl(e.target.value)}
              />
            </div>
            <div className="flex items-end gap-2">
              <div className="flex-1">
                <label className="label">{t('relay.pair.maxUses')}</label>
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
                    onToast(t('relay.pair.regenFailed', { err: errorText(err) }), 'error');
                  } finally {
                    setJoinBusy(false);
                  }
                }}
                className="btn btn-secondary"
              >
                {joinBusy ? t('relay.pair.generating') : t('relay.pair.regen')}
              </button>
            </div>
          </div>

          {joinResult && (
            <div className="space-y-4">
              <div className="rounded-[12px] bg-[var(--s2)] border hair p-4 space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-[13px] font-medium">{t('relay.pair.opt1')}</span>
                  <button
                    type="button"
                    onClick={() => copyText(joinResult.bundle, t('relay.pair.bundleCopied'))}
                    className="btn btn-secondary btn-sm"
                  >
                    <Icon name="copy" className="w-3.5 h-3.5" />
                    <span>{t('relay.pair.copyBundle')}</span>
                  </button>
                </div>
                <textarea className="code text-[12px]" rows={2} readOnly value={joinResult.bundle} />
              </div>

              <div className="rounded-[12px] bg-[var(--s2)] border hair p-4 space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-[13px] font-medium">
                    {t('relay.pair.opt2')}
                  </span>
                  <button
                    type="button"
                    onClick={() => copyText(joinResult.installCommand, t('relay.pair.installCopied'))}
                    className="btn btn-primary btn-sm"
                  >
                    <Icon name="copy" className="w-3.5 h-3.5" />
                    <span>{t('relay.pair.copyCmd')}</span>
                  </button>
                </div>
                <textarea className="code text-[12px]" rows={3} readOnly value={joinResult.installCommand} />
              </div>

              <div className="rounded-[12px] bg-[var(--s2)] border hair p-4 space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-[13px] font-medium">
                    {t('relay.pair.opt3')}
                  </span>
                  <button
                    type="button"
                    onClick={() =>
                      copyText(
                        `sp-node join --bundle "${joinResult.bundle}"${joinLabel.trim() ? ` --name "${joinLabel.trim()}"` : ''}`,
                        t('relay.pair.joinCopied'),
                      )
                    }
                    className="btn btn-secondary btn-sm"
                  >
                    <Icon name="copy" className="w-3.5 h-3.5" />
                    <span>{t('relay.pair.copyCmd')}</span>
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
