export namespace agentvault {
	
	export class AgentLog {
	    id: string;
	    time: string;
	    cmd: string;
	    host: string;
	    mech: string;
	    ok: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AgentLog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.cmd = source["cmd"];
	        this.host = source["host"];
	        this.mech = source["mech"];
	        this.ok = source["ok"];
	    }
	}
	export class ApprovalRequest {
	    id: string;
	    hostId: string;
	    alias: string;
	    hostName: string;
	    authType: string;
	    bypassTun: boolean;
	    command: string;
	    expiresAt: number;
	
	    static createFrom(source: any = {}) {
	        return new ApprovalRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.hostId = source["hostId"];
	        this.alias = source["alias"];
	        this.hostName = source["hostName"];
	        this.authType = source["authType"];
	        this.bypassTun = source["bypassTun"];
	        this.command = source["command"];
	        this.expiresAt = source["expiresAt"];
	    }
	}

}

export namespace main {
	
	export class GitCredSecretInput {
	    privateKeyPem?: string;
	    passphrase?: string;
	    token?: string;
	
	    static createFrom(source: any = {}) {
	        return new GitCredSecretInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.privateKeyPem = source["privateKeyPem"];
	        this.passphrase = source["passphrase"];
	        this.token = source["token"];
	    }
	}
	export class HostSecretInput {
	    password?: string;
	    privateKeyPem?: string;
	    passphrase?: string;
	
	    static createFrom(source: any = {}) {
	        return new HostSecretInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.password = source["password"];
	        this.privateKeyPem = source["privateKeyPem"];
	        this.passphrase = source["passphrase"];
	    }
	}

}

export namespace netdial {
	
	export class LocalNetStatus {
	    physIface: string;
	    physIP: string;
	    physIndex: number;
	    physSubnet?: string;
	    hasIPv6Default: boolean;
	    hasTun: boolean;
	    tunIfaces: string[];
	
	    static createFrom(source: any = {}) {
	        return new LocalNetStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.physIface = source["physIface"];
	        this.physIP = source["physIP"];
	        this.physIndex = source["physIndex"];
	        this.physSubnet = source["physSubnet"];
	        this.hasIPv6Default = source["hasIPv6Default"];
	        this.hasTun = source["hasTun"];
	        this.tunIfaces = source["tunIfaces"];
	    }
	}

}

export namespace services {
	
	export class CandidateDir {
	    dir: string;
	    tag: string;
	
	    static createFrom(source: any = {}) {
	        return new CandidateDir(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.tag = source["tag"];
	    }
	}
	export class ConfigApplyRequest {
	    hostId: string;
	    filePath: string;
	    itemId?: string;
	    newContent: string;
	    expectedHash?: string;
	    force?: boolean;
	    doRestart: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ConfigApplyRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostId = source["hostId"];
	        this.filePath = source["filePath"];
	        this.itemId = source["itemId"];
	        this.newContent = source["newContent"];
	        this.expectedHash = source["expectedHash"];
	        this.force = source["force"];
	        this.doRestart = source["doRestart"];
	    }
	}
	export class ConfigApplyResult {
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
	
	    static createFrom(source: any = {}) {
	        return new ConfigApplyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.conflict = source["conflict"];
	        this.written = source["written"];
	        this.restarted = source["restarted"];
	        this.restartAttempt = source["restartAttempt"];
	        this.backupPath = source["backupPath"];
	        this.writeCommand = source["writeCommand"];
	        this.restartCommand = source["restartCommand"];
	        this.restartOutput = source["restartOutput"];
	        this.warning = source["warning"];
	        this.error = source["error"];
	    }
	}
	export class ConfigCandidate {
	    path: string;
	    name: string;
	    format: string;
	
	    static createFrom(source: any = {}) {
	        return new ConfigCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.format = source["format"];
	    }
	}
	export class ConfigNode {
	    path: string[];
	    key: string;
	    valueType: string;
	    value: string;
	    comment?: string;
	    children?: ConfigNode[];
	
	    static createFrom(source: any = {}) {
	        return new ConfigNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.key = source["key"];
	        this.valueType = source["valueType"];
	        this.value = source["value"];
	        this.comment = source["comment"];
	        this.children = this.convertValues(source["children"], ConfigNode);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ConfigDoc {
	    path: string;
	    name: string;
	    format: string;
	    supported: boolean;
	    fallbackReason?: string;
	    raw: string;
	    hash: string;
	    nodes: ConfigNode[];
	
	    static createFrom(source: any = {}) {
	        return new ConfigDoc(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.format = source["format"];
	        this.supported = source["supported"];
	        this.fallbackReason = source["fallbackReason"];
	        this.raw = source["raw"];
	        this.hash = source["hash"];
	        this.nodes = this.convertValues(source["nodes"], ConfigNode);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ReloadCapability {
	    supported: boolean;
	    serviceId?: string;
	    serviceName?: string;
	    serviceKind?: string;
	    restartCmd?: string;
	    warning?: string;
	
	    static createFrom(source: any = {}) {
	        return new ReloadCapability(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.serviceId = source["serviceId"];
	        this.serviceName = source["serviceName"];
	        this.serviceKind = source["serviceKind"];
	        this.restartCmd = source["restartCmd"];
	        this.warning = source["warning"];
	    }
	}
	export class ConfigInspectResult {
	    doc: ConfigDoc;
	    reloadCapability: ReloadCapability;
	    writeCmdPreview: string;
	
	    static createFrom(source: any = {}) {
	        return new ConfigInspectResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.doc = this.convertValues(source["doc"], ConfigDoc);
	        this.reloadCapability = this.convertValues(source["reloadCapability"], ReloadCapability);
	        this.writeCmdPreview = source["writeCmdPreview"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ConfigPatch {
	    op: string;
	    path: string[];
	    valueType?: string;
	    value?: string;
	
	    static createFrom(source: any = {}) {
	        return new ConfigPatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.op = source["op"];
	        this.path = source["path"];
	        this.valueType = source["valueType"];
	        this.value = source["value"];
	    }
	}
	export class ScriptCandidate {
	    label: string;
	    startCmd: string;
	    stopCmd: string;
	    restartCmd: string;
	    statusCmd: string;
	
	    static createFrom(source: any = {}) {
	        return new ScriptCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.startCmd = source["startCmd"];
	        this.stopCmd = source["stopCmd"];
	        this.restartCmd = source["restartCmd"];
	        this.statusCmd = source["statusCmd"];
	    }
	}
	export class DirScanResult {
	    dir: string;
	    scripts: ScriptCandidate[];
	    logs: string[];
	    configs: ConfigCandidate[];
	
	    static createFrom(source: any = {}) {
	        return new DirScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.scripts = this.convertValues(source["scripts"], ScriptCandidate);
	        this.logs = source["logs"];
	        this.configs = this.convertValues(source["configs"], ConfigCandidate);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DiscoveredItem {
	    kind: string;
	    label: string;
	    sub: string;
	    target: string;
	    workdir: string;
	
	    static createFrom(source: any = {}) {
	        return new DiscoveredItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.sub = source["sub"];
	        this.target = source["target"];
	        this.workdir = source["workdir"];
	    }
	}
	export class GitCommit {
	    hash: string;
	    msg: string;
	    time: string;
	
	    static createFrom(source: any = {}) {
	        return new GitCommit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.msg = source["msg"];
	        this.time = source["time"];
	    }
	}
	export class GitPullOptions {
	    authMode: string;
	    branch: string;
	    pullStrategy: string;
	    withRestart: boolean;
	
	    static createFrom(source: any = {}) {
	        return new GitPullOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authMode = source["authMode"];
	        this.branch = source["branch"];
	        this.pullStrategy = source["pullStrategy"];
	        this.withRestart = source["withRestart"];
	    }
	}
	export class GitPullStep {
	    repoId: string;
	    index: number;
	    title: string;
	    detail: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new GitPullStep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repoId = source["repoId"];
	        this.index = source["index"];
	        this.title = source["title"];
	        this.detail = source["detail"];
	        this.status = source["status"];
	    }
	}
	export class GitRepoStatus {
	    binding: store.GitRepoBinding;
	    branch: string;
	    branches: string[];
	    remote: string;
	    clean: boolean;
	    behind: number;
	    commits: GitCommit[];
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new GitRepoStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.binding = this.convertValues(source["binding"], store.GitRepoBinding);
	        this.branch = source["branch"];
	        this.branches = source["branches"];
	        this.remote = source["remote"];
	        this.clean = source["clean"];
	        this.behind = source["behind"];
	        this.commits = this.convertValues(source["commits"], GitCommit);
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NginxConfSummary {
	    name: string;
	    path: string;
	    domain: string;
	    blocks: number;
	
	    static createFrom(source: any = {}) {
	        return new NginxConfSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.domain = source["domain"];
	        this.blocks = source["blocks"];
	    }
	}
	export class NginxNode {
	    id: string;
	    kind: string;
	    key?: string;
	    args?: string;
	    value?: string;
	    title?: string;
	    enabled: boolean;
	    trailingComment?: string;
	    children?: NginxNode[];
	
	    static createFrom(source: any = {}) {
	        return new NginxNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.key = source["key"];
	        this.args = source["args"];
	        this.value = source["value"];
	        this.title = source["title"];
	        this.enabled = source["enabled"];
	        this.trailingComment = source["trailingComment"];
	        this.children = this.convertValues(source["children"], NginxNode);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NginxDoc {
	    path: string;
	    name: string;
	    domain: string;
	    fallbackRaw: boolean;
	    fallbackReason?: string;
	    raw: string;
	    nodes: NginxNode[];
	
	    static createFrom(source: any = {}) {
	        return new NginxDoc(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.domain = source["domain"];
	        this.fallbackRaw = source["fallbackRaw"];
	        this.fallbackReason = source["fallbackReason"];
	        this.raw = source["raw"];
	        this.nodes = this.convertValues(source["nodes"], NginxNode);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class NginxSaveResult {
	    ok: boolean;
	    rolledBack: boolean;
	    reloaded: boolean;
	    output: string;
	
	    static createFrom(source: any = {}) {
	        return new NginxSaveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.rolledBack = source["rolledBack"];
	        this.reloaded = source["reloaded"];
	        this.output = source["output"];
	    }
	}
	export class Pm2Process {
	    id: number;
	    name: string;
	    pid: number;
	    status: string;
	    cpu: number;
	    memMb: number;
	    restarts: number;
	    cwd: string;
	    uptime: string;
	
	    static createFrom(source: any = {}) {
	        return new Pm2Process(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.pid = source["pid"];
	        this.status = source["status"];
	        this.cpu = source["cpu"];
	        this.memMb = source["memMb"];
	        this.restarts = source["restarts"];
	        this.cwd = source["cwd"];
	        this.uptime = source["uptime"];
	    }
	}
	
	
	export class SystemdContext {
	    unit: string;
	    workdir: string;
	    configPath: string;
	    ports: string[];
	    endpoint: string;
	    webUrl: string;
	    suggestedActions: store.QuickAction[];
	
	    static createFrom(source: any = {}) {
	        return new SystemdContext(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.unit = source["unit"];
	        this.workdir = source["workdir"];
	        this.configPath = source["configPath"];
	        this.ports = source["ports"];
	        this.endpoint = source["endpoint"];
	        this.webUrl = source["webUrl"];
	        this.suggestedActions = this.convertValues(source["suggestedActions"], store.QuickAction);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SystemdUnit {
	    name: string;
	    description: string;
	    activeState: string;
	    subState: string;
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SystemdUnit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.activeState = source["activeState"];
	        this.subState = source["subState"];
	        this.enabled = source["enabled"];
	    }
	}
	export class SystemdUnitBlock {
	    section: string;
	    body: string;
	
	    static createFrom(source: any = {}) {
	        return new SystemdUnitBlock(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.section = source["section"];
	        this.body = source["body"];
	    }
	}

}

export namespace sshpool {
	
	export class FileEntry {
	    name: string;
	    path: string;
	    isDir: boolean;
	    size: number;
	    sizeHuman: string;
	    modified: string;
	    perms: string;
	    isSymlink: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FileEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.isDir = source["isDir"];
	        this.size = source["size"];
	        this.sizeHuman = source["sizeHuman"];
	        this.modified = source["modified"];
	        this.perms = source["perms"];
	        this.isSymlink = source["isSymlink"];
	    }
	}
	export class FileLogChunk {
	    content: string;
	    totalLines: number;
	    startLine: number;
	    endLine: number;
	
	    static createFrom(source: any = {}) {
	        return new FileLogChunk(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.content = source["content"];
	        this.totalLines = source["totalLines"];
	        this.startLine = source["startLine"];
	        this.endLine = source["endLine"];
	    }
	}
	export class HostMetrics {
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
	
	    static createFrom(source: any = {}) {
	        return new HostMetrics(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostId = source["hostId"];
	        this.online = source["online"];
	        this.cpu = source["cpu"];
	        this.memUsed = source["memUsed"];
	        this.memTotal = source["memTotal"];
	        this.memPct = source["memPct"];
	        this.diskPct = source["diskPct"];
	        this.diskTotal = source["diskTotal"];
	        this.latencyMs = source["latencyMs"];
	        this.osName = source["osName"];
	        this.error = source["error"];
	    }
	}
	export class TestConnectResult {
	    hostKeyPub: string;
	    osName: string;
	    latencyMs: number;
	
	    static createFrom(source: any = {}) {
	        return new TestConnectResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostKeyPub = source["hostKeyPub"];
	        this.osName = source["osName"];
	        this.latencyMs = source["latencyMs"];
	    }
	}

}

export namespace store {
	
	export class CustomCmds {
	    statusCmd: string;
	    startCmd: string;
	    stopCmd: string;
	    restartCmd: string;
	    logPath: string;
	
	    static createFrom(source: any = {}) {
	        return new CustomCmds(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.statusCmd = source["statusCmd"];
	        this.startCmd = source["startCmd"];
	        this.stopCmd = source["stopCmd"];
	        this.restartCmd = source["restartCmd"];
	        this.logPath = source["logPath"];
	    }
	}
	export class GitCredMeta {
	    id: string;
	    label: string;
	    kind: string;
	    username?: string;
	
	    static createFrom(source: any = {}) {
	        return new GitCredMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.kind = source["kind"];
	        this.username = source["username"];
	    }
	}
	export class GitRepoBinding {
	    id: string;
	    hostId: string;
	    name: string;
	    path: string;
	    remote: string;
	    branch: string;
	    authMode: string;
	    pullStrategy: string;
	    linkedService: string;
	    postPullCmd: string;
	
	    static createFrom(source: any = {}) {
	        return new GitRepoBinding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.hostId = source["hostId"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.remote = source["remote"];
	        this.branch = source["branch"];
	        this.authMode = source["authMode"];
	        this.pullStrategy = source["pullStrategy"];
	        this.linkedService = source["linkedService"];
	        this.postPullCmd = source["postPullCmd"];
	    }
	}
	export class HostMeta {
	    id: string;
	    alias: string;
	    name: string;
	    host: string;
	    port: number;
	    username: string;
	    authType: string;
	    bypassTun: boolean;
	    allowAgent: boolean;
	    hue: string;
	    bookmarks: string[];
	    hostKeyPub: string;
	    osName: string;
	    nginxDir: string;
	
	    static createFrom(source: any = {}) {
	        return new HostMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.alias = source["alias"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.authType = source["authType"];
	        this.bypassTun = source["bypassTun"];
	        this.allowAgent = source["allowAgent"];
	        this.hue = source["hue"];
	        this.bookmarks = source["bookmarks"];
	        this.hostKeyPub = source["hostKeyPub"];
	        this.osName = source["osName"];
	        this.nginxDir = source["nginxDir"];
	    }
	}
	export class QuickAction {
	    id: string;
	    label: string;
	    cmd: string;
	
	    static createFrom(source: any = {}) {
	        return new QuickAction(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.cmd = source["cmd"];
	    }
	}
	export class ServiceGroup {
	    id: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new ServiceGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}
	export class Settings {
	    agentGlobalEnabled: boolean;
	    autoLockMinutes: number;
	    theme: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentGlobalEnabled = source["agentGlobalEnabled"];
	        this.autoLockMinutes = source["autoLockMinutes"];
	        this.theme = source["theme"];
	    }
	}
	export class WorkbenchItem {
	    id: string;
	    title: string;
	    groupId: string;
	    hostId: string;
	    kind: string;
	    target: string;
	    workdir: string;
	    endpoint: string;
	    webUrl?: string;
	    configPath?: string;
	    note: string;
	    quickActions?: QuickAction[];
	    customCmds?: CustomCmds;
	
	    static createFrom(source: any = {}) {
	        return new WorkbenchItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.groupId = source["groupId"];
	        this.hostId = source["hostId"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.workdir = source["workdir"];
	        this.endpoint = source["endpoint"];
	        this.webUrl = source["webUrl"];
	        this.configPath = source["configPath"];
	        this.note = source["note"];
	        this.quickActions = this.convertValues(source["quickActions"], QuickAction);
	        this.customCmds = this.convertValues(source["customCmds"], CustomCmds);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

