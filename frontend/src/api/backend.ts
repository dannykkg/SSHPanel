import type {
  AgentApprovalRequest,
  AppInfo,
  SpStatus,
  SSHImportResult,
  SSHImportScan,
  SSHKeyMeta,
  BiometricStatus,
  UpdateCheckResult,
  VaultAutoBackup,
  VaultRestoreResult,
  AgentLog,
  CaddyDoc,
  CaddySiteBlock,
  CandidateDir,
  ComposeProject,
  ComposeProjectMeta,
  ConfigApplyRequest,
  ConfigApplyResult,
  ConfigInspectResult,
  ConfigPatch,
  CronTabDoc,
  DBConnMeta,
  DDLTableSpec,
  DeployRelayRequest,
  DirScanResult,
  DiscoveredDB,
  DiscoveredItem,
  DockerContainer,
  DockerContainerStats,
  DockerDiskUsage,
  DockerImage,
  DockerInspectInfo,
  DownloadBatchResult,
  DriveInfo,
  FileEntry,
  FileLogChunk,
  FirewallRuleInput,
  FirewallStatus,
  GitCredMeta,
  GitCredSecretInput,
  GitPullOptions,
  GitPullStep,
  GitRepoBinding,
  GitRepoStatus,
  HostMeta,
  HostMetrics,
  HostSecretInput,
  JoinBundleResult,
  LocalMonitorSnapshot,
  LocalNetStatus,
  LocalNodeSetupResult,
  LocalSSHGuide,
  MongoCollectionSummary,
  MongoIndexInfo,
  MongoOverview,
  MongoQueryResult,
  NginxConfSummary,
  NginxDoc,
  NginxSaveResult,
  Pm2Process,
  QueryResult,
  RedisCmdResult,
  RedisCollectionOp,
  RedisKeyValue,
  RedisOverview,
  RedisScanResult,
  RelayNodeInfo,
  RelayProfile,
  RelayProfileInput,
  RelayRuntimeState,
  RelayServerStatusResponse,
  RemoteRelayStatus,
  RowMutation,
  ServiceGroup,
  HostGroup,
  RecentItem,
  Settings,
  SQLOverview,
  SupervisorConfFile,
  SupervisorProc,
  SystemdContext,
  SystemdUnit,
  SystemdUnitBlock,
  TableSchema,
  TableSummary,
  TestConnectResult,
  TmuxSession,
  TunnelInfo,
  VaultState,
  WindowsService,
  WorkbenchItem,
  WSLDistro,
} from '../types';
import { toAppError } from '../i18n/errors';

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
  // Bound methods reject with a coded payload (internal/apperr); turn it into an Error
  // whose message is already in the current UI language.
  return fn(...args).catch((e: unknown) => {
    throw toAppError(e);
  });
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
  getAppInfo: () => appMethod<AppInfo>('GetAppInfo'),
  checkForUpdate: () => appMethod<UpdateCheckResult>('CheckForUpdate'),
  exportVaultBackup: () => appMethod<string>('ExportVaultBackup'),
  pickVaultBackupFile: () => appMethod<string>('PickVaultBackupFile'),
  listVaultAutoBackups: () => appMethod<VaultAutoBackup[]>('ListVaultAutoBackups'),
  importVaultBackup: (path: string, pwd: string) => appMethod<VaultRestoreResult>('ImportVaultBackup', path, pwd),
  resetVault: (confirm: string) => appMethod<VaultRestoreResult>('ResetVault', confirm),
  getBiometricStatus: () => appMethod<BiometricStatus>('GetBiometricStatus'),
  enableBiometricUnlock: (pwd: string) => appMethod<void>('EnableBiometricUnlock', pwd),
  disableBiometricUnlock: () => appMethod<void>('DisableBiometricUnlock'),
  unlockWithBiometric: () => appMethod<void>('UnlockWithBiometric'),
  changeMasterPassword: (oldPwd: string, newPwd: string) => appMethod<void>('ChangeMasterPassword', oldPwd, newPwd),
  touchActivity: () => appMethod<void>('TouchActivity').catch(() => {}),
  getLocalNetStatus: () => appMethod<LocalNetStatus>('GetLocalNetStatus'),
  getSettings: () => appMethod<Settings>('GetSettings'),
  saveSettings: (s: Settings) => appMethod<void>('SaveSettings', s),
  /** Persist the language preference ('' = follow system). Works while the vault is locked. */
  setLanguage: (pref: string) => appMethod<void>('SetLanguage', pref),
  /** Tell the backend which language the UI shows (tray, native dialogs, notifications). */
  setUILanguage: (lang: string) => appMethod<void>('SetUILanguage', lang).catch(() => {}),

  // Git Creds
  listGitCreds: () => appMethod<GitCredMeta[]>('ListGitCreds'),
  saveGitCred: (m: GitCredMeta, sec: GitCredSecretInput) => appMethod<GitCredMeta>('SaveGitCred', m, sec),
  deleteGitCred: (id: string) => appMethod<void>('DeleteGitCred', id),

  // Hosts, Groups, Workbench
  listHosts: () => appMethod<HostMeta[]>('ListHosts'),
  testAndFetchHostKey: (meta: HostMeta, sec: HostSecretInput) => appMethod<TestConnectResult>('TestAndFetchHostKey', meta, sec),
  saveHost: (meta: HostMeta, sec: HostSecretInput) => appMethod<HostMeta>('SaveHost', meta, sec),
  deleteHost: (id: string) => appMethod<void>('DeleteHost', id),
  listSSHKeys: () => appMethod<SSHKeyMeta[]>('ListSSHKeys'),
  addSSHKey: (name: string, pem: string, passphrase: string) => appMethod<string>('AddSSHKey', name, pem, passphrase),
  renameSSHKey: (id: string, name: string) => appMethod<void>('RenameSSHKey', id, name),
  rotateSSHKey: (id: string, pem: string, passphrase: string) => appMethod<void>('RotateSSHKey', id, pem, passphrase),
  deleteSSHKey: (id: string) => appMethod<void>('DeleteSSHKey', id),
  setHostSSHKey: (hostId: string, keyId: string) => appMethod<void>('SetHostSSHKey', hostId, keyId),
  getHostSSHKeyRef: (hostId: string) => appMethod<string>('GetHostSSHKeyRef', hostId),
  scanSSHConfig: () => appMethod<SSHImportScan>('ScanSSHConfig'),
  importSSHHosts: (req: { items: { alias: string; importAlias: string; name?: string }[]; passphrases: Record<string, string>; groupId?: string }) =>
    appMethod<SSHImportResult>('ImportSSHHosts', req),
  resetHostKey: (id: string) => appMethod<HostMeta>('ResetHostKey', id),
  toggleHostBypassTun: (id: string) => appMethod<HostMeta>('ToggleHostBypassTun', id),
  updateHostBookmarks: (hostId: string, bms: string[]) => appMethod<void>('UpdateHostBookmarks', hostId, bms),
  updateHostNginxDir: (hostId: string, dir: string) => appMethod<HostMeta>('UpdateHostNginxDir', hostId, dir),
  openExternalURL: (url: string) => appMethod<void>('OpenExternalURL', url),
  collectHostMetrics: (hostId: string) => appMethod<HostMetrics>('CollectHostMetrics', hostId),

  listGroups: () => appMethod<ServiceGroup[]>('ListGroups'),
  saveGroup: (g: ServiceGroup) => appMethod<ServiceGroup>('SaveGroup', g),
  deleteGroup: (id: string) => appMethod<void>('DeleteGroup', id),
  listHostGroups: () => appMethod<HostGroup[]>('ListHostGroups'),
  saveHostGroup: (g: HostGroup) => appMethod<HostGroup>('SaveHostGroup', g),
  deleteHostGroup: (id: string) => appMethod<void>('DeleteHostGroup', id),
  setHostGroup: (hostId: string, groupId: string) => appMethod<HostMeta>('SetHostGroup', hostId, groupId),
  listRecent: () => appMethod<RecentItem[]>('ListRecent'),
  touchRecent: (kind: 'host' | 'service', id: string) => appMethod<RecentItem[]>('TouchRecent', kind, id),

  listWorkbench: () => appMethod<WorkbenchItem[]>('ListWorkbench'),
  saveWorkbenchItem: (item: WorkbenchItem) => appMethod<WorkbenchItem>('SaveWorkbenchItem', item),
  removeWorkbenchItem: (id: string) => appMethod<void>('RemoveWorkbenchItem', id),
  refreshAllStatus: () => appMethod<void>('RefreshAllStatus'),
  runWorkbenchAction: (itemId: string, action: string) => appMethod<string>('RunWorkbenchAction', itemId, action),
  tailWorkbenchLog: (itemId: string, lines: number) => appMethod<string>('TailWorkbenchLog', itemId, lines),
  runWorkbenchQuickAction: (itemId: string, actionId: string) => appMethod<string>('RunWorkbenchQuickAction', itemId, actionId),

  // SFTP
  getInitialDir: (hostId: string) => appMethod<string>('GetInitialDir', hostId),
  listDrives: (hostId: string) => appMethod<DriveInfo[]>('ListDrives', hostId),
  listDir: (hostId: string, path: string) => appMethod<FileEntry[]>('ListDir', hostId, path),
  readTextFile: (hostId: string, path: string) => appMethod<string>('ReadTextFile', hostId, path),
  tailFile: (hostId: string, path: string, lines: number) => appMethod<string>('TailFile', hostId, path, lines),
  readFileLineRange: (hostId: string, path: string, startLine: number, endLine: number) =>
    appMethod<FileLogChunk>('ReadFileLineRange', hostId, path, startLine, endLine),
  writeTextFile: (hostId: string, path: string, content: string) => appMethod<void>('WriteTextFile', hostId, path, content),
  mkdir: (hostId: string, path: string) => appMethod<void>('Mkdir', hostId, path),
  deletePath: (hostId: string, path: string) => appMethod<void>('DeletePath', hostId, path),
  renamePath: (hostId: string, oldPath: string, newPath: string) => appMethod<void>('RenamePath', hostId, oldPath, newPath),
  copyPath: (hostId: string, src: string, dst: string) => appMethod<void>('CopyPath', hostId, src, dst),
  createEmptyFile: (hostId: string, path: string) => appMethod<void>('CreateEmptyFile', hostId, path),
  chmodPath: (hostId: string, path: string, octal: string) => appMethod<void>('ChmodPath', hostId, path, octal),
  pickUploadPaths: (mode: 'files' | 'folder', dir: string) => appMethod<string[]>('PickUploadPaths', mode, dir),
  uploadConflicts: (hostId: string, dir: string, paths: string[]) => appMethod<string[]>('UploadConflicts', hostId, dir, paths),
  uploadPaths: (hostId: string, dir: string, paths: string[], conflict: 'overwrite' | 'skip' | 'rename') =>
    appMethod<number>('UploadPaths', hostId, dir, paths, conflict),
  downloadFileDialog: (hostId: string, remotePath: string) => appMethod<string>('DownloadFileDialog', hostId, remotePath),
  downloadPathsDialog: (hostId: string, remotePaths: string[]) =>
    appMethod<DownloadBatchResult>('DownloadPathsDialog', hostId, remotePaths),
  cancelTransfer: (taskId: string) => appMethod<boolean>('CancelTransfer', taskId),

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
  parseNginxSource: (filePath: string, content: string) => appMethod<NginxDoc>('ParseNginxSource', filePath, content),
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
  openTerminalWithCmd: (hostId: string, cwd: string, initCmd: string, cols: number, rows: number) =>
    appMethod<string>('OpenTerminalWithCmd', hostId, cwd, initCmd, cols, rows),
  writeTerminal: (sessionId: string, dataBase64: string) => appMethod<void>('WriteTerminal', sessionId, dataBase64),
  attachTerminal: (sessionId: string) => appMethod<{ chunks: string[]; exited: boolean }>('AttachTerminal', sessionId),
  resizeTerminal: (sessionId: string, cols: number, rows: number) => appMethod<void>('ResizeTerminal', sessionId, cols, rows),
  closeTerminal: (sessionId: string) => appMethod<void>('CloseTerminal', sessionId),

  // Sudo / Local Forward / Streaming
  setHostSudoPassword: (hostId: string, password: string, useHostSSHPassword: boolean) =>
    appMethod<void>('SetHostSudoPassword', hostId, password, useHostSSHPassword),
  startLocalForward: (hostId: string, label: string, remoteAddr: string, localPort: number) =>
    appMethod<TunnelInfo>('StartLocalForward', hostId, label, remoteAddr, localPort),
  stopLocalForward: (tunnelId: string) => appMethod<void>('StopLocalForward', tunnelId),
  listLocalForwards: (hostId: string) => appMethod<TunnelInfo[]>('ListLocalForwards', hostId),
  attachStream: (streamId: string) => appMethod<{ lines: string[]; done: boolean; errMsg?: string }>('AttachStream', streamId),
  stopStream: (streamId: string) => appMethod<void>('StopStream', streamId),

  // Databases
  discoverHostDBs: (hostId: string) => appMethod<DiscoveredDB[]>('DiscoverHostDBs', hostId),
  listDBConns: (hostId: string) => appMethod<DBConnMeta[]>('ListDBConns', hostId),
  saveDBConn: (meta: DBConnMeta, password: string) => appMethod<DBConnMeta>('SaveDBConn', meta, password),
  clearDBConnPassword: (id: string) => appMethod<void>('ClearDBConnPassword', id),
  deleteDBConn: (id: string) => appMethod<void>('DeleteDBConn', id),
  testDBConn: (meta: DBConnMeta, password: string) => appMethod<string>('TestDBConn', meta, password),
  closeDBConn: (id: string) => appMethod<void>('CloseDBConn', id),
  listActiveDBConns: (hostId: string) => appMethod<string[]>('ListActiveDBConns', hostId),

  mysqlOverview: (connId: string) => appMethod<SQLOverview>('MysqlOverview', connId),
  mysqlKillProcess: (connId: string, procId: string) => appMethod<void>('MysqlKillProcess', connId, procId),
  mysqlListTables: (connId: string, dbName: string) => appMethod<TableSummary[]>('MysqlListTables', connId, dbName),
  mysqlTableSchema: (connId: string, dbName: string, table: string) => appMethod<TableSchema>('MysqlTableSchema', connId, dbName, table),
  previewMySQLDDL: (spec: DDLTableSpec, isAlter: boolean) => appMethod<string>('PreviewMySQLDDL', spec, isAlter),
  mysqlDropTable: (connId: string, dbName: string, table: string, truncate: boolean) =>
    appMethod<void>('MysqlDropTable', connId, dbName, table, truncate),
  mysqlQueryTableRows: (
    connId: string,
    dbName: string,
    table: string,
    page: number,
    pageSize: number,
    orderBy: string,
    orderDir: string,
    whereSQL: string,
  ) => appMethod<QueryResult>('MysqlQueryTableRows', connId, dbName, table, page, pageSize, orderBy, orderDir, whereSQL),
  mysqlMutateRow: (connId: string, dbName: string, table: string, mut: RowMutation) =>
    appMethod<number>('MysqlMutateRow', connId, dbName, table, mut),
  mysqlExecSQL: (connId: string, dbName: string, sqlText: string, maxRows: number) =>
    appMethod<QueryResult>('MysqlExecSQL', connId, dbName, sqlText, maxRows),
  mysqlBackupDialog: (connId: string, dbName: string) => appMethod<string>('MysqlBackupDialog', connId, dbName),

  redisOverview: (connId: string, dbIndex: number) => appMethod<RedisOverview>('RedisOverview', connId, dbIndex),
  redisScanKeys: (connId: string, dbIndex: number, pattern: string, cursor: number, count: number) =>
    appMethod<RedisScanResult>('RedisScanKeys', connId, dbIndex, pattern, cursor, count),
  redisGetKey: (connId: string, dbIndex: number, key: string) => appMethod<RedisKeyValue>('RedisGetKey', connId, dbIndex, key),
  redisSetString: (connId: string, dbIndex: number, key: string, value: string, ttlSec: number, keepTTL: boolean) =>
    appMethod<void>('RedisSetString', connId, dbIndex, key, value, ttlSec, keepTTL),
  redisMutateCollection: (connId: string, dbIndex: number, op: RedisCollectionOp) =>
    appMethod<void>('RedisMutateCollection', connId, dbIndex, op),
  redisSetTTL: (connId: string, dbIndex: number, key: string, ttlSec: number) =>
    appMethod<void>('RedisSetTTL', connId, dbIndex, key, ttlSec),
  redisDeleteKeys: (connId: string, dbIndex: number, keys: string[]) =>
    appMethod<number>('RedisDeleteKeys', connId, dbIndex, keys),
  redisDeletePrefix: (connId: string, dbIndex: number, prefix: string) =>
    appMethod<number>('RedisDeletePrefix', connId, dbIndex, prefix),
  redisExecCommand: (connId: string, dbIndex: number, cmdLine: string) =>
    appMethod<RedisCmdResult>('RedisExecCommand', connId, dbIndex, cmdLine),

  pgOverview: (connId: string) => appMethod<SQLOverview>('PgOverview', connId),
  pgKillProcess: (connId: string, pid: string) => appMethod<void>('PgKillProcess', connId, pid),
  pgListSchemas: (connId: string, dbName: string) => appMethod<string[]>('PgListSchemas', connId, dbName),
  pgListTables: (connId: string, dbName: string, schema: string) => appMethod<TableSummary[]>('PgListTables', connId, dbName, schema),
  pgTableSchema: (connId: string, dbName: string, schema: string, table: string) =>
    appMethod<TableSchema>('PgTableSchema', connId, dbName, schema, table),
  previewPGDDL: (spec: DDLTableSpec, isAlter: boolean) => appMethod<string>('PreviewPGDDL', spec, isAlter),
  pgDropTable: (connId: string, dbName: string, schema: string, table: string, truncate: boolean) =>
    appMethod<void>('PgDropTable', connId, dbName, schema, table, truncate),
  pgQueryTableRows: (
    connId: string,
    dbName: string,
    schema: string,
    table: string,
    page: number,
    pageSize: number,
    orderBy: string,
    orderDir: string,
    whereSQL: string,
  ) => appMethod<QueryResult>('PgQueryTableRows', connId, dbName, schema, table, page, pageSize, orderBy, orderDir, whereSQL),
  pgMutateRow: (connId: string, dbName: string, schema: string, table: string, mut: RowMutation) =>
    appMethod<number>('PgMutateRow', connId, dbName, schema, table, mut),
  pgExecSQL: (connId: string, dbName: string, sqlText: string, maxRows: number) =>
    appMethod<QueryResult>('PgExecSQL', connId, dbName, sqlText, maxRows),
  pgBackupDialog: (connId: string, dbName: string) => appMethod<string>('PgBackupDialog', connId, dbName),

  mongoOverview: (connId: string) => appMethod<MongoOverview>('MongoOverview', connId),
  mongoListCollections: (connId: string, dbName: string) => appMethod<MongoCollectionSummary[]>('MongoListCollections', connId, dbName),
  mongoQueryDocs: (connId: string, dbName: string, coll: string, filterJSON: string, sortJSON: string, page: number, pageSize: number) =>
    appMethod<MongoQueryResult>('MongoQueryDocs', connId, dbName, coll, filterJSON, sortJSON, page, pageSize),
  mongoSaveDoc: (connId: string, dbName: string, coll: string, docExtJSON: string, isNew: boolean) =>
    appMethod<void>('MongoSaveDoc', connId, dbName, coll, docExtJSON, isNew),
  mongoDeleteDoc: (connId: string, dbName: string, coll: string, idFilterExtJSON: string) =>
    appMethod<void>('MongoDeleteDoc', connId, dbName, coll, idFilterExtJSON),
  mongoListIndexes: (connId: string, dbName: string, coll: string) => appMethod<MongoIndexInfo[]>('MongoListIndexes', connId, dbName, coll),
  mongoBackupDialog: (connId: string, dbName: string) => appMethod<string>('MongoBackupDialog', connId, dbName),

  exportQueryResultDialog: (res: QueryResult, format: 'csv' | 'json', baseName: string) =>
    appMethod<string>('ExportQueryResultDialog', res, format, baseName),

  // Docker & Compose
  listDockerContainers: (hostId: string) => appMethod<DockerContainer[]>('ListDockerContainers', hostId),
  collectDockerStats: (hostId: string) => appMethod<DockerContainerStats[]>('CollectDockerStats', hostId),
  controlDockerContainer: (hostId: string, containerId: string, action: string) =>
    appMethod<string>('ControlDockerContainer', hostId, containerId, action),
  inspectDockerContainer: (hostId: string, containerId: string) =>
    appMethod<DockerInspectInfo>('InspectDockerContainer', hostId, containerId),
  tailDockerLogs: (hostId: string, containerId: string, tail: number) =>
    appMethod<string>('TailDockerLogs', hostId, containerId, tail),
  startDockerLogStream: (hostId: string, containerId: string, tail: number) =>
    appMethod<string>('StartDockerLogStream', hostId, containerId, tail),
  getDockerExecCmd: (hostId: string, containerId: string, shell: string) =>
    appMethod<string>('GetDockerExecCmd', hostId, containerId, shell),
  listDockerImages: (hostId: string) => appMethod<DockerImage[]>('ListDockerImages', hostId),
  startDockerPullStream: (hostId: string, imageRef: string) => appMethod<string>('StartDockerPullStream', hostId, imageRef),
  removeDockerImage: (hostId: string, imageId: string, force: boolean) =>
    appMethod<string>('RemoveDockerImage', hostId, imageId, force),
  dockerSystemDF: (hostId: string) => appMethod<DockerDiskUsage>('DockerSystemDF', hostId),
  pruneDocker: (hostId: string, target: string) => appMethod<string>('PruneDocker', hostId, target),

  listComposeProjects: (hostId: string) => appMethod<ComposeProject[]>('ListComposeProjects', hostId),
  saveComposeProjectMeta: (meta: ComposeProjectMeta) => appMethod<ComposeProjectMeta>('SaveComposeProjectMeta', meta),
  deleteComposeProjectMeta: (id: string) => appMethod<void>('DeleteComposeProjectMeta', id),
  validateComposeFile: (hostId: string, workDir: string, content: string) =>
    appMethod<NginxSaveResult>('ValidateComposeFile', hostId, workDir, content),
  readComposeFile: (hostId: string, filePath: string) =>
    appMethod<{ content: string; exists: boolean }>('ReadComposeFile', hostId, filePath),
  saveComposeFile: (hostId: string, workDir: string, filePath: string, content: string, isEnv: boolean) =>
    appMethod<string>('SaveComposeFile', hostId, workDir, filePath, content, isEnv),
  runComposeAction: (hostId: string, workDir: string, configFile: string, action: string) =>
    appMethod<string>('RunComposeAction', hostId, workDir, configFile, action),
  startComposeLogStream: (hostId: string, workDir: string, configFile: string, service: string, tail: number) =>
    appMethod<string>('StartComposeLogStream', hostId, workDir, configFile, service, tail),

  // System Tools
  listCrontab: (hostId: string, scope: 'user' | 'root') => appMethod<CronTabDoc>('ListCrontab', hostId, scope),
  previewCronNextRuns: (expr: string) => appMethod<string[]>('PreviewCronNextRuns', expr),
  saveCrontab: (hostId: string, doc: CronTabDoc, rawOverride: string) => appMethod<void>('SaveCrontab', hostId, doc, rawOverride),
  runCronJobNow: (hostId: string, scope: 'user' | 'root', envLines: string[], command: string) =>
    appMethod<string>('RunCronJobNow', hostId, scope, envLines, command),

  getFirewallStatus: (hostId: string) => appMethod<FirewallStatus>('GetFirewallStatus', hostId),
  addFirewallRule: (hostId: string, input: FirewallRuleInput) => appMethod<string>('AddFirewallRule', hostId, input),
  deleteFirewallRule: (hostId: string, backend: string, ruleId: string) =>
    appMethod<string>('DeleteFirewallRule', hostId, backend, ruleId),
  toggleFirewall: (hostId: string, backend: string, enable: boolean) =>
    appMethod<string>('ToggleFirewall', hostId, backend, enable),

  listSupervisorProcs: (hostId: string) => appMethod<SupervisorProc[]>('ListSupervisorProcs', hostId),
  controlSupervisorProc: (hostId: string, name: string, action: string) =>
    appMethod<string>('ControlSupervisorProc', hostId, name, action),
  supervisorRereadUpdate: (hostId: string) => appMethod<string>('SupervisorRereadUpdate', hostId),
  listSupervisorConfs: (hostId: string) => appMethod<SupervisorConfFile[]>('ListSupervisorConfs', hostId),
  tailSupervisorLog: (hostId: string, name: string, stderr: boolean) =>
    appMethod<string>('TailSupervisorLog', hostId, name, stderr),
  startSupervisorLogStream: (hostId: string, name: string, stderr: boolean) =>
    appMethod<string>('StartSupervisorLogStream', hostId, name, stderr),

  detectCaddy: (hostId: string) => appMethod<CaddyDoc>('DetectCaddy', hostId),
  compileCaddyPreview: (blocks: CaddySiteBlock[]) => appMethod<string>('CompileCaddyPreview', blocks),
  parseCaddySource: (cfgPath: string, content: string) => appMethod<CaddyDoc>('ParseCaddySource', cfgPath, content),
  validateCaddyfile: (hostId: string, cfgPath: string, content: string) =>
    appMethod<NginxSaveResult>('ValidateCaddyfile', hostId, cfgPath, content),
  saveAndReloadCaddy: (hostId: string, cfgPath: string, content: string, doReload: boolean) =>
    appMethod<NginxSaveResult>('SaveAndReloadCaddy', hostId, cfgPath, content, doReload),

  // Local Performance Monitor
  getLocalMonitorSnapshot: (includeProcesses: boolean) =>
    appMethod<LocalMonitorSnapshot>('GetLocalMonitorSnapshot', includeProcesses),
  killLocalProcess: (pid: number, force: boolean) =>
    appMethod<void>('KillLocalProcess', pid, force),

  // Windows / WSL 2 / External RDP
  listWSLDistros: (hostId: string) => appMethod<WSLDistro[]>('ListWSLDistros', hostId),
  listWSLTmuxSessions: (hostId: string, distro: string) =>
    appMethod<TmuxSession[]>('ListWSLTmuxSessions', hostId, distro),
  listWindowsServices: (hostId: string) => appMethod<WindowsService[]>('ListWindowsServices', hostId),
  controlWindowsService: (hostId: string, name: string, action: string) =>
    appMethod<string>('ControlWindowsService', hostId, name, action),
  getWindowsSetupScript: () => appMethod<string>('GetWindowsSetupScript'),
  openExternalRDP: (hostId: string) => appMethod<string>('OpenExternalRDP', hostId),

  // AI Agent
  setAgentGlobal: (enabled: boolean) => appMethod<void>('SetAgentGlobal', enabled),
  setHostAllowAgent: (hostId: string, allow: boolean) => appMethod<HostMeta>('SetHostAllowAgent', hostId, allow),
  getAgentLogs: () => appMethod<AgentLog[]>('GetAgentLogs'),
  simulateAgentCheck: (alias: string) => appMethod<AgentLog>('SimulateAgentCheck', alias),
  installSpCliSymlink: () => appMethod<string>('InstallSpCliSymlink'),
  getApprovedAgentHostIDs: () => appMethod<string[]>('GetApprovedAgentHostIDs'),
  getPendingAgentApprovals: () => appMethod<AgentApprovalRequest[]>('GetPendingAgentApprovals'),
  resolveAgentApproval: (id: string, approved: boolean) => appMethod<boolean>('ResolveAgentApproval', id, approved),
  resolveAgentApprovalOnce: (id: string) => appMethod<boolean>('ResolveAgentApprovalOnce', id),
  getSpStatus: () => appMethod<SpStatus>('GetSpStatus'),
  revokeAgentHostApproval: (hostId: string) => appMethod<void>('RevokeAgentHostApproval', hostId),

  // Relay Network & Local Controlled Node
  listRelays: () => appMethod<RelayProfile[]>('ListRelays'),
  listRelayRuntimeStates: () => appMethod<RelayRuntimeState[]>('ListRelayRuntimeStates'),
  testRelayConnection: (endpoint: string, certFingerprint: string, masterToken: string, bypassTun: boolean) =>
    appMethod<RelayServerStatusResponse>('TestRelayConnection', endpoint, certFingerprint, masterToken, bypassTun),
  testRelayConnectionByID: (relayId: string, endpoint: string, certFingerprint: string, masterToken: string, bypassTun: boolean) =>
    appMethod<RelayServerStatusResponse>('TestRelayConnectionByID', relayId, endpoint, certFingerprint, masterToken, bypassTun),
  saveRelayProfile: (input: RelayProfileInput) => appMethod<RelayProfile>('SaveRelayProfile', input),
  deleteRelayProfile: (id: string) => appMethod<void>('DeleteRelayProfile', id),
  refreshRelayNodes: (relayId: string) => appMethod<RelayNodeInfo[]>('RefreshRelayNodes', relayId),
  createRelayJoinBundle: (relayId: string, label: string, ttlMinutes: number, maxUses: number) =>
    appMethod<JoinBundleResult>('CreateRelayJoinBundle', relayId, label, ttlMinutes, maxUses),
  exportRelayMasterBundle: (relayId: string) => appMethod<string>('ExportRelayMasterBundle', relayId),
  decodeRelayMasterBundle: (bundle: string) => appMethod<RelayProfileInput>('DecodeRelayMasterBundle', bundle),
  revokeRelayNode: (relayId: string, nodeId: string) => appMethod<void>('RevokeRelayNode', relayId, nodeId),
  deploySelfHostedRelay: (req: DeployRelayRequest) => appMethod<RelayProfile>('DeploySelfHostedRelay', req),
  manageRemoteRelay: (relayId: string, action: string) =>
    appMethod<RemoteRelayStatus>('ManageRemoteRelay', relayId, action),

  getLocalNodeState: () => appMethod<LocalNodeSetupResult>('GetLocalNodeState'),
  pairLocalNodeWithBundle: (bundleStr: string, nodeName: string, localSshPort: number, bypassTun: boolean) =>
    appMethod<LocalNodeSetupResult>('PairLocalNodeWithBundle', bundleStr, nodeName, localSshPort, bypassTun),
  pairLocalNodeWithRelay: (relayId: string, nodeName: string, localSshPort: number) =>
    appMethod<LocalNodeSetupResult>('PairLocalNodeWithRelay', relayId, nodeName, localSshPort),
  setLocalNodeEnabled: (enabled: boolean) => appMethod<LocalNodeSetupResult>('SetLocalNodeEnabled', enabled),
  updateLocalNodeSettings: (nodeName: string, localSshPort: number, autoStart: boolean, bypassTun: boolean) =>
    appMethod<LocalNodeSetupResult>('UpdateLocalNodeSettings', nodeName, localSshPort, autoStart, bypassTun),
  unpairLocalNode: () => appMethod<LocalNodeSetupResult>('UnpairLocalNode'),
  getLocalSSHGuide: (port: number) => appMethod<LocalSSHGuide>('GetLocalSSHGuide', port),
  openLocalSSHSettings: () => appMethod<void>('OpenLocalSSHSettings'),
};
