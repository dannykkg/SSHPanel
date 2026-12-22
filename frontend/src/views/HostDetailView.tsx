import React, { useEffect, useRef, useState } from 'react';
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
  onToast: (msg: string) => void;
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

const LatencySparkline: React.FC<{ points: number[] }> = ({ points }) => {
  const arr = points.length >= 2 ? points : [18, 16, 17, 15, 16];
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
  const [latencyHist, setLatencyHist] = useState<number[]>([]);
  const [localLive, setLocalLive] = useState<LocalMonitorSnapshot | null>(null);
  const [localCpuHist, setLocalCpuHist] = useState<number[]>([]);

  const isWindows =
    !host.isLocal &&
    (host.osFamily === 'windows' ||
      (!host.osFamily && (host.osName || '').toLowerCase().includes('windows')));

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
      onToast(`读取目录失败：${err?.message || err}`);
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
      onToast(`读取 Nginx 目录失败：${err?.message || err}`);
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
      onToast(`已设置 Nginx 目录为 ${updated.nginxDir}`);
      await loadNginxList(updated.nginxDir);
    } catch (err: any) {
      onToast(`保存目录失败：${err?.message || err}`);
    }
  };

  const handleDetectNginxDirs = async () => {
    setDetectingNginx(true);
    try {
      const dirs = await api.detectNginxDirs(host.id);
      setDetectedNginxDirs(dirs || []);
      if (!dirs || dirs.length === 0) {
        onToast('未自动探测到非空 Nginx 目录，请手动输入路径');
      } else {
        onToast(`探测到 ${dirs.length} 个候选 Nginx 配置路径`);
      }
    } catch (err: any) {
      onToast(`探测失败：${err?.message || err}`);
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
        onNeedSudo('读取 Nginx 配置', () => loadNginxDoc(filePath));
        return;
      }
      onToast(`解析配置失败：${err?.message || err}`);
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
      onToast(`加载 Systemd 失败：${err?.message || err}`);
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
      onToast(`加载 PM2 失败：${err?.message || err}`);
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
        onOpenLogModal(`${entry.name} 日志`, tail, fetchTail, fetchRange);
      } catch (err: any) {
        onToast(String(err?.message || err));
      }
      return;
    }
    if (entry.size > 2 * 1024 * 1024) {
      onToast('文件超过 2 MB，已自动加载末尾 500 行只读查看');
      try {
        const tail = await api.tailFile(host.id, entry.path, 500);
        onOpenFileEditor(host.id, entry.path, tail, true);
      } catch (terr: any) {
        onToast(String(terr?.message || terr));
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
        onToast(`已上传 ${cnt} 个文件`);
        loadFiles(cwd);
      }
    } catch (err: any) {
      const msg = String(err?.message || err);
      if (msg.includes('TRANSFER_CANCELED')) {
        onToast('已取消上传');
        loadFiles(cwd);
      } else {
        onToast(`上传失败：${msg}`);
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
      if (dst) onToast(`已保存到 ${dst}`);
    } catch (err: any) {
      const msg = String(err?.message || err);
      if (msg.includes('TRANSFER_CANCELED')) {
        onToast('已取消下载');
      } else {
        onToast(`下载失败：${msg}`);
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
            ? `已下载 ${res.fileCount} 个文件（${res.dirCount} 个文件夹）到 ${res.destDir}`
            : `已下载 ${res.fileCount} 个文件到 ${res.destDir}`;
        onToast(summary);
        if (clearAfter) {
          setSelectedPaths(new Set());
          setLastSelectedIdx(null);
        }
      }
    } catch (err: any) {
      const msg = String(err?.message || err);
      if (msg.includes('TRANSFER_CANCELED')) {
        onToast('已取消下载');
      } else {
        onToast(`下载失败：${msg}`);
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
      title: `确认删除${entry.isDir ? '目录' : '文件'}「${entry.name}」？`,
      description: entry.isDir
        ? '该操作将递归强制删除此目录及其所有子文件，删除后无法恢复！'
        : '删除远程文件后无法恢复，请确认路径无误。',
      risk: 'danger',
      hostLabel: `${host.name} (${host.host})`,
      targetLabel: entry.path,
      commandPreview: cmdPreview,
      confirmLabel: entry.isDir ? '确认删除目录' : '确认删除文件',
      onConfirm: async () => {
        try {
          await api.deletePath(host.id, entry.path);
          onToast(`已删除 ${entry.name}`);
          loadFiles(cwd);
        } catch (err: any) {
          onToast(`删除失败：${err?.message || err}`);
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
        onToast(`生成源码预览失败：${err?.message || err}`);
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
            parsed.fallbackReason ||
              '源码存在未闭合大括号或语法异常，无法切回模块视图，请先修正语法或直接保存源码',
          );
          return;
        }
        setNginxDoc({ ...parsed, raw: nginxDoc.raw });
        setNginxMode('blocks');
      } catch (err: any) {
        onToast(`解析源码失败，请修正后再切换：${err?.message || err}`);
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
        onToast(`生成 Nginx 预览失败：${err?.message || err}`);
        return;
      }
    }
    if (nextText === nginxDoc.raw) {
      onToast('Nginx 配置未发生变化');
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
        onToast(res.reloaded ? '校验通过，已平滑重载 Nginx' : '校验通过，配置已保存');
      } else if (res.rolledBack) {
        setNginxDiff(null);
        onToast('语法检查未通过，已自动回滚线上原配置');
      }
    } catch (err: any) {
      if (isSudoRequiredError(err)) {
        onNeedSudo('保存并重载 Nginx 配置', () => executeSaveNginx(doReload));
        return;
      }
      onToast(`保存失败：${err?.message || err}`);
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
        onNeedSudo('执行 nginx -t 校验', handleTestNginx);
        return;
      }
      onToast(`测试失败：${err?.message || err}`);
    }
  };

  // Git actions (with confirmation)
  const handlePullGit = (binding: GitRepoBinding, withRestart: boolean) => {
    const st = gitStatuses[binding.id];
    const branch = binding.branch || st?.branch || 'main';
    const strategy = binding.pullStrategy || 'ff-only';
    const isReset = strategy === 'reset';

    onRequestConfirm({
      title: withRestart ? `确认拉取并重启「${binding.name}」？` : `确认拉取代码「${binding.name}」？`,
      description: isReset
        ? '当前合并策略为「强制对齐 (reset --hard)」，将丢弃服务器上未提交的本地改动！'
        : withRestart
        ? '将拉取远端最新代码并执行关联的重启/构建命令。'
        : '将从远端仓库拉取最新提交到服务器目录。',
      risk: isReset ? 'danger' : 'warning',
      hostLabel: `${host.name} (${host.host})`,
      targetLabel: `${binding.path} (${branch})`,
      commandPreview: withRestart && binding.postPullCmd
        ? `git pull (${strategy}, branch=${branch}) && ${binding.postPullCmd}`
        : `git pull (${strategy}, branch=${branch})`,
      confirmLabel: withRestart ? '确认拉取并重启' : '确认拉取',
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
          onToast(withRestart ? `已拉取并重启 ${binding.linkedService}` : `${binding.name} 拉取成功`);
          const nextSt = await api.inspectGitRepo(binding.id);
          setGitStatuses((prev) => ({ ...prev, [binding.id]: nextSt }));
        } catch (err: any) {
          onToast(`拉取失败：${err?.message || err}`);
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

  const physName = netStatus?.physIface || '物理网卡';
  const online = metrics?.online ?? false;
  const baseTabs: [HostTab, string, string][] = host.isLocal
    ? [
        ['database', 'db', '数据库'],
        ['monitor', 'activity', '性能监控'],
        ['containers', 'box', '容器'],
        ['pm2', 'zap', 'PM2'],
        ['nginx', 'globe', 'Nginx'],
        ['git', 'git', '代码仓库'],
        ['systools', 'shield', '系统工具'],
      ]
    : isWindows
      ? [
          ['files', 'folder', '文件'],
          ['windows', 'cpu', 'WSL / 服务'],
          ['git', 'git', '代码仓库'],
          ['containers', 'box', '容器'],
          ['database', 'db', '数据库'],
          ['pm2', 'zap', 'PM2'],
        ]
      : [
          ['files', 'folder', '文件'],
          ['nginx', 'globe', 'Nginx'],
          ['systemd', 'cog', 'Systemd'],
          ['pm2', 'zap', 'PM2'],
          ['git', 'git', '代码仓库'],
          ['database', 'db', '数据库'],
          ['containers', 'box', '容器'],
          ['systools', 'shield', '系统工具'],
        ];
  // 服务 is appended last on every host type; opening a host still lands on its usual default tab.
  const tabs: [HostTab, string, string][] = [...baseTabs, ['services', 'layers', '服务']];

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
                {online ? (host.isLocal ? '本机就绪' : '在线') : metrics ? '离线' : '连接中'}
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
                  <span>免 SSH 本机直连</span>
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
                  <span>{host.authType === 'ssh_key' ? '密钥登录' : '密码登录'}</span>
                </>
              )}
            </div>
          </div>
        </div>

        <div className="flex items-center gap-2">
          {!host.isLocal && (
            <>
              <label
                className="flex items-center gap-2.5 h-8 pl-3 pr-2 rounded-[10px] bg-[var(--s2)] border hair text-[13px] cursor-pointer"
                title="绑定物理网卡直连，绕过 Clash / Surge 虚拟网卡"
              >
                <Icon name="shield" className="w-3.5 h-3.5 text-[var(--mut)]" />
                <span>绕过 TUN</span>
                <input
                  type="checkbox"
                  className="swc"
                  checked={host.bypassTun}
                  onChange={onToggleBypassTun}
                />
              </label>
              <button onClick={onEditHost} className="btn btn-secondary btn-icon" title="编辑主机">
                <Icon name="edit" className="w-4 h-4" />
              </button>
              <button onClick={onDeleteHost} className="btn btn-secondary btn-danger btn-icon" title="删除主机">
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
                    title="直接打开 WSL 2 交互终端（不打断 Windows 桌面）"
                  >
                    <Icon name="code" className="w-4 h-4" />
                    <span>WSL</span>
                  </button>
                  <button
                    onClick={async () => {
                      try {
                        await api.openExternalRDP(host.id);
                        onToast('已拉起外部远程桌面客户端');
                      } catch (err: any) {
                        onToast(String(err?.message || err));
                      }
                    }}
                    className="btn btn-secondary btn-icon"
                    title="外部 RDP 桌面兜底（调用系统 Windows App）"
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
            <span>{host.isLocal ? '本机终端' : isWindows ? 'PowerShell' : '终端'}</span>
          </button>
        </div>
      </section>

      {metrics?.error && !metrics.online && (
        <div className="px-4 py-3 rounded-xl bn-err text-[13px] flex items-center gap-2.5">
          <Icon name="x" className="w-4 h-4" />
          <span className="break-all">{metrics.error}</span>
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
                    ? `${localLive!.system.logicalCores} 核`
                    : `Load ${localLive!.system.load1.toFixed(1)}`
                  : '实时差分',
              ],
              [
                '内存',
                `${memPctVal}%`,
                memPctVal,
                memSub,
              ],
              [
                '磁盘',
                `${diskPctVal}%`,
                diskPctVal,
                diskSub,
              ],
            ].map(([label, val, pct, sub]) => (
              <div
                key={String(label)}
                onClick={host.isLocal ? () => onChangeTab('monitor') : undefined}
                className={`panel p-4 ${host.isLocal ? 'cursor-pointer hover:border-[var(--line-2)] transition-colors' : ''}`}
                title={host.isLocal ? '点击查看本机详细性能监控' : undefined}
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
              title={host.isLocal ? '点击打开性能监控面板' : undefined}
            >
              <div className="text-[12px] text-[var(--mut)]">
                {host.isLocal ? (useLive ? '本机网络 / 趋势' : '连接方式') : '延迟'}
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
                      <span className="text-[20px] font-semibold tracking-tight">本机直连</span>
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
                      {host.bypassTun ? `${physName} 直连` : '系统路由'}
                    </span>
                  </>
                )}
              </div>
              {host.isLocal ? (
                localCpuHist.length >= 2 ? (
                  <LatencySparkline points={localCpuHist} />
                ) : (
                  <div className="mt-3.5 text-[12px] text-[var(--mut)] truncate flex items-center justify-between">
                    <span>点击查看实时性能监控</span>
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
                  <span>算力 {g.utilPct}%</span>
                  <span>{g.tempC}°C</span>
                </div>
              </div>
              <div className="flex items-baseline justify-between text-[12px]">
                <span className="text-[var(--mut)]">显存占用</span>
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
                <div className="px-2 pb-1.5 text-[12px] font-medium text-[var(--mut)]">磁盘分区</div>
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
            <div className="px-2 pb-2 text-[12px] font-medium text-[var(--mut)]">收藏目录</div>
            {(host.bookmarks || [isWindows ? '/C:/' : '/']).map((b) => (
              <button
                key={b}
                onClick={() => setCwd(b)}
                className={`nav ${cwd === b ? 'on' : ''}`}
              >
                <Icon name={b === '/' ? 'server' : 'folder'} className="w-3.5 h-3.5" />
                <span className="mono text-[12.5px] truncate">
                  {b === '/' ? (isWindows ? '此电脑' : '根目录') : b.replace(/\/$/, '').split('/').pop() || b}
                </span>
              </button>
            ))}
          </div>

          <div className="min-w-0">
            <div className="h-12 px-3 flex items-center gap-2 border-b hair">
              <div className="flex items-center min-w-0 overflow-x-auto">
                <button onClick={() => setCwd('/')} className="btn btn-ghost btn-sm">
                  <Icon name="server" className="w-3.5 h-3.5" />
                  <span>{isWindows ? '此电脑' : '根目录'}</span>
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
                  title="刷新目录"
                >
                  <Icon name="refresh" className="w-3.5 h-3.5" />
                </button>
                <button
                  onClick={() => onOpenTerminal(host.id, cwd)}
                  className="btn btn-ghost btn-sm btn-icon"
                  title="在此目录打开终端"
                >
                  <Icon name="terminal" className="w-3.5 h-3.5" />
                </button>
                <button
                  onClick={() => onOpenNewFolder(cwd, () => loadFiles(cwd))}
                  className="btn btn-ghost btn-sm"
                >
                  <Icon name="folderPlus" className="w-3.5 h-3.5" />
                  <span>新建</span>
                </button>
                <button onClick={handleUpload} className="btn btn-primary btn-sm">
                  <Icon name="upload" className="w-3.5 h-3.5" />
                  <span>上传</span>
                </button>
              </div>
            </div>

            {selectedPaths.size > 0 && (
              <div className="px-4 py-2 flex flex-wrap items-center gap-2 border-b hair bg-[var(--acc-s)]">
                <span className="text-[12.5px] font-medium">
                  已选 <span className="num">{selectedPaths.size}</span> 项
                </span>
                <button
                  disabled={downloading}
                  onClick={() => handleDownloadPaths([...selectedPaths], true)}
                  className="btn btn-primary btn-sm"
                >
                  <Icon name="download" className="w-3.5 h-3.5" />
                  <span>{downloading ? '下载中…' : '下载到文件夹'}</span>
                </button>
                {!allFilesSelected && (
                  <button onClick={toggleSelectAllFiles} className="btn btn-ghost btn-sm">
                    全选 ({files.length})
                  </button>
                )}
                <button
                  onClick={() => {
                    setSelectedPaths(new Set());
                    setLastSelectedIdx(null);
                  }}
                  className="btn btn-ghost btn-sm"
                >
                  取消选择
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
                  title={allFilesSelected ? '取消全选' : '全选当前目录'}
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
              <span>名称</span>
              <span>大小</span>
              <span className="hidden sm:block">修改时间</span>
              <span />
            </div>

            <div>
              {loadingFiles ? (
                <div className="py-14 text-center text-[13px] text-[var(--mut)]">读取中…</div>
              ) : files.length === 0 ? (
                <div className="py-14 text-center text-[13px] text-[var(--mut)]">这个文件夹是空的</div>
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
                          title="勾选（支持 Shift 连续多选）"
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
                              title="编辑"
                            >
                              <Icon name="edit" className="w-3.5 h-3.5" />
                            </button>
                            <button
                              disabled={downloading}
                              onClick={() => handleDownload(f.path)}
                              className="btn btn-ghost btn-sm btn-icon"
                              title="另存为…"
                            >
                              <Icon name="download" className="w-3.5 h-3.5" />
                            </button>
                          </>
                        ) : (
                          <button
                            disabled={downloading}
                            onClick={() => handleDownloadPaths([f.path])}
                            className="btn btn-ghost btn-sm btn-icon"
                            title="下载文件夹到…"
                          >
                            <Icon name="download" className="w-3.5 h-3.5" />
                          </button>
                        )}
                        <button
                          onClick={() => handleDeleteFile(f)}
                          className="btn btn-danger btn-sm btn-icon"
                          title="删除"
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
                配置目录 / 文件
              </span>
              <input
                className="field mono flex-1 min-w-[220px]"
                style={{ height: 32 }}
                value={nginxDirInput}
                onChange={(e) => setNginxDirInput(e.target.value)}
                placeholder="输入目录或 .conf 文件，如 /etc/nginx/sites-enabled 或 /etc/nginx/nginx.conf"
              />
              <button
                type="button"
                onClick={() => setNginxPickerOpen(true)}
                className="btn btn-secondary btn-sm"
                title="浏览远程目录或 .conf 文件"
              >
                <Icon name="folder" className="w-3.5 h-3.5" />
                <span>浏览</span>
              </button>
              <button type="submit" className="btn btn-primary btn-sm">
                保存并加载
              </button>
              <button
                type="button"
                disabled={detectingNginx}
                onClick={handleDetectNginxDirs}
                className="btn btn-secondary btn-sm"
              >
                <Icon name="sparkles" className="w-3.5 h-3.5" />
                <span>{detectingNginx ? '探测中…' : '自动探测'}</span>
              </button>
            </form>
            {detectedNginxDirs.length > 0 && (
              <div className="flex flex-wrap items-center gap-1.5 pt-1">
                <span className="text-[12px] text-[var(--mut)]">探测到的路径：</span>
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
              saveOnlyLabel="仅保存并校验 (nginx -t)"
              saveAndRestartLabel="校验并重载 Nginx"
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
              title="选择 Nginx 配置目录或 .conf 文件"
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
                placeholder="搜索服务"
                value={sdQuery}
                onChange={(e) => setSdQuery(e.target.value)}
              />
            </div>
            <div className="seg">
              {(
                [
                  ['all', '全部'],
                  ['active', '运行中'],
                  ['failed', '失败'],
                  ['inactive', '已停止'],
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
              title="刷新"
            >
              <Icon name="refresh" className="w-3.5 h-3.5" />
            </button>
          </div>
          <div className="divide">
            {loadingSystemd ? (
              <div className="py-14 text-center text-[13px] text-[var(--mut)]">加载中…</div>
            ) : filteredUnits.length === 0 ? (
              <div className="py-14 text-center text-[13px] text-[var(--mut)]">没有匹配的服务</div>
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
                        {u.activeState === 'failed' && <span className="pill pill-err">启动失败</span>}
                        {u.enabled && <span className="pill">开机自启</span>}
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
                              onToast(String(e?.message || e));
                            }
                          }}
                          className="btn btn-ghost btn-sm btn-icon"
                          title="分块查看配置"
                        >
                          <Icon name="blocks" className="w-3.5 h-3.5" />
                        </button>
                        <button
                          onClick={async () => {
                            const fetchLog = (lines: number) => api.tailSystemdLog(host.id, u.name, lines);
                            const openLog = async () => {
                              try {
                                const log = await fetchLog(120);
                                onOpenLogModal(`${u.name} 日志`, log, fetchLog);
                              } catch (e: any) {
                                if (isSudoRequiredError(e)) {
                                  onNeedSudo(`查看 ${u.name} 日志`, openLog);
                                  return;
                                }
                                onToast(String(e?.message || e));
                              }
                            };
                            await openLog();
                          }}
                          className="btn btn-ghost btn-sm btn-icon"
                          title="日志"
                        >
                          <Icon name="list" className="w-3.5 h-3.5" />
                        </button>
                        <button
                          onClick={() =>
                            onQuickPin('systemd', u.name, u.name, '/etc/systemd/system')
                          }
                          className="btn btn-ghost btn-sm btn-icon"
                          title="加入工作台"
                        >
                          <Icon name="star" className="w-3.5 h-3.5" />
                        </button>
                        {u.activeState === 'active' && (
                          <button
                            onClick={() =>
                              onRequestConfirm({
                                title: `确认停止 Systemd 服务「${u.name}」？`,
                                description: '停止系统服务可能导致依赖该服务的业务中断。',
                                risk: 'danger',
                                hostLabel: `${host.name} (${host.host})`,
                                targetLabel: u.name,
                                commandPreview: `systemctl stop ${u.name}`,
                                confirmLabel: '确认停止',
                                onConfirm: async () => {
                                  const run = async () => {
                                    try {
                                      await api.controlSystemd(host.id, u.name, 'stop');
                                      onToast(`已停止 ${u.name}`);
                                      loadSystemd();
                                    } catch (e: any) {
                                      if (isSudoRequiredError(e)) {
                                        onNeedSudo(`停止服务 ${u.name}`, run);
                                        return;
                                      }
                                      onToast(`停止失败：${e?.message || e}`);
                                    }
                                  };
                                  await run();
                                },
                              })
                            }
                            className="btn btn-danger btn-sm btn-icon"
                            title="停止"
                          >
                            <Icon name="stop" className="w-3.5 h-3.5" />
                          </button>
                        )}
                      </div>
                      {u.activeState === 'active' ? (
                        <button
                          onClick={() =>
                            onRequestConfirm({
                              title: `确认重启 Systemd 服务「${u.name}」？`,
                              description: '重启期间该服务将短暂中断连接。',
                              risk: 'warning',
                              hostLabel: `${host.name} (${host.host})`,
                              targetLabel: u.name,
                              commandPreview: `systemctl restart ${u.name}`,
                              confirmLabel: '确认重启',
                              onConfirm: async () => {
                                const run = async () => {
                                  try {
                                    await api.controlSystemd(host.id, u.name, 'restart');
                                    onToast(`已重启 ${u.name}`);
                                    loadSystemd();
                                  } catch (e: any) {
                                    if (isSudoRequiredError(e)) {
                                      onNeedSudo(`重启服务 ${u.name}`, run);
                                      return;
                                    }
                                    onToast(`重启失败：${e?.message || e}`);
                                  }
                                };
                                await run();
                              },
                            })
                          }
                          className="btn btn-secondary btn-sm"
                        >
                          <Icon name="refresh" className="w-3.5 h-3.5" />
                          <span>重启</span>
                        </button>
                      ) : (
                        <button
                          onClick={() =>
                            onRequestConfirm({
                              title: `确认启动 Systemd 服务「${u.name}」？`,
                              description: '将在目标主机启动该 Systemd 服务。',
                              risk: 'warning',
                              hostLabel: `${host.name} (${host.host})`,
                              targetLabel: u.name,
                              commandPreview: `systemctl start ${u.name}`,
                              confirmLabel: '确认启动',
                              onConfirm: async () => {
                                const run = async () => {
                                  try {
                                    await api.controlSystemd(host.id, u.name, 'start');
                                    onToast(`已启动 ${u.name}`);
                                    loadSystemd();
                                  } catch (e: any) {
                                    if (isSudoRequiredError(e)) {
                                      onNeedSudo(`启动服务 ${u.name}`, run);
                                      return;
                                    }
                                    onToast(`启动失败：${e?.message || e}`);
                                  }
                                };
                                await run();
                              },
                            })
                          }
                          className="btn btn-primary btn-sm"
                        >
                          <Icon name="play" className="w-3.5 h-3.5" />
                          <span>启动</span>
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
          <div className="panel p-12 text-center text-[13px] text-[var(--mut)]">加载 PM2 进程…</div>
        ) : pm2List.length === 0 ? (
          <div className="panel p-12 text-center">
            <div className="mx-auto w-fit"><Tile icon="zap" hue="#94a3b8" /></div>
            <div className="mt-4 text-[15px] font-semibold">没有 PM2 进程</div>
            <div className="mt-1 text-[13px] text-[var(--mut)]">这台主机上未检测到运行中的 PM2 托管进程。</div>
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
                      {p.status === 'online' ? '运行中' : p.status}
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
                      <span className="text-[var(--mut)]">内存</span>
                      <span className="num">{p.memMb} MB</span>
                    </div>
                    <div className="bar">
                      <i style={{ width: `${Math.min(100, p.memMb / 2)}%` }} />
                    </div>
                  </div>
                </div>
                <div className="hidden lg:block text-right text-[12px] text-[var(--mut)] w-20">
                  <div>{p.uptime}</div>
                  <div>重启 {p.restarts} 次</div>
                </div>
                <div className="flex items-center gap-0.5">
                  <div className="reveal flex items-center">
                    <button
                      onClick={async () => {
                        const fetchLog = (lines: number) => api.tailPm2Log(host.id, p.name, lines);
                        try {
                          const log = await fetchLog(120);
                          onOpenLogModal(`${p.name} 日志`, log, fetchLog);
                        } catch (e: any) {
                          onToast(String(e?.message || e));
                        }
                      }}
                      className="btn btn-ghost btn-sm btn-icon"
                      title="日志"
                    >
                      <Icon name="list" className="w-3.5 h-3.5" />
                    </button>
                    <button
                      onClick={() => onQuickPin('pm2', p.name, p.name, p.cwd)}
                      className="btn btn-ghost btn-sm btn-icon"
                      title="加入工作台"
                    >
                      <Icon name="star" className="w-3.5 h-3.5" />
                    </button>
                    {p.status === 'online' && (
                      <button
                        onClick={() =>
                          onRequestConfirm({
                            title: `确认停止 PM2 进程「${p.name}」？`,
                            description: '停止进程将中断其对外服务。',
                            risk: 'danger',
                            hostLabel: `${host.name} (${host.host})`,
                            targetLabel: p.name,
                            commandPreview: `pm2 stop ${p.name}`,
                            confirmLabel: '确认停止',
                            onConfirm: async () => {
                              try {
                                await api.controlPm2(host.id, p.name, 'stop');
                                onToast(`已停止 ${p.name}`);
                                loadPm2();
                              } catch (e: any) {
                                onToast(`停止失败：${e?.message || e}`);
                              }
                            },
                          })
                        }
                        className="btn btn-danger btn-sm btn-icon"
                        title="停止"
                      >
                        <Icon name="stop" className="w-3.5 h-3.5" />
                      </button>
                    )}
                  </div>
                  {p.status === 'online' ? (
                    <button
                      onClick={() =>
                        onRequestConfirm({
                          title: `确认重载 PM2 进程「${p.name}」？`,
                          description: '将平滑重载该 PM2 进程以应用最新配置或代码。',
                          risk: 'warning',
                          hostLabel: `${host.name} (${host.host})`,
                          targetLabel: p.name,
                          commandPreview: `pm2 reload ${p.name}`,
                          confirmLabel: '确认重载',
                          onConfirm: async () => {
                            try {
                              await api.controlPm2(host.id, p.name, 'reload');
                              onToast(`已平滑重载 ${p.name}`);
                              loadPm2();
                            } catch (e: any) {
                              onToast(`重载失败：${e?.message || e}`);
                            }
                          },
                        })
                      }
                      className="btn btn-secondary btn-sm"
                    >
                      <Icon name="refresh" className="w-3.5 h-3.5" />
                      <span>重载</span>
                    </button>
                  ) : (
                    <button
                      onClick={() =>
                        onRequestConfirm({
                          title: `确认启动 PM2 进程「${p.name}」？`,
                          description: '将在目标主机启动该 PM2 进程。',
                          risk: 'warning',
                          hostLabel: `${host.name} (${host.host})`,
                          targetLabel: p.name,
                          commandPreview: `pm2 start ${p.name}`,
                          confirmLabel: '确认启动',
                          onConfirm: async () => {
                            try {
                              await api.controlPm2(host.id, p.name, 'start');
                              onToast(`已启动 ${p.name}`);
                              loadPm2();
                            } catch (e: any) {
                              onToast(`启动失败：${e?.message || e}`);
                            }
                          },
                        })
                      }
                      className="btn btn-primary btn-sm"
                    >
                      <Icon name="play" className="w-3.5 h-3.5" />
                      <span>启动</span>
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
              代码部署源 · 支持借本地 Vault 私钥转发或一次性 Token 拉取，私钥绝不落服务器
            </span>
            <button onClick={onOpenGitCreds} className="btn btn-secondary btn-sm">
              <Icon name="key" className="w-3.5 h-3.5" />
              <span>管理 Vault Git 凭据 ({gitCreds.length})</span>
            </button>
          </div>

          {loadingGit ? (
            <div className="panel p-12 text-center text-[13px] text-[var(--mut)]">加载中…</div>
          ) : gitBindings.length === 0 ? (
            <div className="panel p-12 text-center">
              <div className="mx-auto w-fit"><Tile icon="git" hue="#f97316" /></div>
              <div className="mt-4 text-[15px] font-semibold">还没有绑定代码仓库</div>
              <div className="mt-1 text-[13px] text-[var(--mut)]">
                把服务器上的 Git 目录绑定进来，即可切分支、借本地 Vault 凭据一键拉取。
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
                  desc: c.kind === 'ssh_key' ? '本机签名转发，不落服务器' : '一次性通道注入，用完即焚',
                })),
                {
                  id: 'server_local',
                  icon: 'server',
                  title: '服务器自带',
                  desc: '使用服务器已有 Git 凭据',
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
                              <span className="pill pill-warn">落后 {st.behind} 个提交</span>
                            ) : (
                              <span className="pill pill-ok">已是最新</span>
                            )
                          ) : (
                            <span className="pill">检测中</span>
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
                        title="加入工作台"
                      >
                        <Icon name="star" className="w-4 h-4" />
                      </button>
                      <button
                        onClick={() => onOpenTerminal(host.id, b.path)}
                        className="btn btn-secondary btn-icon"
                        title="打开目录终端"
                      >
                        <Icon name="terminal" className="w-4 h-4" />
                      </button>
                      <button
                        onClick={() =>
                          onRequestConfirm({
                            title: `确认解绑代码仓库「${b.name}」？`,
                            description: '仅移除 SSHPanel 中的仓库绑定记录，不会删除服务器上的任何代码文件。',
                            risk: 'warning',
                            hostLabel: `${host.name} (${host.host})`,
                            targetLabel: b.path,
                            confirmLabel: '确认解绑',
                            onConfirm: async () => {
                              await api.deleteGitRepo(b.id);
                              setGitBindings((prev) => prev.filter((x) => x.id !== b.id));
                              onToast(`已解绑 ${b.name}`);
                            },
                          })
                        }
                        className="btn btn-ghost btn-icon text-[#ef4444]"
                        title="解绑仓库"
                      >
                        <Icon name="trash" className="w-4 h-4" />
                      </button>
                    </div>
                  </div>

                  {/* Pull Auth Cards */}
                  <div>
                    <div className="text-[12px] font-medium text-[var(--mut)] mb-2">拉取方式</div>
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
                      <span className="text-[12px] font-medium text-[var(--mut)]">合并策略</span>
                      <div className="seg">
                        {(
                          [
                            ['ff-only', '快进'],
                            ['rebase', '变基'],
                            ['reset', '强制对齐'],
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
                          <span>拉取并重启 {b.linkedService || '关联服务'}</span>
                        </button>
                      )}
                      <button
                        disabled={isPulling}
                        onClick={() => handlePullGit(b, false)}
                        className="btn btn-primary"
                      >
                        <Icon name="download" className="w-4 h-4" />
                        <span>{isPulling ? '拉取中…' : '拉取'}</span>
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
                              {s.detail}
                            </div>
                          </div>
                        </div>
                      ))}
                    </div>
                  )}

                  {/* Recent Commits */}
                  {st && st.commits.length > 0 && (
                    <div>
                      <div className="text-[12px] font-medium text-[var(--mut)] mb-2">最近提交</div>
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
            绑定代码目录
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
      {activeTab === 'windows' && isWindows && (
        <WindowsDevTab
          host={host}
          onOpenExecTerminal={onOpenExecTerminal}
          onToast={onToast}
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
              <div className="text-[14px] font-semibold">这台主机上还没有关注的服务</div>
              <div className="mt-1 text-[13px] text-[var(--mut)]">添加后可以在这里和服务页统一管理。</div>
              <button onClick={onAddService} className="btn btn-primary btn-sm mt-4">
                <Icon name="plus" className="w-3.5 h-3.5" />
                <span>添加服务</span>
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
};
