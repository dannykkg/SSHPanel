import type { ErrorPayload } from './i18n/errors';

export type ToastLevel = 'success' | 'warn' | 'error';
export type VaultState = 'uninitialized' | 'locked' | 'unlocked';

export interface LocalNetStatus {
  physIface: string;
  physIP: string;
  physIndex: number;
  hasIPv6Default: boolean;
  hasTun: boolean;
  tunIfaces: string[];
}

export interface Settings {
  agentGlobalEnabled: boolean;
  autoLockMinutes: number;
  theme: 'system' | 'dark' | 'light';
  /** '' follows the system language. */
  language?: '' | 'zh-CN' | 'en';
  /** Terminal font size in px (10-24). */
  terminalFontSize?: number;
  /** Lines of scrollback per terminal tab. */
  terminalScrollback?: number;
  /** Keep running in the tray / Dock when the window is closed. */
  closeToTray?: boolean;
  /** Background status check interval in minutes; 0 = off. */
  patrolMinutes: number;
}

export interface AppInfo {
  version: string;
  commit?: string;
  dataDir: string;
  releases: string;
}

export interface UpdateCheckResult {
  current: string;
  latest: string;
  hasUpdate: boolean;
  url: string;
  notes?: string;
}

export interface VaultRestoreResult {
  keptPath?: string;
}

export interface VaultAutoBackup {
  name: string;
  path: string;
  kind: 'prev' | 'guard' | 'daily' | 'weekly' | string;
  size: number;
  modTime: number;
}

export interface BiometricStatus {
  supported: boolean;
  available: boolean;
  kind: string;
  enrolled: boolean;
  reason?: string;
}

export interface HostMeta {
  id: string;
  alias: string;
  name: string;
  host: string;
  port: number;
  username: string;
  authType: 'ssh_key' | 'password' | 'local';
  isLocal?: boolean;
  bypassTun: boolean;
  allowAgent: boolean;
  hue: string;
  bookmarks: string[];
  hostKeyPub: string;
  osName: string;
  osFamily?: 'linux' | 'windows' | 'darwin' | string;
  shellType?: 'sh' | 'powershell' | 'cmd' | 'wsl' | string;
  defaultWslDistro?: string;
  nginxDir: string;
  connMode?: '' | 'direct' | 'relay' | 'jump';
  relayId?: string;
  relayNodeId?: string;
  jumpHostId?: string;
  /** Optional user-tagged cloud provider key, see utils/cloudProviders.ts */
  cloudProvider?: string;
  /** Optional HostGroup.id for sidebar grouping; empty = ungrouped */
  groupId?: string;
}

export interface RelayProfile {
  id: string;
  name: string;
  kind: 'official' | 'self_hosted' | string;
  endpoint: string;
  certFingerprint?: string;
  managedHostId?: string;
  listenPort?: number;
  bypassTun: boolean;
  enabled: boolean;
}

export interface RelayProfileInput extends RelayProfile {
  masterToken?: string;
}

export interface RelayNodeInfo {
  nodeId: string;
  namespaceId: string;
  name: string;
  hostname: string;
  osFamily: string;
  arch: string;
  sshPort: number;
  sshReady: boolean;
  sshHostKeyPub?: string;
  appVersion: string;
  mode: 'desktop' | 'cli' | string;
  online: boolean;
  remoteIp?: string;
  lastSeenUnix: number;
  connectedUnix?: number;
  activeStreams: number;
}

export interface RelayRuntimeState {
  relayId: string;
  connected: boolean;
  namespaceId?: string;
  version?: string;
  lastError?: string;
  lastErrorInfo?: ErrorPayload;
  nodes: RelayNodeInfo[];
}

export interface RelayServerStatusResponse {
  ok: boolean;
  version: string;
  namespaceId: string;
  onlineNodes: number;
  totalNodes: number;
  activeStreams: number;
  uptimeSeconds: number;
  certFingerprint?: string;
}

export interface JoinBundleResult {
  relayId: string;
  bundle: string;
  joinToken: string;
  expiresAtUnix: number;
  installCommand: string;
  certFingerprint?: string;
}

export interface DeployRelayRequest {
  hostId: string;
  name: string;
  publicHost: string;
  listenPort: number;
  noTls: boolean;
}

export interface RemoteRelayStatus {
  installed: boolean;
  active: boolean;
  serviceState: string;
  version: string;
  certFingerprint: string;
  logs?: string;
}

export interface LocalNodeConfig {
  enabled: boolean;
  autoStart: boolean;
  nodeId: string;
  namespaceId?: string;
  nodeName: string;
  relayName?: string;
  relayEndpoint: string;
  certFingerprint?: string;
  nodeToken: string;
  localSshPort: number;
  mode: string;
  bypassTun: boolean;
}

export interface LocalNodeAgentStatus {
  running: boolean;
  state: 'stopped' | 'connecting' | 'connected' | 'reconnecting' | 'revoked' | 'external' | 'error' | string;
  nodeId: string;
  namespaceId: string;
  nodeName: string;
  relayEndpoint: string;
  localSshPort: number;
  localSshReady: boolean;
  activeStreams: number;
  lastError?: string;
  lastErrorInfo?: ErrorPayload;
  connectedSince?: number;
  externalOwner?: string;
  externalPid?: number;
  osFamily: string;
}

export interface LocalNodeSetupResult {
  config: LocalNodeConfig;
  status: LocalNodeAgentStatus;
}

export interface LocalSSHGuide {
  osFamily: string;
  port: number;
  ready: boolean;
  title: string;
  description: string;
  commandHint?: string;
}

export interface HostSecretInput {
  password?: string;
  privateKeyPem?: string;
  passphrase?: string;
  /** Use a key from the shared key library. */
  keyRef?: string;
}

export interface TestConnectResult {
  hostKeyPub: string;
  osName: string;
  osFamily?: string;
  shellType?: string;
  wslDistros?: string[];
  latencyMs: number;
}

export interface GPUMetric {
  index: number;
  name: string;
  utilPct: number;
  memUsedMb: number;
  memTotalMb: number;
  memPct: number;
  tempC: number;
}

export interface HostMetrics {
  hostId: string;
  online: boolean;
  cpu: number;
  memUsed: string;
  memTotal: string;
  memPct: number;
  diskPct: number;
  diskTotal: string;
  latencyMs: number;
  osName?: string;
  osFamily?: string;
  gpus?: GPUMetric[];
  /** 1 / 5 / 15 minute load average. */
  load?: number[];
  uptimeSec?: number;
  netRxBps: number;
  netTxBps: number;
  netSampled?: boolean;
  /** Current month traffic in bytes, from vnstat on the server when installed. */
  monthRx?: number;
  monthTx?: number;
  monthLabel?: string;
  error?: string;
  errorInfo?: ErrorPayload;
}

export interface ServiceGroup {
  id: string;
  name: string;
}

/** A host opened or a workbench service used recently, newest first. */
export interface RecentItem {
  kind: 'host' | 'service';
  id: string;
  /** unix seconds */
  at: number;
}

/** Sidebar folder for hosts (separate from workbench ServiceGroup). */
export interface HostGroup {
  id: string;
  name: string;
}

export interface CustomCmds {
  statusCmd: string;
  startCmd: string;
  stopCmd: string;
  restartCmd: string;
  logPath: string;
  execEnv?: '' | 'default' | 'powershell' | 'wsl';
  wslDistro?: string;
}

export type ServiceKind =
  | 'nginx'
  | 'pm2'
  | 'systemd'
  | 'git'
  | 'custom'
  | 'docker'
  | 'compose'
  | 'supervisor'
  | 'caddy';

export interface QuickAction {
  id: string;
  label: string;
  cmd: string;
}

export interface WorkbenchItem {
  id: string;
  title: string;
  groupId: string;
  hostId: string;
  kind: ServiceKind;
  target: string;
  workdir: string;
  endpoint: string;
  webUrl?: string;
  configPath?: string;
  note: string;
  quickActions?: QuickAction[];
  customCmds?: CustomCmds;
}

export interface WorkbenchLiveStatus {
  itemId: string;
  status: 'running' | 'stopped' | 'attention' | 'offline' | 'checking';
  detail: string;
}

export interface FileEntry {
  name: string;
  path: string;
  isDir: boolean;
  size: number;
  sizeHuman: string;
  modified: string;
  perms: string;
  isSymlink: boolean;
}

export interface DriveInfo {
  name: string;
  path: string;
  totalGb: number;
  freeGb: number;
  usedPct: number;
}

export interface WSLDistro {
  name: string;
  state: string;
  version: string;
  isDefault: boolean;
}

export interface TmuxSession {
  distro: string;
  name: string;
  windows: number;
  attached: boolean;
  created: string;
}

export interface WindowsService {
  name: string;
  displayName: string;
  status: string;
  startType: string;
}

export interface FileLogChunk {
  content: string;
  totalLines: number;
  startLine: number;
  endLine: number;
}

export interface TransferProgress {
  taskId: string;
  filename: string;
  direction: 'upload' | 'download';
  transferred: number;
  total: number;
  pct: number;
  speedBps?: number;
  fileIndex?: number;
  fileTotal?: number;
  done: boolean;
  canceled?: boolean;
  err?: string;
  errInfo?: ErrorPayload;
}

export interface DownloadBatchResult {
  destDir: string;
  fileCount: number;
  dirCount: number;
}

export interface SystemdUnit {
  name: string;
  description: string;
  activeState: 'active' | 'inactive' | 'failed';
  subState: string;
  enabled: boolean;
}

export interface SystemdUnitBlock {
  section: string;
  body: string;
}

export interface SystemdContext {
  unit: string;
  workdir: string;
  configPath: string;
  ports: string[];
  endpoint: string;
  webUrl: string;
  suggestedActions: QuickAction[];
}

export interface Pm2Process {
  id: number;
  name: string;
  pid: number;
  status: string;
  cpu: number;
  memMb: number;
  restarts: number;
  cwd: string;
  uptime: string;
}

export interface NginxConfSummary {
  name: string;
  path: string;
  domain: string;
  blocks: number;
}

export interface NginxNode {
  id: string;
  kind: 'directive' | 'block' | 'comment';
  key?: string;
  args?: string;
  value?: string;
  title?: string;
  enabled: boolean;
  trailingComment?: string;
  children?: NginxNode[];
}

export interface NginxDoc {
  path: string;
  name: string;
  domain: string;
  fallbackRaw: boolean;
  fallbackReason?: string;
  fallbackReasonInfo?: ErrorPayload;
  raw: string;
  nodes: NginxNode[];
}

export interface NginxSaveResult {
  ok: boolean;
  rolledBack: boolean;
  reloaded: boolean;
  output: string;
}

export interface GitCredMeta {
  id: string;
  label: string;
  kind: 'ssh_key' | 'https_token';
  username?: string;
}

export interface GitCredSecretInput {
  privateKeyPem?: string;
  passphrase?: string;
  token?: string;
}

export interface GitRepoBinding {
  id: string;
  hostId: string;
  name: string;
  path: string;
  remote: string;
  branch: string;
  authMode: string;
  pullStrategy: 'ff-only' | 'rebase' | 'reset';
  linkedService: string;
  postPullCmd: string;
  wslDistro?: string;
}

export interface GitCommit {
  hash: string;
  msg: string;
  time: string;
}

export interface GitRepoStatus {
  binding: GitRepoBinding;
  branch: string;
  branches: string[];
  remote: string;
  clean: boolean;
  behind: number;
  commits: GitCommit[];
  error?: string;
  errorInfo?: ErrorPayload;
}

export interface GitPullOptions {
  authMode: string;
  branch: string;
  pullStrategy: string;
  withRestart: boolean;
}

export interface GitPullStep {
  repoId: string;
  index: number;
  title: string;
  detail: string;
  status: 'ok' | 'error';
  errorInfo?: ErrorPayload;
}

export interface DiscoveredItem {
  kind: ServiceKind;
  label: string;
  sub: string;
  target: string;
  workdir: string;
}

export interface CandidateDir {
  dir: string;
  tag: string;
}

export interface ScriptCandidate {
  label: string;
  startCmd: string;
  stopCmd: string;
  restartCmd: string;
  statusCmd: string;
}

export interface ConfigCandidate {
  path: string;
  name: string;
  format: 'json' | 'yaml' | 'ini' | 'env';
}

export interface DirScanResult {
  dir: string;
  scripts: ScriptCandidate[];
  logs: string[];
  configs: ConfigCandidate[];
}

export type ConfigFormat = 'json' | 'yaml' | 'ini' | 'env' | 'raw';
export type ConfigValueType = 'string' | 'number' | 'bool' | 'null' | 'object' | 'array';

export interface ConfigNode {
  path: string[];
  key: string;
  valueType: ConfigValueType;
  value: string;
  comment?: string;
  children?: ConfigNode[];
}

export interface ConfigPatch {
  op: 'set' | 'add' | 'delete';
  path: string[];
  valueType?: ConfigValueType;
  value?: string;
}

export interface ConfigDoc {
  path: string;
  name: string;
  format: ConfigFormat;
  supported: boolean;
  fallbackReason?: string;
  fallbackReasonInfo?: ErrorPayload;
  raw: string;
  hash: string;
  nodes: ConfigNode[];
}

export interface ReloadCapability {
  supported: boolean;
  serviceId?: string;
  serviceName?: string;
  serviceKind?: string;
  restartCmd?: string;
  warning?: string;
}

export interface ConfigInspectResult {
  doc: ConfigDoc;
  reloadCapability: ReloadCapability;
  writeCmdPreview: string;
}

export interface ConfigApplyRequest {
  hostId: string;
  filePath: string;
  itemId?: string;
  newContent: string;
  expectedHash?: string;
  force?: boolean;
  doRestart: boolean;
}

export interface ConfigApplyResult {
  ok: boolean;
  conflict?: boolean;
  written: boolean;
  newHash?: string;
  restarted: boolean;
  restartAttempt: boolean;
  backupPath?: string;
  writeCommand: string;
  restartCommand?: string;
  restartOutput?: string;
  warning?: string;
  error?: string;
  errorInfo?: ErrorPayload;
}

export interface AgentLog {
  id: string;
  time: string;
  cmd: string;
  host: string;
  mech: string;
  ok: boolean;
}

export interface AgentApprovalRequest {
  id: string;
  hostId: string;
  alias: string;
  hostName: string;
  authType: 'ssh_key' | 'password';
  bypassTun: boolean;
  command: string;
  expiresAt: number;
}

// --- Tunnel & Sudo ---

export interface TunnelInfo {
  id: string;
  hostId: string;
  label: string;
  localAddr: string;
  localPort: number;
  remoteAddr: string;
  activeConns: number;
}

// --- Databases ---

export type DBEngine = 'mysql' | 'redis' | 'postgres' | 'mongo';

export interface DBConnMeta {
  id: string;
  hostId: string;
  engine: DBEngine;
  name: string;
  addr: string;
  port: number;
  username: string;
  defaultDb: string;
  source: 'host' | 'docker';
  containerName?: string;
  tlsMode?: '' | 'skip-verify' | 'required';
}

export interface DiscoveredDB {
  engine: DBEngine;
  name: string;
  addr: string;
  port: number;
  source: 'host' | 'docker';
  containerName?: string;
  detail: string;
  alreadySaved: boolean;
}

export interface DBDatabaseSummary {
  name: string;
  tables: number;
  sizeBytes: number;
  sizeHuman: string;
  collation?: string;
}

export interface DBProcess {
  id: string;
  user: string;
  host: string;
  db: string;
  command: string;
  timeSec: number;
  state: string;
  info: string;
}

export interface SQLOverview {
  engine: string;
  version: string;
  uptimeSec: number;
  connections: number;
  maxConns: number;
  qps: number;
  databases: DBDatabaseSummary[];
  processes: DBProcess[];
}

export interface TableSummary {
  schema?: string;
  name: string;
  engine?: string;
  rows: number;
  sizeBytes: number;
  sizeHuman: string;
  comment?: string;
}

export interface TableColumn {
  name: string;
  type: string;
  nullable: boolean;
  key: string;
  default: string | null;
  extra: string;
  comment: string;
}

export interface TableIndex {
  name: string;
  unique: boolean;
  primary: boolean;
  columns: string[];
  type?: string;
}

export interface TableSchema {
  database: string;
  schema?: string;
  table: string;
  columns: TableColumn[];
  indexes: TableIndex[];
  primaryKeys: string[];
  ddl: string;
}

export interface DDLColumnSpec {
  originalName?: string;
  name: string;
  type: string;
  nullable: boolean;
  primaryKey: boolean;
  autoIncrement: boolean;
  default: string | null;
  dropDefault?: boolean;
  comment: string;
  drop?: boolean;
  unchanged?: boolean;
}

export interface DDLIndexSpec {
  originalName?: string;
  name: string;
  unique: boolean;
  columns: string[];
  drop?: boolean;
  unchanged?: boolean;
}

export interface DDLTableSpec {
  database: string;
  schema?: string;
  table: string;
  engine?: string;
  charset?: string;
  comment?: string;
  columns: DDLColumnSpec[];
  indexes?: DDLIndexSpec[];
}

export interface QueryColumn {
  name: string;
  type: string;
  isBlob?: boolean;
}

export interface QueryCell {
  null?: boolean;
  value: string;
  isBlob?: boolean;
}

export interface QueryResult {
  columns: QueryColumn[];
  rows: QueryCell[][];
  totalCount?: number;
  affectedRows: number;
  durationMs: number;
  truncated?: boolean;
  message?: string;
}

export interface RowMutation {
  op: 'insert' | 'update' | 'delete';
  keys?: Record<string, string | null>;
  values?: Record<string, string | null>;
}

export interface BackupProgress {
  taskId: string;
  connId: string;
  database: string;
  bytes: number;
  done: boolean;
  localPath?: string;
  error?: string;
}

export interface RedisDBInfo {
  index: number;
  keys: number;
  expires: number;
}

export interface RedisOverview {
  version: string;
  mode: string;
  uptimeSec: number;
  connectedClients: number;
  usedMemory: number;
  usedMemoryHuman: string;
  maxMemory: number;
  maxMemoryHuman: string;
  memPct: number;
  hitRate: number;
  opsPerSec: number;
  totalKeys: number;
  dbs: RedisDBInfo[];
}

export interface RedisKeyMeta {
  key: string;
  type: string;
  ttlSec: number;
}

export interface RedisScanResult {
  cursor: number;
  done: boolean;
  keys: RedisKeyMeta[];
}

export interface RedisZSetItem {
  member: string;
  score: number;
}

export interface RedisKeyValue {
  key: string;
  type: string;
  ttlSec: number;
  size: number;
  truncated?: boolean;
  stringVal?: string;
  hashVal?: Record<string, string>;
  listVal?: string[];
  setVal?: string[];
  zsetVal?: RedisZSetItem[];
}

export interface RedisCollectionOp {
  key: string;
  type: 'hash' | 'list' | 'set' | 'zset';
  action: 'set' | 'add' | 'remove' | 'set_index' | 'remove_index';
  field?: string;
  value?: string;
  index?: number;
  score?: number;
}

export interface RedisCmdResult {
  output: string;
  durationMs: number;
}

export interface MongoCollectionSummary {
  name: string;
  count: number;
  sizeBytes: number;
  sizeHuman: string;
}

export interface MongoDBSummary {
  name: string;
  sizeBytes: number;
  sizeHuman: string;
  collections: number;
}

export interface MongoOverview {
  version: string;
  uptimeSec: number;
  connections: number;
  storageEngine: string;
  databases: MongoDBSummary[];
}

export interface MongoQueryResult {
  documents: string[];
  totalCount: number;
  durationMs: number;
}

export interface MongoIndexInfo {
  name: string;
  keys: string;
  unique: boolean;
}

// --- Docker & Compose ---

export interface DockerPortMapping {
  hostIp: string;
  hostPort: number;
  containerPort: string;
  protocol: string;
}

export interface DockerContainer {
  id: string;
  name: string;
  image: string;
  state: string;
  status: string;
  ports: string;
  portMappings: DockerPortMapping[];
  composeProject?: string;
  composeService?: string;
  createdAt: string;
  networks: string;
}

export interface DockerContainerStats {
  id: string;
  name: string;
  cpuPerc: string;
  memUsage: string;
  memPerc: string;
  netIo: string;
  blockIo: string;
  pids: string;
}

export interface DockerMount {
  type: string;
  source: string;
  destination: string;
  mode: string;
  rw: boolean;
}

export interface DockerEnvVar {
  key: string;
  value: string;
  sensitive: boolean;
}

export interface DockerInspectInfo {
  id: string;
  name: string;
  image: string;
  state: string;
  restartPolicy: string;
  command: string;
  created: string;
  ipAddress: string;
  networks: string[];
  ports: string[];
  mounts: DockerMount[];
  env: DockerEnvVar[];
}

export interface DockerImage {
  id: string;
  repository: string;
  tag: string;
  size: string;
  createdSince: string;
  inUse: boolean;
}

export interface DockerDiskUsage {
  imagesSize: string;
  containersSize: string;
  volumesSize: string;
  buildCacheSize: string;
}

export interface ComposeProjectMeta {
  id: string;
  hostId: string;
  name: string;
  configPath: string;
  workdir: string;
}

export interface ComposeProject {
  id: string;
  name: string;
  status: string;
  workDir: string;
  configFile: string;
  running: number;
  total: number;
  source: 'auto' | 'manual';
  savedId?: string;
  composeCmd?: string;
}

// --- System Tools ---

export interface CronJob {
  id: string;
  schedule: string;
  command: string;
  comment: string;
  enabled: boolean;
  nextRuns?: string[];
  lineNo: number;
}

export interface ComposeFileReadResult {
  content: string;
  exists: boolean;
}

export interface CronTabDoc {
  scope: 'user' | 'root';
  envLines: string[];
  jobs: CronJob[];
  raw: string;
  otherLines?: string[];
  useRaw?: boolean;
}

export interface FirewallRule {
  id: string;
  port: string;
  proto: string;
  action: string;
  from: string;
  comment?: string;
  iface?: string;
  v6?: boolean;
  protected?: boolean;
}

export interface ListeningPort {
  proto: string;
  addr: string;
  port: number;
  process: string;
  publicBind: boolean;
  firewallHas: boolean;
}

export interface FirewallStatus {
  backend: 'ufw' | 'firewalld' | 'none';
  enabled: boolean;
  defaultIn?: string;
  defaultOut?: string;
  zone?: string;
  protectedPorts: number[];
  rules: FirewallRule[];
  listeningPorts: ListeningPort[];
  rawOutput?: string;
}

export interface FirewallRuleInput {
  backend: string;
  port: string;
  proto: string;
  action: string;
  from: string;
  comment: string;
}

export interface SupervisorProc {
  name: string;
  state: string;
  pid: number;
  uptime: string;
  detail: string;
}

export interface SupervisorConfFile {
  name: string;
  path: string;
}

export interface CaddySiteBlock {
  id: string;
  addresses: string[];
  upstreams?: string[];
  root?: string;
  fileServer?: boolean;
  encode?: string;
  rawDirectives: string[];
}

export interface CaddyDoc {
  path: string;
  raw: string;
  blocks: CaddySiteBlock[];
  canStruct: boolean;
  reason?: string;
  installed: boolean;
  running: boolean;
  version?: string;
}

// --- Local Performance Monitor ---

export interface LocalSystemInfo {
  hostname: string;
  osName: string;
  arch: string;
  chipModel: string;
  logicalCores: number;
  perfCores: number;
  effCores: number;
  uptimeSeconds: number;
  load1: number;
  load5: number;
  load15: number;
  processCount: number;
}

export interface LocalCoreUsage {
  index: number;
  kind: 'P' | 'E' | 'C' | string;
  total: number;
  user: number;
  system: number;
}

export interface LocalCPUSnapshot {
  totalPct: number;
  userPct: number;
  systemPct: number;
  idlePct: number;
  cores: LocalCoreUsage[];
}

export interface LocalMemorySnapshot {
  totalBytes: number;
  usedBytes: number;
  appBytes: number;
  wiredBytes: number;
  compressedBytes: number;
  cachedBytes: number;
  freeBytes: number;
  usedPct: number;
  pressureLevel: 'normal' | 'warn' | 'critical' | string;
  swapTotalBytes: number;
  swapUsedBytes: number;
  swapFreeBytes: number;
  pageInsPerSec: number;
  pageOutsPerSec: number;
}

export interface LocalGPUSnapshot {
  available: boolean;
  name: string;
  deviceUtilPct: number;
  rendererUtilPct: number;
  tilerUtilPct: number;
  inUseMemBytes: number;
  allocMemBytes: number;
}

export interface LocalNetInterfaceStat {
  name: string;
  kind: 'physical' | 'tun' | 'other' | string;
  ipv4?: string;
  rxBytesSec: number;
  txBytesSec: number;
  totalRx: number;
  totalTx: number;
  up: boolean;
}

export interface LocalNetworkSnapshot {
  rxBytesSec: number;
  txBytesSec: number;
  totalRx: number;
  totalTx: number;
  interfaces: LocalNetInterfaceStat[];
}

export interface LocalDiskVolume {
  mountPoint: string;
  name: string;
  fsType: string;
  totalBytes: number;
  usedBytes: number;
  availBytes: number;
  usedPct: number;
  isPrimary: boolean;
}

export interface LocalDiskSnapshot {
  readBytesSec: number;
  writeBytesSec: number;
  readOpsSec: number;
  writeOpsSec: number;
  totalRead: number;
  totalWrite: number;
  volumes: LocalDiskVolume[];
}

export interface LocalBatterySnapshot {
  present: boolean;
  percent: number;
  isCharging: boolean;
  externalPower: boolean;
  cycleCount: number;
  healthPct: number;
  timeRemainMin: number;
  powerWatts: number;
  temperatureC: number;
}

export interface LocalThermalSnapshot {
  available: boolean;
  pressureState: 'nominal' | 'fair' | 'serious' | 'critical' | string;
  cpuTempC: number;
  gpuTempC: number;
  socTempC: number;
  ssdTempC: number;
}

export interface LocalProcessInfo {
  pid: number;
  ppid: number;
  name: string;
  command: string;
  cpuPct: number;
  memBytes: number;
  memPct: number;
  category: 'db' | 'container' | 'runtime' | 'web' | 'app' | string;
}

export interface LocalMonitorSnapshot {
  timestampMs: number;
  system: LocalSystemInfo;
  cpu: LocalCPUSnapshot;
  memory: LocalMemorySnapshot;
  gpu: LocalGPUSnapshot;
  network: LocalNetworkSnapshot;
  disk: LocalDiskSnapshot;
  battery: LocalBatterySnapshot;
  thermal: LocalThermalSnapshot;
  processes: LocalProcessInfo[];
}

export interface SSHKeyMeta {
  id: string;
  name: string;
  publicKey: string;
  fingerprint: string;
  encrypted: boolean;
  createdAt: number;
  hostIds: string[];
}

export interface SSHImportCandidate {
  alias: string;
  importAlias: string;
  hostName: string;
  user: string;
  port: number;
  keyPath?: string;
  keyStatus: 'ok' | 'encrypted' | 'missing' | 'none' | 'inlibrary';
  keyFingerprint?: string;
  proxyJump?: string;
  jumpAlias?: string;
  exists: boolean;
  source: string;
}

export interface SSHImportScan {
  configPath: string;
  found: boolean;
  candidates: SSHImportCandidate[];
  warnings: string[];
}

export interface SSHImportResult {
  imported: number;
  keysAdded: number;
  keysReused: number;
  needSecret: string[];
  warnings: string[];
}

export interface SpStatus {
  bundled?: string;
  onPath?: string;
  installed: boolean;
  socketPath: string;
  pathPending?: boolean;
}
