import React, { useEffect, useState } from 'react';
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
} from '../types';
import { HOST_HUES, Icon, KIND_META, Tile } from './Icons';
import { RemoteFilePickerModal } from './RemoteFilePickerModal';
import { CLOUD_PROVIDERS } from '../utils/cloudProviders';
import { applyTheme, normalizeTheme, type ThemePref } from '../utils/theme';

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
  onToast: (msg: string) => void;
}> = ({ editHost, prefill, allHosts = [], hostGroups = [], relays = [], relayStates = {}, onClose, onSaved, onDelete, onToast }) => {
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
  const [testBanner, setTestBanner] = useState<{ ok: boolean; msg: string } | null>(null);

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
    hostKeyPub,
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

  const handleTest = async () => {
    setTesting(true);
    setTestBanner(null);
    try {
      const res = await api.testAndFetchHostKey(buildMeta(), {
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
        msg: `连接成功 · ${res.osName}${wslHint} · 延迟 ${res.latencyMs} ms（已获取主机公钥指纹）`,
      });
    } catch (err: any) {
      setTestBanner({ ok: false, msg: String(err?.message || err) });
    } finally {
      setTesting(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      const saved = await api.saveHost(buildMeta(), { password, privateKeyPem, passphrase });
      onToast(`已保存「${saved.name}」`);
      onSaved(saved);
    } catch (err: any) {
      setTestBanner({ ok: false, msg: String(err?.message || err) });
    } finally {
      setSaving(false);
    }
  };

  return (
    <form onSubmit={handleSubmit}>
      <ModalShell
        title={editHost ? '编辑主机' : '添加主机'}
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
                  <span>删除主机</span>
                </button>
              )}
            </div>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={testing || (connMode === 'relay' ? !relayId || !relayNodeId : !host)}
                onClick={handleTest}
                className="btn btn-secondary"
              >
                {testing ? '测试中…' : '测试连接'}
              </button>
              <button type="button" onClick={onClose} className="btn btn-ghost">
                取消
              </button>
              <button type="submit" disabled={saving} className="btn btn-primary">
                {saving ? '保存中…' : editHost ? '保存' : '添加主机'}
              </button>
            </div>
          </div>
        }
      >
        <div>
          <label className="label">连接方式</label>
          <div className="seg">
            <button
              type="button"
              className={connMode === 'direct' ? 'on' : ''}
              onClick={() => setConnMode('direct')}
            >
              <Icon name="globe" className="w-3.5 h-3.5" />
              直连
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
              Relay 中转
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
              跳板机
            </button>
          </div>
        </div>

        <div>
          <label className="label">目标系统</label>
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
              Windows（原生 SSH / WSL 2）
            </button>
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="label">名称</label>
            <input
              className="field"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={osFamily === 'windows' ? 'Windows 工作站 · RTX 4090' : '阿里云 · 杭州主力机'}
            />
          </div>
          <div>
            <label className="label">别名（供 sp ssh 使用）</label>
            <input
              className="field mono"
              required
              value={alias}
              onChange={(e) => setAlias(e.target.value)}
              placeholder="aliyun-main"
            />
          </div>
          <div className={hostGroups.length > 0 ? '' : 'sm:col-span-2'}>
            <label className="label">云厂商（可选，用于工作台筛选）</label>
            <select
              className="field"
              value={cloudProvider}
              onChange={(e) => setCloudProvider(e.target.value)}
            >
              <option value="">未标记</option>
              {CLOUD_PROVIDERS.map((p) => (
                <option key={p.key} value={p.key}>
                  {p.label}
                </option>
              ))}
            </select>
          </div>
          {hostGroups.length > 0 && (
            <div>
              <label className="label">主机分组</label>
              <select className="field" value={groupId} onChange={(e) => setGroupId(e.target.value)}>
                <option value="">未分组</option>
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
                <label className="label">中转服务器 (Relay)</label>
                <select
                  className="field"
                  required
                  value={relayId}
                  onChange={(e) => {
                    setRelayId(e.target.value);
                    setRelayNodeId('');
                  }}
                >
                  <option value="">请选择 Relay…</option>
                  {relays.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name} ({r.endpoint})
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="label">目标被控设备 (Node)</label>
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
                    <option value="">请选择在线设备…</option>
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
                <label className="label">目标被控机 SSH 登录用户</label>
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
                  <label className="label">跳板主机</label>
                  <select
                    className="field"
                    required
                    value={jumpHostId}
                    onChange={(e) => setJumpHostId(e.target.value)}
                  >
                    <option value="">请选择已添加的跳板主机…</option>
                    {jumpCandidates.map((h) => (
                      <option key={h.id} value={h.id}>
                        {h.name} ({h.host})
                      </option>
                    ))}
                  </select>
                </div>
              )}
              <div>
                <label className="label">地址</label>
                <input
                  className="field mono"
                  required
                  value={host}
                  onChange={(e) => setHost(e.target.value)}
                  placeholder={connMode === 'jump' ? '内网 IP 或 127.0.0.1' : 'IP 或域名'}
                />
              </div>
              <div className="grid grid-cols-[88px_1fr] gap-3">
                <div>
                  <label className="label">端口</label>
                  <input
                    className="field mono"
                    type="number"
                    value={port}
                    onChange={(e) => setPort(e.target.value)}
                  />
                </div>
                <div>
                  <label className="label">用户</label>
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
            <span className="text-[12px] font-medium text-[var(--mut)]">登录方式</span>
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
              SSH 密钥
            </button>
            <button
              type="button"
              className={authType === 'password' ? 'on' : ''}
              onClick={() => setAuthType('password')}
            >
              <Icon name="lock" className="w-3.5 h-3.5" />
              密码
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
                    ? '留空则沿用已加密保存的私钥；如需更换请粘贴新的 PEM 私钥…'
                    : '粘贴 -----BEGIN OPENSSH PRIVATE KEY----- 私钥内容…'
                }
              />
              <input
                type="password"
                className="field"
                value={passphrase}
                onChange={(e) => setPassphrase(e.target.value)}
                placeholder="私钥口令（无口令可留空）"
              />
            </div>
          ) : (
            <div className="mt-3">
              <input
                type="password"
                className="field"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={editHost ? '留空则沿用已保存密码' : '输入登录密码'}
              />
            </div>
          )}

          <div className="mt-2.5 flex items-center gap-1.5 text-[12px] text-[var(--mut)]">
            <Icon name="shield" className="w-3.5 h-3.5" />
            加密存入本地 Vault，不读写 ~/.ssh 与钥匙串
          </div>
        </div>

        <div className="rounded-[14px] border hair divide">
          <label className="flex items-center gap-4 px-4 py-3 cursor-pointer">
            <div className="flex-1">
              <div className="text-[13px] font-medium">绕过本机 TUN</div>
              <div className="text-[12px] text-[var(--mut)] mt-0.5">
                绑定物理网卡直连，不受 Clash / Surge 的虚拟网卡影响
              </div>
            </div>
            <input
              type="checkbox"
              className="swc"
              checked={bypassTun}
              onChange={(e) => setBypassTun(e.target.checked)}
            />
          </label>
          <label className="flex items-center gap-4 px-4 py-3 cursor-pointer">
            <div className="flex-1">
              <div className="text-[13px] font-medium">允许 AI 调用</div>
              <div className="text-[12px] text-[var(--mut)] mt-0.5">
                AI 可通过 sp 命令获得这台主机的临时鉴权（需先完成测试连接记录指纹）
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

        {osFamily === 'windows' ? (
          <div className="space-y-3">
            <div>
              <label className="label">默认 WSL 2 发行版（可选，测试连接可自动识别）</label>
              <input
                className="field mono"
                value={defaultWslDistro}
                onChange={(e) => setDefaultWslDistro(e.target.value)}
                placeholder="例如 Ubuntu-24.04（留空使用系统默认 WSL）"
              />
            </div>
            <div className="rounded-xl border hair bg-[var(--s1)] p-3.5">
              <div className="flex items-center justify-between gap-2">
                <span className="text-[12.5px] font-medium">Windows 端 OpenSSH 一键配置脚本</span>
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
                        onToast('已复制 Windows PowerShell 初始化脚本');
                      }
                    }}
                    className="btn btn-secondary btn-sm"
                  >
                    <Icon name="copy" className="w-3.5 h-3.5" />
                    <span>复制脚本</span>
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
                    {showWinGuide ? '收起' : '查看'}
                  </button>
                </div>
              </div>
              <div className="text-[11.5px] text-[var(--mut)] mt-1">
                在目标 Windows 上以管理员 PowerShell 运行：自动开启 OpenSSH Server、设 PowerShell 为默认 Shell、放行 22 端口、关闭休眠与配置 WSL 2 保活。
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
            <label className="label">Nginx 配置目录（可选）</label>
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
            <Icon name={testBanner.ok ? 'check' : 'x'} className="w-4 h-4" />
            <span className="break-all">{testBanner.msg}</span>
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
  onToast: (msg: string) => void;
}> = ({ hosts, groups, initialHostId, initialGroupId, onClose, onAdded, onToast }) => {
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
    setTitle(dir.split('/').filter(Boolean).pop() || '自定义服务');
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
      onToast(`已添加「${saved.title}」`);
      onAdded(saved);
    } catch (err: any) {
      onToast(`添加失败：${err?.message || err}`);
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
        onToast(`正在识别 ${d.label} 的目录、配置与端口…`);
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
          ? `已添加「${saved.title}」（已自动识别配置 ${configPath.split('/').pop()}）`
          : `已添加「${saved.title}」`,
      );
      onAdded(saved);
    } catch (err: any) {
      onToast(`添加失败：${err?.message || err}`);
    }
  };

  if (hosts.length === 0) {
    return (
      <ModalShell
        title="添加到工作台"
        sub="请先至少添加一台云主机。"
        onClose={onClose}
        footer={
          <button type="button" onClick={onClose} className="btn btn-primary">
            知道了
          </button>
        }
      >
        <div className="text-[13px] text-[var(--mut)]">
          添加主机后，这里会自动探测主机上的目录、可执行脚本与运行中的服务。
        </div>
      </ModalShell>
    );
  }

  return (
    <ModalShell
      title="添加到工作台"
      sub="选主机、挑目录，启动脚本与日志会自动识别。"
      wide
      closeOnBackdrop={false}
      onClose={onClose}
      footer={
        mode === 'custom' ? (
          <>
            <button type="button" onClick={onClose} className="btn btn-ghost">
              取消
            </button>
            <button
              type="button"
              disabled={saving || !title.trim()}
              onClick={submitCustom}
              className="btn btn-primary"
            >
              {saving ? '添加中…' : '添加到工作台'}
            </button>
          </>
        ) : (
          <button type="button" onClick={onClose} className="btn btn-primary">
            完成
          </button>
        )
      }
    >
      {/* Step 1: Select Host */}
      <div>
        <div className="text-[12px] font-medium text-[var(--mut)] mb-2">主机</div>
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
          从目录识别
        </button>
        <button
          type="button"
          className={`flex-1 justify-center ${mode === 'discover' ? 'on' : ''}`}
          onClick={() => setMode('discover')}
        >
          <Icon name="grid" className="w-3.5 h-3.5" />
          已有服务
          <span className="cnt">{loadingDisc ? '…' : discovered.length}</span>
        </button>
      </div>

      {mode === 'custom' ? (
        <div className="space-y-4">
          {/* Linked Directory Picker */}
          <div>
            <div className="text-[12px] font-medium text-[var(--mut)] mb-2">
              项目目录 {loadingDirs && <span className="ml-1 opacity-60">正在扫描…</span>}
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
                placeholder="或点击右侧「浏览」选择远程目录，如 /opt/my-app"
              />
              <button
                type="button"
                onClick={() => setPickerTarget('dir')}
                className="btn btn-secondary shrink-0"
                title="打开远程目录浏览器"
              >
                <Icon name="folder" className="w-3.5 h-3.5" />
                <span>浏览</span>
              </button>
              <button
                type="button"
                disabled={scanningDir || !selectedDir}
                onClick={() => handlePickDir(selectedDir)}
                className="btn btn-secondary shrink-0"
              >
                {scanningDir ? '扫描中…' : '扫描脚本'}
              </button>
            </div>
          </div>

          {/* Detected Scripts */}
          {scan && scan.scripts.length > 0 && (
            <div>
              <div className="text-[12px] font-medium text-[var(--mut)] mb-2 flex items-center">
                启动方式
                <span className="pill pill-acc ml-2" style={{ height: 20 }}>
                  <Icon name="sparkles" className="w-3 h-3" />
                  识别到 {scan.scripts.length} 个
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
              <label className="label">名称</label>
              <input className="field" value={title} onChange={(e) => setTitle(e.target.value)} />
            </div>
            <div>
              <label className="label">分组</label>
              <select
                className="field"
                value={groupId}
                onChange={(e) => setGroupId(e.target.value)}
              >
                <option value="">不分组</option>
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="label">启动命令</label>
              <input
                className="field mono"
                value={startCmd}
                onChange={(e) => setStartCmd(e.target.value)}
              />
            </div>
            <div>
              <label className="label">停止命令</label>
              <input
                className="field mono"
                value={stopCmd}
                onChange={(e) => setStopCmd(e.target.value)}
              />
            </div>
            <div>
              <label className="label">重启命令（配置后改配置支持联动重启）</label>
              <input
                className="field mono"
                value={restartCmd}
                onChange={(e) => setRestartCmd(e.target.value)}
                placeholder="留空则修改配置时提示无法确定是否生效"
              />
            </div>
            <div>
              <label className="label">状态检测命令（退出码 0 视为运行中）</label>
              <input
                className="field mono"
                value={statusCmd}
                onChange={(e) => setStatusCmd(e.target.value)}
                placeholder="pgrep -f app_name"
              />
            </div>
            <div>
              <label className="label">配置文件路径（支持 JSON / YAML / INI / .env 图形化）</label>
              <div className="flex gap-1.5">
                <input
                  className="field mono"
                  value={configPath}
                  onChange={(e) => setConfigPath(e.target.value)}
                  placeholder="可选，如 /opt/app/config.yaml"
                />
                <button
                  type="button"
                  onClick={() => setPickerTarget('config')}
                  className="btn btn-secondary shrink-0"
                  title="浏览远程配置文件"
                >
                  <Icon name="folder" className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
            <div>
              <label className="label">日志路径（支持 JSON 日志自动解析）</label>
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
                  title="浏览远程日志文件"
                >
                  <Icon name="folder" className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
          </div>

          {scan && scan.configs && scan.configs.length > 0 && (
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[12px] text-[var(--mut)]">发现配置</span>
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
              <span className="text-[12px] text-[var(--mut)]">发现日志</span>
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
            <label className="label">添加到分组</label>
            <select
              className="field"
              value={groupId}
              onChange={(e) => setGroupId(e.target.value)}
            >
              <option value="">不分组</option>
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
                正在探测该主机服务…
              </div>
            ) : discovered.length === 0 ? (
              <div className="py-10 text-center text-[13px] text-[var(--mut)]">
                这台主机上暂无已发现服务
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
                    添加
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
              ? '选择项目目录'
              : pickerTarget === 'config'
              ? '选择配置文件'
              : '选择日志文件'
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
  onToast: (msg: string) => void;
}> = ({ creds, onClose, onChanged, onRequestDelete, onToast }) => {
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
      onToast('已加密存入 Vault');
    } catch (err: any) {
      onToast(String(err?.message || err));
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (cred: GitCredMeta) => {
    const run = async () => {
      await api.deleteGitCred(cred.id);
      onChanged();
      onToast('已删除 Git 凭据');
    };
    if (onRequestDelete) {
      onRequestDelete(cred, run);
      return;
    }
    await run();
  };

  return (
    <ModalShell
      title="Vault Git 拉取凭据"
      sub="集中托管在本地加密库中，拉取代码时临时转发或一次性注入，绝不落盘到云服务器。"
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
                  {c.kind === 'ssh_key' ? 'SSH 私钥转发' : `HTTPS Token (${c.username || 'x-access-token'})`}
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
        <div className="text-[12px] font-medium text-[var(--mut)]">新增 Git 凭据</div>
        <div className="seg">
          <button
            type="button"
            className={kind === 'ssh_key' ? 'on' : ''}
            onClick={() => setKind('ssh_key')}
          >
            <Icon name="key" className="w-3.5 h-3.5" />
            SSH 私钥转发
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
          <label className="label">名称</label>
          <input
            className="field"
            required
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder={kind === 'ssh_key' ? 'GitHub Ed25519 私钥' : 'GitHub PAT Token'}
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
              placeholder="粘贴用于拉取 Git 仓库的 PEM 私钥…"
            />
            <input
              type="password"
              className="field"
              value={passphrase}
              onChange={(e) => setPassphrase(e.target.value)}
              placeholder="私钥口令（可选）"
            />
          </>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="label">用户名</label>
              <input
                className="field mono"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="x-access-token 或用户名"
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
            {saving ? '保存中…' : '加密保存凭据'}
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
      setSubmitErr(String(err?.message || err || '绑定失败'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={handleSubmit}>
      <ModalShell
        title="绑定代码目录"
        sub="绑定服务器上的 Git 目录，支持一键拉取与自动重启关联服务。"
        closeOnBackdrop={false}
        onClose={onClose}
        footer={
          <>
            <button type="button" onClick={onClose} className="btn btn-ghost">
              取消
            </button>
            <button type="submit" disabled={busy} className="btn btn-primary">
              {busy ? '绑定中…' : '绑定'}
            </button>
          </>
        }
      >
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="label">仓库名称</label>
            <input
              className="field"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="danny/blog-api"
            />
          </div>
          <div>
            <label className="label">服务器目录</label>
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
                title="浏览远程目录"
              >
                <Icon name="folder" className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
        </div>
        <div>
          <label className="label">默认拉取方式</label>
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
            <option value="server_local">服务器自带凭据</option>
          </select>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="label">关联服务名（可选）</label>
            <input
              className="field"
              value={linkedService}
              onChange={(e) => setLinkedService(e.target.value)}
              placeholder="如：blog-api"
            />
          </div>
          <div>
            <label className="label">拉取后联动命令（可选）</label>
            <input
              className="field mono"
              value={postPullCmd}
              onChange={(e) => setPostPullCmd(e.target.value)}
              placeholder="npm run build && pm2 reload blog-api"
            />
          </div>
        </div>
        <div>
          <label className="label">WSL 2 发行版（仅 Windows 宿主机操作 WSL 内部仓库时填写）</label>
          <input
            className="field mono"
            value={wslDistro}
            onChange={(e) => setWslDistro(e.target.value)}
            placeholder="留空则在宿主机直接执行；例如 Ubuntu-24.04"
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
            title="选择服务器 Git 仓库目录"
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
}> = ({ unitName, blocks, onClose }) => (
  <ModalShell title={unitName} sub="按 Unit 配置段分块展示" wide onClose={onClose}>
    {blocks.length === 0 ? (
      <div className="text-[13px] text-[var(--mut)]">未能读取到 Unit 配置文件内容</div>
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
}> = ({ title, sub, label, placeholder, mono, submitLabel = '创建', initialValue = '', onClose, onSubmit }) => {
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
      setSubmitErr(String(err?.message || err || '操作失败'));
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
              取消
            </button>
            <button type="submit" disabled={busy} className="btn btn-primary">
              {busy ? '处理中…' : submitLabel}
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
  onToast: (msg: string) => void;
}> = ({ item, groups, onClose, onSaved, onToast }) => {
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
      onToast(`已更新「${updated.title}」`);
      onSaved(updated);
    } catch (err: any) {
      onToast(`保存失败：${err?.message || err}`);
    } finally {
      setSaving(false);
    }
  };

  const isGitea = (item.title + item.target).toLowerCase().includes('gitea');

  return (
    <form onSubmit={handleSave}>
      <ModalShell
        title={`编辑卡片 · ${item.title}`}
        sub="挂接访问网址、核心配置文件（支持 JSON / YAML / INI / .env 图形化）及常用一键命令按钮。"
        wide
        closeOnBackdrop={false}
        onClose={onClose}
        footer={
          <>
            <button type="button" onClick={onClose} className="btn btn-ghost">
              取消
            </button>
            <button type="submit" disabled={saving} className="btn btn-primary">
              {saving ? '保存中…' : '保存卡片'}
            </button>
          </>
        }
      >
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="label">卡片名称</label>
            <input className="field" required value={title} onChange={(e) => setTitle(e.target.value)} />
          </div>
          <div>
            <label className="label">所属服务组</label>
            <select className="field" value={groupId} onChange={(e) => setGroupId(e.target.value)}>
              <option value="">不分组</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="label">真实工作目录（点目录/终端直达）</label>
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
                title="浏览远程目录"
              >
                <Icon name="folder" className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
          <div>
            <label className="label">端口 / 简要标识</label>
            <input
              className="field mono"
              value={endpoint}
              onChange={(e) => setEndpoint(e.target.value)}
              placeholder=":3000"
            />
          </div>
          <div>
            <label className="label">网页访问地址（挂上后卡片一键浏览器打开）</label>
            <input
              className="field mono"
              value={webUrl}
              onChange={(e) => setWebUrl(e.target.value)}
              placeholder="https://git.yourdomain.com 或 http://ip:3000"
            />
          </div>
          <div>
            <label className="label">核心配置文件路径（JSON / YAML / INI / .env 自动图形化）</label>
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
                title="浏览远程配置文件"
              >
                <Icon name="folder" className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
        </div>

        <div>
          <label className="label">备注</label>
          <input
            className="field"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder="记录该服务的用途、数据路径等"
          />
        </div>

        {item.kind === 'custom' && (
          <div className="space-y-2.5 pt-2 border-t hair">
            <div className="text-[12px] font-medium text-[var(--mut)]">
              自定义启停与日志命令（填写重启命令后，改配置支持一键重启）
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label className="label">执行环境（Windows 主机可选 WSL 2）</label>
                <select
                  className="field"
                  value={execEnv}
                  onChange={(e) => setExecEnv(e.target.value as '' | 'default' | 'powershell' | 'wsl')}
                >
                  <option value="">默认（Linux sh / Windows PowerShell）</option>
                  <option value="powershell">Windows PowerShell</option>
                  <option value="wsl">WSL 2 Linux 环境</option>
                </select>
              </div>
              {execEnv === 'wsl' && (
                <div>
                  <label className="label">WSL 发行版（留空使用默认）</label>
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
                <label className="label">启动命令</label>
                <input
                  className="field mono"
                  value={startCmd}
                  onChange={(e) => setStartCmd(e.target.value)}
                />
              </div>
              <div>
                <label className="label">停止命令</label>
                <input
                  className="field mono"
                  value={stopCmd}
                  onChange={(e) => setStopCmd(e.target.value)}
                />
              </div>
              <div>
                <label className="label">重启命令</label>
                <input
                  className="field mono"
                  value={restartCmd}
                  onChange={(e) => setRestartCmd(e.target.value)}
                  placeholder="留空则改配置后不自动重启"
                />
              </div>
              <div>
                <label className="label">状态检测命令</label>
                <input
                  className="field mono"
                  value={statusCmd}
                  onChange={(e) => setStatusCmd(e.target.value)}
                />
              </div>
              <div className="sm:col-span-2">
                <label className="label">日志文件路径</label>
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
                    title="浏览远程日志文件"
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
              自定义快捷动作按钮（在卡片上直接一键执行并回显结果）
            </span>
            <div className="flex flex-wrap gap-1.5">
              {isGitea && (
                <>
                  <button
                    type="button"
                    onClick={() =>
                      addPreset(
                        '健康体检',
                        `gitea doctor check${configPath ? ` -c '${configPath}'` : ''}`,
                      )
                    }
                    className="add-dashed"
                    style={{ height: 24, fontSize: 12 }}
                  >
                    + Gitea 体检
                  </button>
                  <button
                    type="button"
                    onClick={() =>
                      addPreset(
                        '打包备份',
                        `gitea dump${configPath ? ` -c '${configPath}'` : ''} -f /tmp/gitea-backup-$(date +%Y%m%d-%H%M).zip`,
                      )
                    }
                    className="add-dashed"
                    style={{ height: 24, fontSize: 12 }}
                  >
                    + Gitea 备份
                  </button>
                </>
              )}
              <button
                type="button"
                onClick={() => addPreset('查看监听端口', 'ss -tlnp | head -n 20')}
                className="add-dashed"
                style={{ height: 24, fontSize: 12 }}
              >
                + 查端口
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
              placeholder="按钮名称"
            />
            <input
              className="field mono"
              value={newCmd}
              onChange={(e) => setNewCmd(e.target.value)}
              placeholder="点击执行的命令（自动在工作目录下执行）"
            />
            <button
              type="button"
              onClick={addAction}
              disabled={!newLabel.trim() || !newCmd.trim()}
              className="btn btn-secondary"
            >
              <Icon name="plus" className="w-3.5 h-3.5" />
              添加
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
                ? '选择服务工作目录'
                : pickerTarget === 'config'
                ? '选择核心配置文件'
                : '选择日志文件'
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
  const initialTheme = normalizeTheme(settings.theme);
  const [theme, setTheme] = useState<ThemePref>(initialTheme);
  const [autoLock, setAutoLock] = useState(
    AUTO_LOCK_OPTIONS.includes(settings.autoLockMinutes) ? settings.autoLockMinutes : 15,
  );
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState('');

  // Preview the theme immediately; cancelling restores the saved one.
  const pickTheme = (t: ThemePref) => {
    setTheme(t);
    applyTheme(t);
  };
  const cancel = () => {
    applyTheme(initialTheme);
    onClose();
  };

  const save = async () => {
    setSaving(true);
    setErr('');
    try {
      await onSave({ ...settings, theme, autoLockMinutes: autoLock });
    } catch (e: any) {
      setErr(String(e?.message || e || '保存失败'));
      setSaving(false);
    }
  };

  const themes: [ThemePref, string, string, string][] = [
    ['system', 'laptop', '跟随系统', '随 macOS / Windows 外观自动切换'],
    ['light', 'sun', '浅色', '始终使用浅色界面'],
    ['dark', 'moon', '深色', '始终使用深色界面'],
  ];

  return (
    <ModalShell
      title="设置"
      sub="外观立即生效，点「保存」后记住。"
      onClose={cancel}
      footer={
        <>
          <button type="button" onClick={cancel} className="btn btn-ghost">
            取消
          </button>
          <button type="button" onClick={save} disabled={saving} className="btn btn-primary">
            {saving ? '保存中…' : '保存'}
          </button>
        </>
      }
    >
      <div>
        <label className="label">外观</label>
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
        <label className="label" htmlFor="settings-autolock">
          Vault 自动锁定
        </label>
        <select
          id="settings-autolock"
          className="field"
          value={autoLock}
          onChange={(e) => setAutoLock(Number(e.target.value))}
        >
          {AUTO_LOCK_OPTIONS.map((m) => (
            <option key={m} value={m}>
              无操作 {m} 分钟后锁定
            </option>
          ))}
        </select>
        <div className="mt-1.5 text-[12px] text-[var(--mut)]">锁定后需要重新输入主密码，AI 鉴权通道也会一并断开。</div>
      </div>

      {err && <div className="bn-err rounded-[10px] px-3 py-2 text-[12.5px]">{err}</div>}
    </ModalShell>
  );
};
