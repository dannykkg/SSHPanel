import React, { useEffect, useRef, useState } from 'react';
import { IS_MAC, IS_WINDOWS } from '../utils/platform';
import { api, onEvent } from '../api/backend';
import { isSudoRequiredError } from '../components/SudoPasswordModal';
import type {
  DriveInfo,
  FileEntry,
  FileLogChunk,
  GitCredMeta,
  GitPullStep,
  GitRepoBinding,
  GitRepoStatus,
  HostMeta,
  HostMetrics,
  LocalMonitorSnapshot,
  LocalNetStatus,
  NginxConfSummary,
  NginxDoc,
  NginxSaveResult,
  Pm2Process,
  ServiceKind,
  SystemdUnit,
  SystemdUnitBlock,
  WorkbenchItem,
  WorkbenchLiveStatus,
  ToastLevel,
} from '../types';
import { Icon, Tile } from '../components/Icons';
import { NginxEditorPanel } from '../components/NginxEditorPanel';
import { RemoteFilePickerModal } from '../components/RemoteFilePickerModal';
import { ConfigDiffConfirmModal } from '../components/ConfigDiffConfirmModal';
import type { ConfirmActionSpec } from '../components/ConfirmActionModal';
import { DatabaseTab } from './DatabaseTab';
import { ContainersTab } from './ContainersTab';
import { SysToolsTab } from './SysToolsTab';
import { LocalMonitorTab } from './LocalMonitorTab';
import { WindowsDevTab } from './WindowsDevTab';
import { ServiceCard, ServiceGrid, type ServiceCardActions } from '../components/ServiceCard';
import { t as ti, useI18n } from '../i18n';
import { errorText, hasErrorCode, hasErrorMarker, payloadText } from '../i18n/errors';

export type HostTab =
  | 'files'
  | 'monitor'
  | 'windows'
  | 'nginx'
  | 'systemd'
  | 'pm2'
  | 'git'
  | 'database'
  | 'containers'
  | 'systools'
  | 'services';

interface Props {
  host: HostMeta;
  metrics?: HostMetrics;
  netStatus: LocalNetStatus | null;
  activeTab: HostTab;
  initialDir?: string;
  initialNginxPath?: string;
  gitCreds: GitCredMeta[];
  onChangeTab: (tab: HostTab) => void;
  onToggleBypassTun: () => void;
  onEditHost: () => void;
  onDeleteHost: () => void;
  onHostUpdated: (h: HostMeta) => void;
  onOpenTerminal: (hostId: string, cwd: string) => void;
  onOpenExecTerminal: (hostId: string, cwd: string, initCmd: string, badge: string) => void;
  onQuickPin: (kind: ServiceKind, target: string, label: string, workdir: string) => void;
  onOpenFileEditor: (hostId: string, path: string, content: string, readOnly?: boolean) => void;
  onOpenLogModal: (
    title: string,
    content: string,
    onRefresh?: (lines: number) => Promise<string>,
    onFetchRange?: (startLine: number, endLine: number) => Promise<FileLogChunk>,
  ) => void;
  onOpenStreamLog: (title: string, streamId: string) => void;
  onNeedSudo: (actionDesc: string, retry: () => void | Promise<void>) => void;
  onOpenSystemdBlocks: (unit: string, blocks: SystemdUnitBlock[]) => void;
  onOpenGitCreds: () => void;
  onOpenBindGit: () => void;
  onOpenNewFolder: (cwd: string, onDone: () => void) => void;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
  /** Workbench services on this host, for the 服务 tab. */
  services: WorkbenchItem[];
  wbStatusMap: Record<string, WorkbenchLiveStatus>;
  serviceActions: ServiceCardActions;
  onAddService: () => void;
}

const BLOCK_META: Record<string, [string, string]> = {
  base: ['globe', '#4f8bff'],
  ssl: ['lock', '#10b981'],
  proxy: ['route', '#a855f7'],
  cache: ['zap', '#f59e0b'],
  location: ['route', '#38bdf8'],
  custom: ['code', '#94a3b8'],
};

function fileHue(name: string): string {
  if (name.endsWith('.sh')) return '#10b981';
  if (/\.(json|cjs|js|ts)$/.test(name)) return '#f59e0b';
  if (name.endsWith('.conf')) return '#4f8bff';
  if (/\.ya?ml$/.test(name)) return '#a855f7';
  if (name.endsWith('.gz') || name.endsWith('.zip')) return '#ef4444';
  return '#94a3b8';
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  const u = ['KB', 'MB', 'GB', 'TB'];
  let v = n / 1024;
  let i = 0;
  while (v >= 1024 && i < u.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v >= 100 ? 0 : 1)} ${u[i]}`;
}

function formatBytesRate(bps: number): string {
  return `${formatBytes(Math.max(0, Math.round(bps || 0)))}/s`;
}

function formatUptime(sec: number): string {
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return ti('hostDetail.metric.uptimeDH', { d, h });
  if (h > 0) return ti('hostDetail.metric.uptimeHM', { h, m });
  return ti('hostDetail.metric.uptimeM', { m });
}

const LatencySparkline: React.FC<{ points: number[] }> = ({ points }) => {
  // No samples yet (or offline): draw an empty baseline instead of made-up data.
  if (points.length < 2) {
    return (
      <svg viewBox="0 0 100 28" preserveAspectRatio="none" className="w-full h-8 mt-2" aria-hidden>
        <line x1="0" y1="24" x2="100" y2="24" stroke="var(--line-2)" strokeDasharray="2 3" strokeWidth="1" vectorEffect="non-scaling-stroke" />
      </svg>
    );
  }
  const arr = points;
  const max = Math.max(...arr, 30);
  const coords = arr
    .map((v, i) => {
      const x = (i / Math.max(1, arr.length - 1)) * 100;
      const y = 26 - Math.min(22, (v / max) * 20);
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    })
    .join(' ');
  return (
    <svg viewBox="0 0 100 28" preserveAspectRatio="none" className="w-full h-8 mt-2">
      <defs>
        <linearGradient id="sparkGrad" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="var(--acc)" stopOpacity="0.28" />
          <stop offset="1" stopColor="var(--acc)" stopOpacity="0" />
        </linearGradient>
      </defs>
      <polygon points={`0,28 ${coords} 100,28`} fill="url(#sparkGrad)" />
      <polyline
        points={coords}
        fill="none"
        stroke="var(--acc)"
        strokeWidth="1.6"
        vectorEffect="non-scaling-stroke"
        strokeLinejoin="round"
      />
    </svg>
  );
};

export const HostDetailView: React.FC<Props> = ({
  host,
  metrics,
  netStatus,
  activeTab,
  initialDir,
  initialNginxPath,
  gitCreds,
  onChangeTab,
  onToggleBypassTun,
  onEditHost,
  onDeleteHost,
  onHostUpdated,
  onOpenTerminal,
  onOpenExecTerminal,
  onQuickPin,
  onOpenFileEditor,
  onOpenLogModal,
  onOpenStreamLog,
  onNeedSudo,
  onOpenSystemdBlocks,
  onOpenGitCreds,
  onOpenBindGit,
  onOpenNewFolder,
  onRequestConfirm,
  onToast,
  services,
  wbStatusMap,
  serviceActions,
  onAddService,
}) => {
  const { t } = useI18n();
  const [latencyHist, setLatencyHist] = useState<number[]>([]);
  const [localLive, setLocalLive] = useState<LocalMonitorSnapshot | null>(null);
  const [localCpuHist, setLocalCpuHist] = useState<number[]>([]);

  const isWindows =
    !host.isLocal &&
    (host.osFamily === 'windows' ||
      (!host.osFamily && (host.osName || '').toLowerCase().includes('windows')));
  // The built-in local node running on Windows: Windows tools, no Linux nginx/firewall tabs.
  const isLocalWindows = host.isLocal && IS_WINDOWS;

  // Files state (scoped to host.id so switching hosts never sends the previous host's cwd)
  const defaultDirForHost = initialDir || (isWindows ? '/C:/' : '/');
  const [cwdState, setCwdState] = useState<{ hostId: string; dir: string }>({
    hostId: host.id,
    dir: defaultDirForHost,
  });
  const cwd = cwdState.hostId === host.id ? cwdState.dir : defaultDirForHost;
  const setCwd = (dir: string) => setCwdState({ hostId: host.id, dir });
  const hostEpochRef = useRef(0);
  const filesReqRef = useRef(0);
  const [drives, setDrives] = useState<DriveInfo[]>([]);
  const [files, setFiles] = useState<FileEntry[]>([]);
  const [loadingFiles, setLoadingFiles] = useState(false);
  const [selectedPaths, setSelectedPaths] = useState<Set<string>>(() => new Set());
  const [lastSelectedIdx, setLastSelectedIdx] = useState<number | null>(null);
  const [downloading, setDownloading] = useState(false);

  // Nginx state
  const [nginxDirInput, setNginxDirInput] = useState(host.nginxDir || '/etc/nginx/conf.d');
  const [nginxPickerOpen, setNginxPickerOpen] = useState(false);
  const [detectedNginxDirs, setDetectedNginxDirs] = useState<string[]>([]);
  const [detectingNginx, setDetectingNginx] = useState(false);
  const [nginxList, setNginxList] = useState<NginxConfSummary[]>([]);
  const [activeConfPath, setActiveConfPath] = useState(initialNginxPath || '');
  const [nginxDoc, setNginxDoc] = useState<NginxDoc | null>(null);
  const [nginxMode, setNginxMode] = useState<'blocks' | 'raw'>('blocks');
  const [nginxRawPreview, setNginxRawPreview] = useState('');
  const [nginxBanner, setNginxBanner] = useState<NginxSaveResult | null>(null);
  const [loadingNginx, setLoadingNginx] = useState(false);
  const [savingNginx, setSavingNginx] = useState(false);
  const [nginxDiff, setNginxDiff] = useState<{ oldText: string; newText: string } | null>(null);

  // Systemd state
  const [units, setUnits] = useState<SystemdUnit[]>([]);
  const [loadingSystemd, setLoadingSystemd] = useState(false);
  const [sdQuery, setSdQuery] = useState('');
  const [sdFilter, setSdFilter] = useState<'all' | 'active' | 'failed' | 'inactive'>('all');

  // PM2 state
  const [pm2List, setPm2List] = useState<Pm2Process[]>([]);
  const [loadingPm2, setLoadingPm2] = useState(false);

  // Git state
  const [gitBindings, setGitBindings] = useState<GitRepoBinding[]>([]);
  const [gitStatuses, setGitStatuses] = useState<Record<string, GitRepoStatus>>({});
  const [gitPullSteps, setGitPullSteps] = useState<Record<string, GitPullStep[]>>({});
  const [pullingRepo, setPullingRepo] = useState<string>('');
  const [loadingGit, setLoadingGit] = useState(false);

  // Record latency / local CPU history + periodic metric polling while viewing host
  useEffect(() => {
    if (metrics?.online && metrics.latencyMs >= 0) {
      setLatencyHist((prev) => [...prev.slice(-24), metrics.latencyMs]);
      if (host.isLocal && activeTab !== 'monitor') {
        setLocalCpuHist((prev) => [...prev.slice(-24), metrics.cpu]);
      }
    }
  }, [metrics?.latencyMs, metrics?.cpu, metrics?.online, host.isLocal, activeTab]);

  useEffect(() => {
    const epoch = ++hostEpochRef.current;
    filesReqRef.current += 1;
    setLatencyHist([]);
    setLocalLive(null);
    setLocalCpuHist([]);
    setDrives([]);
    setFiles([]);
    setUnits([]);
    setPm2List([]);
    setGitBindings([]);
    setGitStatuses({});
    setNginxList([]);
    setActiveConfPath(initialNginxPath || '');
    setNginxDirInput(host.nginxDir || '/etc/nginx/conf.d');
    setDetectedNginxDirs([]);
    setNginxDoc(null);
    setNginxRawPreview('');
    setNginxBanner(null);

    if (initialDir) {
      setCwdState({ hostId: host.id, dir: initialDir });
    } else if (isWindows) {
      setCwdState({ hostId: host.id, dir: '/C:/' });
      api
        .getInitialDir(host.id)
        .then((dir) => {
          if (hostEpochRef.current !== epoch) return;
          if (dir) setCwdState({ hostId: host.id, dir });
        })
        .catch(() => {});
      api
        .listDrives(host.id)
        .then((list) => {
          if (hostEpochRef.current !== epoch) return;
          setDrives(list || []);
        })
        .catch(() => {});
    } else {
      setCwdState({ hostId: host.id, dir: '/' });
    }
  }, [host.id]);

  useEffect(() => {
    // When viewing the local Performance Monitor tab, LocalMonitorTab drives 2s native sampling directly.
    if (host.isLocal && activeTab === 'monitor') {
      return;
    }
    api.collectHostMetrics(host.id).catch(() => {});
    const timer = setInterval(() => {
      api.collectHostMetrics(host.id).catch(() => {});
    }, 15000);
    return () => clearInterval(timer);
  }, [host.id, host.isLocal, activeTab]);

  useEffect(() => {
    if (initialDir) setCwd(initialDir);
  }, [initialDir]);

  useEffect(() => {
    if (initialNginxPath) setActiveConfPath(initialNginxPath);
  }, [initialNginxPath]);

  useEffect(() => {
    setSelectedPaths(new Set());
    setLastSelectedIdx(null);
  }, [host.id, cwd]);

  // Load tab data on switch
  const loadFiles = async (dir: string) => {
    const epoch = hostEpochRef.current;
    const reqId = ++filesReqRef.current;
    setLoadingFiles(true);
    try {
      const list = await api.listDir(host.id, dir);
      if (hostEpochRef.current !== epoch || filesReqRef.current !== reqId) return;
      const next = list || [];
      setFiles(next);
      setSelectedPaths((prev) => {
        if (prev.size === 0) return prev;
        const valid = new Set(next.map((f) => f.path));
        const filtered = new Set([...prev].filter((p) => valid.has(p)));
        return filtered.size === prev.size ? prev : filtered;
      });
    } catch (err: any) {
      if (hostEpochRef.current !== epoch || filesReqRef.current !== reqId) return;
      onToast(t('hostDetail.files.listFailed', { err: errorText(err) }), 'error');
    } finally {
      if (hostEpochRef.current === epoch && filesReqRef.current === reqId) {
        setLoadingFiles(false);
      }
    }
  };

  const loadNginxList = async (dirOverride?: string) => {
    const epoch = hostEpochRef.current;
    const targetDir = (dirOverride ?? host.nginxDir) || '/etc/nginx/conf.d';
    setLoadingNginx(true);
    try {
      const list = await api.listNginxConfs(host.id, targetDir);
      if (hostEpochRef.current !== epoch) return;
      setNginxList(list || []);
      const target =
        (activeConfPath && list.some((c) => c.path === activeConfPath) && activeConfPath) ||
        list[0]?.path ||
        '';
      if (target) {
        setActiveConfPath(target);
        await loadNginxDoc(target);
      } else {
        setNginxDoc(null);
      }
    } catch (err: any) {
      if (hostEpochRef.current !== epoch) return;
      setNginxList([]);
      setNginxDoc(null);
      onToast(t('hostDetail.nginx.listFailed', { err: errorText(err) }), 'error');
    } finally {
      if (hostEpochRef.current === epoch) setLoadingNginx(false);
    }
  };

  const handleSaveNginxDir = async (dirToSave?: string) => {
    const clean = (dirToSave ?? nginxDirInput).trim();
    if (!clean) return;
    try {
      const updated = await api.updateHostNginxDir(host.id, clean);
      setNginxDirInput(updated.nginxDir);
      onHostUpdated(updated);
      onToast(t('hostDetail.nginx.dirSet', { dir: updated.nginxDir }));
      await loadNginxList(updated.nginxDir);
    } catch (err: any) {
      onToast(t('hostDetail.nginx.saveDirFailed', { err: errorText(err) }), 'error');
    }
  };

  const handleDetectNginxDirs = async () => {
    setDetectingNginx(true);
    try {
      const dirs = await api.detectNginxDirs(host.id);
      setDetectedNginxDirs(dirs || []);
      if (!dirs || dirs.length === 0) {
        onToast(t('hostDetail.nginx.detectNone'), 'warn');
      } else {
        onToast(t('hostDetail.nginx.detectFound', { n: dirs.length }));
      }
    } catch (err: any) {
      onToast(t('hostDetail.nginx.detectFailed', { err: errorText(err) }), 'error');
    } finally {
      setDetectingNginx(false);
    }
  };

  const loadNginxDoc = async (filePath: string) => {
    const epoch = hostEpochRef.current;
    setNginxBanner(null);
    try {
      const doc = await api.parseNginxConf(host.id, filePath);
      if (hostEpochRef.current !== epoch) return;
      setNginxDoc(doc);
      setNginxMode(doc.fallbackRaw ? 'raw' : 'blocks');
      setNginxRawPreview(doc.raw);
    } catch (err: any) {
      if (hostEpochRef.current !== epoch) return;
      if (isSudoRequiredError(err)) {
        onNeedSudo(t('hostDetail.nginx.sudoRead'), () => loadNginxDoc(filePath));
        return;
      }
      onToast(t('hostDetail.nginx.parseFailed', { err: errorText(err) }), 'error');
    }
  };

  const loadSystemd = async () => {
    const epoch = hostEpochRef.current;
    setLoadingSystemd(true);
    try {
      const list = await api.listSystemd(host.id);
      if (hostEpochRef.current !== epoch) return;
      setUnits(list || []);
    } catch (err: any) {
      if (hostEpochRef.current !== epoch) return;
      onToast(t('hostDetail.systemd.loadFailed', { err: errorText(err) }), 'error');
    } finally {
      if (hostEpochRef.current === epoch) setLoadingSystemd(false);
    }
  };

  const loadPm2 = async () => {
    const epoch = hostEpochRef.current;
    setLoadingPm2(true);
    try {
      const list = await api.listPm2(host.id);
      if (hostEpochRef.current !== epoch) return;
      setPm2List(list || []);
    } catch (err: any) {
      if (hostEpochRef.current !== epoch) return;
      onToast(t('hostDetail.pm2.loadFailed', { err: errorText(err) }), 'error');
    } finally {
      if (hostEpochRef.current === epoch) setLoadingPm2(false);
    }
  };

  const loadGit = async () => {
    const epoch = hostEpochRef.current;
    setLoadingGit(true);
    try {
      const bindings = await api.listGitRepos(host.id);
      if (hostEpochRef.current !== epoch) return;
      setGitBindings(bindings || []);
      for (const b of bindings || []) {
        api
          .inspectGitRepo(b.id)
          .then((st) => {
            if (hostEpochRef.current !== epoch) return;
            setGitStatuses((prev) => ({ ...prev, [b.id]: st }));
          })
          .catch(() => {});
      }
    } finally {
      if (hostEpochRef.current === epoch) setLoadingGit(false);
    }
  };

  useEffect(() => {
    if (host.isLocal && (activeTab === 'files' || activeTab === 'systemd')) {
      onChangeTab('database');
      return;
    }
    if (activeTab === 'nginx') loadNginxList();
    else if (activeTab === 'systemd') loadSystemd();
    else if (activeTab === 'pm2') loadPm2();
    else if (activeTab === 'git') loadGit();
  }, [host.id, activeTab]);

  useEffect(() => {
    if (!host.isLocal && activeTab === 'files') loadFiles(cwd);
  }, [host.id, activeTab, cwd]);

  // Live Git pull steps subscription
  useEffect(() => {
    return onEvent<GitPullStep>('git:pull:step', (step) => {
      setGitPullSteps((prev) => {
        const cur = prev[step.repoId] || [];
        const next = [...cur.filter((s) => s.index !== step.index), step].sort(
          (a, b) => a.index - b.index,
        );
        return { ...prev, [step.repoId]: next };
      });
    });
  }, []);

  // File actions
  const handleOpenFile = async (entry: FileEntry) => {
    if (entry.isDir) {
      setCwd(entry.path);
      return;
    }
    const isLogFile = /\.(log|out|ndjson|jsonl)$/i.test(entry.name);
    if (isLogFile) {
      const fetchTail = (lines: number) => api.tailFile(host.id, entry.path, lines);
      const fetchRange = (startLine: number, endLine: number) =>
        api.readFileLineRange(host.id, entry.path, startLine, endLine);
      try {
        const tail = await fetchTail(120);
        onOpenLogModal(t('hostDetail.logTitle', { name: entry.name }), tail, fetchTail, fetchRange);
      } catch (err: any) {
        onToast(errorText(err), 'error');
      }
      return;
    }
    if (entry.size > 2 * 1024 * 1024) {
      onToast(t('hostDetail.files.largeFileTail'), 'warn');
      try {
        const tail = await api.tailFile(host.id, entry.path, 500);
        onOpenFileEditor(host.id, entry.path, tail, true);
      } catch (terr: any) {
        onToast(errorText(terr), 'error');
      }
      return;
    }
    // Delegate editable text/config files directly to ConfigEditorModal (auto-detects JSON/YAML/INI/.env)
    onOpenFileEditor(host.id, entry.path, '', false);
  };

  const handleUpload = async () => {
    try {
      const cnt = await api.uploadFilesDialog(host.id, cwd);
      if (cnt > 0) {
        onToast(t('hostDetail.files.uploaded', { n: cnt }));
        loadFiles(cwd);
      }
    } catch (err: any) {
      if (hasErrorMarker(err, 'TRANSFER_CANCELED')) {
        onToast(t('hostDetail.files.uploadCanceled'));
        loadFiles(cwd);
      } else {
        onToast(t('hostDetail.files.uploadFailed', { err: errorText(err) }), 'error');
      }
    }
  };

  const toggleSelectFile = (idx: number, filePath: string, shiftKey: boolean) => {
    setSelectedPaths((prev) => {
      const next = new Set(prev);
      if (shiftKey && lastSelectedIdx !== null && lastSelectedIdx >= 0 && lastSelectedIdx < files.length) {
        const start = Math.min(lastSelectedIdx, idx);
        const end = Math.max(lastSelectedIdx, idx);
        const shouldSelect = !prev.has(filePath);
        for (let i = start; i <= end; i++) {
          if (shouldSelect) next.add(files[i].path);
          else next.delete(files[i].path);
        }
      } else {
        if (next.has(filePath)) next.delete(filePath);
        else next.add(filePath);
      }
      return next;
    });
    setLastSelectedIdx(idx);
  };

  const allFilesSelected = files.length > 0 && files.every((f) => selectedPaths.has(f.path));
  const someFilesSelected = files.some((f) => selectedPaths.has(f.path));

  const toggleSelectAllFiles = () => {
    if (allFilesSelected) {
      setSelectedPaths(new Set());
      setLastSelectedIdx(null);
    } else {
      setSelectedPaths(new Set(files.map((f) => f.path)));
    }
  };

  const handleDownload = async (remotePath: string) => {
    if (downloading) return;
    setDownloading(true);
    try {
      const dst = await api.downloadFileDialog(host.id, remotePath);
      if (dst) onToast(t('hostDetail.files.savedTo', { path: dst }));
    } catch (err: any) {
      if (hasErrorMarker(err, 'TRANSFER_CANCELED')) {
        onToast(t('hostDetail.files.downloadCanceled'));
      } else {
        onToast(t('hostDetail.files.downloadFailed', { err: errorText(err) }), 'error');
      }
    } finally {
      setDownloading(false);
    }
  };

  const handleDownloadPaths = async (paths: string[], clearAfter = false) => {
    if (downloading || paths.length === 0) return;
    setDownloading(true);
    try {
      const res = await api.downloadPathsDialog(host.id, paths);
      if (res?.destDir) {
        const summary =
          res.dirCount > 0
            ? t('hostDetail.files.downloadedWithDirs', { files: res.fileCount, dirs: res.dirCount, dest: res.destDir })
            : t('hostDetail.files.downloaded', { files: res.fileCount, dest: res.destDir });
        onToast(summary);
        if (clearAfter) {
          setSelectedPaths(new Set());
          setLastSelectedIdx(null);
        }
      }
    } catch (err: any) {
      if (hasErrorMarker(err, 'TRANSFER_CANCELED')) {
        onToast(t('hostDetail.files.downloadCanceled'));
      } else {
        onToast(t('hostDetail.files.downloadFailed', { err: errorText(err) }), 'error');
      }
    } finally {
      setDownloading(false);
    }
  };

  const handleDeleteFile = (entry: FileEntry) => {
    const winPath = entry.path.replace(/^\/([A-Za-z]:)/, '$1').replace(/\//g, '\\');
    const cmdPreview = isWindows
      ? entry.isDir
        ? `Remove-Item -LiteralPath '${winPath}' -Recurse -Force`
        : `Remove-Item -LiteralPath '${winPath}' -Force`
      : entry.isDir
        ? `rm -rf -- '${entry.path}'`
        : `rm -- '${entry.path}'`;
    onRequestConfirm({
      title: entry.isDir ? t('hostDetail.files.deleteDirTitle', { name: entry.name }) : t('hostDetail.files.deleteFileTitle', { name: entry.name }),
      description: entry.isDir
        ? t('hostDetail.files.deleteDirDesc')
        : t('hostDetail.files.deleteFileDesc'),
      risk: 'danger',
      hostLabel: `${host.name} (${host.host})`,
      targetLabel: entry.path,
      commandPreview: cmdPreview,
      confirmLabel: entry.isDir ? t('hostDetail.files.deleteDirConfirm') : t('hostDetail.files.deleteFileConfirm'),
      onConfirm: async () => {
        try {
          await api.deletePath(host.id, entry.path);
          onToast(t('hostDetail.files.deleted', { name: entry.name }));
          loadFiles(cwd);
        } catch (err: any) {
          onToast(t('hostDetail.files.deleteFailed', { err: errorText(err) }), 'error');
        }
      },
    });
  };

  // Nginx mode switch & save (opens Diff confirmation first)
  const switchNginxMode = async (m: 'blocks' | 'raw') => {
    if (m === nginxMode) return;
    if (m === 'raw' && nginxDoc) {
      try {
        const preview = await api.compileNginxPreview(nginxDoc);
        setNginxRawPreview(preview);
      } catch (err: any) {
        onToast(t('hostDetail.nginx.previewSourceFailed', { err: errorText(err) }), 'error');
        return;
      }
      setNginxMode('raw');
      return;
    }
    if (m === 'blocks' && nginxDoc) {
      try {
        const parsed = await api.parseNginxSource(nginxDoc.path, nginxRawPreview);
        if (parsed.fallbackRaw) {
          onToast(
            payloadText(parsed.fallbackReasonInfo, parsed.fallbackReason) ||
              t('hostDetail.nginx.cannotSwitchToBlocks'), 'warn'
          );
          return;
        }
        setNginxDoc({ ...parsed, raw: nginxDoc.raw });
        setNginxMode('blocks');
      } catch (err: any) {
        onToast(t('hostDetail.nginx.parseSourceFailed', { err: errorText(err) }), 'error');
      }
      return;
    }
    setNginxMode(m);
  };

  const handleRequestSaveNginx = async () => {
    if (!nginxDoc) return;
    let nextText = nginxRawPreview;
    if (nginxMode === 'blocks') {
      try {
        nextText = await api.compileNginxPreview(nginxDoc);
      } catch (err: any) {
        onToast(t('hostDetail.nginx.previewFailed', { err: errorText(err) }), 'error');
        return;
      }
    }
    if (nextText === nginxDoc.raw) {
      onToast(t('hostDetail.nginx.noChanges'), 'warn');
      return;
    }
    setNginxDiff({ oldText: nginxDoc.raw, newText: nextText });
  };

  const executeSaveNginx = async (doReload: boolean) => {
    if (!nginxDoc || !nginxDiff) return;
    setSavingNginx(true);
    setNginxBanner(null);
    try {
      const payload: NginxDoc =
        nginxMode === 'raw'
          ? { ...nginxDoc, fallbackRaw: true, raw: nginxDiff.newText }
          : nginxDoc;
      const res = await api.saveAndReloadNginx(host.id, payload, doReload);
      setNginxBanner(res);
      if (res.ok) {
        if (nginxMode === 'raw') {
          try {
            const parsed = await api.parseNginxSource(nginxDoc.path, nginxDiff.newText);
            setNginxDoc(parsed);
          } catch {
            setNginxDoc((prev) => (prev ? { ...prev, raw: nginxDiff.newText } : prev));
          }
        } else {
          setNginxDoc((prev) => (prev ? { ...prev, raw: nginxDiff.newText } : prev));
        }
        setNginxRawPreview(nginxDiff.newText);
        setNginxDiff(null);
        onToast(res.reloaded ? t('hostDetail.nginx.savedReloaded') : t('hostDetail.nginx.savedOnly'));
      } else if (res.rolledBack) {
        setNginxDiff(null);
        onToast(t('hostDetail.nginx.rolledBack'));
      }
    } catch (err: any) {
      if (isSudoRequiredError(err)) {
        onNeedSudo(t('hostDetail.nginx.sudoSave'), () => executeSaveNginx(doReload));
        return;
      }
      onToast(t('hostDetail.nginx.saveFailed', { err: errorText(err) }), 'error');
    } finally {
      setSavingNginx(false);
    }
  };

  const handleTestNginx = async () => {
    try {
      const res = await api.testNginx(host.id);
      setNginxBanner(res);
    } catch (err: any) {
      if (isSudoRequiredError(err)) {
        onNeedSudo(t('hostDetail.nginx.sudoTest'), handleTestNginx);
        return;
      }
      onToast(t('hostDetail.nginx.testFailed', { err: errorText(err) }), 'error');
    }
  };

  // Git actions (with confirmation)
  const handlePullGit = (binding: GitRepoBinding, withRestart: boolean) => {
    const st = gitStatuses[binding.id];
    const branch = binding.branch || st?.branch || 'main';
    const strategy = binding.pullStrategy || 'ff-only';
    const isReset = strategy === 'reset';

    onRequestConfirm({
      title: withRestart ? t('hostDetail.git.pullRestartTitle', { name: binding.name }) : t('hostDetail.git.pullTitle', { name: binding.name }),
      description: isReset
        ? t('hostDetail.git.pullResetDesc')
        : withRestart
        ? t('hostDetail.git.pullRestartDesc')
        : t('hostDetail.git.pullDesc'),
      risk: isReset ? 'danger' : 'warning',
      hostLabel: `${host.name} (${host.host})`,
      targetLabel: `${binding.path} (${branch})`,
      commandPreview: withRestart && binding.postPullCmd
        ? `git pull (${strategy}, branch=${branch}) && ${binding.postPullCmd}`
        : `git pull (${strategy}, branch=${branch})`,
      confirmLabel: withRestart ? t('hostDetail.git.pullRestartConfirm') : t('hostDetail.git.pullConfirm'),
      onConfirm: async () => {
        setPullingRepo(binding.id);
        setGitPullSteps((prev) => ({ ...prev, [binding.id]: [] }));
        try {
          const steps = await api.pullGitRepo(binding.id, {
            authMode: binding.authMode,
            branch,
            pullStrategy: strategy,
            withRestart,
          });
          setGitPullSteps((prev) => ({ ...prev, [binding.id]: steps }));
          onToast(withRestart ? t('hostDetail.git.pulledRestarted', { name: binding.linkedService }) : t('hostDetail.git.pulled', { name: binding.name }));
          const nextSt = await api.inspectGitRepo(binding.id);
          setGitStatuses((prev) => ({ ...prev, [binding.id]: nextSt }));
        } catch (err: any) {
          onToast(t('hostDetail.git.pullFailed', { err: errorText(err) }), 'error');
        } finally {
          setPullingRepo('');
        }
      },
    });
  };

  const updateGitBindingField = async (
    binding: GitRepoBinding,
    patch: Partial<GitRepoBinding>,
  ) => {
    const updated = await api.bindGitRepo({ ...binding, ...patch });
    setGitBindings((prev) => prev.map((x) => (x.id === updated.id ? updated : x)));
  };

  const physName = netStatus?.physIface || t('hostDetail.physIface');
  const online = metrics?.online ?? false;
  const baseTabs: [HostTab, string, string][] = isLocalWindows
    ? [
        ['database', 'db', t('hostDetail.tab.database')],
        ['monitor', 'activity', t('hostDetail.tab.monitor')],
        ['windows', 'cpu', t('hostDetail.tab.windows')],
        ['containers', 'box', t('hostDetail.tab.containers')],
        ['pm2', 'zap', 'PM2'],
        ['git', 'git', t('hostDetail.tab.git')],
      ]
    : host.isLocal
    ? [
        ['database', 'db', t('hostDetail.tab.database')],
        ['monitor', 'activity', t('hostDetail.tab.monitor')],
        ['containers', 'box', t('hostDetail.tab.containers')],
        ['pm2', 'zap', 'PM2'],
        ['nginx', 'globe', 'Nginx'],
        ['git', 'git', t('hostDetail.tab.git')],
        ['systools', 'shield', t('hostDetail.tab.systools')],
      ]
    : isWindows
      ? [
          ['files', 'folder', t('hostDetail.tab.files')],
          ['windows', 'cpu', t('hostDetail.tab.windows')],
          ['git', 'git', t('hostDetail.tab.git')],
          ['containers', 'box', t('hostDetail.tab.containers')],
          ['database', 'db', t('hostDetail.tab.database')],
          ['pm2', 'zap', 'PM2'],
        ]
      : [
          ['files', 'folder', t('hostDetail.tab.files')],
          ['nginx', 'globe', 'Nginx'],
          ['systemd', 'cog', 'Systemd'],
          ['pm2', 'zap', 'PM2'],
          ['git', 'git', t('hostDetail.tab.git')],
          ['database', 'db', t('hostDetail.tab.database')],
          ['containers', 'box', t('hostDetail.tab.containers')],
          ['systools', 'shield', t('hostDetail.tab.systools')],
        ];
  // 服务 is appended last on every host type; opening a host still lands on its usual default tab.
  const tabs: [HostTab, string, string][] = [...baseTabs, ['services', 'layers', t('hostDetail.tab.services')]];

  const filteredUnits = units.filter(
    (u) =>
      (sdFilter === 'all' || u.activeState === sdFilter) &&
      (!sdQuery || u.name.toLowerCase().includes(sdQuery.toLowerCase())),
  );

  const crumbs = cwd === '/' ? [] : cwd.split('/').filter(Boolean);

  return (
    <div className="max-w-[1720px] mx-auto px-8 py-8 space-y-6 fade-in">
      {/* Host Header */}
      <section className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-4 min-w-0">
          <Tile icon={host.isLocal ? 'laptop' : 'server'} hue={host.hue} size={52} />
          <div className="min-w-0">
            <div className="flex items-center gap-2.5">
              <h1 className="text-[24px] font-semibold tracking-tight m-0 truncate">{host.name}</h1>
              <span className={`pill ${online ? 'pill-ok' : metrics ? 'pill-err' : ''}`}>
                <span
                  className={`dot dot-still ${
                    online ? 'dot-ok' : metrics ? 'dot-err' : 'dot-off'
                  }`}
                />
                {online ? (host.isLocal ? t('hostDetail.status.localReady') : t('common.online')) : metrics ? t('common.offline') : t('hostDetail.status.connecting')}
              </span>
            </div>
            <div className="mt-1 text-[13px] text-[var(--mut)] flex flex-wrap items-center gap-x-2">
              {host.isLocal ? (
                <>
                  <span className="mono">{host.username}@localhost</span>
                  {host.osName && (
                    <>
                      <span className="opacity-40">·</span>
                      <span>{host.osName}</span>
                    </>
                  )}
                  <span className="opacity-40">·</span>
                  <span>{t('hostDetail.header.localDirect')}</span>
                </>
              ) : (
                <>
                  <span className="mono">
                    {host.username}@{host.host}
                    {host.port !== 22 ? `:${host.port}` : ''}
                  </span>
                  {host.osName && (
                    <>
                      <span className="opacity-40">·</span>
                      <span>{host.osName}</span>
                    </>
                  )}
                  <span className="opacity-40">·</span>
                  <span>{host.authType === 'ssh_key' ? t('hostDetail.header.authKey') : t('hostDetail.header.authPassword')}</span>
                </>
              )}
            </div>
          </div>
        </div>

        <div className="flex items-center gap-2">
          {!host.isLocal && (
            <>
              {IS_MAC && (
              <label
                className="flex items-center gap-2.5 h-8 pl-3 pr-2 rounded-[10px] bg-[var(--s2)] border hair text-[13px] cursor-pointer"
                title={t('hostDetail.header.bypassTunTitle')}
              >
                <Icon name="shield" className="w-3.5 h-3.5 text-[var(--mut)]" />
                <span>{t('hostDetail.header.bypassTun')}</span>
                <input
                  type="checkbox"
                  className="swc"
                  checked={host.bypassTun}
                  onChange={onToggleBypassTun}
                />
              </label>
              )}
              <button onClick={onEditHost} className="btn btn-secondary btn-icon" title={t('hostDetail.header.editHost')}>
                <Icon name="edit" className="w-4 h-4" />
              </button>
              <button onClick={onDeleteHost} className="btn btn-secondary btn-danger btn-icon" title={t('hostDetail.header.deleteHost')}>
                <Icon name="trash" className="w-4 h-4" />
              </button>
              {isWindows && (
                <>
                  <button
                    onClick={() =>
                      onOpenExecTerminal(
                        host.id,
                        '/',
                        host.defaultWslDistro ? `wsl.exe -d "${host.defaultWslDistro}"` : 'wsl.exe',
                        host.defaultWslDistro ? `WSL · ${host.defaultWslDistro}` : 'WSL 2',
                      )
                    }
                    className="btn btn-secondary"
                    title={t('hostDetail.header.wslTitle')}
                  >
                    <Icon name="code" className="w-4 h-4" />
                    <span>WSL</span>
                  </button>
                  <button
                    onClick={async () => {
                      try {
                        await api.openExternalRDP(host.id);
                        onToast(t('hostDetail.header.rdpLaunched'));
                      } catch (err: any) {
                        onToast(errorText(err), 'error');
                      }
                    }}
                    className="btn btn-secondary btn-icon"
                    title={t('hostDetail.header.rdpTitle')}
                  >
                    <Icon name="laptop" className="w-4 h-4" />
                  </button>
                </>
              )}
            </>
          )}
          <button
            onClick={() => onOpenTerminal(host.id, host.isLocal ? '' : cwd)}
            className="btn btn-primary"
          >
            <Icon name="terminal" className="w-4 h-4" />
            <span>{host.isLocal ? t('hostDetail.header.localTerminal') : isWindows ? 'PowerShell' : t('hostDetail.header.terminal')}</span>
          </button>
        </div>
      </section>

      {metrics?.error && !metrics.online && (
        <div className="px-4 py-3 rounded-xl bn-err text-[13px] flex items-center gap-2.5">
          <Icon name="x" className="w-4 h-4 shrink-0" />
          <div className="min-w-0 flex-1">
            <span className="break-all">{payloadText(metrics.errorInfo, metrics.error)}</span>
            {hasErrorCode(metrics.errorInfo, 'sshpool.host_key_mismatch') && (
              <div className="mt-1 text-[12px] opacity-90">{t('modals.host.hostKeyMismatchHint')}</div>
            )}
          </div>
          {hasErrorCode(metrics.errorInfo, 'sshpool.host_key_mismatch') && (
            <button
              type="button"
              className="btn btn-secondary btn-sm shrink-0"
              onClick={() =>
                onRequestConfirm({
                  title: t('modals.host.hostKeyResetTitle', { name: host.name }),
                  description: t('modals.host.hostKeyResetDesc'),
                  risk: 'warning',
                  hostLabel: host.name,
                  confirmLabel: t('modals.host.hostKeyReset'),
                  onConfirm: async () => {
                    const updated = await api.resetHostKey(host.id);
                    onHostUpdated(updated);
                    onToast(t('modals.host.hostKeyResetDone'));
                  },
                })
              }
            >
              {t('modals.host.hostKeyReset')}
            </button>
          )}
        </div>
      )}

      {/* 4 Metric Stat Cards */}
      {(() => {
        const useLive = host.isLocal && localLive != null;
        const cpuVal = useLive ? Math.round(localLive!.cpu.totalPct) : online ? metrics!.cpu : 0;
        const memPctVal = useLive
          ? Math.round(localLive!.memory.usedPct)
          : online
            ? metrics!.memPct
            : 0;
        const memSub = useLive
          ? `${(localLive!.memory.usedBytes / 1073741824).toFixed(1)}G / ${(localLive!.memory.totalBytes / 1073741824).toFixed(1)}G`
          : online
            ? `${metrics!.memUsed} / ${metrics!.memTotal}`
            : '—';
        const liveVols = useLive ? localLive?.disk?.volumes || [] : [];
        const primaryVol = useLive
          ? liveVols.find((v) => v.isPrimary) || liveVols[0]
          : undefined;
        const diskPctVal = primaryVol
          ? Math.round(primaryVol.usedPct)
          : online
            ? metrics!.diskPct
            : 0;
        const diskSub = primaryVol
          ? `${Math.round(primaryVol.totalBytes / 1073741824)} GB`
          : online
            ? metrics!.diskTotal || '/'
            : '—';

        const formatCompactNet = (bps: number) => {
          if (!bps || bps < 1024) return `${Math.round(bps || 0)} B/s`;
          if (bps < 1024 * 1024) return `${(bps / 1024).toFixed(0)} KB/s`;
          return `${(bps / 1048576).toFixed(1)} MB/s`;
        };

        return (
          <section className="grid grid-cols-2 lg:grid-cols-4 gap-4">
            {[
              [
                'CPU',
                `${cpuVal}%`,
                cpuVal,
                useLive
                  ? (localLive!.system.osName || '').toLowerCase().includes('windows') && localLive!.system.load1 === 0
                    ? t('hostDetail.metric.cores', { n: localLive!.system.logicalCores })
                    : `Load ${localLive!.system.load1.toFixed(1)}`
                  : online && metrics?.load && metrics.load.length >= 3
                    ? `Load ${metrics.load.map((v) => v.toFixed(2)).join(' / ')}`
                    : t('hostDetail.metric.liveDelta'),
              ],
              [
                t('hostDetail.metric.memory'),
                `${memPctVal}%`,
                memPctVal,
                memSub,
              ],
              [
                t('hostDetail.metric.disk'),
                `${diskPctVal}%`,
                diskPctVal,
                diskSub,
              ],
            ].map(([label, val, pct, sub]) => (
              <div
                key={String(label)}
                onClick={host.isLocal ? () => onChangeTab('monitor') : undefined}
                className={`panel p-4 ${host.isLocal ? 'cursor-pointer hover:border-[var(--line-2)] transition-colors' : ''}`}
                title={host.isLocal ? t('hostDetail.metric.openMonitorTitle') : undefined}
              >
                <div className="text-[12px] text-[var(--mut)]">{label}</div>
                <div className="mt-1 flex items-baseline justify-between gap-2">
                  <span className="text-[22px] font-semibold tracking-tight num">{val}</span>
                  <span className="text-[12px] text-[var(--mut)]">{sub}</span>
                </div>
                <div className="bar mt-3.5">
                  <i style={{ width: `${pct}%` }} />
                </div>
              </div>
            ))}
            <div
              onClick={host.isLocal ? () => onChangeTab('monitor') : undefined}
              className={`panel p-4 ${host.isLocal ? 'cursor-pointer hover:border-[var(--line-2)] transition-colors' : ''}`}
              title={host.isLocal ? t('hostDetail.metric.openMonitorPanel') : undefined}
            >
              <div className="text-[12px] text-[var(--mut)]">
                {host.isLocal ? (useLive ? t('hostDetail.metric.localNet') : t('hostDetail.metric.connMode')) : t('hostDetail.metric.latency')}
              </div>
              <div className="mt-1 flex items-baseline justify-between gap-2">
                {host.isLocal ? (
                  useLive ? (
                    <>
                      <span className="text-[15px] font-semibold tracking-tight mono num truncate" style={{ color: '#38bdf8' }}>
                        ↓ {formatCompactNet(localLive!.network.rxBytesSec)}
                      </span>
                      <span className="text-[12px] mono num text-[var(--mut)] shrink-0">
                        ↑ {formatCompactNet(localLive!.network.txBytesSec)}
                      </span>
                    </>
                  ) : (
                    <>
                      <span className="text-[20px] font-semibold tracking-tight">{t('hostDetail.metric.localDirect')}</span>
                      <span className="text-[12px] text-[var(--mut)]">0 ms</span>
                    </>
                  )
                ) : (
                  <>
                    <span className="text-[22px] font-semibold tracking-tight num">
                      {online ? metrics!.latencyMs : '—'}
                      {online && (
                        <span className="text-[13px] font-medium text-[var(--mut)] ml-0.5">ms</span>
                      )}
                    </span>
                    <span className="text-[12px] text-[var(--mut)]">
                      {host.bypassTun && IS_MAC ? t('hostDetail.metric.viaIface', { iface: physName }) : t('hostDetail.metric.systemRoute')}
                    </span>
                  </>
                )}
              </div>
              {host.isLocal ? (
                localCpuHist.length >= 2 ? (
                  <LatencySparkline points={localCpuHist} />
                ) : (
                  <div className="mt-3.5 text-[12px] text-[var(--mut)] truncate flex items-center justify-between">
                    <span>{t('hostDetail.metric.viewLive')}</span>
                    <Icon name="chevronRight" className="w-3.5 h-3.5 shrink-0 opacity-60" />
                  </div>
                )
              ) : (
                <LatencySparkline points={latencyHist} />
              )}
            </div>
          </section>
        );
      })()}

      {/* Network / uptime / monthly traffic, read over SSH (no agent on the server) */}
      {!host.isLocal && online && metrics && (metrics.netSampled || metrics.uptimeSec || metrics.monthLabel) && (
        <section className="panel px-4 py-3 flex flex-wrap items-center gap-x-8 gap-y-2 text-[13px]">
          <span className="flex items-center gap-2">
            <span className="text-[var(--mut)]">{t('hostDetail.metric.netSpeed')}</span>
            {metrics.netSampled ? (
              <span className="mono num">
                <span style={{ color: '#38bdf8' }}>↓ {formatBytesRate(metrics.netRxBps)}</span>
                <span className="text-[var(--mut)] mx-1.5">·</span>
                <span style={{ color: '#a78bfa' }}>↑ {formatBytesRate(metrics.netTxBps)}</span>
              </span>
            ) : (
              <span className="text-[var(--mut)]">{t('hostDetail.metric.netWaiting')}</span>
            )}
          </span>
          {!!metrics.uptimeSec && (
            <span className="flex items-center gap-2">
              <span className="text-[var(--mut)]">{t('hostDetail.metric.uptime')}</span>
              <span className="num">{formatUptime(metrics.uptimeSec)}</span>
            </span>
          )}
          {metrics.monthLabel ? (
            <span className="flex items-center gap-2" title={t('hostDetail.metric.monthTrafficTip')}>
              <span className="text-[var(--mut)]">{t('hostDetail.metric.monthTraffic', { month: metrics.monthLabel })}</span>
              <span className="mono num">
                ↓ {formatBytes(metrics.monthRx || 0)} · ↑ {formatBytes(metrics.monthTx || 0)}
              </span>
            </span>
          ) : (
            <span className="text-[12px] text-[var(--mut)]" title={t('hostDetail.metric.vnstatHintTip')}>
              {t('hostDetail.metric.vnstatHint')}
            </span>
          )}
        </section>
      )}

      {/* GPU Metrics Strip (NVIDIA nvidia-smi, Linux + Windows) */}
      {online && metrics?.gpus && metrics.gpus.length > 0 && (
        <section className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {metrics.gpus.map((g) => (
            <div key={g.index} className="panel p-4 flex flex-col gap-2.5">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 min-w-0">
                  <Icon name="cpu" className="w-4 h-4 text-[#10b981] shrink-0" />
                  <span className="text-[13px] font-semibold truncate">
                    GPU {g.index} · {g.name}
                  </span>
                </div>
                <div className="flex items-center gap-2.5 text-[12px] text-[var(--mut)] shrink-0 num">
                  <span>{t('hostDetail.gpu.util', { pct: g.utilPct })}</span>
                  <span>{g.tempC}°C</span>
                </div>
              </div>
              <div className="flex items-baseline justify-between text-[12px]">
                <span className="text-[var(--mut)]">{t('hostDetail.gpu.vram')}</span>
                <span className="mono num">
                  {(g.memUsedMb / 1024).toFixed(1)}G / {(g.memTotalMb / 1024).toFixed(1)}G ({g.memPct}%)
                </span>
              </div>
              <div className="bar">
                <i style={{ width: `${g.memPct}%`, background: g.memPct > 90 ? '#ef4444' : '#10b981' }} />
              </div>
            </div>
          ))}
        </section>
      )}

      {/* Underline Tabs */}
      <nav className="tabs">
        {tabs.map(([id, ic, lb]) => (
          <button
            key={id}
            className={`tab ${activeTab === id ? 'on' : ''}`}
            onClick={() => onChangeTab(id)}
          >
            <Icon name={ic} className="w-3.5 h-3.5" />
            {lb}
            {id === 'services' && services.length > 0 && (
              <span className="text-[12px] text-[var(--mut)] num">{services.length}</span>
            )}
          </button>
        ))}
      </nav>

      {/* TAB 1: SFTP FILES */}
      {activeTab === 'files' && (
        <div className="panel overflow-hidden grid grid-cols-1 md:grid-cols-[200px_1fr]">
          <div className="border-b md:border-b-0 md:border-r hair p-3 bg-[var(--s1)] space-y-0.5">
            {isWindows && drives.length > 0 && (
              <div className="mb-3">
                <div className="px-2 pb-1.5 text-[12px] font-medium text-[var(--mut)]">{t('hostDetail.files.drives')}</div>
                {drives.map((d) => (
                  <button
                    key={d.path}
                    onClick={() => setCwd(d.path)}
                    className={`nav ${cwd.startsWith(d.path) || cwd === d.path.replace(/\/$/, '') ? 'on' : ''}`}
                  >
                    <Icon name="hardDrive" className="w-3.5 h-3.5" />
                    <span className="mono text-[12.5px]">{d.name}</span>
                    {d.totalGb > 0 && (
                      <span className="ml-auto text-[11px] text-[var(--mut)] num">{d.usedPct}%</span>
                    )}
                  </button>
                ))}
              </div>
            )}
            <div className="px-2 pb-2 text-[12px] font-medium text-[var(--mut)]">{t('hostDetail.files.bookmarks')}</div>
            {(host.bookmarks || [isWindows ? '/C:/' : '/']).map((b) => (
              <button
                key={b}
                onClick={() => setCwd(b)}
                className={`nav ${cwd === b ? 'on' : ''}`}
              >
                <Icon name={b === '/' ? 'server' : 'folder'} className="w-3.5 h-3.5" />
                <span className="mono text-[12.5px] truncate">
                  {b === '/' ? (isWindows ? t('hostDetail.files.thisPc') : t('hostDetail.files.root')) : b.replace(/\/$/, '').split('/').pop() || b}
                </span>
              </button>
            ))}
          </div>

          <div className="min-w-0">
            <div className="h-12 px-3 flex items-center gap-2 border-b hair">
              <div className="flex items-center min-w-0 overflow-x-auto">
                <button onClick={() => setCwd('/')} className="btn btn-ghost btn-sm">
                  <Icon name="server" className="w-3.5 h-3.5" />
                  <span>{isWindows ? t('hostDetail.files.thisPc') : t('hostDetail.files.root')}</span>
                </button>
                {crumbs.map((seg, i) => {
                  const rawTarget = '/' + crumbs.slice(0, i + 1).join('/');
                  const target = isWindows && i === 0 && /^[A-Za-z]:$/.test(seg) ? rawTarget + '/' : rawTarget;
                  return (
                    <React.Fragment key={target}>
                      <Icon name="chevronRight" className="w-3.5 h-3.5 text-[var(--mut)] opacity-60" />
                      <button
                        onClick={() => setCwd(target)}
                        className="btn btn-ghost btn-sm mono"
                      >
                        {seg}
                      </button>
                    </React.Fragment>
                  );
                })}
              </div>
              <div className="ml-auto flex items-center gap-1 shrink-0">
                <button
                  onClick={() => loadFiles(cwd)}
                  className="btn btn-ghost btn-sm btn-icon"
                  title={t('hostDetail.files.refreshDir')}
                >
                  <Icon name="refresh" className="w-3.5 h-3.5" />
                </button>
                <button
                  onClick={() => onOpenTerminal(host.id, cwd)}
                  className="btn btn-ghost btn-sm btn-icon"
                  title={t('hostDetail.files.openTerminalHere')}
                >
                  <Icon name="terminal" className="w-3.5 h-3.5" />
                </button>
                <button
                  onClick={() => onOpenNewFolder(cwd, () => loadFiles(cwd))}
                  className="btn btn-ghost btn-sm"
                >
                  <Icon name="folderPlus" className="w-3.5 h-3.5" />
                  <span>{t('hostDetail.files.newFolder')}</span>
                </button>
                <button onClick={handleUpload} className="btn btn-primary btn-sm">
                  <Icon name="upload" className="w-3.5 h-3.5" />
                  <span>{t('hostDetail.files.upload')}</span>
                </button>
              </div>
            </div>

            {selectedPaths.size > 0 && (
              <div className="px-4 py-2 flex flex-wrap items-center gap-2 border-b hair bg-[var(--acc-s)]">
                <span className="text-[12.5px] font-medium num">
                  {t('hostDetail.files.selectedCount', { n: selectedPaths.size })}
                </span>
                <button
                  disabled={downloading}
                  onClick={() => handleDownloadPaths([...selectedPaths], true)}
                  className="btn btn-primary btn-sm"
                >
                  <Icon name="download" className="w-3.5 h-3.5" />
                  <span>{downloading ? t('hostDetail.files.downloading') : t('hostDetail.files.downloadToFolder')}</span>
                </button>
                {!allFilesSelected && (
                  <button onClick={toggleSelectAllFiles} className="btn btn-ghost btn-sm">
                    {t('hostDetail.files.selectAll', { n: files.length })}
                  </button>
                )}
                <button
                  onClick={() => {
                    setSelectedPaths(new Set());
                    setLastSelectedIdx(null);
                  }}
                  className="btn btn-ghost btn-sm"
                >
                  {t('hostDetail.files.clearSelection')}
                </button>
              </div>
            )}

            <div className="grid grid-cols-[36px_1fr_90px_130px_110px] px-4 h-9 items-center text-[12px] text-[var(--mut)] border-b hair">
              <div className="flex items-center justify-center">
                <button
                  type="button"
                  role="checkbox"
                  aria-checked={allFilesSelected ? true : someFilesSelected ? 'mixed' : false}
                  disabled={files.length === 0}
                  onClick={toggleSelectAllFiles}
                  title={allFilesSelected ? t('hostDetail.files.deselectAll') : t('hostDetail.files.selectAllInDir')}
                  className={`w-4 h-4 rounded-[5px] border grid place-items-center transition-colors cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed ${
                    allFilesSelected || someFilesSelected
                      ? 'bg-[var(--acc)] border-[var(--acc)] text-white'
                      : 'border-[var(--line-2)] bg-transparent hover:border-[var(--mut)]'
                  }`}
                >
                  {allFilesSelected ? (
                    <Icon name="check" className="w-3 h-3" />
                  ) : someFilesSelected ? (
                    <span className="w-2 h-0.5 rounded-full bg-current" />
                  ) : null}
                </button>
              </div>
              <span>{t('common.name')}</span>
              <span>{t('hostDetail.files.colSize')}</span>
              <span className="hidden sm:block">{t('hostDetail.files.colModified')}</span>
              <span />
            </div>

            <div>
              {loadingFiles ? (
                <div className="py-14 text-center text-[13px] text-[var(--mut)]">{t('hostDetail.files.loading')}</div>
              ) : files.length === 0 ? (
                <div className="py-14 text-center text-[13px] text-[var(--mut)]">{t('hostDetail.files.emptyDir')}</div>
              ) : (
                files.map((f, idx) => {
                  const isSelected = selectedPaths.has(f.path);
                  return (
                    <div
                      key={f.path}
                      className={`group row-hover grid grid-cols-[36px_1fr_90px_130px_110px] px-4 h-12 items-center ${
                        isSelected ? 'bg-[var(--acc-s)]' : ''
                      }`}
                    >
                      <div className="flex items-center justify-center">
                        <button
                          type="button"
                          role="checkbox"
                          aria-checked={isSelected}
                          onClick={(e) => {
                            e.stopPropagation();
                            toggleSelectFile(idx, f.path, e.shiftKey);
                          }}
                          title={t('hostDetail.files.checkTitle')}
                          className={`w-4 h-4 rounded-[5px] border grid place-items-center transition-colors cursor-pointer ${
                            isSelected
                              ? 'bg-[var(--acc)] border-[var(--acc)] text-white'
                              : 'border-[var(--line-2)] bg-transparent opacity-60 group-hover:opacity-100 hover:border-[var(--mut)]'
                          }`}
                        >
                          {isSelected && <Icon name="check" className="w-3 h-3" />}
                        </button>
                      </div>
                      <button
                        onClick={() => handleOpenFile(f)}
                        className="flex items-center gap-3 min-w-0 text-left cursor-pointer"
                      >
                        <Tile
                          icon={f.isDir ? 'folder' : 'file'}
                          hue={f.isDir ? '#4f8bff' : fileHue(f.name)}
                          sm
                        />
                        <span className={`truncate text-[13px] ${f.isDir ? 'font-medium' : ''}`}>
                          {f.name}
                        </span>
                      </button>
                      <span className="text-[12.5px] text-[var(--mut)] num">{f.sizeHuman}</span>
                      <span className="text-[12.5px] text-[var(--mut)] hidden sm:block num">
                        {f.modified}
                      </span>
                      <div className="reveal flex items-center justify-end">
                        {!f.isDir ? (
                          <>
                            <button
                              onClick={() => handleOpenFile(f)}
                              className="btn btn-ghost btn-sm btn-icon"
                              title={t('common.edit')}
                            >
                              <Icon name="edit" className="w-3.5 h-3.5" />
                            </button>
                            <button
                              disabled={downloading}
                              onClick={() => handleDownload(f.path)}
                              className="btn btn-ghost btn-sm btn-icon"
                              title={t('hostDetail.files.saveAs')}
                            >
                              <Icon name="download" className="w-3.5 h-3.5" />
                            </button>
                          </>
                        ) : (
                          <button
                            disabled={downloading}
                            onClick={() => handleDownloadPaths([f.path])}
                            className="btn btn-ghost btn-sm btn-icon"
                            title={t('hostDetail.files.downloadFolderTo')}
                          >
                            <Icon name="download" className="w-3.5 h-3.5" />
                          </button>
                        )}
                        <button
                          onClick={() => handleDeleteFile(f)}
                          className="btn btn-danger btn-sm btn-icon"
                          title={t('common.delete')}
                        >
                          <Icon name="trash" className="w-3.5 h-3.5" />
                        </button>
                      </div>
                    </div>
                  );
                })
              )}
            </div>
          </div>
        </div>
      )}

      {/* TAB 2: NGINX MODULAR BLOCKS */}
      {activeTab === 'nginx' && (
        <div className="space-y-4">
          {/* Always-visible Nginx Directory Setting & Auto-Detect Bar */}
          <div className="panel p-3.5 space-y-2.5">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                handleSaveNginxDir();
              }}
              className="flex flex-wrap items-center gap-2"
            >
              <span className="text-[12.5px] font-medium text-[var(--mut)] flex items-center gap-1.5 shrink-0">
                <Icon name="folder" className="w-3.5 h-3.5" />
                {t('hostDetail.nginx.dirLabel')}
              </span>
              <input
                className="field mono flex-1 min-w-[220px]"
                style={{ height: 32 }}
                value={nginxDirInput}
                onChange={(e) => setNginxDirInput(e.target.value)}
                placeholder={t('hostDetail.nginx.dirPlaceholder')}
              />
              <button
                type="button"
                onClick={() => setNginxPickerOpen(true)}
                className="btn btn-secondary btn-sm"
                title={t('hostDetail.nginx.browseTitle')}
              >
                <Icon name="folder" className="w-3.5 h-3.5" />
                <span>{t('hostDetail.nginx.browse')}</span>
              </button>
              <button type="submit" className="btn btn-primary btn-sm">
                {t('hostDetail.nginx.saveAndLoad')}
              </button>
              <button
                type="button"
                disabled={detectingNginx}
                onClick={handleDetectNginxDirs}
                className="btn btn-secondary btn-sm"
              >
                <Icon name="sparkles" className="w-3.5 h-3.5" />
                <span>{detectingNginx ? t('hostDetail.nginx.detecting') : t('hostDetail.nginx.autoDetect')}</span>
              </button>
            </form>
            {detectedNginxDirs.length > 0 && (
              <div className="flex flex-wrap items-center gap-1.5 pt-1">
                <span className="text-[12px] text-[var(--mut)]">{t('hostDetail.nginx.detectedPaths')}</span>
                {detectedNginxDirs.map((p) => (
                  <button
                    key={p}
                    type="button"
                    onClick={() => handleSaveNginxDir(p)}
                    className={`chipbtn ${host.nginxDir === p ? 'on' : ''}`}
                    style={{ height: 26, fontSize: 12 }}
                  >
                    <span className="mono">{p}</span>
                  </button>
                ))}
              </div>
            )}
          </div>

          <NginxEditorPanel
            nginxList={nginxList}
            activeConfPath={activeConfPath}
            doc={nginxDoc}
            mode={nginxMode}
            rawPreview={nginxRawPreview}
            banner={nginxBanner}
            loading={loadingNginx}
            saving={savingNginx}
            nginxDir={host.nginxDir}
            onSelectConf={(p) => {
              setActiveConfPath(p);
              loadNginxDoc(p);
            }}
            onSwitchMode={switchNginxMode}
            onChangeDoc={setNginxDoc}
            onChangeRaw={setNginxRawPreview}
            onTest={handleTestNginx}
            onSaveAndReload={handleRequestSaveNginx}
            onPin={(p, domain) => onQuickPin('nginx', p, domain, host.nginxDir)}
          />
          {nginxDiff && nginxDoc && (
            <ConfigDiffConfirmModal
              hostLabel={`${host.name} (${host.host})`}
              filePath={nginxDoc.path}
              oldText={nginxDiff.oldText}
              newText={nginxDiff.newText}
              writeCommandPreview={`cp -p '${nginxDoc.path}' '/tmp/.sshpanel_nginx.bak' && write '${nginxDoc.path}' && nginx -t`}
              reloadCapability={{
                supported: true,
                serviceName: `Nginx (${nginxDoc.domain || nginxDoc.name})`,
                serviceKind: 'nginx',
                restartCmd: 'nginx -t && nginx -s reload',
              }}
              saveOnlyLabel={t('hostDetail.nginx.saveOnlyLabel')}
              saveAndRestartLabel={t('hostDetail.nginx.saveAndReloadLabel')}
              busy={savingNginx}
              onClose={() => setNginxDiff(null)}
              onConfirm={({ doRestart }) => executeSaveNginx(doRestart)}
            />
          )}
          {nginxPickerOpen && (
            <RemoteFilePickerModal
              hostId={host.id}
              hostName={host.name}
              bookmarks={host.bookmarks}
              initialPath={nginxDirInput || '/etc/nginx'}
              mode="both"
              title={t('hostDetail.nginx.pickerTitle')}
              onClose={() => setNginxPickerOpen(false)}
              onSelect={(p) => {
                setNginxPickerOpen(false);
                handleSaveNginxDir(p);
              }}
            />
          )}
        </div>
      )}

      {/* TAB 3: SYSTEMD */}
      {activeTab === 'systemd' && (
        <div className="panel overflow-hidden">
          <div className="px-5 py-3.5 flex flex-wrap items-center gap-3 border-b hair">
            <div className="relative w-60">
              <span className="absolute left-3 top-1/2 -translate-y-1/2 text-[var(--mut)]">
                <Icon name="search" className="w-3.5 h-3.5" />
              </span>
              <input
                className="field"
                style={{ paddingLeft: 32, height: 32 }}
                placeholder={t('hostDetail.systemd.searchPlaceholder')}
                value={sdQuery}
                onChange={(e) => setSdQuery(e.target.value)}
              />
            </div>
            <div className="seg">
              {(
                [
                  ['all', t('hostDetail.systemd.filterAll')],
                  ['active', t('hostDetail.systemd.filterActive')],
                  ['failed', t('hostDetail.systemd.filterFailed')],
                  ['inactive', t('hostDetail.systemd.filterInactive')],
                ] as const
              ).map(([k, lb]) => (
                <button
                  key={k}
                  className={sdFilter === k ? 'on' : ''}
                  onClick={() => setSdFilter(k)}
                >
                  {lb}
                </button>
              ))}
            </div>
            <button
              onClick={loadSystemd}
              className="btn btn-ghost btn-sm ml-auto"
              title={t('common.refresh')}
            >
              <Icon name="refresh" className="w-3.5 h-3.5" />
            </button>
          </div>
          <div className="divide">
            {loadingSystemd ? (
              <div className="py-14 text-center text-[13px] text-[var(--mut)]">{t('common.loading')}</div>
            ) : filteredUnits.length === 0 ? (
              <div className="py-14 text-center text-[13px] text-[var(--mut)]">{t('hostDetail.systemd.noMatch')}</div>
            ) : (
              filteredUnits.slice(0, 80).map((u) => {
                const dk =
                  u.activeState === 'active'
                    ? 'ok'
                    : u.activeState === 'failed'
                    ? 'err'
                    : 'off';
                return (
                  <div key={u.name} className="group row-hover flex items-center gap-4 px-5 py-3.5">
                    <span className={`dot dot-${dk} ${dk === 'ok' ? 'dot-still' : ''}`} />
                    <div className="flex-1 min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-[13.5px] font-medium mono truncate">{u.name}</span>
                        {u.activeState === 'failed' && <span className="pill pill-err">{t('hostDetail.systemd.failedPill')}</span>}
                        {u.enabled && <span className="pill">{t('hostDetail.systemd.enabledPill')}</span>}
                      </div>
                      <div className="text-[12.5px] text-[var(--mut)] truncate mt-0.5">
                        {u.description || u.subState}
                      </div>
                    </div>
                    <div className="flex items-center gap-0.5">
                      <div className="reveal flex items-center">
                        <button
                          onClick={async () => {
                            try {
                              const blks = await api.getSystemdUnitBlocks(host.id, u.name);
                              onOpenSystemdBlocks(u.name, blks);
                            } catch (e: any) {
                              onToast(errorText(e), 'error');
                            }
                          }}
                          className="btn btn-ghost btn-sm btn-icon"
                          title={t('hostDetail.systemd.viewBlocks')}
                        >
                          <Icon name="blocks" className="w-3.5 h-3.5" />
                        </button>
                        <button
                          onClick={async () => {
                            const fetchLog = (lines: number) => api.tailSystemdLog(host.id, u.name, lines);
                            const openLog = async () => {
                              try {
                                const log = await fetchLog(120);
                                onOpenLogModal(t('hostDetail.logTitle', { name: u.name }), log, fetchLog);
                              } catch (e: any) {
                                if (isSudoRequiredError(e)) {
                                  onNeedSudo(t('hostDetail.systemd.sudoViewLog', { name: u.name }), openLog);
                                  return;
                                }
                                onToast(errorText(e), 'error');
                              }
                            };
                            await openLog();
                          }}
                          className="btn btn-ghost btn-sm btn-icon"
                          title={t('hostDetail.svc.logs')}
                        >
                          <Icon name="list" className="w-3.5 h-3.5" />
                        </button>
                        <button
                          onClick={() =>
                            onQuickPin('systemd', u.name, u.name, '/etc/systemd/system')
                          }
                          className="btn btn-ghost btn-sm btn-icon"
                          title={t('hostDetail.svc.pin')}
                        >
                          <Icon name="star" className="w-3.5 h-3.5" />
                        </button>
                        {u.activeState === 'active' && (
                          <button
                            onClick={() =>
                              onRequestConfirm({
                                title: t('hostDetail.systemd.stopTitle', { name: u.name }),
                                description: t('hostDetail.systemd.stopDesc'),
                                risk: 'danger',
                                hostLabel: `${host.name} (${host.host})`,
                                targetLabel: u.name,
                                commandPreview: `systemctl stop ${u.name}`,
                                confirmLabel: t('hostDetail.svc.stopConfirm'),
                                onConfirm: async () => {
                                  const run = async () => {
                                    try {
                                      await api.controlSystemd(host.id, u.name, 'stop');
                                      onToast(t('hostDetail.svc.stopped', { name: u.name }));
                                      loadSystemd();
                                    } catch (e: any) {
                                      if (isSudoRequiredError(e)) {
                                        onNeedSudo(t('hostDetail.systemd.sudoStop', { name: u.name }), run);
                                        return;
                                      }
                                      onToast(t('hostDetail.svc.stopFailed', { err: errorText(e) }), 'error');
                                    }
                                  };
                                  await run();
                                },
                              })
                            }
                            className="btn btn-danger btn-sm btn-icon"
                            title={t('common.stop')}
                          >
                            <Icon name="stop" className="w-3.5 h-3.5" />
                          </button>
                        )}
                      </div>
                      {u.activeState === 'active' ? (
                        <button
                          onClick={() =>
                            onRequestConfirm({
                              title: t('hostDetail.systemd.restartTitle', { name: u.name }),
                              description: t('hostDetail.systemd.restartDesc'),
                              risk: 'warning',
                              hostLabel: `${host.name} (${host.host})`,
                              targetLabel: u.name,
                              commandPreview: `systemctl restart ${u.name}`,
                              confirmLabel: t('hostDetail.svc.restartConfirm'),
                              onConfirm: async () => {
                                const run = async () => {
                                  try {
                                    await api.controlSystemd(host.id, u.name, 'restart');
                                    onToast(t('hostDetail.svc.restarted', { name: u.name }));
                                    loadSystemd();
                                  } catch (e: any) {
                                    if (isSudoRequiredError(e)) {
                                      onNeedSudo(t('hostDetail.systemd.sudoRestart', { name: u.name }), run);
                                      return;
                                    }
                                    onToast(t('hostDetail.svc.restartFailed', { err: errorText(e) }), 'error');
                                  }
                                };
                                await run();
                              },
                            })
                          }
                          className="btn btn-secondary btn-sm"
                        >
                          <Icon name="refresh" className="w-3.5 h-3.5" />
                          <span>{t('common.restart')}</span>
                        </button>
                      ) : (
                        <button
                          onClick={() =>
                            onRequestConfirm({
                              title: t('hostDetail.systemd.startTitle', { name: u.name }),
                              description: t('hostDetail.systemd.startDesc'),
                              risk: 'warning',
                              hostLabel: `${host.name} (${host.host})`,
                              targetLabel: u.name,
                              commandPreview: `systemctl start ${u.name}`,
                              confirmLabel: t('hostDetail.svc.startConfirm'),
                              onConfirm: async () => {
                                const run = async () => {
                                  try {
                                    await api.controlSystemd(host.id, u.name, 'start');
                                    onToast(t('hostDetail.svc.started', { name: u.name }));
                                    loadSystemd();
                                  } catch (e: any) {
                                    if (isSudoRequiredError(e)) {
                                      onNeedSudo(t('hostDetail.systemd.sudoStart', { name: u.name }), run);
                                      return;
                                    }
                                    onToast(t('hostDetail.svc.startFailed', { err: errorText(e) }), 'error');
                                  }
                                };
                                await run();
                              },
                            })
                          }
                          className="btn btn-primary btn-sm"
                        >
                          <Icon name="play" className="w-3.5 h-3.5" />
                          <span>{t('common.start')}</span>
                        </button>
                      )}
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </div>
      )}

      {/* TAB 4: PM2 */}
      {activeTab === 'pm2' && (
        loadingPm2 ? (
          <div className="panel p-12 text-center text-[13px] text-[var(--mut)]">{t('hostDetail.pm2.loading')}</div>
        ) : pm2List.length === 0 ? (
          <div className="panel p-12 text-center">
            <div className="mx-auto w-fit"><Tile icon="zap" hue="#94a3b8" /></div>
            <div className="mt-4 text-[15px] font-semibold">{t('hostDetail.pm2.emptyTitle')}</div>
            <div className="mt-1 text-[13px] text-[var(--mut)]">{t('hostDetail.pm2.emptyDesc')}</div>
          </div>
        ) : (
          <div className="panel overflow-hidden divide">
            {pm2List.map((p) => (
              <div key={p.id + p.name} className="group row-hover flex items-center gap-4 px-5 py-4">
                <Tile icon="zap" hue={p.status === 'online' ? '#6366f1' : '#94a3b8'} sm />
                <div className="flex-1 min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-[14px] font-medium">{p.name}</span>
                    <span className={`pill ${p.status === 'online' ? 'pill-ok' : ''}`}>
                      {p.status === 'online' ? t('hostDetail.pm2.online') : p.status}
                    </span>
                  </div>
                  <div className="mono text-[12px] text-[var(--mut)] truncate mt-0.5">{p.cwd}</div>
                </div>
                <div className="hidden md:grid grid-cols-2 gap-5 w-56">
                  <div>
                    <div className="flex justify-between text-[12px] mb-1.5">
                      <span className="text-[var(--mut)]">CPU</span>
                      <span className="num">{p.cpu}%</span>
                    </div>
                    <div className="bar">
                      <i style={{ width: `${Math.min(100, p.cpu * 10)}%` }} />
                    </div>
                  </div>
                  <div>
                    <div className="flex justify-between text-[12px] mb-1.5">
                      <span className="text-[var(--mut)]">{t('hostDetail.metric.memory')}</span>
                      <span className="num">{p.memMb} MB</span>
                    </div>
                    <div className="bar">
                      <i style={{ width: `${Math.min(100, p.memMb / 2)}%` }} />
                    </div>
                  </div>
                </div>
                <div className="hidden lg:block text-right text-[12px] text-[var(--mut)] w-20">
                  <div>{p.uptime}</div>
                  <div>{t('hostDetail.pm2.restarts', { n: p.restarts })}</div>
                </div>
                <div className="flex items-center gap-0.5">
                  <div className="reveal flex items-center">
                    <button
                      onClick={async () => {
                        const fetchLog = (lines: number) => api.tailPm2Log(host.id, p.name, lines);
                        try {
                          const log = await fetchLog(120);
                          onOpenLogModal(t('hostDetail.logTitle', { name: p.name }), log, fetchLog);
                        } catch (e: any) {
                          onToast(errorText(e), 'error');
                        }
                      }}
                      className="btn btn-ghost btn-sm btn-icon"
                      title={t('hostDetail.svc.logs')}
                    >
                      <Icon name="list" className="w-3.5 h-3.5" />
                    </button>
                    <button
                      onClick={() => onQuickPin('pm2', p.name, p.name, p.cwd)}
                      className="btn btn-ghost btn-sm btn-icon"
                      title={t('hostDetail.svc.pin')}
                    >
                      <Icon name="star" className="w-3.5 h-3.5" />
                    </button>
                    {p.status === 'online' && (
                      <button
                        onClick={() =>
                          onRequestConfirm({
                            title: t('hostDetail.pm2.stopTitle', { name: p.name }),
                            description: t('hostDetail.pm2.stopDesc'),
                            risk: 'danger',
                            hostLabel: `${host.name} (${host.host})`,
                            targetLabel: p.name,
                            commandPreview: `pm2 stop ${p.name}`,
                            confirmLabel: t('hostDetail.svc.stopConfirm'),
                            onConfirm: async () => {
                              try {
                                await api.controlPm2(host.id, p.name, 'stop');
                                onToast(t('hostDetail.svc.stopped', { name: p.name }));
                                loadPm2();
                              } catch (e: any) {
                                onToast(t('hostDetail.svc.stopFailed', { err: errorText(e) }), 'error');
                              }
                            },
                          })
                        }
                        className="btn btn-danger btn-sm btn-icon"
                        title={t('common.stop')}
                      >
                        <Icon name="stop" className="w-3.5 h-3.5" />
                      </button>
                    )}
                  </div>
                  {p.status === 'online' ? (
                    <button
                      onClick={() =>
                        onRequestConfirm({
                          title: t('hostDetail.pm2.reloadTitle', { name: p.name }),
                          description: t('hostDetail.pm2.reloadDesc'),
                          risk: 'warning',
                          hostLabel: `${host.name} (${host.host})`,
                          targetLabel: p.name,
                          commandPreview: `pm2 reload ${p.name}`,
                          confirmLabel: t('hostDetail.pm2.reloadConfirm'),
                          onConfirm: async () => {
                            try {
                              await api.controlPm2(host.id, p.name, 'reload');
                              onToast(t('hostDetail.pm2.reloaded', { name: p.name }));
                              loadPm2();
                            } catch (e: any) {
                              onToast(t('hostDetail.pm2.reloadFailed', { err: errorText(e) }), 'error');
                            }
                          },
                        })
                      }
                      className="btn btn-secondary btn-sm"
                    >
                      <Icon name="refresh" className="w-3.5 h-3.5" />
                      <span>{t('hostDetail.pm2.reload')}</span>
                    </button>
                  ) : (
                    <button
                      onClick={() =>
                        onRequestConfirm({
                          title: t('hostDetail.pm2.startTitle', { name: p.name }),
                          description: t('hostDetail.pm2.startDesc'),
                          risk: 'warning',
                          hostLabel: `${host.name} (${host.host})`,
                          targetLabel: p.name,
                          commandPreview: `pm2 start ${p.name}`,
                          confirmLabel: t('hostDetail.svc.startConfirm'),
                          onConfirm: async () => {
                            try {
                              await api.controlPm2(host.id, p.name, 'start');
                              onToast(t('hostDetail.svc.started', { name: p.name }));
                              loadPm2();
                            } catch (e: any) {
                              onToast(t('hostDetail.svc.startFailed', { err: errorText(e) }), 'error');
                            }
                          },
                        })
                      }
                      className="btn btn-primary btn-sm"
                    >
                      <Icon name="play" className="w-3.5 h-3.5" />
                      <span>{t('common.start')}</span>
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )
      )}

      {/* TAB 5: GIT REPOSITORIES */}
      {activeTab === 'git' && (
        <div className="space-y-4">
          <div className="flex items-center justify-between">
            <span className="text-[12.5px] text-[var(--mut)]">
              {t('hostDetail.git.intro')}
            </span>
            <button onClick={onOpenGitCreds} className="btn btn-secondary btn-sm">
              <Icon name="key" className="w-3.5 h-3.5" />
              <span>{t('hostDetail.git.manageCreds', { n: gitCreds.length })}</span>
            </button>
          </div>

          {loadingGit ? (
            <div className="panel p-12 text-center text-[13px] text-[var(--mut)]">{t('common.loading')}</div>
          ) : gitBindings.length === 0 ? (
            <div className="panel p-12 text-center">
              <div className="mx-auto w-fit"><Tile icon="git" hue="#f97316" /></div>
              <div className="mt-4 text-[15px] font-semibold">{t('hostDetail.git.emptyTitle')}</div>
              <div className="mt-1 text-[13px] text-[var(--mut)]">
                {t('hostDetail.git.emptyDesc')}
              </div>
            </div>
          ) : (
            gitBindings.map((b) => {
              const st = gitStatuses[b.id];
              const steps = gitPullSteps[b.id];
              const isPulling = pullingRepo === b.id;
              const authOptions = [
                ...gitCreds.map((c) => ({
                  id: c.id,
                  icon: c.kind === 'ssh_key' ? 'key' : 'shield',
                  title: c.label,
                  desc: c.kind === 'ssh_key' ? t('hostDetail.git.authKeyDesc') : t('hostDetail.git.authTokenDesc'),
                })),
                {
                  id: 'server_local',
                  icon: 'server',
                  title: t('hostDetail.git.authServer'),
                  desc: t('hostDetail.git.authServerDesc'),
                },
              ];

              return (
                <div key={b.id} className="panel p-5 space-y-5">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="flex items-center gap-3 min-w-0">
                      <Tile icon="git" hue="#f97316" />
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <span className="text-[15px] font-semibold tracking-tight">{b.name}</span>
                          {st ? (
                            st.behind > 0 ? (
                              <span className="pill pill-warn">{t('hostDetail.git.behind', { n: st.behind })}</span>
                            ) : (
                              <span className="pill pill-ok">{t('hostDetail.git.upToDate')}</span>
                            )
                          ) : (
                            <span className="pill">{t('hostDetail.git.checking')}</span>
                          )}
                        </div>
                        <div className="mono text-[12px] text-[var(--mut)] truncate mt-0.5">
                          {b.path} {st?.remote ? ` ←  ${st.remote}` : ''}
                        </div>
                      </div>
                    </div>

                    <div className="flex items-center gap-2">
                      {(() => {
                        const selectedBranch = b.branch || st?.branch || 'main';
                        const branchList = Array.from(
                          new Set([
                            ...(st?.branches?.length ? st.branches : []),
                            selectedBranch,
                          ].filter(Boolean)),
                        );
                        return (
                          <select
                            className="field mono"
                            style={{ height: 32, width: 'auto' }}
                            value={selectedBranch}
                            onChange={(e) => updateGitBindingField(b, { branch: e.target.value })}
                          >
                            {branchList.map((br) => (
                              <option key={br} value={br}>
                                {br}
                              </option>
                            ))}
                          </select>
                        );
                      })()}
                      <button
                        onClick={() => onQuickPin('git', b.id, b.name, b.path)}
                        className="btn btn-ghost btn-icon"
                        title={t('hostDetail.svc.pin')}
                      >
                        <Icon name="star" className="w-4 h-4" />
                      </button>
                      <button
                        onClick={() => onOpenTerminal(host.id, b.path)}
                        className="btn btn-secondary btn-icon"
                        title={t('hostDetail.git.openTerminal')}
                      >
                        <Icon name="terminal" className="w-4 h-4" />
                      </button>
                      <button
                        onClick={() =>
                          onRequestConfirm({
                            title: t('hostDetail.git.unbindTitle', { name: b.name }),
                            description: t('hostDetail.git.unbindDesc'),
                            risk: 'warning',
                            hostLabel: `${host.name} (${host.host})`,
                            targetLabel: b.path,
                            confirmLabel: t('hostDetail.git.unbindConfirm'),
                            onConfirm: async () => {
                              await api.deleteGitRepo(b.id);
                              setGitBindings((prev) => prev.filter((x) => x.id !== b.id));
                              onToast(t('hostDetail.git.unbound', { name: b.name }));
                            },
                          })
                        }
                        className="btn btn-ghost btn-icon text-[#ef4444]"
                        title={t('hostDetail.git.unbind')}
                      >
                        <Icon name="trash" className="w-4 h-4" />
                      </button>
                    </div>
                  </div>

                  {/* Pull Auth Cards */}
                  <div>
                    <div className="text-[12px] font-medium text-[var(--mut)] mb-2">{t('hostDetail.git.authMode')}</div>
                    <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                      {authOptions.map((a) => (
                        <button
                          key={a.id}
                          onClick={() => updateGitBindingField(b, { authMode: a.id })}
                          className={`opt ${b.authMode === a.id ? 'on' : ''}`}
                        >
                          <div className="flex items-center gap-2.5">
                            <Tile
                              icon={a.icon}
                              hue={b.authMode === a.id ? '#7c6cff' : '#94a3b8'}
                              sm
                            />
                            <div className="min-w-0">
                              <div className="text-[13px] font-medium truncate">{a.title}</div>
                              <div className="text-[12px] text-[var(--mut)] truncate">{a.desc}</div>
                            </div>
                          </div>
                        </button>
                      ))}
                    </div>
                  </div>

                  {/* Strategy + Pull Action */}
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="flex items-center gap-3">
                      <span className="text-[12px] font-medium text-[var(--mut)]">{t('hostDetail.git.strategy')}</span>
                      <div className="seg">
                        {(
                          [
                            ['ff-only', t('hostDetail.git.strategyFf')],
                            ['rebase', t('hostDetail.git.strategyRebase')],
                            ['reset', t('hostDetail.git.strategyReset')],
                          ] as const
                        ).map(([k, lb]) => (
                          <button
                            key={k}
                            className={b.pullStrategy === k ? 'on' : ''}
                            onClick={() => updateGitBindingField(b, { pullStrategy: k })}
                          >
                            {lb}
                          </button>
                        ))}
                      </div>
                    </div>
                    <div className="flex items-center gap-2">
                      {b.postPullCmd && (
                        <button
                          disabled={isPulling}
                          onClick={() => handlePullGit(b, true)}
                          className="btn btn-secondary"
                        >
                          <Icon name="refresh" className="w-4 h-4" />
                          <span>{t('hostDetail.git.pullAndRestart', { name: b.linkedService || t('hostDetail.git.linkedService') })}</span>
                        </button>
                      )}
                      <button
                        disabled={isPulling}
                        onClick={() => handlePullGit(b, false)}
                        className="btn btn-primary"
                      >
                        <Icon name="download" className="w-4 h-4" />
                        <span>{isPulling ? t('hostDetail.git.pulling') : t('hostDetail.git.pull')}</span>
                      </button>
                    </div>
                  </div>

                  {/* Pull Steps Timeline */}
                  {steps && steps.length > 0 && (
                    <div className="rounded-[14px] bg-[var(--s1)] border hair p-4 space-y-3 fade-in">
                      {steps.map((s) => (
                        <div key={s.index} className="flex gap-3">
                          <span
                            className={`mt-0.5 w-5 h-5 rounded-full grid place-items-center shrink-0 ${
                              s.status === 'ok' ? 'bn-ok' : 'bn-err'
                            }`}
                          >
                            <Icon name={s.status === 'ok' ? 'check' : 'x'} className="w-3 h-3" />
                          </span>
                          <div className="min-w-0">
                            <div className="text-[13px] font-medium">{s.title}</div>
                            <div className="mono text-[12px] text-[var(--mut)] break-all">
                              {s.errorInfo ? payloadText(s.errorInfo) : s.detail}
                            </div>
                          </div>
                        </div>
                      ))}
                    </div>
                  )}

                  {/* Recent Commits */}
                  {st && st.commits.length > 0 && (
                    <div>
                      <div className="text-[12px] font-medium text-[var(--mut)] mb-2">{t('hostDetail.git.recentCommits')}</div>
                      <div className="divide rounded-[14px] border hair">
                        {st.commits.map((c) => (
                          <div
                            key={c.hash}
                            className="flex items-center gap-3 px-4 h-11 text-[13px]"
                          >
                            <span className="mono text-[12px] px-1.5 py-0.5 rounded-md bg-[var(--s2)] text-[var(--mut)]">
                              {c.hash}
                            </span>
                            <span className="flex-1 truncate">{c.msg}</span>
                            <span className="text-[12px] text-[var(--mut)] shrink-0">{c.time}</span>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              );
            })
          )}

          <button
            onClick={onOpenBindGit}
            className="add-dashed w-full justify-center h-11"
          >
            <Icon name="plus" className="w-3.5 h-3.5" />
            {t('hostDetail.git.bindDir')}
          </button>
        </div>
      )}

      {/* TAB 6: DATABASES (MySQL / Redis / PostgreSQL / MongoDB) */}
      {activeTab === 'database' && (
        <DatabaseTab host={host} onRequestConfirm={onRequestConfirm} onToast={onToast} />
      )}

      {/* TAB: LOCAL PERFORMANCE MONITOR */}
      {activeTab === 'monitor' && host.isLocal && (
        <LocalMonitorTab
          onLiveSnapshot={(snap) => {
            setLocalLive(snap);
            setLocalCpuHist((prev) => [...prev.slice(-24), Math.round(snap.cpu.totalPct)]);
          }}
          onRequestConfirm={onRequestConfirm}
          onToast={onToast}
        />
      )}

      {/* TAB: WINDOWS WSL 2 & SERVICES */}
      {activeTab === 'windows' && (isWindows || isLocalWindows) && (
        <WindowsDevTab
          host={host}
          onOpenExecTerminal={onOpenExecTerminal}
          onToast={onToast}
          onRequestConfirm={onRequestConfirm}
        />
      )}

      {/* TAB 7: CONTAINERS (Docker / Docker Compose) */}
      {activeTab === 'containers' && (
        <ContainersTab
          host={host}
          onQuickPin={onQuickPin}
          onOpenStreamLog={onOpenStreamLog}
          onOpenExecTerminal={onOpenExecTerminal}
          onNeedSudo={onNeedSudo}
          onRequestConfirm={onRequestConfirm}
          onToast={onToast}
        />
      )}

      {/* TAB 8: SYSTEM TOOLS (Crontab / Firewall / Supervisor / Caddy) */}
      {activeTab === 'systools' && (
        <SysToolsTab
          host={host}
          onQuickPin={onQuickPin}
          onOpenStreamLog={onOpenStreamLog}
          onOpenLogText={(title, content) => onOpenLogModal(title, content)}
          onOpenFileEditor={(hid, p, content) => onOpenFileEditor(hid, p, content)}
          onNeedSudo={onNeedSudo}
          onRequestConfirm={onRequestConfirm}
          onToast={onToast}
        />
      )}

      {/* TAB 9: WORKBENCH SERVICES ON THIS HOST (same cards as the services page) */}
      {activeTab === 'services' && (
        <div className="@container space-y-3">
          {services.length > 0 ? (
            <ServiceGrid>
              {services.map((item) => (
                <ServiceCard
                  key={item.id}
                  item={item}
                  host={host}
                  live={wbStatusMap[item.id]}
                  actions={serviceActions}
                />
              ))}
            </ServiceGrid>
          ) : (
            <div className="panel p-10 text-center">
              <div className="text-[14px] font-semibold">{t('hostDetail.services.emptyTitle')}</div>
              <div className="mt-1 text-[13px] text-[var(--mut)]">{t('hostDetail.services.emptyDesc')}</div>
              <button onClick={onAddService} className="btn btn-primary btn-sm mt-4">
                <Icon name="plus" className="w-3.5 h-3.5" />
                <span>{t('hostDetail.services.add')}</span>
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
};
