import React, { useCallback, useEffect, useRef, useState } from 'react';
import { IS_MAC, IS_WINDOWS, MOD } from './utils/platform';
import { api, onEvent } from './api/backend';
import type {
  AgentApprovalRequest,
  ToastLevel,
  AgentLog,
  FileLogChunk,
  GitCredMeta,
  HostGroup,
  HostMeta,
  HostMetrics,
  LocalNetStatus,
  LocalNodeAgentStatus,
  LocalNodeSetupResult,
  RecentItem,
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
import { Icon, KIND_META, Tile } from './components/Icons';
import { VaultLockScreen } from './components/VaultLockScreen';
import { TerminalDrawer, type TerminalRequest } from './components/TerminalDrawer';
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
import { SettingsModal } from './components/SettingsModal';
import { ImportSSHConfigModal, SSHKeysModal } from './components/SSHKeysModals';
import { OverviewView } from './views/OverviewView';
import { ServicesView } from './views/ServicesView';
import { HostsView } from './views/HostsView';
import type { ServiceCardActions } from './components/ServiceCard';
import { applyTheme } from './utils/theme';
import { t, useI18n } from './i18n';
import { errorText } from './i18n/errors';
import { applyLanguage } from './i18n/apply';
import {
  ALL_HOSTS,
  EMPTY_HOST_FILTER,
  EMPTY_SERVICE_FILTER,
  hostNeedsAttention,
  serviceStatus,
  type HostFilter,
  type ServiceFilter,
} from './utils/scope';
import { HostDetailView, type HostTab } from './views/HostDetailView';
import { AgentVaultView } from './views/AgentVaultView';
import { RelayView } from './views/RelayView';

type ModalState =
  | null
  | { type: 'host'; host?: HostMeta | null; prefill?: HostModalPrefill | null }
  | { type: 'wizard' }
  | { type: 'new_group' }
  | { type: 'settings' }
  | { type: 'host_group'; group?: HostGroup | null }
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
  | { type: 'ssh_keys' }
  | { type: 'import_ssh' }
  | { type: 'bind_git'; hostId: string };

const RECENT_OPEN_KEY = 'sshpanel.sidebar.recentOpen';

const loadRecentOpen = (): boolean => {
  try {
    return localStorage.getItem(RECENT_OPEN_KEY) !== '0';
  } catch {
    return true;
  }
};

const formatAgo = (unix: number): string => {
  const sec = Math.max(0, Math.floor(Date.now() / 1000) - unix);
  if (sec < 60) return t('app.ago.justNow');
  if (sec < 3600) return t('app.ago.minutes', { n: Math.floor(sec / 60) });
  if (sec < 86400) return t('app.ago.hours', { n: Math.floor(sec / 3600) });
  if (sec < 2 * 86400) return t('app.ago.yesterday');
  return t('app.ago.days', { n: Math.floor(sec / 86400) });
};

type View = 'workbench' | 'services' | 'hosts' | 'host' | 'agent' | 'relay';

interface RecentRow {
  kind: RecentItem['kind'];
  id: string;
  at: number;
  title: string;
  sub: string;
  icon: string;
  hue: string;
  open: () => void;
}

export const App: React.FC = () => {
  // Subscribing here re-renders the whole tree when the language changes.
  const { t, lang } = useI18n();
  const [vaultState, setVaultState] = useState<VaultState>('locked');
  const [view, setView] = useState<View>('workbench');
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
    terminalFontSize: 13,
    patrolMinutes: 5,
  });
  const [hosts, setHosts] = useState<HostMeta[]>([]);
  const [groups, setGroups] = useState<ServiceGroup[]>([]);
  const [hostGroups, setHostGroups] = useState<HostGroup[]>([]);
  const [hostFilter, setHostFilter] = useState<HostFilter>(EMPTY_HOST_FILTER);
  const [svcFilter, setSvcFilter] = useState<ServiceFilter>(EMPTY_SERVICE_FILTER);
  const [focusSvcId, setFocusSvcId] = useState<string | null>(null);
  const [recent, setRecent] = useState<RecentItem[]>([]);
  const [recentOpen, setRecentOpen] = useState<boolean>(loadRecentOpen);
  const [workbench, setWorkbench] = useState<WorkbenchItem[]>([]);
  const [gitCreds, setGitCreds] = useState<GitCredMeta[]>([]);
  const [agentLogs, setAgentLogs] = useState<AgentLog[]>([]);
  const [approvedAgentHostIds, setApprovedAgentHostIds] = useState<string[]>([]);
  const [pendingApprovals, setPendingApprovals] = useState<AgentApprovalRequest[]>([]);
  // Alias of the last AI request refused because the vault was locked (shown on the lock screen).
  const [lockedAgentAlias, setLockedAgentAlias] = useState('');
  const [relays, setRelays] = useState<RelayProfile[]>([]);
  const [relayStates, setRelayStates] = useState<Record<string, RelayRuntimeState>>({});
  const [localNode, setLocalNode] = useState<LocalNodeSetupResult | null>(null);

  const [metricsMap, setMetricsMap] = useState<Record<string, HostMetrics>>({});
  const [wbStatusMap, setWbStatusMap] = useState<Record<string, WorkbenchLiveStatus>>({});

  // Terminal drawer state
  const [termOpen, setTermOpen] = useState(false);
  const [termRequest, setTermRequest] = useState<TerminalRequest | null>(null);
  const [termTabCount, setTermTabCount] = useState(0);
  const [termReset, setTermReset] = useState(0);
  const termNonceRef = useRef(0);

  // Palette, Modal, Confirm, Sudo, Toast
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [modal, setModal] = useState<ModalState>(null);
  const [confirmSpec, setConfirmSpec] = useState<ConfirmActionSpec | null>(null);
  const [sudoPrompt, setSudoPrompt] = useState<SudoPromptState | null>(null);
  const [toast, setToast] = useState<{ msg: string; level: ToastLevel } | null>(null);
  const toastTimer = useRef<number | null>(null);
  const [transfers, setTransfers] = useState<TransferProgress[]>([]);
  const [cancelingTransferIds, setCancelingTransferIds] = useState<Set<string>>(() => new Set());

  const showToast = useCallback((msg: string, level: ToastLevel = 'success') => {
    setToast({ msg, level });
    if (toastTimer.current) window.clearTimeout(toastTimer.current);
    // Errors stay longer and can be read in full; hovering pauses the timer.
    const ms = level === 'error' ? 8000 : level === 'warn' ? 5000 : 2800;
    toastTimer.current = window.setTimeout(() => setToast(null), ms);
  }, []);
  const holdToast = useCallback(() => {
    if (toastTimer.current) window.clearTimeout(toastTimer.current);
  }, []);
  const releaseToast = useCallback(() => {
    if (toastTimer.current) window.clearTimeout(toastTimer.current);
    toastTimer.current = window.setTimeout(() => setToast(null), 2500);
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
      api
        .listHostGroups()
        .then((hg) => setHostGroups(hg || []))
        .catch(() => setHostGroups([]));
      api
        .listRecent()
        .then((r) => setRecent(r || []))
        .catch(() => setRecent([]));
      setWorkbench(wbList || []);
      setGitCreds(gcList || []);
      if (cfg) {
        setSettings(cfg);
        applyTheme(cfg.theme);
        applyLanguage(cfg.language);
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
      }
      // Fire non-blocking background status probe
      api.refreshAllStatus().catch(() => {});
    } catch {}
  }, [activeHostId]);

  // Some host display data is built by the backend in the UI language (e.g. the local host's default name).
  useEffect(() => {
    if (vaultState !== 'unlocked') return;
    api
      .listHosts()
      .then((h) => setHosts(h || []))
      .catch(() => {});
  }, [lang]); // eslint-disable-line react-hooks/exhaustive-deps

  // Initial startup check
  useEffect(() => {
    applyTheme('system');
    applyLanguage('');
    // Theme and language live in the plain-text prefs, so they apply on the lock screen too.
    api
      .getSettings()
      .then((cfg) => {
        if (!cfg) return;
        applyTheme(cfg.theme);
        applyLanguage(cfg.language);
      })
      .catch(() => {});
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
        // Drop everything read from the Vault-backed workspace so nothing is left
        // in memory or rendered behind the lock screen. Unlock reloads it.
        setHosts([]);
        setGroups([]);
        setHostGroups([]);
        setWorkbench([]);
        setGitCreds([]);
        setRecent([]);
        setMetricsMap({});
        setWbStatusMap({});
        setAgentLogs([]);
        setLocalNode(null);
        setActiveHostId('');
        setView((v) => (v === 'host' ? 'hosts' : v));
        setTermReset((n) => n + 1);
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
      onEvent<string>('agent:locked_request', (alias) => {
        setLockedAgentAlias(alias);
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

  // Low-frequency background patrol while unlocked, every settings.patrolMinutes (0 = off).
  // Anomalies automatically trigger rapid multi-attempt confirmation on the backend.
  const patrolMinutes = settings.patrolMinutes ?? 5;
  useEffect(() => {
    if (vaultState !== 'unlocked' || patrolMinutes <= 0) return;
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'hidden') return;
      api.refreshAllStatus().catch(() => {});
    }, patrolMinutes * 60 * 1000);
    return () => window.clearInterval(timer);
  }, [vaultState, patrolMinutes]);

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
      if ((e.metaKey || e.ctrlKey) && e.key === ',') {
        e.preventDefault();
        setPaletteOpen(false);
        setModal((cur) => cur || { type: 'settings' });
      } else if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setPaletteOpen((p) => !p);
      } else if (e.ctrlKey && e.key === '`') {
        e.preventDefault();
        toggleTerminal();
      } else if (e.key === 'Escape') {
        setPaletteOpen(false);
        // Only Escape-close read-only viewers; protect editing forms from accidental dismissal
        setModal((cur) => (cur && (cur.type === 'logs' || cur.type === 'systemd_blocks') ? null : cur));
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [vaultState, termOpen, termTabCount, activeHostId, hosts]);

  const openContextualTerminal = (hostId?: string, cwd?: string) => {
    const targetHost = hostId || activeHostId || hosts[0]?.id;
    if (!targetHost) {
      showToast(t('app.term.addHostFirst'), 'warn');
      return;
    }
    const target = hosts.find((h) => h.id === targetHost);
    if (target?.isLocal && !IS_MAC) {
      showToast(t('term.localUnsupported'), 'warn');
      return;
    }
    setTermRequest({ nonce: ++termNonceRef.current, hostId: targetHost, cwd: cwd || '/' });
    setTermOpen(true);
  };

  const openExecTerminal = (hostId: string, cwd: string, initCmd: string, badge: string) => {
    setTermRequest({ nonce: ++termNonceRef.current, hostId, cwd: cwd || '/', initCmd, badge });
    setTermOpen(true);
  };

  // Show / hide the drawer. Hiding keeps every tab's session alive; with no
  // tabs yet, opens a terminal for the current host.
  const toggleTerminal = () => {
    if (termOpen) setTermOpen(false);
    else if (termTabCount > 0) setTermOpen(true);
    else openContextualTerminal();
  };

  const selectHost = (hostId: string, tab?: HostTab) => {
    const target = hosts.find((h) => h.id === hostId);
    let nextTab: HostTab = tab || (target?.isLocal ? 'database' : 'files');
    if (target?.isLocal && (nextTab === 'files' || nextTab === 'systemd')) {
      nextTab = 'database';
    }
    if (target?.isLocal && IS_WINDOWS && (nextTab === 'nginx' || nextTab === 'systools')) {
      nextTab = 'windows';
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
    recordRecent('host', hostId);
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
      if (action === 'start') return item.customCmds.startCmd || t('app.svc.noStartCmd');
      if (action === 'stop') return item.customCmds.stopCmd || t('app.svc.noStopCmd');
      if (action === 'restart') {
        return (
          item.customCmds.restartCmd ||
          [item.customCmds.stopCmd, item.customCmds.startCmd].filter(Boolean).join('; ') ||
          t('app.svc.noRestartCmd')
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
      const fetchLogs = (lines: number) => api.tailWorkbenchLog(item.id, lines);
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
            title: t('app.svc.logsTitle', { name: item.title }),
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
                actionDesc: t('app.svc.viewLogsDesc', { name: item.title }),
                onSuccess: () => runLogFetch(),
              });
              return;
            }
          }
          showToast(t('app.svc.readLogFailed', { err: errorText(err) }), 'error');
        }
      };
      await runLogFetch();
      return;
    }

    const name = item.title;
    const actionLabels: Record<string, { title: string; done: string; risk: 'danger' | 'warning'; desc: string }> = {
      stop: {
        title: t('app.svc.confirmStopTitle', { name }),
        done: t('app.svc.stoppedToast', { name }),
        risk: 'danger',
        desc: t('app.svc.confirmStopDesc'),
      },
      restart: {
        title: t('app.svc.confirmRestartTitle', { name }),
        done: t('app.svc.restartedToast', { name }),
        risk: 'warning',
        desc: t('app.svc.confirmRestartDesc'),
      },
      reload: {
        title: t('app.svc.confirmReloadTitle', { name }),
        done: t('app.svc.reloadedToast', { name }),
        risk: 'warning',
        desc: t('app.svc.confirmReloadDesc'),
      },
      start: {
        title: t('app.svc.confirmStartTitle', { name }),
        done: t('app.svc.startedToast', { name }),
        risk: 'warning',
        desc: t('app.svc.confirmStartDesc'),
      },
    };
    const meta = actionLabels[action] || {
      title: t('app.svc.confirmRunTitle', { action }),
      done: t('app.svc.ranToast', { name }),
      risk: 'warning' as const,
      desc: t('app.svc.confirmRunDesc'),
    };

    setConfirmSpec({
      title: meta.title,
      description: meta.desc,
      risk: meta.risk,
      hostLabel: getHostLabel(item.hostId),
      targetLabel: item.title,
      commandPreview: describeWorkbenchCommand(item, action),
      confirmLabel:
        action === 'stop'
          ? t('app.svc.confirmStop')
          : action === 'restart'
          ? t('app.svc.confirmRestart')
          : action === 'reload'
          ? t('app.svc.confirmReload')
          : t('app.svc.confirmStart'),
      onConfirm: async () => {
        const execAction = async () => {
          await api.runWorkbenchAction(item.id, action);
          showToast(meta.done);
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
                onSuccess: () => execAction().catch((e: any) => showToast(t('app.opFailedErr', { err: errorText(e) }), 'error')),
              });
              return;
            }
          }
          showToast(t('app.opFailedErr', { err: errorText(err) }), 'error');
          throw err;
        }
      },
    });
  };

  // Optimistic update so the sidebar reacts at once; the backend reply is authoritative.
  const recordRecent = (kind: 'host' | 'service', id: string) => {
    const now = Math.floor(Date.now() / 1000);
    setRecent((prev) => [{ kind, id, at: now }, ...prev.filter((r) => !(r.kind === kind && r.id === id))].slice(0, 8));
    api
      .touchRecent(kind, id)
      .then((list) => list && setRecent(list))
      .catch(() => {});
  };

  const toggleRecentOpen = () =>
    setRecentOpen((v) => {
      try {
        localStorage.setItem(RECENT_OPEN_KEY, v ? '0' : '1');
      } catch {
        /* storage unavailable */
      }
      return !v;
    });

  /** Show one service card on the services page: clear filters so it is visible, then flash it. */
  const focusService = (itemId: string) => {
    setActiveGroupId('all');
    setSvcFilter(EMPTY_SERVICE_FILTER);
    setFocusSvcId(itemId);
    setView('services');
  };

  const moveHostToGroup = async (hostId: string, groupId: string) => {
    const h = hosts.find((x) => x.id === hostId);
    if (!h || h.isLocal || (h.groupId || '') === groupId) return;
    try {
      const updated = await api.setHostGroup(hostId, groupId);
      setHosts((prev) => prev.map((x) => (x.id === updated.id ? updated : x)));
      const g = hostGroups.find((x) => x.id === groupId);
      showToast(g ? t('app.hostGroup.moved', { host: h.name, group: g.name }) : t('app.hostGroup.removedFrom', { host: h.name }));
    } catch (err: any) {
      showToast(errorText(err), 'error');
    }
  };

  const confirmDeleteHostGroup = (g: HostGroup) => {
    const n = hosts.filter((h) => h.groupId === g.id).length;
    setConfirmSpec({
      title: t('app.hostGroup.confirmDeleteTitle', { name: g.name }),
      description:
        n > 0
          ? t('app.hostGroup.confirmDeleteDescN', { n })
          : t('app.hostGroup.confirmDeleteDescEmpty'),
      risk: 'danger',
      targetLabel: g.name,
      confirmLabel: t('app.confirmDeleteGroup'),
      onConfirm: async () => {
        await api.deleteHostGroup(g.id);
        const [hg, hl] = await Promise.all([api.listHostGroups(), api.listHosts()]);
        setHostGroups(hg || []);
        setHosts(hl || []);
        showToast(t('app.hostGroup.deleted'));
      },
    });
  };

  // Shared by the host cards, the host detail header and the edit-host modal.
  const confirmDeleteHost = (id: string) => {
    const h = hosts.find((x) => x.id === id);
    if (!h || h.isLocal) return;
    const n = workbench.filter((w) => w.hostId === id).length;
    setConfirmSpec({
      title: t('app.host.confirmDeleteTitle', { name: h.name }),
      description: n > 0 ? t('app.host.confirmDeleteDescN', { n }) : t('app.host.confirmDeleteDesc'),
      risk: 'danger',
      hostLabel: `${h.name} (${h.host})`,
      confirmLabel: t('app.host.confirmDelete'),
      onConfirm: async () => {
        await api.deleteHost(id);
        const [hl, wb] = await Promise.all([api.listHosts(), api.listWorkbench()]);
        setHosts(hl || []);
        setWorkbench(wb || []);
        setModal(null);
        if (view === 'host' && activeHost?.id === id) setView('hosts');
        showToast(t('app.host.deleted', { name: h.name }));
      },
    });
  };

  // Shared by the services page and the host detail 服务 tab.
  const serviceActions: ServiceCardActions = {
    onSelectHost: (hid, t) => selectHost(hid, t as HostTab | undefined),
    onWorkbenchAction: handleWorkbenchAction,
    onEditItem: (item) => setModal({ type: 'wb_edit', item }),
    onOpenConfig: (item) => {
      if (!item.configPath) return;
      setModal({
        type: 'config_editor',
        hostId: item.hostId,
        path: item.configPath,
        itemId: item.id,
        readOnly: false,
      });
    },
    onOpenWebURL: async (url) => {
      try {
        await api.openExternalURL(url);
      } catch (err: any) {
        showToast(errorText(err), 'error');
      }
    },
    onRunQuickAction: (item, actionId, label) => {
      const qa = (item.quickActions || []).find((q) => q.id === actionId);
      setConfirmSpec({
        title: t('app.quick.confirmTitle', { label }),
        description: t('app.quick.confirmDesc'),
        risk: 'warning',
        hostLabel: getHostLabel(item.hostId),
        targetLabel: item.title,
        commandPreview: qa?.cmd || label,
        confirmLabel: t('app.quick.confirm'),
        onConfirm: async () => {
          showToast(t('app.quick.running', { label }));
          try {
            const out = await api.runWorkbenchQuickAction(item.id, actionId);
            setModal({
              type: 'logs',
              title: `${item.title} · ${label}`,
              content: out || t('app.quick.noOutput'),
            });
          } catch (err: any) {
            setModal({
              type: 'logs',
              title: t('app.quick.failedTitle', { name: item.title, label }),
              content: errorText(err),
            });
          }
        },
      });
    },
    onRemoveItem: (id) => {
      const item = workbench.find((w) => w.id === id);
      setConfirmSpec({
        title: t('app.card.confirmDeleteTitle', { name: item?.title || id }),
        description: t('app.card.confirmDeleteDesc'),
        risk: 'warning',
        hostLabel: item ? getHostLabel(item.hostId) : undefined,
        targetLabel: item?.title || id,
        confirmLabel: t('app.card.confirmDelete'),
        onConfirm: async () => {
          await api.removeWorkbenchItem(id);
          setWorkbench(await api.listWorkbench());
          showToast(t('app.card.deleted'));
        },
      });
    },
    onJumpDir: jumpToHostDir,
    onOpenTerminal: openContextualTerminal,
    onUsed: (item) => recordRecent('service', item.id),
  };

  const deleteServiceGroup = (gid: string) => {
      const grp = groups.find((g) => g.id === gid);
      setConfirmSpec({
        title: t('app.svcGroup.confirmDeleteTitle', { name: grp?.name || gid }),
        description: t('app.svcGroup.confirmDeleteDesc'),
        risk: 'danger',
        targetLabel: grp?.name || gid,
        confirmLabel: t('app.confirmDeleteGroup'),
        onConfirm: async () => {
          await api.deleteGroup(gid);
          setGroups(await api.listGroups());
          setWorkbench(await api.listWorkbench());
          setActiveGroupId('all');
          showToast(t('app.svcGroup.deleted'));
        },
      });
    };

  const refreshAllStatus = () => {
      api.refreshAllStatus().catch(() => {});
      showToast(t('app.refreshingStatus'));
    };

  const hostsNeedingAttention = hosts.filter((h) => hostNeedsAttention(h, metricsMap[h.id])).length;
  const servicesNeedingAttention = workbench.filter((w) => {
    const st = serviceStatus(wbStatusMap[w.id]);
    return st === 'attention' || st === 'offline';
  }).length;

  // Recent rows resolved against live data; entries whose target is gone are skipped.
  const recentRows = recent.flatMap((r): RecentRow[] => {
    if (r.kind === 'host') {
      const h = hosts.find((x) => x.id === r.id);
      if (!h) return [];
      const g = hostGroups.find((x) => x.id === h.groupId);
      return [
        {
          kind: r.kind,
          id: r.id,
          at: r.at,
          title: h.name,
          sub: h.isLocal ? t('app.recent.hostLocal') : t('app.recent.hostIn', { group: g?.name || t('app.recent.ungrouped') }),
          icon: h.isLocal ? 'laptop' : 'server',
          hue: h.hue,
          open: () => selectHost(h.id),
        },
      ];
    }
    const w = workbench.find((x) => x.id === r.id);
    if (!w) return [];
    const km = KIND_META[w.kind];
    return [
      {
        kind: r.kind,
        id: r.id,
        at: r.at,
        title: w.title,
        sub: t('app.recent.serviceOn', { host: hosts.find((x) => x.id === w.hostId)?.name || t('app.recent.unknownHost') }),
        icon: km.icon,
        hue: km.hue,
        open: () => focusService(w.id),
      },
    ];
  });

  const activeHost = hosts.find((h) => h.id === activeHostId) || hosts[0];
  const physName = netStatus?.physIface || t('app.physIface');

  return (
    <div className="h-screen w-screen overflow-hidden flex bg-[var(--background)] text-[var(--foreground)]">
      {/* Left macOS Sidebar */}
      <aside className="side w-[236px] shrink-0 hidden md:flex flex-col min-h-0">
        {/* macOS: keep clear of the traffic-light buttons in the hidden-inset title bar */}
        {IS_MAC ? <div className="h-[52px] px-4 shrink-0 wails-drag" /> : <div className="h-3 shrink-0" />}

        <div className="px-4 pb-5 flex items-center gap-2.5">
          <img
            src="/app-icon.png"
            alt="SSHPanel"
            draggable={false}
            className="w-8 h-8 rounded-[9px] shrink-0 object-cover ring-1 ring-white/15 shadow-[0_4px_14px_-4px_rgba(124,108,255,0.55)]"
          />
          <div className="leading-tight">
            <div className="text-[14px] font-semibold tracking-tight">SSHPanel</div>
            <div className="text-[12px] text-[var(--mut)]">{t('app.tagline')}</div>
          </div>
        </div>

        <div className="px-2.5 space-y-0.5">
          <button
            onClick={() => setView('workbench')}
            className={`nav ${view === 'workbench' ? 'on' : ''}`}
          >
            <Icon name="grid" />
            <span className="flex-1">{t('app.nav.workbench')}</span>
          </button>
          <button
            onClick={() => setView('agent')}
            className={`nav ${view === 'agent' ? 'on' : ''}`}
          >
            <Icon name="bot" />
            <span className="flex-1">{t('app.nav.agent')}</span>
            <span
              className={`dot ${settings.agentGlobalEnabled ? 'dot-ok dot-still' : 'dot-off'}`}
            />
          </button>
          <button
            onClick={() => setView('relay')}
            className={`nav ${view === 'relay' ? 'on' : ''}`}
          >
            <Icon name="route" />
            <span className="flex-1">{t('app.nav.relay')}</span>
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

        <div className="px-4 pt-6 pb-1.5 text-[12px] font-medium text-[var(--mut)]">{t('app.nav.resources')}</div>
        <div className="px-2.5 space-y-0.5">
          <button
            onClick={() => setView('hosts')}
            className={`nav ${view === 'hosts' || view === 'host' ? 'on' : ''}`}
          >
            <Icon name="server" />
            <span className="flex-1">{t('app.nav.hosts')}</span>
            {hostsNeedingAttention > 0 && (
              <span
                className="min-w-[18px] h-[18px] px-1 rounded-full grid place-items-center text-[11px] font-semibold num bg-[var(--error)]/15 text-[var(--error)]"
                title={t('app.nav.hostsAttention', { n: hostsNeedingAttention })}
              >
                {hostsNeedingAttention}
              </span>
            )}
            <span className="text-[12px] num opacity-60">{hosts.length}</span>
          </button>
          <button
            onClick={() => setView('services')}
            className={`nav ${view === 'services' ? 'on' : ''}`}
          >
            <Icon name="layers" />
            <span className="flex-1">{t('app.nav.services')}</span>
            {servicesNeedingAttention > 0 && (
              <span
                className="min-w-[18px] h-[18px] px-1 rounded-full grid place-items-center text-[11px] font-semibold num bg-[var(--warning)]/15 text-[var(--warning)]"
                title={t('app.nav.servicesAttention', { n: servicesNeedingAttention })}
              >
                {servicesNeedingAttention}
              </span>
            )}
            <span className="text-[12px] num opacity-60">{workbench.length}</span>
          </button>
        </div>

        <button
          onClick={toggleRecentOpen}
          className="mx-4 mt-6 mb-1.5 flex items-center gap-1.5 text-[12px] font-medium text-[var(--mut)] hover:text-[var(--foreground)] cursor-pointer text-left"
          title={recentOpen ? t('app.recent.collapse') : t('app.recent.expand')}
        >
          <Icon name="chevronRight" className={`w-3 h-3 transition-transform ${recentOpen ? 'rotate-90' : ''}`} />
          <span className="flex-1">{t('app.recent.title')}</span>
          {recentRows.length > 0 && <span className="num opacity-60">{recentRows.length}</span>}
        </button>
        <div className="px-2.5 space-y-0.5 flex-1 overflow-y-auto scroll pb-2">
          {recentOpen &&
            (recentRows.length === 0 ? (
              <div className="px-2.5 py-1.5 text-[12px] text-[var(--mut)] opacity-80">{t('app.recent.empty')}</div>
            ) : (
              recentRows.map((r) => (
                <button
                  key={`${r.kind}-${r.id}`}
                  onClick={r.open}
                  className="w-full flex items-center gap-2 min-h-[36px] px-2 py-1 rounded-[9px] text-left cursor-pointer hover:bg-[var(--s2)] transition-colors"
                  title={r.title}
                >
                  <Tile icon={r.icon} hue={r.hue} size={22} />
                  <span className="flex-1 min-w-0 leading-tight">
                    <span className="block text-[12.5px] font-medium truncate">{r.title}</span>
                    <span className="block text-[11px] text-[var(--mut)] truncate">{r.sub}</span>
                  </span>
                  <span className="text-[11px] text-[var(--mut)] whitespace-nowrap">{formatAgo(r.at)}</span>
                </button>
              ))
            ))}
        </div>

        {/* Vault Status Footer */}
        <div className="p-3">
          <div className="rounded-[14px] p-3 bg-[var(--s2)] border hair flex items-center gap-2.5">
            <Tile icon="shield" hue="#10b981" sm />
            <div className="flex-1 min-w-0 leading-tight">
              <div className="text-[13px] font-medium">{t('app.vault.unlocked')}</div>
              <div className="text-[12px] text-[var(--mut)] mt-0.5">
                {t('app.vault.autoLock', { n: settings.autoLockMinutes })}
              </div>
            </div>
            <button
              onClick={() => api.lockVault()}
              className="btn btn-ghost btn-sm btn-icon"
              title={t('app.vault.lockNow')}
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
            {view === 'host' ? (
              <>
                <button
                  onClick={() => setView('hosts')}
                  className="text-[var(--mut)] hover:text-[var(--foreground)] cursor-pointer"
                >
                  {t('app.nav.hosts')}
                </button>
                <Icon name="chevronRight" className="w-3.5 h-3.5 text-[var(--mut)]" />
                <span className="font-medium truncate">{activeHost?.name || ''}</span>
              </>
            ) : (
              <span className="font-medium">
                {
                  {
                    workbench: t('app.nav.workbench'),
                    services: t('app.nav.services'),
                    hosts: t('app.nav.hosts'),
                    agent: t('app.nav.agent'),
                    relay: t('app.nav.relay'),
                  }[view]
                }
              </span>
            )}
          </div>

          <button
            onClick={() => setPaletteOpen(true)}
            className="mx-auto flex items-center gap-2.5 h-8 w-[min(440px,42vw)] px-3 rounded-[10px] bg-[var(--s2)] border hair text-[var(--mut)] hover:bg-[var(--s3)] cursor-pointer transition-colors wails-nodrag"
          >
            <Icon name="search" className="w-3.5 h-3.5" />
            <span className="flex-1 text-left text-[13px] truncate">
              {t('app.top.searchPlaceholder')}
            </span>
            <span className="kbd">{MOD}K</span>
          </button>

          <div className="flex items-center gap-1.5 justify-end w-[220px] wails-nodrag">
            {netStatus?.physIface && (
              <span
                className="pill hidden xl:inline-flex"
                title={
                  netStatus.hasTun
                    ? t('app.top.tunDetected', { tun: netStatus.tunIfaces.join(', '), phys: netStatus.physIface })
                    : t('app.top.activeIface', { phys: netStatus.physIface, ip: netStatus.physIP })
                }
              >
                <span className="dot dot-ok dot-still" />
                {t('app.top.direct', { phys: physName })}
              </span>
            )}
            <button
              onClick={toggleTerminal}
              className="btn btn-ghost btn-icon"
              title={t('app.top.terminal')}
            >
              <Icon name="terminal" />
            </button>
            <button
              onClick={() => setModal({ type: 'settings' })}
              className="btn btn-ghost btn-icon"
              title={t('app.top.settings', { mod: MOD })}
            >
              <Icon name="cog" />
            </button>
          </div>
        </header>

        {/* Scrollable Content */}
        <main className="canvas flex-1 overflow-y-auto scroll min-w-0">
          {view === 'workbench' && (
            <OverviewView
              hosts={hosts}
              hostGroups={hostGroups}
              metricsMap={metricsMap}
              groups={groups}
              workbench={workbench}
              wbStatusMap={wbStatusMap}
              onOpenServices={({ status, groupId }) => {
                setActiveGroupId(groupId || 'all');
                setSvcFilter({ ...EMPTY_SERVICE_FILTER, status: status || 'all' });
                setView('services');
              }}
              onOpenHosts={({ status, groupId }) => {
                setHostFilter({
                  ...EMPTY_HOST_FILTER,
                  status: status || 'all',
                  scope: groupId !== undefined ? { kind: 'group', id: groupId } : ALL_HOSTS,
                });
                setView('hosts');
              }}
              onSelectHost={(hid) => selectHost(hid)}
              onFocusService={focusService}
              onWorkbenchAction={(item, action) => {
                recordRecent('service', item.id);
                handleWorkbenchAction(item, action);
              }}
              onAddHost={() => setModal({ type: 'host', host: null })}
              onAddService={() => setModal({ type: 'wizard' })}
              onRefreshAll={refreshAllStatus}
            />
          )}

          {view === 'services' && (
            <ServicesView
              hosts={hosts}
              hostGroups={hostGroups}
              metricsMap={metricsMap}
              groups={groups}
              activeGroupId={activeGroupId}
              workbench={workbench}
              wbStatusMap={wbStatusMap}
              filter={svcFilter}
              onFilterChange={setSvcFilter}
              focusId={focusSvcId}
              onFocusDone={() => setFocusSvcId(null)}
              actions={serviceActions}
              onSelectGroup={setActiveGroupId}
              onNewGroup={() => setModal({ type: 'new_group' })}
              onDeleteGroup={deleteServiceGroup}
              onAddService={() => setModal({ type: 'wizard' })}
            />
          )}

          {view === 'hosts' && (
            <HostsView
              hosts={hosts}
              hostGroups={hostGroups}
              metricsMap={metricsMap}
              netStatus={netStatus}
              filter={hostFilter}
              onFilterChange={setHostFilter}
              onSelectHost={(hid, tab) => selectHost(hid, tab)}
              onOpenTerminal={(hid) => openContextualTerminal(hid)}
              onImportSSH={() => setModal({ type: 'import_ssh' })}
              onOpenKeys={() => setModal({ type: 'ssh_keys' })}
              onAddHost={() => setModal({ type: 'host', host: null })}
              onNewGroup={() => setModal({ type: 'host_group', group: null })}
              onRenameGroup={(g) => setModal({ type: 'host_group', group: g })}
              onDeleteGroup={confirmDeleteHostGroup}
              onMoveHost={moveHostToGroup}
              onEditHost={(h) => setModal({ type: 'host', host: h })}
              onDeleteHost={(h) => confirmDeleteHost(h.id)}
            />
          )}

          {vaultState === 'unlocked' && view === 'host' && activeHost && (
            <HostDetailView
              host={activeHost}
              services={workbench.filter((w) => w.hostId === activeHost.id)}
              wbStatusMap={wbStatusMap}
              serviceActions={serviceActions}
              onAddService={() => setModal({ type: 'wizard' })}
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
                    ? t('app.host.switchedDirect', { phys: physName })
                    : t('app.host.switchedSystem'),
                );
                api.collectHostMetrics(updated.id).catch(() => {});
              }}
              onEditHost={() => setModal({ type: 'host', host: activeHost })}
              onDeleteHost={() => confirmDeleteHost(activeHost.id)}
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
                  showToast(t('app.pin.detecting', { label }));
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
                    ? t('app.pin.addedWithConfig', { label, file: configPath.split('/').pop() })
                    : t('app.pin.added', { label }),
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
                showToast(v ? t('app.agent.enabled') : t('app.agent.disabled'));
              }}
              onToggleHost={async (hostId, v) => {
                const updated = await api.setHostAllowAgent(hostId, v);
                setHosts((prev) => prev.map((h) => (h.id === updated.id ? updated : h)));
              }}
              onRevokeApproval={async (hostId) => {
                await api.revokeAgentHostApproval(hostId);
                showToast(t('app.agent.revoked'));
              }}
              onSimulate={async (alias) => {
                const entry = await api.simulateAgentCheck(alias);
                showToast(entry.ok ? t('app.agent.allowed', { alias }) : t('app.agent.blocked', { mech: entry.mech }));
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
          request={termRequest}
          resetNonce={termReset}
          fontSize={settings.terminalFontSize || 13}
          scrollback={settings.terminalScrollback || 5000}
          onNewTab={(hid) => openContextualTerminal(hid)}
          onTabCountChange={setTermTabCount}
          onHide={() => setTermOpen(false)}
        />
      </div>

      {/* Vault Lock / Init Screen */}
      {vaultState !== 'unlocked' && (
        <VaultLockScreen
          vaultState={vaultState}
          onUnlocked={() => {
            setVaultState('unlocked');
            setLockedAgentAlias('');
            loadWorkspaceData();
            showToast(t('app.vault.unlocked'));
          }}
          onReset={() => setVaultState('uninitialized')}
          agentWaitingAlias={lockedAgentAlias}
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
        onOpenSettings={() => setModal({ type: 'settings' })}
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
          hostGroups={hostGroups}
          relays={relays}
          relayStates={relayStates}
          onClose={() => setModal(null)}
          onSaved={async (saved) => {
            const list = await api.listHosts();
            setHosts(list);
            setModal(null);
            selectHost(saved.id, 'files');
          }}
          onDelete={confirmDeleteHost}
          onHostKeyReset={(updated) => setHosts((prev) => prev.map((h) => (h.id === updated.id ? updated : h)))}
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
            setView('services');
            api.refreshAllStatus().catch(() => {});
          }}
          onToast={showToast}
        />
      )}

      {modal?.type === 'new_group' && (
        <PromptInputModal
          title={t('app.svcGroup.newTitle')}
          sub={t('app.svcGroup.newSub')}
          label={t('app.groupName')}
          placeholder={t('app.svcGroup.placeholder')}
          onClose={() => setModal(null)}
          onSubmit={async (name) => {
            const g = await api.saveGroup({ id: '', name });
            setGroups(await api.listGroups());
            setActiveGroupId(g.id);
            setModal(null);
            showToast(t('app.svcGroup.created', { name }));
          }}
        />
      )}

      {modal?.type === 'settings' && (
        <SettingsModal
          settings={settings}
          onClose={() => setModal(null)}
          onSave={async (next) => {
            await api.saveSettings(next);
            setSettings(next);
            applyTheme(next.theme);
            applyLanguage(next.language);
            setModal(null);
            showToast(t('app.settingsSaved'));
          }}
          onToast={showToast}
        />
      )}

      {modal?.type === 'ssh_keys' && <SSHKeysModal hosts={hosts} onClose={() => setModal(null)} onToast={showToast} />}

      {modal?.type === 'import_ssh' && (
        <ImportSSHConfigModal
          hostGroups={hostGroups}
          onClose={() => setModal(null)}
          onImported={async () => {
            setHosts(await api.listHosts());
            api.refreshAllStatus().catch(() => {});
          }}
          onToast={showToast}
        />
      )}

      {modal?.type === 'host_group' && (
        <PromptInputModal
          title={modal.group ? t('app.hostGroup.renameTitle') : t('app.hostGroup.newTitle')}
          sub={t('app.hostGroup.sub')}
          label={t('app.groupName')}
          placeholder={t('app.hostGroup.placeholder')}
          initialValue={modal.group?.name || ''}
          submitLabel={modal.group ? t('common.save') : t('common.create')}
          onClose={() => setModal(null)}
          onSubmit={async (name) => {
            await api.saveHostGroup({ id: modal.group?.id || '', name });
            setHostGroups(await api.listHostGroups());
            setModal(null);
            showToast(modal.group ? t('app.hostGroup.renamed', { name }) : t('app.hostGroup.created', { name }));
          }}
        />
      )}

      {modal?.type === 'new_folder' && activeHost && (
        <PromptInputModal
          title={t('app.folder.newTitle')}
          sub={t('app.folder.location', { path: modal.cwd })}
          label={t('app.folder.name')}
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
            showToast(t('app.folder.created', { name: clean }));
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
              actionDesc: t('app.config.sudoDesc', { path: modal.path }),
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
              title: t('app.gitCred.confirmDeleteTitle', { label: cred.label }),
              description: t('app.gitCred.confirmDeleteDesc'),
              risk: 'danger',
              targetLabel: cred.label,
              confirmLabel: t('app.gitCred.confirmDelete'),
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
            showToast(t('app.git.bound'));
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
          onAllowOnce={async (id) => {
            await api.resolveAgentApprovalOnce(id);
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
        <div
          className={`toast toast-${toast.level} pop-in z-[60]`}
          role={toast.level === 'error' ? 'alert' : 'status'}
          onMouseEnter={holdToast}
          onMouseLeave={releaseToast}
        >
          <span
            className="w-5 h-5 rounded-full grid place-items-center text-white shrink-0"
            style={{
              background:
                toast.level === 'error' ? 'var(--error)' : toast.level === 'warn' ? 'var(--warning)' : 'var(--success)',
            }}
          >
            <Icon name={toast.level === 'error' ? 'x' : toast.level === 'warn' ? 'alert' : 'check'} className="w-3 h-3" />
          </span>
          <span className={toast.level === 'success' ? 'truncate' : 'toast-msg selectable'}>{toast.msg}</span>
          {toast.level !== 'success' && (
            <button
              type="button"
              className="btn btn-ghost btn-sm shrink-0"
              title={t('common.copy')}
              onClick={() => navigator.clipboard.writeText(toast.msg).catch(() => {})}
            >
              <Icon name="copy" className="w-3.5 h-3.5" />
            </button>
          )}
          <button type="button" className="btn btn-ghost btn-sm shrink-0" onClick={() => setToast(null)} aria-label="close">
            <Icon name="x" className="w-3.5 h-3.5" />
          </button>
        </div>
      )}
    </div>
  );
};

export default App;
