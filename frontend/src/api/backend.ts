import type {
  AgentApprovalRequest,
  AgentLog,
  CandidateDir,
  ConfigApplyRequest,
  ConfigApplyResult,
  ConfigInspectResult,
  ConfigPatch,
  DirScanResult,
  DiscoveredItem,
  FileEntry,
  FileLogChunk,
  GitCredMeta,
  GitCredSecretInput,
  GitPullOptions,
  GitPullStep,
  GitRepoBinding,
  GitRepoStatus,
  HostMeta,
  HostMetrics,
  HostSecretInput,
  LocalNetStatus,
  NginxConfSummary,
  NginxDoc,
  NginxSaveResult,
  Pm2Process,
  ServiceGroup,
  Settings,
  SystemdContext,
  SystemdUnit,
  SystemdUnitBlock,
  TestConnectResult,
  VaultState,
  WorkbenchItem,
} from '../types';

declare global {
  interface Window {
    go?: {
      main?: {
        App?: Record<string, (...args: any[]) => Promise<any>>;
      };
    };
    runtime?: {
      EventsOn: (eventName: string, callback: (...data: any[]) => void) => () => void;
      EventsOff: (...eventNames: string[]) => void;
    };
  }
}

function appMethod<T>(name: string, ...args: any[]): Promise<T> {
  const fn = window.go?.main?.App?.[name];
  if (!fn) {
    return Promise.reject(new Error(`Wails backend method ${name} unavailable`));
  }
  return fn(...args);
}

export function onEvent<T = any>(eventName: string, cb: (payload: T) => void): () => void {
  if (!window.runtime?.EventsOn) {
    return () => {};
  }
  return window.runtime.EventsOn(eventName, cb);
}

export const api = {
  // Vault & System
  getVaultState: () => appMethod<VaultState>('GetVaultState'),
  initVault: (pwd: string) => appMethod<void>('InitVault', pwd),
  unlockVault: (pwd: string) => appMethod<void>('UnlockVault', pwd),
  lockVault: () => appMethod<void>('LockVault'),
  changeMasterPassword: (oldPwd: string, newPwd: string) => appMethod<void>('ChangeMasterPassword', oldPwd, newPwd),
  touchActivity: () => appMethod<void>('TouchActivity').catch(() => {}),
  getLocalNetStatus: () => appMethod<LocalNetStatus>('GetLocalNetStatus'),
  getSettings: () => appMethod<Settings>('GetSettings'),
  saveSettings: (s: Settings) => appMethod<void>('SaveSettings', s),

  // Git Creds
  listGitCreds: () => appMethod<GitCredMeta[]>('ListGitCreds'),
  saveGitCred: (m: GitCredMeta, sec: GitCredSecretInput) => appMethod<GitCredMeta>('SaveGitCred', m, sec),
  deleteGitCred: (id: string) => appMethod<void>('DeleteGitCred', id),

  // Hosts, Groups, Workbench
  listHosts: () => appMethod<HostMeta[]>('ListHosts'),
  testAndFetchHostKey: (meta: HostMeta, sec: HostSecretInput) => appMethod<TestConnectResult>('TestAndFetchHostKey', meta, sec),
  saveHost: (meta: HostMeta, sec: HostSecretInput) => appMethod<HostMeta>('SaveHost', meta, sec),
  deleteHost: (id: string) => appMethod<void>('DeleteHost', id),
  toggleHostBypassTun: (id: string) => appMethod<HostMeta>('ToggleHostBypassTun', id),
  updateHostBookmarks: (hostId: string, bms: string[]) => appMethod<void>('UpdateHostBookmarks', hostId, bms),
  updateHostNginxDir: (hostId: string, dir: string) => appMethod<HostMeta>('UpdateHostNginxDir', hostId, dir),
  openExternalURL: (url: string) => appMethod<void>('OpenExternalURL', url),
  collectHostMetrics: (hostId: string) => appMethod<HostMetrics>('CollectHostMetrics', hostId),

  listGroups: () => appMethod<ServiceGroup[]>('ListGroups'),
  saveGroup: (g: ServiceGroup) => appMethod<ServiceGroup>('SaveGroup', g),
  deleteGroup: (id: string) => appMethod<void>('DeleteGroup', id),

  listWorkbench: () => appMethod<WorkbenchItem[]>('ListWorkbench'),
  saveWorkbenchItem: (item: WorkbenchItem) => appMethod<WorkbenchItem>('SaveWorkbenchItem', item),
  removeWorkbenchItem: (id: string) => appMethod<void>('RemoveWorkbenchItem', id),
  refreshAllStatus: () => appMethod<void>('RefreshAllStatus'),
  runWorkbenchAction: (itemId: string, action: string) => appMethod<string>('RunWorkbenchAction', itemId, action),
  runWorkbenchQuickAction: (itemId: string, actionId: string) => appMethod<string>('RunWorkbenchQuickAction', itemId, actionId),

  // SFTP
  listDir: (hostId: string, path: string) => appMethod<FileEntry[]>('ListDir', hostId, path),
  readTextFile: (hostId: string, path: string) => appMethod<string>('ReadTextFile', hostId, path),
  tailFile: (hostId: string, path: string, lines: number) => appMethod<string>('TailFile', hostId, path, lines),
  readFileLineRange: (hostId: string, path: string, startLine: number, endLine: number) =>
    appMethod<FileLogChunk>('ReadFileLineRange', hostId, path, startLine, endLine),
  writeTextFile: (hostId: string, path: string, content: string) => appMethod<void>('WriteTextFile', hostId, path, content),
  mkdir: (hostId: string, path: string) => appMethod<void>('Mkdir', hostId, path),
  deletePath: (hostId: string, path: string) => appMethod<void>('DeletePath', hostId, path),
  uploadFilesDialog: (hostId: string, dir: string) => appMethod<number>('UploadFilesDialog', hostId, dir),
  downloadFileDialog: (hostId: string, remotePath: string) => appMethod<string>('DownloadFileDialog', hostId, remotePath),

  // Services
  listSystemd: (hostId: string) => appMethod<SystemdUnit[]>('ListSystemd', hostId),
  controlSystemd: (hostId: string, unit: string, action: string) => appMethod<string>('ControlSystemd', hostId, unit, action),
  getSystemdUnitBlocks: (hostId: string, unit: string) => appMethod<SystemdUnitBlock[]>('GetSystemdUnitBlocks', hostId, unit),
  inspectSystemdContext: (hostId: string, unit: string) => appMethod<SystemdContext>('InspectSystemdContext', hostId, unit),
  parseINIConfig: (hostId: string, path: string) => appMethod<SystemdUnitBlock[]>('ParseINIConfig', hostId, path),
  saveINIConfig: (hostId: string, path: string, blocks: SystemdUnitBlock[]) => appMethod<void>('SaveINIConfig', hostId, path, blocks),
  inspectConfigFile: (hostId: string, path: string, itemId = '') =>
    appMethod<ConfigInspectResult>('InspectConfigFile', hostId, path, itemId),
  previewConfigPatches: (filePath: string, origRaw: string, format: string, patches: ConfigPatch[]) =>
    appMethod<string>('PreviewConfigPatches', filePath, origRaw, format, patches),
  applyConfigUpdate: (req: ConfigApplyRequest) =>
    appMethod<ConfigApplyResult>('ApplyConfigUpdate', req),
  rollbackConfigBackup: (hostId: string, remotePath: string, bakPath: string) =>
    appMethod<void>('RollbackConfigBackup', hostId, remotePath, bakPath),
  tailSystemdLog: (hostId: string, unit: string, lines: number) => appMethod<string>('TailSystemdLog', hostId, unit, lines),

  listPm2: (hostId: string) => appMethod<Pm2Process[]>('ListPm2', hostId),
  controlPm2: (hostId: string, name: string, action: string) => appMethod<string>('ControlPm2', hostId, name, action),
  tailPm2Log: (hostId: string, name: string, lines: number) => appMethod<string>('TailPm2Log', hostId, name, lines),

  listNginxConfs: (hostId: string, dir: string) => appMethod<NginxConfSummary[]>('ListNginxConfs', hostId, dir),
  detectNginxDirs: (hostId: string) => appMethod<string[]>('DetectNginxDirs', hostId),
  parseNginxConf: (hostId: string, path: string) => appMethod<NginxDoc>('ParseNginxConf', hostId, path),
  compileNginxPreview: (doc: NginxDoc) => appMethod<string>('CompileNginxPreview', doc),
  testNginx: (hostId: string) => appMethod<NginxSaveResult>('TestNginx', hostId),
  saveAndReloadNginx: (hostId: string, doc: NginxDoc, doReload: boolean) => appMethod<NginxSaveResult>('SaveAndReloadNginx', hostId, doc, doReload),

  listGitRepos: (hostId: string) => appMethod<GitRepoBinding[]>('ListGitRepos', hostId),
  bindGitRepo: (b: GitRepoBinding) => appMethod<GitRepoBinding>('BindGitRepo', b),
  deleteGitRepo: (id: string) => appMethod<void>('DeleteGitRepo', id),
  inspectGitRepo: (repoId: string) => appMethod<GitRepoStatus>('InspectGitRepo', repoId),
  pullGitRepo: (repoId: string, opts: GitPullOptions) => appMethod<GitPullStep[]>('PullGitRepo', repoId, opts),

  discoverHostServices: (hostId: string) => appMethod<DiscoveredItem[]>('DiscoverHostServices', hostId),
  listCandidateDirs: (hostId: string) => appMethod<CandidateDir[]>('ListCandidateDirs', hostId),
  scanDirScripts: (hostId: string, dir: string) => appMethod<DirScanResult>('ScanDirScripts', hostId, dir),

  // Terminal PTY
  openTerminal: (hostId: string, cwd: string, cols: number, rows: number) => appMethod<string>('OpenTerminal', hostId, cwd, cols, rows),
  writeTerminal: (sessionId: string, dataBase64: string) => appMethod<void>('WriteTerminal', sessionId, dataBase64),
  resizeTerminal: (sessionId: string, cols: number, rows: number) => appMethod<void>('ResizeTerminal', sessionId, cols, rows),
  closeTerminal: (sessionId: string) => appMethod<void>('CloseTerminal', sessionId),

  // AI Agent
  setAgentGlobal: (enabled: boolean) => appMethod<void>('SetAgentGlobal', enabled),
  setHostAllowAgent: (hostId: string, allow: boolean) => appMethod<HostMeta>('SetHostAllowAgent', hostId, allow),
  getAgentLogs: () => appMethod<AgentLog[]>('GetAgentLogs'),
  simulateAgentCheck: (alias: string) => appMethod<AgentLog>('SimulateAgentCheck', alias),
  installSpCliSymlink: () => appMethod<string>('InstallSpCliSymlink'),
  getApprovedAgentHostIDs: () => appMethod<string[]>('GetApprovedAgentHostIDs'),
  getPendingAgentApprovals: () => appMethod<AgentApprovalRequest[]>('GetPendingAgentApprovals'),
  resolveAgentApproval: (id: string, approved: boolean) => appMethod<boolean>('ResolveAgentApproval', id, approved),
  revokeAgentHostApproval: (hostId: string) => appMethod<void>('RevokeAgentHostApproval', hostId),
};
