import React, { useCallback, useEffect, useRef, useState } from 'react';
import { api, onEvent } from './api/backend';
import type {
  AgentApprovalRequest,
  AgentLog,
  FileLogChunk,
  GitCredMeta,
  HostMeta,
  HostMetrics,
  LocalNetStatus,
  LocalNodeAgentStatus,
  LocalNodeSetupResult,
  RelayProfile,
  RelayRuntimeState,
  ServiceGroup,
  Settings,
  SystemdUnitBlock,
  TransferProgress,
  VaultState,
  WorkbenchItem,
  WorkbenchLiveStatus,
} from './types';
import { Icon, Tile } from './components/Icons';
import { VaultLockScreen } from './components/VaultLockScreen';
import { TerminalDrawer } from './components/TerminalDrawer';
import { CommandPalette } from './components/CommandPalette';
import { AgentApprovalModal } from './components/AgentApprovalModal';
import { ConfirmActionModal, type ConfirmActionSpec } from './components/ConfirmActionModal';
import { ConfigEditorModal } from './components/ConfigEditorModal';
import { LogViewerModal } from './components/LogViewerModal';
import { isSudoRequiredError, SudoPasswordModal, type SudoPromptState } from './components/SudoPasswordModal';
import { TransferPanel } from './components/TransferPanel';
import {
  BindGitRepoModal,
  GitCredModal,
  HostModal,
  type HostModalPrefill,
  PromptInputModal,
  SmartServiceWizardModal,
  SystemdBlocksModal,
  WorkbenchEditModal,
} from './components/Modals';
import { WorkbenchView } from './views/WorkbenchView';
import { HostDetailView, type HostTab } from './views/HostDetailView';
import { AgentVaultView } from './views/AgentVaultView';
import { RelayView } from './views/RelayView';

type ModalState =
  | null
  | { type: 'host'; host?: HostMeta | null; prefill?: HostModalPrefill | null }
  | { type: 'wizard' }
  | { type: 'new_group' }
  | { type: 'new_folder'; cwd: string; onDone: () => void }
  | {
      type: 'config_editor';
      hostId: string;
      path: string;
      itemId?: string;
      readOnly?: boolean;
      initialRawReadOnly?: string;
    }
  | { type: 'wb_edit'; item: WorkbenchItem }
  | {
      type: 'logs';
      title: string;
      content: string;
      streamId?: string;
      onRefresh?: (lines: number) => Promise<string>;
      onFetchRange?: (startLine: number, endLine: number) => Promise<FileLogChunk>;
    }
  | { type: 'systemd_blocks'; unit: string; blocks: SystemdUnitBlock[] }
  | { type: 'git_creds' }
  | { type: 'bind_git'; hostId: string };

export const App: React.FC = () => {
  const [vaultState, setVaultState] = useState<VaultState>('locked');
  const [view, setView] = useState<'workbench' | 'host' | 'agent' | 'relay'>('workbench');
  const [activeHostId, setActiveHostId] = useState('');
  const [activeHostTab, setActiveHostTab] = useState<HostTab>('files');
  const [hostInitDir, setHostInitDir] = useState<string | undefined>(undefined);
  const [hostInitNginx, setHostInitNginx] = useState<string | undefined>(undefined);
  const [activeGroupId, setActiveGroupId] = useState('all');

  const [netStatus, setNetStatus] = useState<LocalNetStatus | null>(null);
  const [settings, setSettings] = useState<Settings>({
    agentGlobalEnabled: false,
    autoLockMinutes: 15,
    theme: 'system',
  });
  const [hosts, setHosts] = useState<HostMeta[]>([]);
  const [groups, setGroups] = useState<ServiceGroup[]>([]);
  const [workbench, setWorkbench] = useState<WorkbenchItem[]>([]);
  const [gitCreds, setGitCreds] = useState<GitCredMeta[]>([]);
  const [agentLogs, setAgentLogs] = useState<AgentLog[]>([]);
  const [approvedAgentHostIds, setApprovedAgentHostIds] = useState<string[]>([]);
  const [pendingApprovals, setPendingApprovals] = useState<AgentApprovalRequest[]>([]);
  const [relays, setRelays] = useState<RelayProfile[]>([]);
  const [relayStates, setRelayStates] = useState<Record<string, RelayRuntimeState>>({});
  const [localNode, setLocalNode] = useState<LocalNodeSetupResult | null>(null);

  const [metricsMap, setMetricsMap] = useState<Record<string, HostMetrics>>({});
  const [wbStatusMap, setWbStatusMap] = useState<Record<string, WorkbenchLiveStatus>>({});

  // Terminal drawer state
  const [termOpen, setTermOpen] = useState(false);
  const [termHostId, setTermHostId] = useState('');
  const [termCwd, setTermCwd] = useState('/');
  const [termInitCmd, setTermInitCmd] = useState<string | undefined>(undefined);
  const [termBadge, setTermBadge] = useState<string | undefined>(undefined);
  const [termNonce, setTermNonce] = useState(0);

  // Palette, Modal, Confirm, Sudo, Toast
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [modal, setModal] = useState<ModalState>(null);
  const [confirmSpec, setConfirmSpec] = useState<ConfirmActionSpec | null>(null);
  const [sudoPrompt, setSudoPrompt] = useState<SudoPromptState | null>(null);
  const [toast, setToast] = useState('');
  const toastTimer = useRef<number | null>(null);
  const [transfers, setTransfers] = useState<TransferProgress[]>([]);
  const [cancelingTransferIds, setCancelingTransferIds] = useState<Set<string>>(() => new Set());

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    if (toastTimer.current) window.clearTimeout(toastTimer.current);
    toastTimer.current = window.setTimeout(() => setToast(''), 2800);
  }, []);

  const reloadRelays = useCallback(async () => {
    try {
      const [rList, rStates] = await Promise.all([api.listRelays(), api.listRelayRuntimeStates()]);
      setRelays(rList || []);
      const map: Record<string, RelayRuntimeState> = {};
      for (const st of rStates || []) {
        map[st.relayId] = st;
      }
      setRelayStates(map);
    } catch {}
  }, []);

  const loadWorkspaceData = useCallback(async () => {
    try {
      const [hList, gList, wbList, gcList, cfg, aLogs, approvedIds, pendingList, net, rList, rStates] = await Promise.all([
        api.listHosts(),
        api.listGroups(),
        api.listWorkbench(),
        api.listGitCreds(),
        api.getSettings(),
        api.getAgentLogs(),
        api.getApprovedAgentHostIDs(),
        api.getPendingAgentApprovals(),
        api.getLocalNetStatus(),
        api.listRelays().catch(() => [] as RelayProfile[]),
        api.listRelayRuntimeStates().catch(() => [] as RelayRuntimeState[]),
      ]);
      setHosts(hList || []);
      setGroups(gList || []);
      setWorkbench(wbList || []);
      setGitCreds(gcList || []);
      if (cfg) {
        setSettings(cfg);
        document.documentElement.setAttribute('data-theme', cfg.theme || 'system');
      }
      setAgentLogs(aLogs || []);
      setApprovedAgentHostIds(approvedIds || []);
      setPendingApprovals(pendingList || []);
      setNetStatus(net);
      setRelays(rList || []);
      const rMap: Record<string, RelayRuntimeState> = {};
      for (const st of rStates || []) {
        rMap[st.relayId] = st;
      }
      setRelayStates(rMap);
      if (hList && hList.length > 0 && !activeHostId) {
        setActiveHostId(hList[0].id);
        setTermHostId(hList[0].id);
      }
      // Fire non-blocking background status probe
      api.refreshAllStatus().catch(() => {});
    } catch {}
  }, [activeHostId]);

  // Initial startup check
  useEffect(() => {
    document.documentElement.setAttribute('data-theme', 'system');
    api
      .getVaultState()
      .then((st) => {
        setVaultState(st);
        if (st === 'unlocked') {
          loadWorkspaceData();
        }
      })
      .catch(() => {});
    api
      .getLocalNetStatus()
      .then(setNetStatus)
      .catch(() => {});
    api
      .getLocalNodeState()
      .then(setLocalNode)
      .catch(() => {});
  }, []);

  // Real-time Wails events
  useEffect(() => {
    const offs = [
      onEvent<string>('vault:locked', () => {
        setVaultState('locked');
        setTermOpen(false);
        setModal(null);
        setConfirmSpec(null);
        setSudoPrompt(null);
        setPaletteOpen(false);
        setPendingApprovals([]);
        setApprovedAgentHostIds([]);
        setRelays([]);
        setRelayStates({});
        setTransfers([]);
        setCancelingTransferIds(new Set());
      }),
      onEvent<HostMetrics>('host:metrics', (m) => {
        setMetricsMap((prev) => ({ ...prev, [m.hostId]: m }));
        if (m.osName) {
          setHosts((prev) =>
            prev.map((h) => (h.id === m.hostId && h.osName !== m.osName ? { ...h, osName: m.osName! } : h)),
          );
        }
      }),
      onEvent<WorkbenchLiveStatus>('workbench:status', (st) => {
        setWbStatusMap((prev) => ({ ...prev, [st.itemId]: st }));
      }),
      onEvent<TransferProgress>('sftp:progress', (p) => {
        setTransfers((prev) => {
          const idx = prev.findIndex((x) => x.taskId === p.taskId);
          if (idx === -1) {
            return [p, ...prev].slice(0, 12);
          }
          const next = [...prev];
          next[idx] = p;
          return next;
        });
        if (p.done) {
          setCancelingTransferIds((prev) => {
            if (!prev.has(p.taskId)) return prev;
            const next = new Set(prev);
            next.delete(p.taskId);
            return next;
          });
        }
      }),
      onEvent<AgentLog>('agent:log', (entry) => {
        setAgentLogs((prev) => [entry, ...prev].slice(0, 50));
      }),
      onEvent<AgentApprovalRequest>('agent:approval:request', (req) => {
        setPendingApprovals((prev) => (prev.some((p) => p.id === req.id) ? prev : [...prev, req]));
      }),
      onEvent<string>('agent:approval:resolved', (id) => {
        setPendingApprovals((prev) => prev.filter((p) => p.id !== id));
      }),
      onEvent<string[]>('agent:approvals:changed', (ids) => {
        setApprovedAgentHostIds(ids || []);
      }),
      onEvent<RelayRuntimeState>('relay:state', (st) => {
        setRelayStates((prev) => ({ ...prev, [st.relayId]: st }));
      }),
      onEvent<LocalNodeAgentStatus>('relay:node:status', (st) => {
        setLocalNode((prev) => (prev ? { ...prev, status: st } : prev));
      }),
      onEvent<string>('relay:toast', (msg) => {
        if (msg) showToast(msg);
      }),
      onEvent<{ taskId: string; database: string; bytes: number; done: boolean; localPath?: string; error?: string }>('db:backup:progress', (bp) => {
        setTransfers((prev) => {
          const tp: TransferProgress = {
            taskId: bp.taskId,
            filename: `${bp.database || 'database'}.backup`,
            direction: 'download',
            transferred: bp.bytes,
            total: bp.done ? bp.bytes : 0,
            pct: bp.done ? (bp.error ? 0 : 100) : 0,
            done: bp.done,
            err: bp.error,
          };
          const idx = prev.findIndex((x) => x.taskId === bp.taskId);
          if (idx === -1) return [tp, ...prev].slice(0, 12);
          const next = [...prev];
          next[idx] = tp;
          return next;
        });
      }),
    ];
    return () => offs.forEach((off) => off());
  }, [showToast]);

  // Low-frequency background patrol every 5 minutes while unlocked
  // (anomalies automatically trigger rapid multi-attempt confirmation on the backend).
  useEffect(() => {
    if (vaultState !== 'unlocked') return;
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'hidden') return;
      api.refreshAllStatus().catch(() => {});
    }, 5 * 60 * 1000);
    return () => window.clearInterval(timer);
  }, [vaultState]);

  // Throttled user activity touch for 15-min auto-lock
  useEffect(() => {
    let last = 0;
    const touch = () => {
      const now = Date.now();
      if (now - last > 30000) {
        last = now;
        api.touchActivity();
      }
    };
    window.addEventListener('mousedown', touch);
    window.addEventListener('keydown', touch);
    return () => {
      window.removeEventListener('mousedown', touch);
      window.removeEventListener('keydown', touch);
    };
  }, []);

  // Global keyboard shortcuts (Cmd+K, Ctrl+`, Escape)
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (vaultState !== 'unlocked') return;
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setPaletteOpen((p) => !p);
      } else if (e.ctrlKey && e.key === '`') {
        e.preventDefault();
        if (termOpen) {
          setTermOpen(false);
        } else {
          openContextualTerminal();
        }
      } else if (e.key === 'Escape') {
        setPaletteOpen(false);
        // Only Escape-close read-only viewers; protect editing forms from accidental dismissal
        setModal((cur) => (cur && (cur.type === 'logs' || cur.type === 'systemd_blocks') ? null : cur));
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [vaultState, termOpen, activeHostId, hosts]);

  const openContextualTerminal = (hostId?: string, cwd?: string) => {
    const targetHost = hostId || activeHostId || hosts[0]?.id;
    if (!targetHost) {
      showToast('请先添加一台云主机');
      return;
    }
    setTermHostId(targetHost);
    setTermCwd(cwd || '/');
    setTermInitCmd(undefined);
    setTermBadge(undefined);
    setTermOpen(true);
    setTermNonce((n) => n + 1);
  };

  const openExecTerminal = (hostId: string, cwd: string, initCmd: string, badge: string) => {
    setTermHostId(hostId);
    setTermCwd(cwd || '/');
    setTermInitCmd(initCmd);
    setTermBadge(badge);
    setTermOpen(true);
    setTermNonce((n) => n + 1);
  };

  const selectHost = (hostId: string, tab?: HostTab) => {
    const target = hosts.find((h) => h.id === hostId);
    let nextTab: HostTab = tab || (target?.isLocal ? 'database' : 'files');
    if (target?.isLocal && (nextTab === 'files' || nextTab === 'systemd')) {
      nextTab = 'database';
    }
    if (!target?.isLocal && nextTab === 'monitor') {
      nextTab = 'files';
    }
    const targetIsWindows =
      !target?.isLocal &&
      (target?.osFamily === 'windows' ||
        (!target?.osFamily && (target?.osName || '').toLowerCase().includes('windows')));
    if (targetIsWindows && (nextTab === 'systemd' || nextTab === 'nginx' || nextTab === 'systools')) {
      nextTab = 'files';
    }
    if (!targetIsWindows && nextTab === 'windows') {
      nextTab = 'files';
    }
    setActiveHostId(hostId);
    setActiveHostTab(nextTab);
    setView('host');
  };

  const jumpToHostDir = (hostId: string, dir: string) => {
    const target = hosts.find((h) => h.id === hostId);
    if (target?.isLocal) {
      openContextualTerminal(hostId, dir);
      return;
    }
    setHostInitDir(dir);
    selectHost(hostId, 'files');
  };

  const handleOpenWorkbenchItem = (item: WorkbenchItem) => {
    if (item.kind === 'nginx') {
      setHostInitNginx(item.target);
      selectHost(item.hostId, 'nginx');
    } else if (item.kind === 'git') {
      selectHost(item.hostId, 'git');
    } else if (item.kind === 'pm2') {
      selectHost(item.hostId, 'pm2');
    } else if (item.kind === 'systemd') {
      selectHost(item.hostId, 'systemd');
    } else if (item.kind === 'docker' || item.kind === 'compose') {
      selectHost(item.hostId, 'containers');
    } else if (item.kind === 'supervisor' || item.kind === 'caddy') {
      selectHost(item.hostId, 'systools');
    } else {
      jumpToHostDir(item.hostId, item.workdir || '/');
    }
  };

  const getHostLabel = useCallback(
    (hostId: string) => {
      const h = hosts.find((x) => x.id === hostId);
      return h ? `${h.name} (${h.host})` : hostId;
    },
    [hosts],
  );

  const describeWorkbenchCommand = (item: WorkbenchItem, action: string): string => {
    if (item.kind === 'systemd') return `systemctl ${action} ${item.target}`;
    if (item.kind === 'pm2') return `pm2 ${action} ${item.target}`;
    if (item.kind === 'nginx' && action === 'reload') return 'nginx -t && nginx -s reload';
    if (item.kind === 'custom' && item.customCmds) {
      if (action === 'start') return item.customCmds.startCmd || '（未配置启动命令）';
      if (action === 'stop') return item.customCmds.stopCmd || '（未配置停止命令）';
      if (action === 'restart') {
        return (
          item.customCmds.restartCmd ||
          [item.customCmds.stopCmd, item.customCmds.startCmd].filter(Boolean).join('; ') ||
          '（未配置重启命令）'
        );
      }
    }
    return `${item.kind} ${action} ${item.target}`;
  };

  const handleWorkbenchAction = async (item: WorkbenchItem, action: string) => {
    if (action === 'edit' && item.kind === 'nginx') {
      setHostInitNginx(item.target);
      selectHost(item.hostId, 'nginx');
      return;
    }
    if (action === 'edit' && item.kind === 'caddy') {
      selectHost(item.hostId, 'systools');
      return;
    }
    if (action === 'pull' && item.kind === 'git') {
      selectHost(item.hostId, 'git');
      return;
    }
    if (action === 'log') {
      const fetchLogs = async (lines: number) => {
        if (item.kind === 'systemd') {
          return api.tailSystemdLog(item.hostId, item.target, lines);
        }
        if (item.kind === 'pm2') {
          return api.tailPm2Log(item.hostId, item.target, lines);
        }
        if (item.kind === 'custom' && item.customCmds?.logPath) {
          return api.tailFile(item.hostId, item.customCmds.logPath, lines);
        }
        return api.runWorkbenchAction(item.id, 'log');
      };
      const fetchRange =
        item.kind === 'custom' && item.customCmds?.logPath
          ? (startLine: number, endLine: number) =>
              api.readFileLineRange(item.hostId, item.customCmds!.logPath, startLine, endLine)
          : undefined;
      const runLogFetch = async () => {
        try {
          const logText = await fetchLogs(120);
          setModal({
            type: 'logs',
            title: `${item.title} 日志`,
            content: logText,
            onRefresh: fetchLogs,
            onFetchRange: fetchRange,
          });
        } catch (err: any) {
          if (isSudoRequiredError(err)) {
            const h = hosts.find((x) => x.id === item.hostId);
            if (h) {
              setSudoPrompt({
                host: h,
                actionDesc: `查看 ${item.title} 日志`,
                onSuccess: () => runLogFetch(),
              });
              return;
            }
          }
          showToast(`读取日志失败：${err?.message || err}`);
        }
      };
      await runLogFetch();
      return;
    }

    const actionLabels: Record<string, { title: string; verb: string; risk: 'danger' | 'warning'; desc: string }> = {
      stop: {
        title: `确认停止「${item.title}」？`,
        verb: '已停止',
        risk: 'danger',
        desc: '停止服务可能导致线上业务中断，请确认目标主机与服务无误。',
      },
      restart: {
        title: `确认重启「${item.title}」？`,
        verb: '已重启',
        risk: 'warning',
        desc: '重启期间服务可能会短暂不可用，请确认后执行。',
      },
      reload: {
        title: `确认重载「${item.title}」？`,
        verb: '已校验并重载',
        risk: 'warning',
        desc: '将重新加载服务配置使其生效，请确认后执行。',
      },
      start: {
        title: `确认启动「${item.title}」？`,
        verb: '已启动',
        risk: 'warning',
        desc: '将在目标主机启动该服务。',
      },
    };
    const meta = actionLabels[action] || {
      title: `确认执行「${action}」？`,
      verb: '已执行',
      risk: 'warning' as const,
      desc: '将在目标主机执行该服务操作。',
    };

    setConfirmSpec({
      title: meta.title,
      description: meta.desc,
      risk: meta.risk,
      hostLabel: getHostLabel(item.hostId),
      targetLabel: item.title,
      commandPreview: describeWorkbenchCommand(item, action),
      confirmLabel: action === 'stop' ? '确认停止' : action === 'restart' ? '确认重启' : action === 'reload' ? '确认重载' : '确认启动',
      onConfirm: async () => {
        const execAction = async () => {
          await api.runWorkbenchAction(item.id, action);
          showToast(`${meta.verb} ${item.title}`);
          api.refreshAllStatus().catch(() => {});
        };
        try {
          await execAction();
        } catch (err: any) {
          if (isSudoRequiredError(err)) {
            const h = hosts.find((x) => x.id === item.hostId);
            if (h) {
              setSudoPrompt({
                host: h,
                actionDesc: `${action} ${item.title}`,
                onSuccess: () => execAction().catch((e: any) => showToast(`操作失败：${e?.message || e}`)),
              });
              return;
            }
          }
          showToast(`操作失败：${err?.message || err}`);
          throw err;
        }
      },
    });
  };

  const activeHost = hosts.find((h) => h.id === activeHostId) || hosts[0];
  const physName = netStatus?.physIface || '物理网卡';

  return (
    <div className="h-screen w-screen overflow-hidden flex bg-[var(--background)] text-[var(--foreground)]">
      {/* Left macOS Sidebar */}
      <aside className="side w-[236px] shrink-0 hidden md:flex flex-col min-h-0">
        {/* Top 52px macOS Traffic Lights safe drag space */}
        <div className="h-[52px] px-4 shrink-0 wails-drag" />

        <div className="px-4 pb-5 flex items-center gap-2.5">
          <img
            src="/app-icon.png"
            alt="SSHPanel"
            draggable={false}
            className="w-8 h-8 rounded-[9px] shrink-0 object-cover ring-1 ring-white/15 shadow-[0_4px_14px_-4px_rgba(124,108,255,0.55)]"
          />
          <div className="leading-tight">
            <div className="text-[14px] font-semibold tracking-tight">SSHPanel</div>
            <div className="text-[12px] text-[var(--mut)]">个人云工作台</div>
          </div>
        </div>

        <div className="px-2.5 space-y-0.5">
          <button
            onClick={() => setView('workbench')}
            className={`nav ${view === 'workbench' ? 'on' : ''}`}
          >
            <Icon name="grid" />
            <span className="flex-1">工作台</span>
            <span className="text-[12px] num opacity-60">{workbench.length}</span>
          </button>
          <button
            onClick={() => setView('agent')}
            className={`nav ${view === 'agent' ? 'on' : ''}`}
          >
            <Icon name="bot" />
            <span className="flex-1">AI 鉴权</span>
            <span
              className={`dot ${settings.agentGlobalEnabled ? 'dot-ok dot-still' : 'dot-off'}`}
            />
          </button>
          <button
            onClick={() => setView('relay')}
            className={`nav ${view === 'relay' ? 'on' : ''}`}
          >
            <Icon name="route" />
            <span className="flex-1">中转网络</span>
            <span
              className={`dot ${
                Object.values(relayStates).some((s) => s.connected) ||
                localNode?.status.state === 'connected' ||
                localNode?.status.state === 'external'
                  ? 'dot-ok dot-still'
                  : 'dot-off'
              }`}
            />
          </button>
        </div>

        <div className="px-4 pt-7 pb-1.5 flex items-center justify-between">
          <span className="text-[12px] font-medium text-[var(--mut)]">主机</span>
          <button
            onClick={() => setModal({ type: 'host', host: null })}
            className="btn btn-ghost btn-sm btn-icon"
            title="添加主机"
          >
            <Icon name="plus" className="w-3.5 h-3.5" />
          </button>
        </div>

        <div className="px-2.5 space-y-0.5 flex-1 overflow-y-auto scroll">
          {hosts.map((h) => {
            const m = metricsMap[h.id];
            return (
              <button
                key={h.id}
                onClick={() => selectHost(h.id, h.isLocal ? 'database' : 'files')}
                className={`nav nav-host ${
                  view === 'host' && activeHostId === h.id ? 'on' : ''
                }`}
              >
                <span
                  className={`dot dot-still ${
                    h.isLocal ? 'dot-ok' : !m ? 'dot-off' : m.online ? 'dot-ok' : 'dot-err'
                  }`}
                />
                <span className="flex-1 min-w-0 truncate">{h.name}</span>
                {h.isLocal ? (
                  <span className="text-[11px] opacity-55">本机</span>
                ) : (
                  <span className="flex items-center gap-1 shrink-0">
                    {h.connMode === 'relay' && (
                      <span className="text-[10px] px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-400">
                        Relay
                      </span>
                    )}
                    {h.connMode === 'jump' && (
                      <span className="text-[10px] px-1.5 py-0.5 rounded bg-indigo-500/15 text-indigo-300">
                        跳板
                      </span>
                    )}
                    {m?.online && <span className="text-[12px] num opacity-50">{m.latencyMs}ms</span>}
                  </span>
                )}
              </button>
            );
          })}
        </div>

        {/* Vault Status Footer */}
        <div className="p-3">
          <div className="rounded-[14px] p-3 bg-[var(--s2)] border hair flex items-center gap-2.5">
            <Tile icon="shield" hue="#10b981" sm />
            <div className="flex-1 min-w-0 leading-tight">
              <div className="text-[13px] font-medium">Vault 已解锁</div>
              <div className="text-[12px] text-[var(--mut)] mt-0.5">
                {settings.autoLockMinutes} 分钟自动锁定
              </div>
            </div>
            <button
              onClick={() => api.lockVault()}
              className="btn btn-ghost btn-sm btn-icon"
              title="立即锁定 Vault"
            >
              <Icon name="lock" className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>
      </aside>

      {/* Main Column */}
      <div className="flex-1 flex flex-col min-w-0 min-h-0">
        {/* Topbar */}
        <header className="h-[52px] shrink-0 flex items-center gap-3 px-5 border-b hair wails-drag">
          <div className="flex items-center gap-1.5 text-[13px] min-w-0 w-[220px] wails-nodrag">
            <button
              onClick={() => setPaletteOpen(true)}
              className="btn btn-ghost btn-sm btn-icon md:hidden"
            >
              <Icon name="menu" className="w-4 h-4" />
            </button>
            {view === 'workbench' ? (
              <span className="font-medium">工作台</span>
            ) : view === 'agent' ? (
              <span className="font-medium">AI 鉴权</span>
            ) : view === 'relay' ? (
              <span className="font-medium">中转网络</span>
            ) : (
              <>
                <span className="text-[var(--mut)]">主机</span>
                <Icon name="chevronRight" className="w-3.5 h-3.5 text-[var(--mut)]" />
                <span className="font-medium truncate">{activeHost?.name || ''}</span>
              </>
            )}
          </div>

          <button
            onClick={() => setPaletteOpen(true)}
            className="mx-auto flex items-center gap-2.5 h-8 w-[min(440px,42vw)] px-3 rounded-[10px] bg-[var(--s2)] border hair text-[var(--mut)] hover:bg-[var(--s3)] cursor-pointer transition-colors wails-nodrag"
          >
            <Icon name="search" className="w-3.5 h-3.5" />
            <span className="flex-1 text-left text-[13px] truncate">
              搜索主机、服务，或执行操作…
            </span>
            <span className="kbd">⌘K</span>
          </button>

          <div className="flex items-center gap-1.5 justify-end w-[220px] wails-nodrag">
            {netStatus?.physIface && (
              <span
                className="pill hidden xl:inline-flex"
                title={
                  netStatus.hasTun
                    ? `本机检测到 ${netStatus.tunIfaces.join(', ')}，绕过 TUN 将绑定物理网卡 ${netStatus.physIface}`
                    : `当前活跃物理网卡 ${netStatus.physIface} (${netStatus.physIP})`
                }
              >
                <span className="dot dot-ok dot-still" />
                {physName} 直连
              </span>
            )}
            <button
              onClick={() => {
                if (!termOpen) openContextualTerminal();
                else setTermOpen(false);
              }}
              className="btn btn-ghost btn-icon"
              title="终端  ⌃`"
            >
              <Icon name="terminal" />
            </button>
            <button
              onClick={() => setModal({ type: 'wizard' })}
              className="btn btn-primary btn-sm"
            >
              <Icon name="plus" className="w-3.5 h-3.5" />
              <span>添加服务</span>
            </button>
          </div>
        </header>

        {/* Scrollable Content */}
        <main className="canvas flex-1 overflow-y-auto scroll min-w-0">
          {view === 'workbench' && (
            <WorkbenchView
              hosts={hosts}
              metricsMap={metricsMap}
              groups={groups}
              activeGroupId={activeGroupId}
              workbench={workbench}
              wbStatusMap={wbStatusMap}
              netStatus={netStatus}
              onSelectGroup={setActiveGroupId}
              onNewGroup={() => setModal({ type: 'new_group' })}
              onDeleteGroup={(gid) => {
                const grp = groups.find((g) => g.id === gid);
                setConfirmSpec({
                  title: `确认删除分组「${grp?.name || gid}」？`,
                  description: '删除分组不会停止远程服务，组内卡片将保留在「全部」视图中。',
                  risk: 'danger',
                  targetLabel: grp?.name || gid,
                  confirmLabel: '确认删除分组',
                  onConfirm: async () => {
                    await api.deleteGroup(gid);
                    setGroups(await api.listGroups());
                    setWorkbench(await api.listWorkbench());
                    setActiveGroupId('all');
                    showToast('分组已删除，服务保留在「全部」中');
                  },
                });
              }}
              onAddHost={() => setModal({ type: 'host', host: null })}
              onAddService={() => setModal({ type: 'wizard' })}
              onSelectHost={(hid, t) => selectHost(hid, t as HostTab | undefined)}
              onWorkbenchAction={handleWorkbenchAction}
              onEditItem={(item) => setModal({ type: 'wb_edit', item })}
              onOpenConfig={(item) => {
                if (!item.configPath) return;
                setModal({
                  type: 'config_editor',
                  hostId: item.hostId,
                  path: item.configPath,
                  itemId: item.id,
                  readOnly: false,
                });
              }}
              onOpenWebURL={async (url) => {
                try {
                  await api.openExternalURL(url);
                } catch (err: any) {
                  showToast(String(err?.message || err));
                }
              }}
              onRunQuickAction={(item, actionId, label) => {
                const qa = (item.quickActions || []).find((q) => q.id === actionId);
                setConfirmSpec({
                  title: `确认执行快捷动作「${label}」？`,
                  description: '该命令将在远程主机的服务工作目录下直接执行。',
                  risk: 'warning',
                  hostLabel: getHostLabel(item.hostId),
                  targetLabel: item.title,
                  commandPreview: qa?.cmd || label,
                  confirmLabel: '确认执行',
                  onConfirm: async () => {
                    showToast(`正在执行「${label}」…`);
                    try {
                      const out = await api.runWorkbenchQuickAction(item.id, actionId);
                      setModal({
                        type: 'logs',
                        title: `${item.title} · ${label}`,
                        content: out || '（执行完成，无标准输出）',
                      });
                    } catch (err: any) {
                      setModal({
                        type: 'logs',
                        title: `${item.title} · ${label}（失败）`,
                        content: String(err?.message || err),
                      });
                    }
                  },
                });
              }}
              onRemoveItem={(id) => {
                const item = workbench.find((w) => w.id === id);
                setConfirmSpec({
                  title: `从工作台移除「${item?.title || id}」？`,
                  description: '仅移除工作台卡片，不会影响服务器上运行中的服务。',
                  risk: 'warning',
                  hostLabel: item ? getHostLabel(item.hostId) : undefined,
                  targetLabel: item?.title || id,
                  confirmLabel: '确认移除',
                  onConfirm: async () => {
                    await api.removeWorkbenchItem(id);
                    setWorkbench(await api.listWorkbench());
                    showToast('已从工作台移除');
                  },
                });
              }}
              onJumpDir={jumpToHostDir}
              onOpenTerminal={openContextualTerminal}
              onRefreshAll={() => {
                api.refreshAllStatus().catch(() => {});
                showToast('正在刷新各主机与服务状态…');
              }}
            />
          )}

          {vaultState === 'unlocked' && view === 'host' && activeHost && (
            <HostDetailView
              host={activeHost}
              metrics={metricsMap[activeHost.id]}
              netStatus={netStatus}
              activeTab={activeHostTab}
              initialDir={hostInitDir}
              initialNginxPath={hostInitNginx}
              gitCreds={gitCreds}
              onChangeTab={setActiveHostTab}
              onToggleBypassTun={async () => {
                const updated = await api.toggleHostBypassTun(activeHost.id);
                setHosts((prev) => prev.map((h) => (h.id === updated.id ? updated : h)));
                showToast(
                  updated.bypassTun
                    ? `已切换为 ${physName} 物理网卡直连`
                    : '已切换为跟随系统路由',
                );
                api.collectHostMetrics(updated.id).catch(() => {});
              }}
              onEditHost={() => setModal({ type: 'host', host: activeHost })}
              onHostUpdated={(updated) =>
                setHosts((prev) => prev.map((h) => (h.id === updated.id ? updated : h)))
              }
              onOpenTerminal={openContextualTerminal}
              onOpenExecTerminal={openExecTerminal}
              onQuickPin={async (kind, target, label, workdir) => {
                let realWorkdir = workdir;
                let endpoint = '';
                let webUrl = '';
                let configPath = '';
                let quickActions = undefined;

                if (kind === 'systemd') {
                  showToast(`正在识别 ${label} 的目录、配置与端口…`);
                  try {
                    const ctx = await api.inspectSystemdContext(activeHost.id, target);
                    if (ctx.workdir) realWorkdir = ctx.workdir;
                    if (ctx.endpoint) endpoint = ctx.endpoint;
                    if (ctx.webUrl) webUrl = ctx.webUrl;
                    if (ctx.configPath) configPath = ctx.configPath;
                    if (ctx.suggestedActions?.length) quickActions = ctx.suggestedActions;
                  } catch {}
                } else if (kind === 'pm2' && realWorkdir && realWorkdir !== '/') {
                  try {
                    const dirScan = await api.scanDirScripts(activeHost.id, realWorkdir);
                    if (dirScan.configs?.length) configPath = dirScan.configs[0].path;
                  } catch {}
                }

                await api.saveWorkbenchItem({
                  id: '',
                  title: label,
                  groupId: groups[0]?.id || '',
                  hostId: activeHost.id,
                  kind,
                  target,
                  workdir: realWorkdir,
                  endpoint,
                  webUrl,
                  configPath,
                  quickActions,
                  note: '',
                });
                setWorkbench(await api.listWorkbench());
                api.refreshAllStatus().catch(() => {});
                showToast(
                  configPath
                    ? `已将「${label}」加入工作台（自动识别配置 ${configPath.split('/').pop()}）`
                    : `已将「${label}」加入工作台`,
                );
              }}
              onOpenFileEditor={(hostId, path, content, readOnly) =>
                setModal({
                  type: 'config_editor',
                  hostId,
                  path,
                  readOnly,
                  initialRawReadOnly: readOnly ? content : undefined,
                })
              }
              onOpenLogModal={(title, content, onRefresh, onFetchRange) =>
                setModal({ type: 'logs', title, content, onRefresh, onFetchRange })
              }
              onOpenStreamLog={(title, streamId) =>
                setModal({ type: 'logs', title, content: '', streamId })
              }
              onNeedSudo={(actionDesc, retry) =>
                setSudoPrompt({ host: activeHost, actionDesc, onSuccess: retry })
              }
              onOpenSystemdBlocks={(unit, blocks) =>
                setModal({ type: 'systemd_blocks', unit, blocks })
              }
              onOpenGitCreds={() => setModal({ type: 'git_creds' })}
              onOpenBindGit={() => setModal({ type: 'bind_git', hostId: activeHost.id })}
              onOpenNewFolder={(cwd, onDone) => setModal({ type: 'new_folder', cwd, onDone })}
              onRequestConfirm={setConfirmSpec}
              onToast={showToast}
            />
          )}

          {view === 'agent' && (
            <AgentVaultView
              enabled={settings.agentGlobalEnabled}
              hosts={hosts}
              logs={agentLogs}
              approvedHostIds={approvedAgentHostIds}
              onToggleGlobal={async (v) => {
                await api.setAgentGlobal(v);
                setSettings((prev) => ({ ...prev, agentGlobalEnabled: v }));
                showToast(v ? 'AI 鉴权接口已开启' : 'AI 鉴权接口已关闭');
              }}
              onToggleHost={async (hostId, v) => {
                const updated = await api.setHostAllowAgent(hostId, v);
                setHosts((prev) => prev.map((h) => (h.id === updated.id ? updated : h)));
              }}
              onRevokeApproval={async (hostId) => {
                await api.revokeAgentHostApproval(hostId);
                showToast('已撤销该主机的本次会话授权');
              }}
              onSimulate={async (alias) => {
                const entry = await api.simulateAgentCheck(alias);
                showToast(entry.ok ? `已放行 ${alias}` : `已拦截：${entry.mech}`);
              }}
              onToast={showToast}
            />
          )}

          {view === 'relay' && (
            <RelayView
              hosts={hosts}
              relays={relays}
              relayStates={relayStates}
              localNode={localNode}
              onRelaysChanged={reloadRelays}
              onLocalNodeChanged={setLocalNode}
              onAddHostFromNode={(rp, node) => {
                const cleanAlias =
                  node.name
                    .toLowerCase()
                    .replace(/[^a-z0-9_-]+/g, '-')
                    .replace(/^-+|-+$/g, '')
                    .slice(0, 32) || node.nodeId;
                setModal({
                  type: 'host',
                  host: null,
                  prefill: {
                    name: node.name,
                    alias: cleanAlias,
                    osFamily: node.osFamily === 'windows' ? 'windows' : node.osFamily === 'darwin' ? 'darwin' : 'linux',
                    connMode: 'relay',
                    relayId: rp.id,
                    relayNodeId: node.nodeId,
                    hostKeyPub: node.sshHostKeyPub || '',
                  },
                });
              }}
              onOpenHost={(hid) => selectHost(hid, 'files')}
              onOpenLogs={(title, content) => setModal({ type: 'logs', title, content })}
              onNeedSudo={(host, actionDesc, retry) =>
                setSudoPrompt({ host, actionDesc, onSuccess: retry })
              }
              onRequestConfirm={setConfirmSpec}
              onToast={showToast}
            />
          )}
        </main>

        {/* Real xterm.js Contextual Terminal Drawer */}
        <TerminalDrawer
          open={termOpen}
          hosts={hosts}
          hostId={termHostId}
          cwd={termCwd}
          initCmd={termInitCmd}
          titleBadge={termBadge}
          connectNonce={termNonce}
          onChangeHost={(hid) => {
            setTermHostId(hid);
            setTermCwd('/');
            setTermInitCmd(undefined);
            setTermBadge(undefined);
            setTermNonce((n) => n + 1);
          }}
          onClose={() => setTermOpen(false)}
        />
      </div>

      {/* Vault Lock / Init Screen */}
      {vaultState !== 'unlocked' && (
        <VaultLockScreen
          vaultState={vaultState}
          onUnlocked={() => {
            setVaultState('unlocked');
            loadWorkspaceData();
            showToast('Vault 已解锁');
          }}
        />
      )}

      {/* Command Palette (Cmd+K) */}
      <CommandPalette
        open={paletteOpen}
        hosts={hosts}
        workbench={workbench}
        onClose={() => setPaletteOpen(false)}
        onAddService={() => setModal({ type: 'wizard' })}
        onAddHost={() => setModal({ type: 'host', host: null })}
        onOpenTerminal={openContextualTerminal}
        onOpenAgent={() => setView('agent')}
        onLockVault={() => api.lockVault()}
        onSelectHost={(hid, tab) => selectHost(hid, (tab as HostTab) || 'files')}
        onOpenWorkbenchItem={handleOpenWorkbenchItem}
      />

      {/* Active Modals */}
      {modal?.type === 'host' && (
        <HostModal
          editHost={modal.host}
          prefill={modal.prefill}
          allHosts={hosts}
          relays={relays}
          relayStates={relayStates}
          onClose={() => setModal(null)}
          onSaved={async (saved) => {
            const list = await api.listHosts();
            setHosts(list);
            setModal(null);
            selectHost(saved.id, 'files');
          }}
          onDelete={(id) => {
            const h = hosts.find((x) => x.id === id);
            setConfirmSpec({
              title: `确认删除主机「${h?.name || id}」？`,
              description: '将删除该主机配置、本地加密凭据以及绑定在此主机上的工作台卡片与 Git 仓库记录。',
              risk: 'danger',
              hostLabel: h ? `${h.name} (${h.host})` : id,
              confirmLabel: '确认删除主机',
              onConfirm: async () => {
                await api.deleteHost(id);
                const list = await api.listHosts();
                setHosts(list);
                setWorkbench(await api.listWorkbench());
                setModal(null);
                setView('workbench');
                showToast('已删除主机');
              },
            });
          }}
          onToast={showToast}
        />
      )}

      {modal?.type === 'wizard' && (
        <SmartServiceWizardModal
          hosts={hosts}
          groups={groups}
          initialHostId={view === 'host' ? activeHostId : hosts[0]?.id}
          initialGroupId={activeGroupId !== 'all' ? activeGroupId : groups[0]?.id}
          onClose={() => setModal(null)}
          onAdded={async () => {
            setWorkbench(await api.listWorkbench());
            setModal(null);
            setView('workbench');
            api.refreshAllStatus().catch(() => {});
          }}
          onToast={showToast}
        />
      )}

      {modal?.type === 'new_group' && (
        <PromptInputModal
          title="新建分组"
          sub="只是一个收纳夹，方便归类工作台上的服务。"
          label="分组名称"
          placeholder="例如：个人博客、测试环境"
          onClose={() => setModal(null)}
          onSubmit={async (name) => {
            const g = await api.saveGroup({ id: '', name });
            setGroups(await api.listGroups());
            setActiveGroupId(g.id);
            setModal(null);
            showToast(`已创建分组「${name}」`);
          }}
        />
      )}

      {modal?.type === 'new_folder' && activeHost && (
        <PromptInputModal
          title="新建文件夹"
          sub={`位置：${modal.cwd}`}
          label="文件夹名称"
          placeholder="backups"
          mono
          onClose={() => setModal(null)}
          onSubmit={async (name) => {
            const clean = name.replace(/\//g, '');
            const base = modal.cwd.endsWith('/') ? modal.cwd.slice(0, -1) : modal.cwd;
            const full = base + '/' + clean;
            await api.mkdir(activeHost.id, full);
            setModal(null);
            modal.onDone();
            showToast(`已创建 ${clean}`);
          }}
        />
      )}

      {modal?.type === 'config_editor' && (
        <ConfigEditorModal
          hostId={modal.hostId}
          hostLabel={getHostLabel(modal.hostId)}
          filePath={modal.path}
          itemId={modal.itemId}
          readOnly={modal.readOnly}
          initialRawReadOnly={modal.initialRawReadOnly}
          onClose={() => setModal(null)}
          onApplied={() => {
            api.refreshAllStatus().catch(() => {});
          }}
          onToast={showToast}
          onNeedSudo={(retry) => {
            const targetHost = hosts.find((h) => h.id === modal.hostId);
            if (!targetHost) return;
            setSudoPrompt({
              host: targetHost,
              actionDesc: `读写配置文件 ${modal.path}`,
              onSuccess: retry,
            });
          }}
        />
      )}

      {modal?.type === 'wb_edit' && (
        <WorkbenchEditModal
          item={modal.item}
          groups={groups}
          onClose={() => setModal(null)}
          onSaved={async () => {
            setWorkbench(await api.listWorkbench());
            setModal(null);
            api.refreshAllStatus().catch(() => {});
          }}
          onToast={showToast}
        />
      )}

      {modal?.type === 'logs' && (
        <LogViewerModal
          title={modal.title}
          content={modal.content}
          streamId={modal.streamId}
          onRefresh={modal.onRefresh}
          onFetchRange={modal.onFetchRange}
          onToast={showToast}
          onClose={() => setModal(null)}
        />
      )}

      {modal?.type === 'systemd_blocks' && (
        <SystemdBlocksModal
          unitName={modal.unit}
          blocks={modal.blocks}
          onClose={() => setModal(null)}
        />
      )}

      {modal?.type === 'git_creds' && (
        <GitCredModal
          creds={gitCreds}
          onClose={() => setModal(null)}
          onChanged={async () => setGitCreds(await api.listGitCreds())}
          onRequestDelete={(cred, doDelete) =>
            setConfirmSpec({
              title: `确认删除 Git 凭据「${cred.label}」？`,
              description: '删除后依赖该凭据的仓库将无法使用此方式拉取代码。',
              risk: 'danger',
              targetLabel: cred.label,
              confirmLabel: '确认删除凭据',
              onConfirm: doDelete,
            })
          }
          onToast={showToast}
        />
      )}

      {modal?.type === 'bind_git' && (
        <BindGitRepoModal
          hostId={modal.hostId}
          creds={gitCreds}
          onClose={() => setModal(null)}
          onSaved={() => {
            setModal(null);
            setActiveHostTab('files');
            setTimeout(() => setActiveHostTab('git'), 10);
            showToast('已绑定代码目录');
          }}
        />
      )}

      {/* AI Agent First-Access Approval Modal */}
      {vaultState === 'unlocked' && pendingApprovals.length > 0 && (
        <AgentApprovalModal
          request={pendingApprovals[0]}
          queuedCount={pendingApprovals.length}
          onResolve={async (id, approved) => {
            await api.resolveAgentApproval(id, approved);
            setPendingApprovals((prev) => prev.filter((p) => p.id !== id));
          }}
        />
      )}

      {/* Global Dangerous Action Confirmation Modal */}
      {vaultState === 'unlocked' && confirmSpec && (
        <ConfirmActionModal spec={confirmSpec} onClose={() => setConfirmSpec(null)} />
      )}

      {/* Session-Only Sudo Password Modal */}
      {vaultState === 'unlocked' && (
        <SudoPasswordModal
          prompt={sudoPrompt}
          onClose={() => setSudoPrompt(null)}
          onToast={showToast}
        />
      )}

      {/* Floating File Transfer Progress Panel */}
      <TransferPanel
        transfers={transfers}
        cancelingIds={cancelingTransferIds}
        onCancel={async (taskId) => {
          setCancelingTransferIds((prev) => new Set(prev).add(taskId));
          try {
            await api.cancelTransfer(taskId);
          } catch {
            setCancelingTransferIds((prev) => {
              const next = new Set(prev);
              next.delete(taskId);
              return next;
            });
          }
        }}
        onDismiss={(taskId) =>
          setTransfers((prev) => prev.filter((t) => t.taskId !== taskId))
        }
        onClearDone={() => setTransfers((prev) => prev.filter((t) => !t.done))}
      />

      {/* Floating Bottom Toast */}
      {toast && (
        <div className="toast pop-in z-[60]">
          <span className="w-5 h-5 rounded-full grid place-items-center bg-[var(--success)] text-white shrink-0">
            <Icon name="check" className="w-3 h-3" />
          </span>
          <span className="truncate">{toast}</span>
        </div>
      )}
    </div>
  );
};

export default App;
