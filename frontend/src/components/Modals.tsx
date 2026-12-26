import React, { useEffect, useState } from 'react';
import { IS_MAC } from '../utils/platform';
import { api } from '../api/backend';
import type {
  CandidateDir,
  DirScanResult,
  DiscoveredItem,
  GitCredMeta,
  GitRepoBinding,
  HostGroup,
  HostMeta,
  QuickAction,
  RelayProfile,
  RelayRuntimeState,
  ServiceGroup,
  Settings,
  SystemdUnitBlock,
  WorkbenchItem,
  ToastLevel,
} from '../types';
import { HOST_HUES, Icon, KIND_META, Tile } from './Icons';
import { RemoteFilePickerModal } from './RemoteFilePickerModal';
import { CLOUD_PROVIDERS } from '../utils/cloudProviders';
import { applyTheme, normalizeTheme, type ThemePref } from '../utils/theme';
import { useI18n, type LangPref } from '../i18n';
import { applyLanguage } from '../i18n/apply';
import { errorText, hasErrorCode } from '../i18n/errors';

export const ModalShell: React.FC<{
  title: string;
  sub?: React.ReactNode;
  wide?: boolean;
  closeOnBackdrop?: boolean;
  onClose: () => void;
  footer?: React.ReactNode;
  children: React.ReactNode;
}> = ({ title, sub, wide, closeOnBackdrop = true, onClose, footer, children }) => (
  <div
    className="fixed inset-0 z-40 overlay flex items-center justify-center p-4"
    onClick={(e) => {
      if (closeOnBackdrop && e.target === e.currentTarget) onClose();
    }}
  >
    <div
      className="sheet pop-in w-full max-h-[88vh] overflow-y-auto scroll"
      style={{ maxWidth: wide ? 740 : 560 }}
    >
      <div className="px-6 pt-6 flex items-start justify-between gap-4">
        <div>
          <h3 className="text-[18px] font-semibold tracking-tight m-0">{title}</h3>
          {sub && <p className="mt-1 text-[13px] text-[var(--mut)] m-0">{sub}</p>}
        </div>
        <button type="button" onClick={onClose} className="btn btn-ghost btn-sm btn-icon">
          <Icon name="x" className="w-3.5 h-3.5" />
        </button>
      </div>
      <div className="p-6 space-y-5">{children}</div>
      {footer && (
        <div className="px-6 py-4 border-t hair flex justify-end gap-2 bg-[var(--s1)] rounded-b-[20px]">
          {footer}
        </div>
      )}
    </div>
  </div>
);

// ==================== HOST MODAL ====================
export interface HostModalPrefill {
  name?: string;
  alias?: string;
  osFamily?: 'linux' | 'windows' | 'darwin';
  connMode?: 'direct' | 'relay' | 'jump';
  relayId?: string;
  relayNodeId?: string;
  username?: string;
  hostKeyPub?: string;
}

export const HostModal: React.FC<{
  editHost?: HostMeta | null;
  prefill?: HostModalPrefill | null;
  allHosts?: HostMeta[];
  hostGroups?: HostGroup[];
  relays?: RelayProfile[];
  relayStates?: Record<string, RelayRuntimeState>;
  onClose: () => void;
  onSaved: (h: HostMeta) => void;
  onDelete?: (id: string) => void;
  onHostKeyReset?: (h: HostMeta) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}> = ({ editHost, prefill, allHosts = [], hostGroups = [], relays = [], relayStates = {}, onClose, onSaved, onDelete, onHostKeyReset, onToast }) => {
  const { t } = useI18n();
  const initConnMode: 'direct' | 'relay' | 'jump' =
    editHost?.connMode === 'relay' || (!editHost && prefill?.connMode === 'relay')
      ? 'relay'
      : editHost?.connMode === 'jump' || (!editHost && prefill?.connMode === 'jump')
        ? 'jump'
        : 'direct';

  const [connMode, setConnMode] = useState<'direct' | 'relay' | 'jump'>(initConnMode);
  const [relayId, setRelayId] = useState(editHost?.relayId || prefill?.relayId || relays[0]?.id || '');
  const [relayNodeId, setRelayNodeId] = useState(editHost?.relayNodeId || prefill?.relayNodeId || '');
  const [jumpHostId, setJumpHostId] = useState(editHost?.jumpHostId || '');
  const [cloudProvider, setCloudProvider] = useState(editHost?.cloudProvider || '');
  const [groupId, setGroupId] = useState(editHost?.groupId || '');

  const [name, setName] = useState(editHost?.name || prefill?.name || '');
  const [alias, setAlias] = useState(editHost?.alias || prefill?.alias || '');
  const [host, setHost] = useState(editHost?.host || '');
  const [port, setPort] = useState(String(editHost?.port || 22));
  const [username, setUsername] = useState(
    editHost?.username || prefill?.username || (prefill?.osFamily === 'windows' ? 'Administrator' : 'root'),
  );
  const [authType, setAuthType] = useState<'ssh_key' | 'password'>(editHost?.authType === 'password' ? 'password' : 'ssh_key');
  const [password, setPassword] = useState('');
  const [privateKeyPem, setPrivateKeyPem] = useState('');
  const [passphrase, setPassphrase] = useState('');
  const [bypassTun, setBypassTun] = useState(editHost ? editHost.bypassTun : true);
  const [allowAgent, setAllowAgent] = useState(editHost ? editHost.allowAgent : false);
  const [hue, setHue] = useState(editHost?.hue || HOST_HUES[0]);
  const [nginxDir, setNginxDir] = useState(editHost?.nginxDir || '/etc/nginx/conf.d');
  const [hostKeyPub, setHostKeyPub] = useState(editHost?.hostKeyPub || prefill?.hostKeyPub || '');
  const [osName, setOsName] = useState(editHost?.osName || '');
  const [osFamily, setOsFamily] = useState<'linux' | 'windows' | 'darwin'>(
    editHost?.osFamily === 'windows' ||
      (!editHost && prefill?.osFamily === 'windows') ||
      (!editHost?.osFamily && (editHost?.osName || '').toLowerCase().includes('windows'))
      ? 'windows'
      : editHost?.osFamily === 'darwin' || (!editHost && prefill?.osFamily === 'darwin')
        ? 'darwin'
        : 'linux',
  );
  const [shellType, setShellType] = useState(editHost?.shellType || '');
  const [defaultWslDistro, setDefaultWslDistro] = useState(editHost?.defaultWslDistro || '');
  const [showWinGuide, setShowWinGuide] = useState(false);
  const [winScript, setWinScript] = useState('');
  const [testing, setTesting] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testBanner, setTestBanner] = useState<{ ok: boolean; msg: string; keyMismatch?: boolean } | null>(null);
  const [confirmKeyReset, setConfirmKeyReset] = useState(false);
  const [keyFingerprint, setKeyFingerprint] = useState('');

  // The stored host key belongs to the server at the old address. Once the address
  // changes it must not be sent back, or every connection fails the key check.
  const addressChanged =
    !!editHost &&
    (connMode === 'relay'
      ? editHost.connMode !== 'relay' || editHost.relayId !== relayId || editHost.relayNodeId !== relayNodeId.trim()
      : editHost.connMode === 'relay' ||
        editHost.host.trim().toLowerCase() !== host.trim().toLowerCase() ||
        (editHost.port || 22) !== (Number(port) || 22));
  const effectiveHostKeyPub = addressChanged && hostKeyPub === editHost?.hostKeyPub ? '' : hostKeyPub;

  useEffect(() => {
    const b64 = effectiveHostKeyPub.trim().split(/\s+/)[1] || '';
    if (!b64) {
      setKeyFingerprint('');
      return;
    }
    let cancelled = false;
    try {
      const raw = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
      crypto.subtle
        .digest('SHA-256', raw)
        .then((d) => {
          if (cancelled) return;
          const fp = btoa(String.fromCharCode(...new Uint8Array(d))).replace(/=+$/, '');
          setKeyFingerprint(`${effectiveHostKeyPub.split(' ')[0]} SHA256:${fp}`);
        })
        .catch(() => !cancelled && setKeyFingerprint(effectiveHostKeyPub.slice(0, 48)));
    } catch {
      setKeyFingerprint(effectiveHostKeyPub.slice(0, 48));
    }
    return () => {
      cancelled = true;
    };
  }, [effectiveHostKeyPub]);

  const selectedRelayNodes = relayStates[relayId]?.nodes || [];
  const jumpCandidates = allHosts.filter((h) => !h.isLocal && h.id !== editHost?.id);

  const buildMeta = (): HostMeta => ({
    id: editHost?.id || '',
    alias: alias.trim(),
    name: name.trim() || alias.trim(),
    host: connMode === 'relay' ? host.trim() || (relayNodeId ? `relay-${relayNodeId}.local` : '') : host.trim(),
    port: Number(port) || 22,
    username: username.trim() || (osFamily === 'windows' ? 'Administrator' : 'root'),
    authType,
    bypassTun,
    allowAgent,
    hue,
    bookmarks:
      editHost?.bookmarks ||
      (osFamily === 'windows' ? ['/C:/Users', '/C:/'] : ['/', '/etc/nginx', '/var/www', '/opt']),
    hostKeyPub: effectiveHostKeyPub,
    osName,
    osFamily,
    shellType: shellType || (osFamily === 'windows' ? 'powershell' : 'sh'),
    defaultWslDistro: defaultWslDistro.trim(),
    nginxDir: osFamily === 'windows' ? '' : nginxDir.trim() || '/etc/nginx/conf.d',
    connMode: connMode === 'direct' ? '' : connMode,
    relayId: connMode === 'relay' ? relayId : '',
    relayNodeId: connMode === 'relay' ? relayNodeId.trim() : '',
    jumpHostId: connMode === 'jump' ? jumpHostId : '',
    cloudProvider,
    groupId,
  });

  const handleSelectOSFamily = (next: 'linux' | 'windows' | 'darwin') => {
    setOsFamily(next);
    if (!editHost) {
      if (next === 'windows' && username === 'root') {
        setUsername('Administrator');
      } else if (next === 'linux' && username === 'Administrator') {
        setUsername('root');
      }
    }
    if (next === 'windows' && !winScript) {
      api
        .getWindowsSetupScript()
        .then((s) => setWinScript(s || ''))
        .catch(() => {});
    }
  };

  const handleTest = async (retrust = false) => {
    setTesting(true);
    setTestBanner(null);
    try {
      const meta = buildMeta();
      if (retrust) meta.hostKeyPub = '';
      const res = await api.testAndFetchHostKey(meta, {
        password,
        privateKeyPem,
        passphrase,
      });
      setHostKeyPub(res.hostKeyPub);
      setOsName(res.osName);
      if (res.osFamily === 'windows' || res.osFamily === 'linux' || res.osFamily === 'darwin') {
        setOsFamily(res.osFamily);
      }
      if (res.shellType) {
        setShellType(res.shellType);
      }
      if (res.wslDistros && res.wslDistros.length > 0 && !defaultWslDistro) {
        setDefaultWslDistro(res.wslDistros[0]);
      }
      const wslHint =
        res.wslDistros && res.wslDistros.length > 0 ? ` · WSL: ${res.wslDistros.join(', ')}` : '';
      setTestBanner({
        ok: true,
        msg: t('modals.host.testOk', { os: res.osName, wsl: wslHint, ms: res.latencyMs }),
      });
    } catch (err: any) {
      setTestBanner({ ok: false, msg: errorText(err), keyMismatch: hasErrorCode(err, 'sshpool.host_key_mismatch') });
    } finally {
      setTesting(false);
    }
  };

  const handleResetHostKey = async () => {
    if (!editHost) return;
    try {
      const updated = await api.resetHostKey(editHost.id);
      setHostKeyPub('');
      setConfirmKeyReset(false);
      onHostKeyReset?.(updated);
      onToast(t('modals.host.hostKeyResetDone'));
    } catch (err: any) {
      setTestBanner({ ok: false, msg: errorText(err) });
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      const saved = await api.saveHost(buildMeta(), { password, privateKeyPem, passphrase });
      onToast(t('modals.host.saved', { name: saved.name }));
      onSaved(saved);
    } catch (err: any) {
      setTestBanner({ ok: false, msg: errorText(err) });
    } finally {
      setSaving(false);
    }
  };

  return (
    <form onSubmit={handleSubmit}>
      <ModalShell
        title={editHost ? t('modals.host.titleEdit') : t('modals.host.titleAdd')}
        closeOnBackdrop={false}
        onClose={onClose}
        footer={
          <div className="w-full flex items-center justify-between">
            <div>
              {editHost && onDelete && (
                <button
                  type="button"
                  onClick={() => onDelete(editHost.id)}
                  className="btn btn-danger btn-sm"
                >
                  <Icon name="trash" className="w-3.5 h-3.5" />
                  <span>{t('modals.host.deleteHost')}</span>
                </button>
              )}
            </div>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={testing || (connMode === 'relay' ? !relayId || !relayNodeId : !host)}
                onClick={() => handleTest()}
                className="btn btn-secondary"
              >
                {testing ? t('modals.host.testing') : t('modals.host.test')}
              </button>
              <button type="button" onClick={onClose} className="btn btn-ghost">
                {t('common.cancel')}
              </button>
              <button type="submit" disabled={saving} className="btn btn-primary">
                {saving ? t('common.saving') : editHost ? t('common.save') : t('modals.host.titleAdd')}
              </button>
            </div>
          </div>
        }
      >
        <div>
          <label className="label">{t('modals.host.connMode')}</label>
          <div className="seg">
            <button
              type="button"
              className={connMode === 'direct' ? 'on' : ''}
              onClick={() => setConnMode('direct')}
            >
              <Icon name="globe" className="w-3.5 h-3.5" />
              {t('modals.host.direct')}
            </button>
            <button
              type="button"
              className={connMode === 'relay' ? 'on' : ''}
              onClick={() => {
                setConnMode('relay');
                if (!relayId && relays.length > 0) setRelayId(relays[0].id);
              }}
            >
              <Icon name="route" className="w-3.5 h-3.5" />
              {t('modals.host.relay')}
            </button>
            <button
              type="button"
              className={connMode === 'jump' ? 'on' : ''}
              onClick={() => {
                setConnMode('jump');
                if (!jumpHostId && jumpCandidates.length > 0) setJumpHostId(jumpCandidates[0].id);
              }}
            >
              <Icon name="link" className="w-3.5 h-3.5" />
              {t('modals.host.jump')}
            </button>
          </div>
        </div>

        <div>
          <label className="label">{t('modals.host.targetOs')}</label>
          <div className="seg">
            <button
              type="button"
              className={osFamily === 'linux' ? 'on' : ''}
              onClick={() => handleSelectOSFamily('linux')}
            >
              <Icon name="server" className="w-3.5 h-3.5" />
              Linux / Unix
            </button>
            <button
              type="button"
              className={osFamily === 'windows' ? 'on' : ''}
              onClick={() => handleSelectOSFamily('windows')}
            >
              <Icon name="laptop" className="w-3.5 h-3.5" />
              {t('modals.host.windowsOpt')}
            </button>
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="label">{t('common.name')}</label>
            <input
              className="field"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={osFamily === 'windows' ? t('modals.host.namePhWin') : t('modals.host.namePh')}
            />
          </div>
          <div>
            <label className="label">{t('modals.host.alias')}</label>
            <input
              className="field mono"
              required
              value={alias}
              onChange={(e) => setAlias(e.target.value)}
              placeholder="aliyun-main"
            />
          </div>
          <div className={hostGroups.length > 0 ? '' : 'sm:col-span-2'}>
            <label className="label">{t('modals.host.cloudProvider')}</label>
            <select
              className="field"
              value={cloudProvider}
              onChange={(e) => setCloudProvider(e.target.value)}
            >
              <option value="">{t('modals.host.cloudUnset')}</option>
              {CLOUD_PROVIDERS.map((p) => (
                <option key={p.key} value={p.key}>
                  {p.label}
                </option>
              ))}
            </select>
          </div>
          {hostGroups.length > 0 && (
            <div>
              <label className="label">{t('modals.host.group')}</label>
              <select className="field" value={groupId} onChange={(e) => setGroupId(e.target.value)}>
                <option value="">{t('modals.host.ungrouped')}</option>
                {hostGroups.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
              </select>
            </div>
          )}
          {connMode === 'relay' ? (
            <>
              <div>
                <label className="label">{t('modals.host.relayServer')}</label>
                <select
                  className="field"
                  required
                  value={relayId}
                  onChange={(e) => {
                    setRelayId(e.target.value);
                    setRelayNodeId('');
                  }}
                >
                  <option value="">{t('modals.host.relayPick')}</option>
                  {relays.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name} ({r.endpoint})
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="label">{t('modals.host.node')}</label>
                {selectedRelayNodes.length > 0 ? (
                  <select
                    className="field mono"
                    required
                    value={relayNodeId}
                    onChange={(e) => {
                      const nid = e.target.value;
                      setRelayNodeId(nid);
                      const found = selectedRelayNodes.find((n) => n.nodeId === nid);
                      if (found) {
                        if (found.sshHostKeyPub) setHostKeyPub(found.sshHostKeyPub);
                        if (!editHost) {
                          if (!name) setName(found.name);
                          if (!alias) setAlias(found.name.toLowerCase().replace(/[^a-z0-9_-]+/g, '-').slice(0, 32) || nid);
                          if (found.osFamily === 'windows') handleSelectOSFamily('windows');
                          else if (found.osFamily === 'darwin') handleSelectOSFamily('darwin');
                        }
                      }
                    }}
                  >
                    <option value="">{t('modals.host.nodePick')}</option>
                    {selectedRelayNodes.map((n) => (
                      <option key={n.nodeId} value={n.nodeId}>
                        {n.online ? '● ' : '○ '}
                        {n.name} ({n.nodeId})
                      </option>
                    ))}
                  </select>
                ) : (
                  <input
                    className="field mono"
                    required
                    value={relayNodeId}
                    onChange={(e) => setRelayNodeId(e.target.value)}
                    placeholder="node-xxxxxx"
                  />
                )}
              </div>
              <div className="sm:col-span-2">
                <label className="label">{t('modals.host.relayUser')}</label>
                <input
                  className="field mono"
                  required
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder={osFamily === 'windows' ? 'Administrator' : 'root'}
                />
              </div>
            </>
          ) : (
            <>
              {connMode === 'jump' && (
                <div className="sm:col-span-2">
                  <label className="label">{t('modals.host.jumpHost')}</label>
                  <select
                    className="field"
                    required
                    value={jumpHostId}
                    onChange={(e) => setJumpHostId(e.target.value)}
                  >
                    <option value="">{t('modals.host.jumpPick')}</option>
                    {jumpCandidates.map((h) => (
                      <option key={h.id} value={h.id}>
                        {h.name} ({h.host})
                      </option>
                    ))}
                  </select>
                </div>
              )}
              <div>
                <label className="label">{t('modals.host.address')}</label>
                <input
                  className="field mono"
                  required
                  value={host}
                  onChange={(e) => setHost(e.target.value)}
                  placeholder={connMode === 'jump' ? t('modals.host.addrPhJump') : t('modals.host.addrPh')}
                />
              </div>
              <div className="grid grid-cols-[88px_1fr] gap-3">
                <div>
                  <label className="label">{t('modals.host.port')}</label>
                  <input
                    className="field mono"
                    type="number"
                    value={port}
                    onChange={(e) => setPort(e.target.value)}
                  />
                </div>
                <div>
                  <label className="label">{t('modals.host.user')}</label>
                  <input
                    className="field mono"
                    required
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                  />
                </div>
              </div>
            </>
          )}
        </div>

        <div>
          <div className="flex items-center justify-between mb-2">
            <span className="text-[12px] font-medium text-[var(--mut)]">{t('modals.host.auth')}</span>
            <div className="flex items-center gap-1.5">
              {HOST_HUES.map((c) => (
                <button
                  key={c}
                  type="button"
                  onClick={() => setHue(c)}
                  className="w-4 h-4 rounded-full cursor-pointer transition-transform"
                  style={{
                    background: c,
                    transform: hue === c ? 'scale(1.25)' : 'scale(1)',
                    boxShadow: hue === c ? `0 0 0 2px var(--card), 0 0 0 3.5px ${c}` : 'none',
                  }}
                />
              ))}
            </div>
          </div>
          <div className="seg">
            <button
              type="button"
              className={authType === 'ssh_key' ? 'on' : ''}
              onClick={() => setAuthType('ssh_key')}
            >
              <Icon name="key" className="w-3.5 h-3.5" />
              {t('modals.host.sshKey')}
            </button>
            <button
              type="button"
              className={authType === 'password' ? 'on' : ''}
              onClick={() => setAuthType('password')}
            >
              <Icon name="lock" className="w-3.5 h-3.5" />
              {t('modals.host.password')}
            </button>
          </div>

          {authType === 'ssh_key' ? (
            <div className="mt-3 space-y-2.5">
              <textarea
                className="code"
                rows={4}
                spellCheck={false}
                value={privateKeyPem}
                onChange={(e) => setPrivateKeyPem(e.target.value)}
                placeholder={
                  editHost
                    ? t('modals.host.keyPhEdit')
                    : t('modals.host.keyPh')
                }
              />
              <input
                type="password"
                className="field"
                value={passphrase}
                onChange={(e) => setPassphrase(e.target.value)}
                placeholder={t('modals.host.passphrasePh')}
              />
            </div>
          ) : (
            <div className="mt-3">
              <input
                type="password"
                className="field"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={editHost ? t('modals.host.passwordPhEdit') : t('modals.host.passwordPh')}
              />
            </div>
          )}

          <div className="mt-2.5 flex items-center gap-1.5 text-[12px] text-[var(--mut)]">
            <Icon name="shield" className="w-3.5 h-3.5" />
            {t('modals.host.vaultNote')}
          </div>
        </div>

        <div className="rounded-[14px] border hair divide">
          {IS_MAC && (
          <label className="flex items-center gap-4 px-4 py-3 cursor-pointer">
            <div className="flex-1">
              <div className="text-[13px] font-medium">{t('modals.host.bypassTun')}</div>
              <div className="text-[12px] text-[var(--mut)] mt-0.5">
                {t('modals.host.bypassTunDesc')}
              </div>
            </div>
            <input
              type="checkbox"
              className="swc"
              checked={bypassTun}
              onChange={(e) => setBypassTun(e.target.checked)}
            />
          </label>
          )}
          <label className="flex items-center gap-4 px-4 py-3 cursor-pointer">
            <div className="flex-1">
              <div className="text-[13px] font-medium">{t('modals.host.allowAgent')}</div>
              <div className="text-[12px] text-[var(--mut)] mt-0.5">
                {t('modals.host.allowAgentDesc')}
              </div>
            </div>
            <input
              type="checkbox"
              className="swc"
              checked={allowAgent}
              onChange={(e) => setAllowAgent(e.target.checked)}
            />
          </label>
        </div>

        {editHost && !editHost.isLocal && (
          <div className="rounded-[14px] border hair px-4 py-3">
            <div className="flex items-center gap-3">
              <div className="flex-1 min-w-0">
                <div className="text-[13px] font-medium">{t('modals.host.hostKey')}</div>
                <div className="text-[12px] text-[var(--mut)] mt-0.5 mono break-all selectable">
                  {addressChanged && editHost.hostKeyPub && !effectiveHostKeyPub
                    ? t('modals.host.hostKeyAddrChanged')
                    : keyFingerprint || t('modals.host.hostKeyNone')}
                </div>
              </div>
              {editHost.hostKeyPub && !addressChanged && !confirmKeyReset && (
                <button type="button" className="btn btn-secondary btn-sm shrink-0" onClick={() => setConfirmKeyReset(true)}>
                  {t('modals.host.hostKeyReset')}
                </button>
              )}
            </div>
            {confirmKeyReset && (
              <div className="mt-2.5 p-3 rounded-xl bn-warn text-[12.5px] space-y-2">
                <div className="font-medium">{t('modals.host.hostKeyResetTitle', { name: editHost.name })}</div>
                <div>{t('modals.host.hostKeyResetDesc')}</div>
                <div className="flex justify-end gap-2">
                  <button type="button" className="btn btn-ghost btn-sm" onClick={() => setConfirmKeyReset(false)}>
                    {t('common.cancel')}
                  </button>
                  <button type="button" className="btn btn-danger btn-sm" onClick={handleResetHostKey}>
                    {t('modals.host.hostKeyReset')}
                  </button>
                </div>
              </div>
            )}
          </div>
        )}

        {osFamily === 'windows' ? (
          <div className="space-y-3">
            <div>
              <label className="label">{t('modals.host.wslDistro')}</label>
              <input
                className="field mono"
                value={defaultWslDistro}
                onChange={(e) => setDefaultWslDistro(e.target.value)}
                placeholder={t('modals.host.wslDistroPh')}
              />
            </div>
            <div className="rounded-xl border hair bg-[var(--s1)] p-3.5">
              <div className="flex items-center justify-between gap-2">
                <span className="text-[12.5px] font-medium">{t('modals.host.winScript')}</span>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    onClick={async () => {
                      let script = winScript;
                      if (!script) {
                        script = await api.getWindowsSetupScript().catch(() => '');
                        setWinScript(script);
                      }
                      if (script) {
                        await navigator.clipboard.writeText(script);
                        onToast(t('modals.host.winScriptCopied'));
                      }
                    }}
                    className="btn btn-secondary btn-sm"
                  >
                    <Icon name="copy" className="w-3.5 h-3.5" />
                    <span>{t('modals.host.copyScript')}</span>
                  </button>
                  <button
                    type="button"
                    onClick={async () => {
                      if (!winScript) {
                        const s = await api.getWindowsSetupScript().catch(() => '');
                        setWinScript(s);
                      }
                      setShowWinGuide((v) => !v);
                    }}
                    className="btn btn-ghost btn-sm"
                  >
                    {showWinGuide ? t('modals.host.hideScript') : t('modals.host.showScript')}
                  </button>
                </div>
              </div>
              <div className="text-[11.5px] text-[var(--mut)] mt-1">
                {t('modals.host.winScriptDesc')}
              </div>
              {showWinGuide && winScript && (
                <pre className="mt-2.5 p-2.5 rounded-lg bg-[var(--s2)] text-[11.5px] mono overflow-x-auto max-h-48 scroll whitespace-pre">
                  {winScript}
                </pre>
              )}
            </div>
          </div>
        ) : (
          <div>
            <label className="label">{t('modals.host.nginxDir')}</label>
            <input
              className="field mono"
              value={nginxDir}
              onChange={(e) => setNginxDir(e.target.value)}
              placeholder="/etc/nginx/conf.d"
            />
          </div>
        )}

        {testBanner && (
          <div
            className={`fade-in flex items-center gap-2.5 px-3.5 py-2.5 rounded-xl text-[13px] ${
              testBanner.ok ? 'bn-ok' : 'bn-err'
            }`}
          >
            <Icon name={testBanner.ok ? 'check' : 'x'} className="w-4 h-4 shrink-0" />
            <div className="min-w-0 flex-1">
              <span className="break-all">{testBanner.msg}</span>
              {testBanner.keyMismatch && (
                <div className="mt-2 flex items-center gap-2 flex-wrap">
                  <span className="text-[12px] opacity-90">{t('modals.host.hostKeyMismatchHint')}</span>
                  <button type="button" className="btn btn-secondary btn-sm" disabled={testing} onClick={() => handleTest(true)}>
                    {t('modals.host.hostKeyRetrust')}
                  </button>
                </div>
              )}
            </div>
          </div>
        )}
      </ModalShell>
    </form>
  );
};

// ==================== SMART LINKED SERVICE WIZARD ====================
export const SmartServiceWizardModal: React.FC<{
  hosts: HostMeta[];
  groups: ServiceGroup[];
  initialHostId?: string;
  initialGroupId?: string;
  onClose: () => void;
  onAdded: (item: WorkbenchItem) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}> = ({ hosts, groups, initialHostId, initialGroupId, onClose, onAdded, onToast }) => {
  const { t } = useI18n();
  const [hostId, setHostId] = useState(initialHostId || hosts[0]?.id || '');
  const [groupId, setGroupId] = useState(initialGroupId || groups[0]?.id || '');
  const [mode, setMode] = useState<'custom' | 'discover'>('custom');

  const [dirs, setDirs] = useState<CandidateDir[]>([]);
  const [loadingDirs, setLoadingDirs] = useState(false);
  const [selectedDir, setSelectedDir] = useState('');
  const [scan, setScan] = useState<DirScanResult | null>(null);
  const [scanningDir, setScanningDir] = useState(false);
  const [scriptIdx, setScriptIdx] = useState(0);

  const [discovered, setDiscovered] = useState<DiscoveredItem[]>([]);
  const [loadingDisc, setLoadingDisc] = useState(false);

  const [title, setTitle] = useState('');
  const [startCmd, setStartCmd] = useState('');
  const [stopCmd, setStopCmd] = useState('');
  const [restartCmd, setRestartCmd] = useState('');
  const [statusCmd, setStatusCmd] = useState('');
  const [logPath, setLogPath] = useState('');
  const [configPath, setConfigPath] = useState('');
  const [saving, setSaving] = useState(false);
  const [pickerTarget, setPickerTarget] = useState<null | 'dir' | 'log' | 'config'>(null);

  useEffect(() => {
    if (!hostId) return;
    let alive = true;
    setLoadingDirs(true);
    setLoadingDisc(true);
    setDirs([]);
    setScan(null);
    setDiscovered([]);

    api
      .listCandidateDirs(hostId)
      .then((list) => {
        if (!alive) return;
        setDirs(list || []);
        if (list && list.length > 0) {
          handlePickDir(list[0].dir, hostId);
        }
      })
      .catch(() => {})
      .finally(() => alive && setLoadingDirs(false));

    api
      .discoverHostServices(hostId)
      .then((list) => {
        if (!alive) return;
        setDiscovered(list || []);
      })
      .catch(() => {})
      .finally(() => alive && setLoadingDisc(false));

    return () => {
      alive = false;
    };
  }, [hostId]);

  const handlePickDir = async (dir: string, overrideHostId?: string) => {
    const hid = overrideHostId || hostId;
    setSelectedDir(dir);
    setTitle(dir.split('/').filter(Boolean).pop() || t('modals.wizard.defaultTitle'));
    setScanningDir(true);
    try {
      const res = await api.scanDirScripts(hid, dir);
      setScan(res);
      setScriptIdx(0);
      if (res.scripts.length > 0) {
        const sc = res.scripts[0];
        setStartCmd(sc.startCmd);
        setStopCmd(sc.stopCmd);
        setRestartCmd(sc.restartCmd);
        setStatusCmd(sc.statusCmd);
      } else {
        setStartCmd('');
        setStopCmd('');
        setRestartCmd('');
        setStatusCmd('');
      }
      setLogPath(res.logs[0] || '');
      setConfigPath(res.configs?.[0]?.path || '');
    } catch {
      setScan(null);
    } finally {
      setScanningDir(false);
    }
  };

  const handlePickScript = (idx: number) => {
    setScriptIdx(idx);
    const sc = scan?.scripts[idx];
    if (!sc) return;
    setStartCmd(sc.startCmd);
    setStopCmd(sc.stopCmd);
    setRestartCmd(sc.restartCmd);
    setStatusCmd(sc.statusCmd);
  };

  const submitCustom = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!hostId || !title.trim()) return;
    setSaving(true);
    try {
      const saved = await api.saveWorkbenchItem({
        id: '',
        title: title.trim(),
        groupId,
        hostId,
        kind: 'custom',
        target: title.trim(),
        workdir: selectedDir || '/',
        endpoint: startCmd,
        configPath: configPath.trim(),
        note: logPath,
        customCmds: {
          statusCmd,
          startCmd,
          stopCmd,
          restartCmd,
          logPath,
        },
      });
      onToast(t('modals.wizard.added', { title: saved.title }));
      onAdded(saved);
    } catch (err: any) {
      onToast(t('modals.wizard.addFailed', { err: errorText(err) }), 'error');
    } finally {
      setSaving(false);
    }
  };

  const addDiscovered = async (d: DiscoveredItem) => {
    try {
      let workdir = d.workdir;
      let endpoint = d.sub;
      let webUrl = '';
      let configPath = '';
      let quickActions: QuickAction[] = [];

      if (d.kind === 'systemd') {
        onToast(t('modals.wizard.inspecting', { name: d.label }));
        try {
          const ctx = await api.inspectSystemdContext(hostId, d.target);
          if (ctx.workdir) workdir = ctx.workdir;
          if (ctx.endpoint) endpoint = ctx.endpoint;
          if (ctx.webUrl) webUrl = ctx.webUrl;
          if (ctx.configPath) configPath = ctx.configPath;
          if (ctx.suggestedActions?.length) quickActions = ctx.suggestedActions;
        } catch {}
      } else if (d.kind === 'pm2' && workdir && workdir !== '/') {
        try {
          const dirScan = await api.scanDirScripts(hostId, workdir);
          if (dirScan.configs?.length) configPath = dirScan.configs[0].path;
        } catch {}
      }

      const saved = await api.saveWorkbenchItem({
        id: '',
        title: d.label,
        groupId,
        hostId,
        kind: d.kind,
        target: d.target,
        workdir,
        endpoint,
        webUrl,
        configPath,
        quickActions,
        note: '',
      });
      onToast(
        configPath
          ? t('modals.wizard.addedWithConfig', { title: saved.title, config: configPath.split('/').pop() })
          : t('modals.wizard.added', { title: saved.title }),
      );
      onAdded(saved);
    } catch (err: any) {
      onToast(t('modals.wizard.addFailed', { err: errorText(err) }), 'error');
    }
  };

  if (hosts.length === 0) {
    return (
      <ModalShell
        title={t('modals.wizard.title')}
        sub={t('modals.wizard.noHostsSub')}
        onClose={onClose}
        footer={
          <button type="button" onClick={onClose} className="btn btn-primary">
            {t('modals.wizard.gotIt')}
          </button>
        }
      >
        <div className="text-[13px] text-[var(--mut)]">
          {t('modals.wizard.noHostsDesc')}
        </div>
      </ModalShell>
    );
  }

  return (
    <ModalShell
      title={t('modals.wizard.title')}
      sub={t('modals.wizard.sub')}
      wide
      closeOnBackdrop={false}
      onClose={onClose}
      footer={
        mode === 'custom' ? (
          <>
            <button type="button" onClick={onClose} className="btn btn-ghost">
              {t('common.cancel')}
            </button>
            <button
              type="button"
              disabled={saving || !title.trim()}
              onClick={submitCustom}
              className="btn btn-primary"
            >
              {saving ? t('modals.wizard.adding') : t('modals.wizard.title')}
            </button>
          </>
        ) : (
          <button type="button" onClick={onClose} className="btn btn-primary">
            {t('common.done')}
          </button>
        )
      }
    >
      {/* Step 1: Select Host */}
      <div>
        <div className="text-[12px] font-medium text-[var(--mut)] mb-2">{t('modals.wizard.host')}</div>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
          {hosts.map((x) => (
            <button
              key={x.id}
              type="button"
              onClick={() => setHostId(x.id)}
              className={`opt ${x.id === hostId ? 'on' : ''}`}
            >
              <div className="flex items-center gap-2.5">
                <Tile icon="server" hue={x.hue} sm />
                <div className="min-w-0">
                  <div className="text-[13px] font-medium truncate">{x.name}</div>
                  <div className="text-[12px] text-[var(--mut)] mono truncate">{x.host}</div>
                </div>
              </div>
            </button>
          ))}
        </div>
      </div>

      {/* Mode Segmented */}
      <div className="seg w-full">
        <button
          type="button"
          className={`flex-1 justify-center ${mode === 'custom' ? 'on' : ''}`}
          onClick={() => setMode('custom')}
        >
          <Icon name="sparkles" className="w-3.5 h-3.5" />
          {t('modals.wizard.fromDir')}
        </button>
        <button
          type="button"
          className={`flex-1 justify-center ${mode === 'discover' ? 'on' : ''}`}
          onClick={() => setMode('discover')}
        >
          <Icon name="grid" className="w-3.5 h-3.5" />
          {t('modals.wizard.existing')}
          <span className="cnt">{loadingDisc ? '…' : discovered.length}</span>
        </button>
      </div>

      {mode === 'custom' ? (
        <div className="space-y-4">
          {/* Linked Directory Picker */}
          <div>
            <div className="text-[12px] font-medium text-[var(--mut)] mb-2">
              {t('modals.wizard.projectDir')} {loadingDirs && <span className="ml-1 opacity-60">{t('modals.wizard.scanning')}</span>}
            </div>
            {dirs.length > 0 && (
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-2 mb-2.5">
                {dirs.slice(0, 9).map((d) => (
                  <button
                    key={d.dir}
                    type="button"
                    onClick={() => handlePickDir(d.dir)}
                    className={`opt ${selectedDir === d.dir ? 'on' : ''}`}
                  >
                    <div className="flex items-center gap-1.5 text-[12px] text-[var(--mut)]">
                      <Icon name="folder" className="w-3.5 h-3.5" />
                      <span className="truncate">{d.tag}</span>
                    </div>
                    <div className="mt-1.5 mono text-[12.5px] font-medium truncate">{d.dir}</div>
                  </button>
                ))}
              </div>
            )}
            <div className="flex gap-2">
              <input
                className="field mono"
                value={selectedDir}
                onChange={(e) => setSelectedDir(e.target.value)}
                placeholder={t('modals.wizard.dirPh')}
              />
              <button
                type="button"
                onClick={() => setPickerTarget('dir')}
                className="btn btn-secondary shrink-0"
                title={t('modals.wizard.openDirBrowser')}
              >
                <Icon name="folder" className="w-3.5 h-3.5" />
                <span>{t('modals.wizard.browse')}</span>
              </button>
              <button
                type="button"
                disabled={scanningDir || !selectedDir}
                onClick={() => handlePickDir(selectedDir)}
                className="btn btn-secondary shrink-0"
              >
                {scanningDir ? t('modals.wizard.scanningShort') : t('modals.wizard.scanScripts')}
              </button>
            </div>
          </div>

          {/* Detected Scripts */}
          {scan && scan.scripts.length > 0 && (
            <div>
              <div className="text-[12px] font-medium text-[var(--mut)] mb-2 flex items-center">
                {t('modals.wizard.launchMode')}
                <span className="pill pill-acc ml-2" style={{ height: 20 }}>
                  <Icon name="sparkles" className="w-3 h-3" />
                  {t('modals.wizard.detected', { n: scan.scripts.length })}
                </span>
              </div>
              <div className="flex flex-wrap gap-2">
                {scan.scripts.map((sc, i) => (
                  <button
                    key={sc.label + i}
                    type="button"
                    onClick={() => handlePickScript(i)}
                    className={`chipbtn ${i === scriptIdx ? 'on' : ''}`}
                  >
                    <Icon name={i === scriptIdx ? 'check' : 'file'} className="w-3.5 h-3.5" />
                    <span className="mono">{sc.label}</span>
                  </button>
                ))}
              </div>
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="label">{t('common.name')}</label>
              <input className="field" value={title} onChange={(e) => setTitle(e.target.value)} />
            </div>
            <div>
              <label className="label">{t('modals.wizard.group')}</label>
              <select
                className="field"
                value={groupId}
                onChange={(e) => setGroupId(e.target.value)}
              >
                <option value="">{t('modals.svc.noGroup')}</option>
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="label">{t('modals.svc.startCmd')}</label>
              <input
                className="field mono"
                value={startCmd}
                onChange={(e) => setStartCmd(e.target.value)}
              />
            </div>
            <div>
              <label className="label">{t('modals.svc.stopCmd')}</label>
              <input
                className="field mono"
                value={stopCmd}
                onChange={(e) => setStopCmd(e.target.value)}
              />
            </div>
            <div>
              <label className="label">{t('modals.wizard.restartCmd')}</label>
              <input
                className="field mono"
                value={restartCmd}
                onChange={(e) => setRestartCmd(e.target.value)}
                placeholder={t('modals.wizard.restartPh')}
              />
            </div>
            <div>
              <label className="label">{t('modals.wizard.statusCmd')}</label>
              <input
                className="field mono"
                value={statusCmd}
                onChange={(e) => setStatusCmd(e.target.value)}
                placeholder="pgrep -f app_name"
              />
            </div>
            <div>
              <label className="label">{t('modals.wizard.configPath')}</label>
              <div className="flex gap-1.5">
                <input
                  className="field mono"
                  value={configPath}
                  onChange={(e) => setConfigPath(e.target.value)}
                  placeholder={t('modals.wizard.configPh')}
                />
                <button
                  type="button"
                  onClick={() => setPickerTarget('config')}
                  className="btn btn-secondary shrink-0"
                  title={t('modals.svc.browseConfig')}
                >
                  <Icon name="folder" className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
            <div>
              <label className="label">{t('modals.wizard.logPath')}</label>
              <div className="flex gap-1.5">
                <input
                  className="field mono"
                  value={logPath}
                  onChange={(e) => setLogPath(e.target.value)}
                />
                <button
                  type="button"
                  onClick={() => setPickerTarget('log')}
                  className="btn btn-secondary shrink-0"
                  title={t('modals.svc.browseLog')}
                >
                  <Icon name="folder" className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
          </div>

          {scan && scan.configs && scan.configs.length > 0 && (
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[12px] text-[var(--mut)]">{t('modals.wizard.foundConfigs')}</span>
              {scan.configs.map((cf) => (
                <button
                  key={cf.path}
                  type="button"
                  onClick={() => setConfigPath(cf.path)}
                  className={`chipbtn ${configPath === cf.path ? 'on' : ''}`}
                >
                  <span className="pill pill-acc" style={{ height: 18, fontSize: 10, padding: '0 5px' }}>
                    {cf.format.toUpperCase()}
                  </span>
                  <span className="mono">{cf.name}</span>
                </button>
              ))}
            </div>
          )}

          {scan && scan.logs.length > 0 && (
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[12px] text-[var(--mut)]">{t('modals.wizard.foundLogs')}</span>
              {scan.logs.map((lp) => (
                <button
                  key={lp}
                  type="button"
                  onClick={() => setLogPath(lp)}
                  className={`chipbtn ${logPath === lp ? 'on' : ''}`}
                >
                  <span className="mono">{lp}</span>
                </button>
              ))}
            </div>
          )}
        </div>
      ) : (
        <div className="space-y-3">
          <div>
            <label className="label">{t('modals.wizard.addToGroup')}</label>
            <select
              className="field"
              value={groupId}
              onChange={(e) => setGroupId(e.target.value)}
            >
              <option value="">{t('modals.svc.noGroup')}</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name}
                </option>
              ))}
            </select>
          </div>
          <div className="divide rounded-[14px] border hair max-h-72 overflow-y-auto scroll">
            {loadingDisc ? (
              <div className="py-10 text-center text-[13px] text-[var(--mut)]">
                {t('modals.wizard.probing')}
              </div>
            ) : discovered.length === 0 ? (
              <div className="py-10 text-center text-[13px] text-[var(--mut)]">
                {t('modals.wizard.noDiscovered')}
              </div>
            ) : (
              discovered.map((d, i) => (
                <div key={d.kind + d.target + i} className="flex items-center gap-3 px-4 py-3">
                  <Tile icon={KIND_META[d.kind].icon} hue={KIND_META[d.kind].hue} sm />
                  <div className="flex-1 min-w-0">
                    <div className="text-[13px] font-medium truncate">{d.label}</div>
                    <div className="text-[12px] text-[var(--mut)] truncate">
                      {KIND_META[d.kind].label} · {d.sub}
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => addDiscovered(d)}
                    className="btn btn-secondary btn-sm"
                  >
                    <Icon name="plus" className="w-3.5 h-3.5" />
                    {t('common.add')}
                  </button>
                </div>
              ))
            )}
          </div>
        </div>
      )}

      {pickerTarget && (
        <RemoteFilePickerModal
          hostId={hostId}
          hostName={hosts.find((h) => h.id === hostId)?.name}
          bookmarks={hosts.find((h) => h.id === hostId)?.bookmarks}
          initialPath={
            pickerTarget === 'dir'
              ? selectedDir || '/'
              : pickerTarget === 'config'
              ? configPath || selectedDir || '/'
              : logPath || selectedDir || '/'
          }
          mode={pickerTarget === 'dir' ? 'dir' : 'file'}
          title={
            pickerTarget === 'dir'
              ? t('modals.wizard.pickDir')
              : pickerTarget === 'config'
              ? t('modals.wizard.pickConfig')
              : t('modals.svc.pickLog')
          }
          onClose={() => setPickerTarget(null)}
          onSelect={(p) => {
            const t = pickerTarget;
            setPickerTarget(null);
            if (t === 'dir') {
              handlePickDir(p);
            } else if (t === 'config') {
              setConfigPath(p);
            } else {
              setLogPath(p);
            }
          }}
        />
      )}
    </ModalShell>
  );
};

// ==================== GIT CREDENTIALS MODAL ====================
export const GitCredModal: React.FC<{
  creds: GitCredMeta[];
  onClose: () => void;
  onChanged: () => void;
  onRequestDelete?: (cred: GitCredMeta, doDelete: () => Promise<void>) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}> = ({ creds, onClose, onChanged, onRequestDelete, onToast }) => {
  const { t } = useI18n();
  const [label, setLabel] = useState('');
  const [kind, setKind] = useState<'ssh_key' | 'https_token'>('ssh_key');
  const [username, setUsername] = useState('x-access-token');
  const [privKey, setPrivKey] = useState('');
  const [passphrase, setPassphrase] = useState('');
  const [token, setToken] = useState('');
  const [saving, setSaving] = useState(false);

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!label.trim()) return;
    setSaving(true);
    try {
      await api.saveGitCred(
        { id: '', label: label.trim(), kind, username: kind === 'https_token' ? username : '' },
        { privateKeyPem: privKey, passphrase, token },
      );
      setLabel('');
      setPrivKey('');
      setPassphrase('');
      setToken('');
      onChanged();
      onToast(t('modals.gitCred.saved'));
    } catch (err: any) {
      onToast(errorText(err), 'error');
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (cred: GitCredMeta) => {
    const run = async () => {
      await api.deleteGitCred(cred.id);
      onChanged();
      onToast(t('modals.gitCred.deleted'));
    };
    if (onRequestDelete) {
      onRequestDelete(cred, run);
      return;
    }
    await run();
  };

  return (
    <ModalShell
      title={t('modals.gitCred.title')}
      sub={t('modals.gitCred.sub')}
      closeOnBackdrop={false}
      onClose={onClose}
    >
      {creds.length > 0 && (
        <div className="divide rounded-[14px] border hair">
          {creds.map((c) => (
            <div key={c.id} className="flex items-center gap-3 px-4 py-3">
              <Tile icon={c.kind === 'ssh_key' ? 'key' : 'shield'} hue="#7c6cff" sm />
              <div className="flex-1 min-w-0">
                <div className="text-[13px] font-medium truncate">{c.label}</div>
                <div className="text-[12px] text-[var(--mut)]">
                  {c.kind === 'ssh_key' ? t('modals.gitCred.sshForward') : `HTTPS Token (${c.username || 'x-access-token'})`}
                </div>
              </div>
              <button
                type="button"
                onClick={() => handleDelete(c)}
                className="btn btn-danger btn-sm btn-icon"
              >
                <Icon name="trash" className="w-3.5 h-3.5" />
              </button>
            </div>
          ))}
        </div>
      )}

      <form onSubmit={handleSave} className="space-y-3 pt-2 border-t hair">
        <div className="text-[12px] font-medium text-[var(--mut)]">{t('modals.gitCred.add')}</div>
        <div className="seg">
          <button
            type="button"
            className={kind === 'ssh_key' ? 'on' : ''}
            onClick={() => setKind('ssh_key')}
          >
            <Icon name="key" className="w-3.5 h-3.5" />
            {t('modals.gitCred.sshForward')}
          </button>
          <button
            type="button"
            className={kind === 'https_token' ? 'on' : ''}
            onClick={() => setKind('https_token')}
          >
            <Icon name="shield" className="w-3.5 h-3.5" />
            HTTPS PAT Token
          </button>
        </div>
        <div>
          <label className="label">{t('common.name')}</label>
          <input
            className="field"
            required
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder={kind === 'ssh_key' ? t('modals.gitCred.keyNamePh') : 'GitHub PAT Token'}
          />
        </div>
        {kind === 'ssh_key' ? (
          <>
            <textarea
              className="code"
              rows={3}
              required
              spellCheck={false}
              value={privKey}
              onChange={(e) => setPrivKey(e.target.value)}
              placeholder={t('modals.gitCred.keyPh')}
            />
            <input
              type="password"
              className="field"
              value={passphrase}
              onChange={(e) => setPassphrase(e.target.value)}
              placeholder={t('modals.gitCred.passphrasePh')}
            />
          </>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="label">{t('modals.gitCred.username')}</label>
              <input
                className="field mono"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder={t('modals.gitCred.usernamePh')}
              />
            </div>
            <div>
              <label className="label">Token</label>
              <input
                type="password"
                className="field mono"
                required
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder="ghp_xxxxxxxx…"
              />
            </div>
          </div>
        )}
        <div className="flex justify-end">
          <button type="submit" disabled={saving} className="btn btn-primary btn-sm">
            {saving ? t('common.saving') : t('modals.gitCred.save')}
          </button>
        </div>
      </form>
    </ModalShell>
  );
};

// ==================== BIND GIT REPO MODAL ====================
export const BindGitRepoModal: React.FC<{
  hostId: string;
  creds: GitCredMeta[];
  onClose: () => void;
  onSaved: (r: GitRepoBinding) => void;
}> = ({ hostId, creds, onClose, onSaved }) => {
  const { t } = useI18n();
  const [name, setName] = useState('');
  const [path, setPath] = useState('/var/www/');
  const [authMode, setAuthMode] = useState(creds[0]?.id || 'server_local');
  const [linkedService, setLinkedService] = useState('');
  const [postPullCmd, setPostPullCmd] = useState('');
  const [wslDistro, setWslDistro] = useState('');
  const [browseOpen, setBrowseOpen] = useState(false);
  const [submitErr, setSubmitErr] = useState('');
  const [busy, setBusy] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSubmitErr('');
    setBusy(true);
    try {
      const saved = await api.bindGitRepo({
        id: '',
        hostId,
        name: name.trim() || path.split('/').filter(Boolean).pop() || 'repo',
        path: path.trim(),
        remote: '',
        branch: 'main',
        authMode,
        pullStrategy: 'ff-only',
        linkedService: linkedService.trim(),
        postPullCmd: postPullCmd.trim(),
        wslDistro: wslDistro.trim() || undefined,
      });
      onSaved(saved);
    } catch (err: any) {
      setSubmitErr(errorText(err, t('modals.bindRepo.bindFailed')));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={handleSubmit}>
      <ModalShell
        title={t('modals.bindRepo.title')}
        sub={t('modals.bindRepo.sub')}
        closeOnBackdrop={false}
        onClose={onClose}
        footer={
          <>
            <button type="button" onClick={onClose} className="btn btn-ghost">
              {t('common.cancel')}
            </button>
            <button type="submit" disabled={busy} className="btn btn-primary">
              {busy ? t('modals.bindRepo.binding') : t('modals.bindRepo.bind')}
            </button>
          </>
        }
      >
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="label">{t('modals.bindRepo.repoName')}</label>
            <input
              className="field"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="danny/blog-api"
            />
          </div>
          <div>
            <label className="label">{t('modals.bindRepo.serverDir')}</label>
            <div className="flex gap-1.5">
              <input
                className="field mono"
                required
                value={path}
                onChange={(e) => setPath(e.target.value)}
              />
              <button
                type="button"
                onClick={() => setBrowseOpen(true)}
                className="btn btn-secondary shrink-0"
                title={t('modals.svc.browseDir')}
              >
                <Icon name="folder" className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
        </div>
        <div>
          <label className="label">{t('modals.bindRepo.pullAuth')}</label>
          <select
            className="field"
            value={authMode}
            onChange={(e) => setAuthMode(e.target.value)}
          >
            {creds.map((c) => (
              <option key={c.id} value={c.id}>
                {c.label}
              </option>
            ))}
            <option value="server_local">{t('modals.bindRepo.serverLocal')}</option>
          </select>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="label">{t('modals.bindRepo.linkedService')}</label>
            <input
              className="field"
              value={linkedService}
              onChange={(e) => setLinkedService(e.target.value)}
              placeholder={t('modals.bindRepo.linkedServicePh')}
            />
          </div>
          <div>
            <label className="label">{t('modals.bindRepo.postPull')}</label>
            <input
              className="field mono"
              value={postPullCmd}
              onChange={(e) => setPostPullCmd(e.target.value)}
              placeholder="npm run build && pm2 reload blog-api"
            />
          </div>
        </div>
        <div>
          <label className="label">{t('modals.bindRepo.wslDistro')}</label>
          <input
            className="field mono"
            value={wslDistro}
            onChange={(e) => setWslDistro(e.target.value)}
            placeholder={t('modals.bindRepo.wslPh')}
          />
        </div>
        {submitErr && (
          <div className="px-3.5 py-2.5 rounded-xl bn-err text-[12.5px]">{submitErr}</div>
        )}
        {browseOpen && (
          <RemoteFilePickerModal
            hostId={hostId}
            initialPath={path || '/'}
            mode="dir"
            title={t('modals.bindRepo.pickDir')}
            onClose={() => setBrowseOpen(false)}
            onSelect={(p) => {
              setPath(p);
              if (!name.trim()) {
                setName(p.split('/').filter(Boolean).pop() || '');
              }
              setBrowseOpen(false);
            }}
          />
        )}
      </ModalShell>
    </form>
  );
};

// ==================== SYSTEMD BLOCKS & PROMPT MODALS ====================
export const SystemdBlocksModal: React.FC<{
  unitName: string;
  blocks: SystemdUnitBlock[];
  onClose: () => void;
}> = ({ unitName, blocks, onClose }) => {
  const { t } = useI18n();
  return (
  <ModalShell title={unitName} sub={t('modals.systemd.sub')} wide onClose={onClose}>
    {blocks.length === 0 ? (
      <div className="text-[13px] text-[var(--mut)]">{t('modals.systemd.empty')}</div>
    ) : (
      blocks.map((b, i) => (
        <div key={b.section + i}>
          <div className="mono text-[12px] font-medium text-[var(--mut)] mb-1.5">{b.section}</div>
          <pre className="code p-3.5 m-0 whitespace-pre-wrap selectable">{b.body}</pre>
        </div>
      ))
    )}
  </ModalShell>
  );
};

export const PromptInputModal: React.FC<{
  title: string;
  sub?: string;
  label: string;
  placeholder?: string;
  mono?: boolean;
  submitLabel?: string;
  initialValue?: string;
  onClose: () => void;
  onSubmit: (val: string) => Promise<void>;
}> = ({ title, sub, label, placeholder, mono, submitLabel, initialValue = '', onClose, onSubmit }) => {
  const { t } = useI18n();
  const [val, setVal] = useState(initialValue);
  const [busy, setBusy] = useState(false);
  const [submitErr, setSubmitErr] = useState('');

  const handle = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!val.trim()) return;
    setBusy(true);
    setSubmitErr('');
    try {
      await onSubmit(val.trim());
    } catch (err: any) {
      setSubmitErr(errorText(err, t('common.opFailed')));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={handle}>
      <ModalShell
        title={title}
        sub={sub}
        closeOnBackdrop={false}
        onClose={onClose}
        footer={
          <>
            <button type="button" onClick={onClose} className="btn btn-ghost">
              {t('common.cancel')}
            </button>
            <button type="submit" disabled={busy} className="btn btn-primary">
              {busy ? t('common.processing') : submitLabel ?? t('common.create')}
            </button>
          </>
        }
      >
        <div>
          <label className="label">{label}</label>
          <input
            autoFocus
            className={`field ${mono ? 'mono' : ''}`}
            value={val}
            onChange={(e) => setVal(e.target.value)}
            placeholder={placeholder}
            required
          />
        </div>
        {submitErr && (
          <div className="px-3.5 py-2.5 rounded-xl bn-err text-[12.5px]">{submitErr}</div>
        )}
      </ModalShell>
    </form>
  );
};

// ==================== WORKBENCH CARD EDIT MODAL ====================
export const WorkbenchEditModal: React.FC<{
  item: WorkbenchItem;
  groups: ServiceGroup[];
  onClose: () => void;
  onSaved: (updated: WorkbenchItem) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}> = ({ item, groups, onClose, onSaved, onToast }) => {
  const { t } = useI18n();
  const [title, setTitle] = useState(item.title);
  const [groupId, setGroupId] = useState(item.groupId);
  const [workdir, setWorkdir] = useState(item.workdir);
  const [endpoint, setEndpoint] = useState(item.endpoint);
  const [webUrl, setWebUrl] = useState(item.webUrl || '');
  const [configPath, setConfigPath] = useState(item.configPath || '');
  const [note, setNote] = useState(item.note || '');
  const [startCmd, setStartCmd] = useState(item.customCmds?.startCmd || '');
  const [stopCmd, setStopCmd] = useState(item.customCmds?.stopCmd || '');
  const [restartCmd, setRestartCmd] = useState(item.customCmds?.restartCmd || '');
  const [statusCmd, setStatusCmd] = useState(item.customCmds?.statusCmd || '');
  const [logPath, setLogPath] = useState(item.customCmds?.logPath || '');
  const [execEnv, setExecEnv] = useState<'' | 'default' | 'powershell' | 'wsl'>(
    item.customCmds?.execEnv || '',
  );
  const [wslDistro, setWslDistro] = useState(item.customCmds?.wslDistro || '');
  const [actions, setActions] = useState<QuickAction[]>(item.quickActions || []);
  const [newLabel, setNewLabel] = useState('');
  const [newCmd, setNewCmd] = useState('');
  const [saving, setSaving] = useState(false);
  const [pickerTarget, setPickerTarget] = useState<null | 'dir' | 'config' | 'log'>(null);

  const addAction = () => {
    if (!newLabel.trim() || !newCmd.trim()) return;
    setActions((prev) => [
      ...prev,
      { id: 'qa-' + Date.now(), label: newLabel.trim(), cmd: newCmd.trim() },
    ]);
    setNewLabel('');
    setNewCmd('');
  };

  const addPreset = (label: string, cmd: string) => {
    setActions((prev) => [...prev, { id: 'qa-' + Date.now() + Math.random(), label, cmd }]);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      const updated = await api.saveWorkbenchItem({
        ...item,
        title: title.trim() || item.title,
        groupId,
        workdir: workdir.trim() || '/',
        endpoint: endpoint.trim(),
        webUrl: webUrl.trim(),
        configPath: configPath.trim(),
        note: note.trim(),
        quickActions: actions,
        ...(item.kind === 'custom'
          ? {
              customCmds: {
                startCmd: startCmd.trim(),
                stopCmd: stopCmd.trim(),
                restartCmd: restartCmd.trim(),
                statusCmd: statusCmd.trim(),
                logPath: logPath.trim(),
                execEnv: execEnv || undefined,
                wslDistro: execEnv === 'wsl' ? wslDistro.trim() || undefined : undefined,
              },
            }
          : {}),
      });
      onToast(t('modals.workbench.updated', { title: updated.title }));
      onSaved(updated);
    } catch (err: any) {
      onToast(t('modals.workbench.saveFailed', { err: errorText(err) }), 'error');
    } finally {
      setSaving(false);
    }
  };

  const isGitea = (item.title + item.target).toLowerCase().includes('gitea');

  return (
    <form onSubmit={handleSave}>
      <ModalShell
        title={t('modals.workbench.title', { title: item.title })}
        sub={t('modals.workbench.sub')}
        wide
        closeOnBackdrop={false}
        onClose={onClose}
        footer={
          <>
            <button type="button" onClick={onClose} className="btn btn-ghost">
              {t('common.cancel')}
            </button>
            <button type="submit" disabled={saving} className="btn btn-primary">
              {saving ? t('common.saving') : t('modals.workbench.saveCard')}
            </button>
          </>
        }
      >
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="label">{t('modals.workbench.cardName')}</label>
            <input className="field" required value={title} onChange={(e) => setTitle(e.target.value)} />
          </div>
          <div>
            <label className="label">{t('modals.workbench.group')}</label>
            <select className="field" value={groupId} onChange={(e) => setGroupId(e.target.value)}>
              <option value="">{t('modals.svc.noGroup')}</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="label">{t('modals.workbench.workdir')}</label>
            <div className="flex gap-1.5">
              <input
                className="field mono"
                value={workdir}
                onChange={(e) => setWorkdir(e.target.value)}
                placeholder="/var/lib/gitea"
              />
              <button
                type="button"
                onClick={() => setPickerTarget('dir')}
                className="btn btn-secondary shrink-0"
                title={t('modals.svc.browseDir')}
              >
                <Icon name="folder" className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
          <div>
            <label className="label">{t('modals.workbench.endpoint')}</label>
            <input
              className="field mono"
              value={endpoint}
              onChange={(e) => setEndpoint(e.target.value)}
              placeholder=":3000"
            />
          </div>
          <div>
            <label className="label">{t('modals.workbench.webUrl')}</label>
            <input
              className="field mono"
              value={webUrl}
              onChange={(e) => setWebUrl(e.target.value)}
              placeholder={t('modals.workbench.webUrlPh')}
            />
          </div>
          <div>
            <label className="label">{t('modals.workbench.configPath')}</label>
            <div className="flex gap-1.5">
              <input
                className="field mono"
                value={configPath}
                onChange={(e) => setConfigPath(e.target.value)}
                placeholder="/etc/app/config.yaml"
              />
              <button
                type="button"
                onClick={() => setPickerTarget('config')}
                className="btn btn-secondary shrink-0"
                title={t('modals.svc.browseConfig')}
              >
                <Icon name="folder" className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
        </div>

        <div>
          <label className="label">{t('modals.workbench.note')}</label>
          <input
            className="field"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder={t('modals.workbench.notePh')}
          />
        </div>

        {item.kind === 'custom' && (
          <div className="space-y-2.5 pt-2 border-t hair">
            <div className="text-[12px] font-medium text-[var(--mut)]">
              {t('modals.workbench.customCmds')}
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label className="label">{t('modals.workbench.execEnv')}</label>
                <select
                  className="field"
                  value={execEnv}
                  onChange={(e) => setExecEnv(e.target.value as '' | 'default' | 'powershell' | 'wsl')}
                >
                  <option value="">{t('modals.workbench.execDefault')}</option>
                  <option value="powershell">Windows PowerShell</option>
                  <option value="wsl">{t('modals.workbench.execWsl')}</option>
                </select>
              </div>
              {execEnv === 'wsl' && (
                <div>
                  <label className="label">{t('modals.workbench.wslDistro')}</label>
                  <input
                    className="field mono"
                    value={wslDistro}
                    onChange={(e) => setWslDistro(e.target.value)}
                    placeholder="Ubuntu-24.04"
                  />
                </div>
              )}
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label className="label">{t('modals.svc.startCmd')}</label>
                <input
                  className="field mono"
                  value={startCmd}
                  onChange={(e) => setStartCmd(e.target.value)}
                />
              </div>
              <div>
                <label className="label">{t('modals.svc.stopCmd')}</label>
                <input
                  className="field mono"
                  value={stopCmd}
                  onChange={(e) => setStopCmd(e.target.value)}
                />
              </div>
              <div>
                <label className="label">{t('modals.workbench.restartCmd')}</label>
                <input
                  className="field mono"
                  value={restartCmd}
                  onChange={(e) => setRestartCmd(e.target.value)}
                  placeholder={t('modals.workbench.restartPh')}
                />
              </div>
              <div>
                <label className="label">{t('modals.workbench.statusCmd')}</label>
                <input
                  className="field mono"
                  value={statusCmd}
                  onChange={(e) => setStatusCmd(e.target.value)}
                />
              </div>
              <div className="sm:col-span-2">
                <label className="label">{t('modals.workbench.logPath')}</label>
                <div className="flex gap-1.5">
                  <input
                    className="field mono"
                    value={logPath}
                    onChange={(e) => setLogPath(e.target.value)}
                  />
                  <button
                    type="button"
                    onClick={() => setPickerTarget('log')}
                    className="btn btn-secondary shrink-0"
                    title={t('modals.svc.browseLog')}
                  >
                    <Icon name="folder" className="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>
            </div>
          </div>
        )}

        {/* Custom Quick Action Buttons */}
        <div className="space-y-2.5 pt-2 border-t hair">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-[12px] font-medium text-[var(--mut)]">
              {t('modals.workbench.quickActions')}
            </span>
            <div className="flex flex-wrap gap-1.5">
              {isGitea && (
                <>
                  <button
                    type="button"
                    onClick={() =>
                      addPreset(
                        t('modals.workbench.presetHealth'),
                        `gitea doctor check${configPath ? ` -c '${configPath}'` : ''}`,
                      )
                    }
                    className="add-dashed"
                    style={{ height: 24, fontSize: 12 }}
                  >
                    {t('modals.workbench.presetGiteaCheck')}
                  </button>
                  <button
                    type="button"
                    onClick={() =>
                      addPreset(
                        t('modals.workbench.presetBackup'),
                        `gitea dump${configPath ? ` -c '${configPath}'` : ''} -f /tmp/gitea-backup-$(date +%Y%m%d-%H%M).zip`,
                      )
                    }
                    className="add-dashed"
                    style={{ height: 24, fontSize: 12 }}
                  >
                    {t('modals.workbench.presetGiteaBackup')}
                  </button>
                </>
              )}
              <button
                type="button"
                onClick={() => addPreset(t('modals.workbench.presetPorts'), 'ss -tlnp | head -n 20')}
                className="add-dashed"
                style={{ height: 24, fontSize: 12 }}
              >
                {t('modals.workbench.presetPortsBtn')}
              </button>
            </div>
          </div>

          {actions.length > 0 && (
            <div className="divide rounded-[12px] border hair">
              {actions.map((qa) => (
                <div key={qa.id} className="flex items-center gap-3 px-3.5 py-2.5 text-[12.5px]">
                  <span className="pill pill-acc shrink-0">{qa.label}</span>
                  <span className="mono text-[var(--mut)] flex-1 truncate">{qa.cmd}</span>
                  <button
                    type="button"
                    onClick={() => setActions((prev) => prev.filter((x) => x.id !== qa.id))}
                    className="btn btn-danger btn-sm btn-icon"
                  >
                    <Icon name="trash" className="w-3.5 h-3.5" />
                  </button>
                </div>
              ))}
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-[140px_1fr_auto] gap-2">
            <input
              className="field"
              value={newLabel}
              onChange={(e) => setNewLabel(e.target.value)}
              placeholder={t('modals.workbench.btnNamePh')}
            />
            <input
              className="field mono"
              value={newCmd}
              onChange={(e) => setNewCmd(e.target.value)}
              placeholder={t('modals.workbench.cmdPh')}
            />
            <button
              type="button"
              onClick={addAction}
              disabled={!newLabel.trim() || !newCmd.trim()}
              className="btn btn-secondary"
            >
              <Icon name="plus" className="w-3.5 h-3.5" />
              {t('common.add')}
            </button>
          </div>
        </div>

        {pickerTarget && (
          <RemoteFilePickerModal
            hostId={item.hostId}
            initialPath={
              pickerTarget === 'dir'
                ? workdir || '/'
                : pickerTarget === 'config'
                ? configPath || workdir || '/etc'
                : logPath || workdir || '/var/log'
            }
            mode={pickerTarget === 'dir' ? 'dir' : 'file'}
            title={
              pickerTarget === 'dir'
                ? t('modals.workbench.pickDir')
                : pickerTarget === 'config'
                ? t('modals.workbench.pickConfig')
                : t('modals.svc.pickLog')
            }
            onClose={() => setPickerTarget(null)}
            onSelect={(p) => {
              if (pickerTarget === 'dir') setWorkdir(p);
              else if (pickerTarget === 'config') setConfigPath(p);
              else setLogPath(p);
              setPickerTarget(null);
            }}
          />
        )}
      </ModalShell>
    </form>
  );
};

// ==================== SETTINGS ====================
const AUTO_LOCK_OPTIONS = [5, 10, 15, 30, 60];

export const SettingsModal: React.FC<{
  settings: Settings;
  onClose: () => void;
  onSave: (next: Settings) => Promise<void>;
}> = ({ settings, onClose, onSave }) => {
  const { t } = useI18n();
  const initialTheme = normalizeTheme(settings.theme);
  const initialLang: LangPref = settings.language || '';
  const [theme, setTheme] = useState<ThemePref>(initialTheme);
  const [language, setLanguage] = useState<LangPref>(initialLang);
  const [autoLock, setAutoLock] = useState(
    AUTO_LOCK_OPTIONS.includes(settings.autoLockMinutes) ? settings.autoLockMinutes : 15,
  );
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState('');

  // Preview theme and language immediately; cancelling restores the saved ones.
  const pickTheme = (th: ThemePref) => {
    setTheme(th);
    applyTheme(th);
  };
  const pickLanguage = (l: LangPref) => {
    setLanguage(l);
    applyLanguage(l);
  };
  const cancel = () => {
    applyTheme(initialTheme);
    applyLanguage(initialLang);
    onClose();
  };

  const save = async () => {
    setSaving(true);
    setErr('');
    try {
      await onSave({ ...settings, theme, language, autoLockMinutes: autoLock });
    } catch (e: any) {
      setErr(errorText(e, t('common.saveFailed')));
      setSaving(false);
    }
  };

  const themes: [ThemePref, string, string, string][] = [
    ['system', 'laptop', t('modals.settings.themeSystem'), t('modals.settings.themeSystemDesc')],
    ['light', 'sun', t('modals.settings.themeLight'), t('modals.settings.themeLightDesc')],
    ['dark', 'moon', t('modals.settings.themeDark'), t('modals.settings.themeDarkDesc')],
  ];
  const languages: [LangPref, string][] = [
    ['', t('common.langSystem')],
    ['zh-CN', t('common.langZh')],
    ['en', t('common.langEn')],
  ];

  return (
    <ModalShell
      title={t('modals.settings.title')}
      sub={t('modals.settings.sub')}
      onClose={cancel}
      footer={
        <>
          <button type="button" onClick={cancel} className="btn btn-ghost">
            {t('common.cancel')}
          </button>
          <button type="button" onClick={save} disabled={saving} className="btn btn-primary">
            {saving ? t('common.saving') : t('common.save')}
          </button>
        </>
      }
    >
      <div>
        <label className="label">{t('modals.settings.appearance')}</label>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
          {themes.map(([k, ic, name, desc]) => (
            <button
              key={k}
              type="button"
              onClick={() => pickTheme(k)}
              className={`opt ${theme === k ? 'on' : ''}`}
              aria-pressed={theme === k}
            >
              <div className="flex items-center gap-2 text-[13.5px] font-semibold">
                <Icon name={ic} className="w-3.5 h-3.5" />
                {name}
              </div>
              <div className="mt-1 text-[12px] text-[var(--mut)] leading-snug">{desc}</div>
            </button>
          ))}
        </div>
      </div>

      <div>
        <label className="label" htmlFor="settings-language">
          {t('common.language')}
        </label>
        <select
          id="settings-language"
          className="field"
          value={language}
          onChange={(e) => pickLanguage(e.target.value as LangPref)}
        >
          {languages.map(([k, name]) => (
            <option key={k || 'system'} value={k}>
              {name}
            </option>
          ))}
        </select>
      </div>

      <div>
        <label className="label" htmlFor="settings-autolock">
          {t('modals.settings.autoLock')}
        </label>
        <select
          id="settings-autolock"
          className="field"
          value={autoLock}
          onChange={(e) => setAutoLock(Number(e.target.value))}
        >
          {AUTO_LOCK_OPTIONS.map((m) => (
            <option key={m} value={m}>
              {t('modals.settings.autoLockOption', { m })}
            </option>
          ))}
        </select>
        <div className="mt-1.5 text-[12px] text-[var(--mut)]">{t('modals.settings.autoLockHint')}</div>
      </div>

      {err && <div className="bn-err rounded-[10px] px-3 py-2 text-[12.5px]">{err}</div>}
    </ModalShell>
  );
};
