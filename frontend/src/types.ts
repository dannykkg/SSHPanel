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
}

export interface HostMeta {
  id: string;
  alias: string;
  name: string;
  host: string;
  port: number;
  username: string;
  authType: 'ssh_key' | 'password';
  bypassTun: boolean;
  allowAgent: boolean;
  hue: string;
  bookmarks: string[];
  hostKeyPub: string;
  osName: string;
  nginxDir: string;
}

export interface HostSecretInput {
  password?: string;
  privateKeyPem?: string;
  passphrase?: string;
}

export interface TestConnectResult {
  hostKeyPub: string;
  osName: string;
  latencyMs: number;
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
  error?: string;
}

export interface ServiceGroup {
  id: string;
  name: string;
}

export interface CustomCmds {
  statusCmd: string;
  startCmd: string;
  stopCmd: string;
  restartCmd: string;
  logPath: string;
}

export type ServiceKind = 'nginx' | 'pm2' | 'systemd' | 'git' | 'custom';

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
  done: boolean;
  err?: string;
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
  restarted: boolean;
  restartAttempt: boolean;
  backupPath?: string;
  writeCommand: string;
  restartCommand?: string;
  restartOutput?: string;
  warning?: string;
  error?: string;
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
