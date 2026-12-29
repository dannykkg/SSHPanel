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
	export class SpStatus {
	    bundled?: string;
	    onPath?: string;
	    installed: boolean;
	    socketPath: string;
	    pathPending?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SpStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bundled = source["bundled"];
	        this.onPath = source["onPath"];
	        this.installed = source["installed"];
	        this.socketPath = source["socketPath"];
	        this.pathPending = source["pathPending"];
	    }
	}

}

export namespace apperr {
	
	export class Payload {
	    code?: string;
	    message: string;
	    params?: Record<string, any>;
	    cause?: Payload;
	
	    static createFrom(source: any = {}) {
	        return new Payload(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.params = source["params"];
	        this.cause = this.convertValues(source["cause"], Payload);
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

export namespace biometric {
	
	export class Status {
	    supported: boolean;
	    available: boolean;
	    kind: string;
	    enrolled: boolean;
	    reason?: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.available = source["available"];
	        this.kind = source["kind"];
	        this.enrolled = source["enrolled"];
	        this.reason = source["reason"];
	    }
	}

}

export namespace client {
	
	export class JoinBundleResult {
	    relayId: string;
	    bundle: string;
	    joinToken: string;
	    expiresAtUnix: number;
	    installCommand: string;
	    certFingerprint?: string;
	
	    static createFrom(source: any = {}) {
	        return new JoinBundleResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.relayId = source["relayId"];
	        this.bundle = source["bundle"];
	        this.joinToken = source["joinToken"];
	        this.expiresAtUnix = source["expiresAtUnix"];
	        this.installCommand = source["installCommand"];
	        this.certFingerprint = source["certFingerprint"];
	    }
	}
	export class RelayRuntimeState {
	    relayId: string;
	    connected: boolean;
	    namespaceId?: string;
	    version?: string;
	    lastError?: string;
	    lastErrorInfo?: apperr.Payload;
	    nodes: proto.NodeInfo[];
	
	    static createFrom(source: any = {}) {
	        return new RelayRuntimeState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.relayId = source["relayId"];
	        this.connected = source["connected"];
	        this.namespaceId = source["namespaceId"];
	        this.version = source["version"];
	        this.lastError = source["lastError"];
	        this.lastErrorInfo = this.convertValues(source["lastErrorInfo"], apperr.Payload);
	        this.nodes = this.convertValues(source["nodes"], proto.NodeInfo);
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

export namespace dbclient {
	
	export class DBDatabaseSummary {
	    name: string;
	    tables: number;
	    sizeBytes: number;
	    sizeHuman: string;
	    collation?: string;
	
	    static createFrom(source: any = {}) {
	        return new DBDatabaseSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.tables = source["tables"];
	        this.sizeBytes = source["sizeBytes"];
	        this.sizeHuman = source["sizeHuman"];
	        this.collation = source["collation"];
	    }
	}
	export class DBProcess {
	    id: string;
	    user: string;
	    host: string;
	    db: string;
	    command: string;
	    timeSec: number;
	    state: string;
	    info: string;
	
	    static createFrom(source: any = {}) {
	        return new DBProcess(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.user = source["user"];
	        this.host = source["host"];
	        this.db = source["db"];
	        this.command = source["command"];
	        this.timeSec = source["timeSec"];
	        this.state = source["state"];
	        this.info = source["info"];
	    }
	}
	export class DDLColumnSpec {
	    originalName?: string;
	    name: string;
	    type: string;
	    nullable: boolean;
	    primaryKey: boolean;
	    autoIncrement: boolean;
	    default?: string;
	    dropDefault?: boolean;
	    comment: string;
	    drop?: boolean;
	    unchanged?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DDLColumnSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.originalName = source["originalName"];
	        this.name = source["name"];
	        this.type = source["type"];
	        this.nullable = source["nullable"];
	        this.primaryKey = source["primaryKey"];
	        this.autoIncrement = source["autoIncrement"];
	        this.default = source["default"];
	        this.dropDefault = source["dropDefault"];
	        this.comment = source["comment"];
	        this.drop = source["drop"];
	        this.unchanged = source["unchanged"];
	    }
	}
	export class DDLIndexSpec {
	    originalName?: string;
	    name: string;
	    unique: boolean;
	    columns: string[];
	    drop?: boolean;
	    unchanged?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DDLIndexSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.originalName = source["originalName"];
	        this.name = source["name"];
	        this.unique = source["unique"];
	        this.columns = source["columns"];
	        this.drop = source["drop"];
	        this.unchanged = source["unchanged"];
	    }
	}
	export class DDLTableSpec {
	    database: string;
	    schema?: string;
	    table: string;
	    engine?: string;
	    charset?: string;
	    comment?: string;
	    columns: DDLColumnSpec[];
	    indexes?: DDLIndexSpec[];
	
	    static createFrom(source: any = {}) {
	        return new DDLTableSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.database = source["database"];
	        this.schema = source["schema"];
	        this.table = source["table"];
	        this.engine = source["engine"];
	        this.charset = source["charset"];
	        this.comment = source["comment"];
	        this.columns = this.convertValues(source["columns"], DDLColumnSpec);
	        this.indexes = this.convertValues(source["indexes"], DDLIndexSpec);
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
	export class DiscoveredDB {
	    engine: string;
	    name: string;
	    addr: string;
	    port: number;
	    source: string;
	    containerName?: string;
	    detail: string;
	    alreadySaved: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DiscoveredDB(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.name = source["name"];
	        this.addr = source["addr"];
	        this.port = source["port"];
	        this.source = source["source"];
	        this.containerName = source["containerName"];
	        this.detail = source["detail"];
	        this.alreadySaved = source["alreadySaved"];
	    }
	}
	export class MongoCollectionSummary {
	    name: string;
	    count: number;
	    sizeBytes: number;
	    sizeHuman: string;
	
	    static createFrom(source: any = {}) {
	        return new MongoCollectionSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.count = source["count"];
	        this.sizeBytes = source["sizeBytes"];
	        this.sizeHuman = source["sizeHuman"];
	    }
	}
	export class MongoDBSummary {
	    name: string;
	    sizeBytes: number;
	    sizeHuman: string;
	    collections: number;
	
	    static createFrom(source: any = {}) {
	        return new MongoDBSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.sizeBytes = source["sizeBytes"];
	        this.sizeHuman = source["sizeHuman"];
	        this.collections = source["collections"];
	    }
	}
	export class MongoIndexInfo {
	    name: string;
	    keys: string;
	    unique: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MongoIndexInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.keys = source["keys"];
	        this.unique = source["unique"];
	    }
	}
	export class MongoOverview {
	    version: string;
	    uptimeSec: number;
	    connections: number;
	    storageEngine: string;
	    databases: MongoDBSummary[];
	
	    static createFrom(source: any = {}) {
	        return new MongoOverview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.uptimeSec = source["uptimeSec"];
	        this.connections = source["connections"];
	        this.storageEngine = source["storageEngine"];
	        this.databases = this.convertValues(source["databases"], MongoDBSummary);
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
	export class MongoQueryResult {
	    documents: string[];
	    totalCount: number;
	    durationMs: number;
	
	    static createFrom(source: any = {}) {
	        return new MongoQueryResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.documents = source["documents"];
	        this.totalCount = source["totalCount"];
	        this.durationMs = source["durationMs"];
	    }
	}
	export class QueryCell {
	    null?: boolean;
	    value: string;
	    isBlob?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new QueryCell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.null = source["null"];
	        this.value = source["value"];
	        this.isBlob = source["isBlob"];
	    }
	}
	export class QueryColumn {
	    name: string;
	    type: string;
	    isBlob?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new QueryColumn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.isBlob = source["isBlob"];
	    }
	}
	export class QueryResult {
	    columns: QueryColumn[];
	    rows: QueryCell[][];
	    totalCount?: number;
	    affectedRows: number;
	    durationMs: number;
	    truncated?: boolean;
	    message?: string;
	
	    static createFrom(source: any = {}) {
	        return new QueryResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.columns = this.convertValues(source["columns"], QueryColumn);
	        this.rows = this.convertValues(source["rows"], QueryCell);
	        this.totalCount = source["totalCount"];
	        this.affectedRows = source["affectedRows"];
	        this.durationMs = source["durationMs"];
	        this.truncated = source["truncated"];
	        this.message = source["message"];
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
	export class RedisCmdResult {
	    output: string;
	    durationMs: number;
	
	    static createFrom(source: any = {}) {
	        return new RedisCmdResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.output = source["output"];
	        this.durationMs = source["durationMs"];
	    }
	}
	export class RedisCollectionOp {
	    key: string;
	    type: string;
	    action: string;
	    field?: string;
	    value?: string;
	    index?: number;
	    score?: number;
	
	    static createFrom(source: any = {}) {
	        return new RedisCollectionOp(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.type = source["type"];
	        this.action = source["action"];
	        this.field = source["field"];
	        this.value = source["value"];
	        this.index = source["index"];
	        this.score = source["score"];
	    }
	}
	export class RedisDBInfo {
	    index: number;
	    keys: number;
	    expires: number;
	
	    static createFrom(source: any = {}) {
	        return new RedisDBInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.keys = source["keys"];
	        this.expires = source["expires"];
	    }
	}
	export class RedisKeyMeta {
	    key: string;
	    type: string;
	    ttlSec: number;
	
	    static createFrom(source: any = {}) {
	        return new RedisKeyMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.type = source["type"];
	        this.ttlSec = source["ttlSec"];
	    }
	}
	export class RedisZSetItem {
	    member: string;
	    score: number;
	
	    static createFrom(source: any = {}) {
	        return new RedisZSetItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.member = source["member"];
	        this.score = source["score"];
	    }
	}
	export class RedisKeyValue {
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
	
	    static createFrom(source: any = {}) {
	        return new RedisKeyValue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.type = source["type"];
	        this.ttlSec = source["ttlSec"];
	        this.size = source["size"];
	        this.truncated = source["truncated"];
	        this.stringVal = source["stringVal"];
	        this.hashVal = source["hashVal"];
	        this.listVal = source["listVal"];
	        this.setVal = source["setVal"];
	        this.zsetVal = this.convertValues(source["zsetVal"], RedisZSetItem);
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
	export class RedisOverview {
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
	
	    static createFrom(source: any = {}) {
	        return new RedisOverview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.mode = source["mode"];
	        this.uptimeSec = source["uptimeSec"];
	        this.connectedClients = source["connectedClients"];
	        this.usedMemory = source["usedMemory"];
	        this.usedMemoryHuman = source["usedMemoryHuman"];
	        this.maxMemory = source["maxMemory"];
	        this.maxMemoryHuman = source["maxMemoryHuman"];
	        this.memPct = source["memPct"];
	        this.hitRate = source["hitRate"];
	        this.opsPerSec = source["opsPerSec"];
	        this.totalKeys = source["totalKeys"];
	        this.dbs = this.convertValues(source["dbs"], RedisDBInfo);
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
	export class RedisScanResult {
	    cursor: number;
	    done: boolean;
	    keys: RedisKeyMeta[];
	
	    static createFrom(source: any = {}) {
	        return new RedisScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cursor = source["cursor"];
	        this.done = source["done"];
	        this.keys = this.convertValues(source["keys"], RedisKeyMeta);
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
	
	export class string {
	
	
	    static createFrom(source: any = {}) {
	        return new string(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	
	    }
	}
	export class RowMutation {
	    op: string;
	    keys?: Record<string, string>;
	    values?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new RowMutation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.op = source["op"];
	        this.keys = source["keys"];
	        this.values = source["values"];
	    }
	}
	export class SQLOverview {
	    engine: string;
	    version: string;
	    uptimeSec: number;
	    connections: number;
	    maxConns: number;
	    qps: number;
	    databases: DBDatabaseSummary[];
	    processes: DBProcess[];
	
	    static createFrom(source: any = {}) {
	        return new SQLOverview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.version = source["version"];
	        this.uptimeSec = source["uptimeSec"];
	        this.connections = source["connections"];
	        this.maxConns = source["maxConns"];
	        this.qps = source["qps"];
	        this.databases = this.convertValues(source["databases"], DBDatabaseSummary);
	        this.processes = this.convertValues(source["processes"], DBProcess);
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
	export class TableColumn {
	    name: string;
	    type: string;
	    nullable: boolean;
	    key: string;
	    default?: string;
	    extra: string;
	    comment: string;
	
	    static createFrom(source: any = {}) {
	        return new TableColumn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.nullable = source["nullable"];
	        this.key = source["key"];
	        this.default = source["default"];
	        this.extra = source["extra"];
	        this.comment = source["comment"];
	    }
	}
	export class TableIndex {
	    name: string;
	    unique: boolean;
	    primary: boolean;
	    columns: string[];
	    type?: string;
	
	    static createFrom(source: any = {}) {
	        return new TableIndex(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.unique = source["unique"];
	        this.primary = source["primary"];
	        this.columns = source["columns"];
	        this.type = source["type"];
	    }
	}
	export class TableSchema {
	    database: string;
	    schema?: string;
	    table: string;
	    columns: TableColumn[];
	    indexes: TableIndex[];
	    primaryKeys: string[];
	    ddl: string;
	
	    static createFrom(source: any = {}) {
	        return new TableSchema(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.database = source["database"];
	        this.schema = source["schema"];
	        this.table = source["table"];
	        this.columns = this.convertValues(source["columns"], TableColumn);
	        this.indexes = this.convertValues(source["indexes"], TableIndex);
	        this.primaryKeys = source["primaryKeys"];
	        this.ddl = source["ddl"];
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
	export class TableSummary {
	    schema?: string;
	    name: string;
	    engine?: string;
	    rows: number;
	    sizeBytes: number;
	    sizeHuman: string;
	    comment?: string;
	
	    static createFrom(source: any = {}) {
	        return new TableSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schema = source["schema"];
	        this.name = source["name"];
	        this.engine = source["engine"];
	        this.rows = source["rows"];
	        this.sizeBytes = source["sizeBytes"];
	        this.sizeHuman = source["sizeHuman"];
	        this.comment = source["comment"];
	    }
	}

}

export namespace deploy {
	
	export class DeployRequest {
	    hostId: string;
	    name: string;
	    publicHost: string;
	    listenPort: number;
	    noTls: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DeployRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostId = source["hostId"];
	        this.name = source["name"];
	        this.publicHost = source["publicHost"];
	        this.listenPort = source["listenPort"];
	        this.noTls = source["noTls"];
	    }
	}
	export class RemoteRelayStatus {
	    installed: boolean;
	    active: boolean;
	    serviceState: string;
	    version: string;
	    certFingerprint: string;
	    logs?: string;
	
	    static createFrom(source: any = {}) {
	        return new RemoteRelayStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.installed = source["installed"];
	        this.active = source["active"];
	        this.serviceState = source["serviceState"];
	        this.version = source["version"];
	        this.certFingerprint = source["certFingerprint"];
	        this.logs = source["logs"];
	    }
	}

}

export namespace localmon {
	
	export class BatterySnapshot {
	    present: boolean;
	    percent: number;
	    isCharging: boolean;
	    externalPower: boolean;
	    cycleCount: number;
	    healthPct: number;
	    timeRemainMin: number;
	    powerWatts: number;
	    temperatureC: number;
	
	    static createFrom(source: any = {}) {
	        return new BatterySnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.present = source["present"];
	        this.percent = source["percent"];
	        this.isCharging = source["isCharging"];
	        this.externalPower = source["externalPower"];
	        this.cycleCount = source["cycleCount"];
	        this.healthPct = source["healthPct"];
	        this.timeRemainMin = source["timeRemainMin"];
	        this.powerWatts = source["powerWatts"];
	        this.temperatureC = source["temperatureC"];
	    }
	}
	export class CoreUsage {
	    index: number;
	    kind: string;
	    total: number;
	    user: number;
	    system: number;
	
	    static createFrom(source: any = {}) {
	        return new CoreUsage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.kind = source["kind"];
	        this.total = source["total"];
	        this.user = source["user"];
	        this.system = source["system"];
	    }
	}
	export class CPUSnapshot {
	    totalPct: number;
	    userPct: number;
	    systemPct: number;
	    idlePct: number;
	    cores: CoreUsage[];
	
	    static createFrom(source: any = {}) {
	        return new CPUSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.totalPct = source["totalPct"];
	        this.userPct = source["userPct"];
	        this.systemPct = source["systemPct"];
	        this.idlePct = source["idlePct"];
	        this.cores = this.convertValues(source["cores"], CoreUsage);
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
	
	export class DiskVolume {
	    mountPoint: string;
	    name: string;
	    fsType: string;
	    totalBytes: number;
	    usedBytes: number;
	    availBytes: number;
	    usedPct: number;
	    isPrimary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DiskVolume(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mountPoint = source["mountPoint"];
	        this.name = source["name"];
	        this.fsType = source["fsType"];
	        this.totalBytes = source["totalBytes"];
	        this.usedBytes = source["usedBytes"];
	        this.availBytes = source["availBytes"];
	        this.usedPct = source["usedPct"];
	        this.isPrimary = source["isPrimary"];
	    }
	}
	export class DiskSnapshot {
	    readBytesSec: number;
	    writeBytesSec: number;
	    readOpsSec: number;
	    writeOpsSec: number;
	    totalRead: number;
	    totalWrite: number;
	    volumes: DiskVolume[];
	
	    static createFrom(source: any = {}) {
	        return new DiskSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.readBytesSec = source["readBytesSec"];
	        this.writeBytesSec = source["writeBytesSec"];
	        this.readOpsSec = source["readOpsSec"];
	        this.writeOpsSec = source["writeOpsSec"];
	        this.totalRead = source["totalRead"];
	        this.totalWrite = source["totalWrite"];
	        this.volumes = this.convertValues(source["volumes"], DiskVolume);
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
	
	export class GPUSnapshot {
	    available: boolean;
	    name: string;
	    deviceUtilPct: number;
	    rendererUtilPct: number;
	    tilerUtilPct: number;
	    inUseMemBytes: number;
	    allocMemBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new GPUSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.name = source["name"];
	        this.deviceUtilPct = source["deviceUtilPct"];
	        this.rendererUtilPct = source["rendererUtilPct"];
	        this.tilerUtilPct = source["tilerUtilPct"];
	        this.inUseMemBytes = source["inUseMemBytes"];
	        this.allocMemBytes = source["allocMemBytes"];
	    }
	}
	export class MemorySnapshot {
	    totalBytes: number;
	    usedBytes: number;
	    appBytes: number;
	    wiredBytes: number;
	    compressedBytes: number;
	    cachedBytes: number;
	    freeBytes: number;
	    usedPct: number;
	    pressureLevel: string;
	    swapTotalBytes: number;
	    swapUsedBytes: number;
	    swapFreeBytes: number;
	    pageInsPerSec: number;
	    pageOutsPerSec: number;
	
	    static createFrom(source: any = {}) {
	        return new MemorySnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.totalBytes = source["totalBytes"];
	        this.usedBytes = source["usedBytes"];
	        this.appBytes = source["appBytes"];
	        this.wiredBytes = source["wiredBytes"];
	        this.compressedBytes = source["compressedBytes"];
	        this.cachedBytes = source["cachedBytes"];
	        this.freeBytes = source["freeBytes"];
	        this.usedPct = source["usedPct"];
	        this.pressureLevel = source["pressureLevel"];
	        this.swapTotalBytes = source["swapTotalBytes"];
	        this.swapUsedBytes = source["swapUsedBytes"];
	        this.swapFreeBytes = source["swapFreeBytes"];
	        this.pageInsPerSec = source["pageInsPerSec"];
	        this.pageOutsPerSec = source["pageOutsPerSec"];
	    }
	}
	export class NetInterfaceStat {
	    name: string;
	    kind: string;
	    ipv4?: string;
	    rxBytesSec: number;
	    txBytesSec: number;
	    totalRx: number;
	    totalTx: number;
	    up: boolean;
	
	    static createFrom(source: any = {}) {
	        return new NetInterfaceStat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.ipv4 = source["ipv4"];
	        this.rxBytesSec = source["rxBytesSec"];
	        this.txBytesSec = source["txBytesSec"];
	        this.totalRx = source["totalRx"];
	        this.totalTx = source["totalTx"];
	        this.up = source["up"];
	    }
	}
	export class NetworkSnapshot {
	    rxBytesSec: number;
	    txBytesSec: number;
	    totalRx: number;
	    totalTx: number;
	    interfaces: NetInterfaceStat[];
	
	    static createFrom(source: any = {}) {
	        return new NetworkSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rxBytesSec = source["rxBytesSec"];
	        this.txBytesSec = source["txBytesSec"];
	        this.totalRx = source["totalRx"];
	        this.totalTx = source["totalTx"];
	        this.interfaces = this.convertValues(source["interfaces"], NetInterfaceStat);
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
	export class ProcessInfo {
	    pid: number;
	    ppid: number;
	    name: string;
	    command: string;
	    cpuPct: number;
	    memBytes: number;
	    memPct: number;
	    category: string;
	
	    static createFrom(source: any = {}) {
	        return new ProcessInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pid = source["pid"];
	        this.ppid = source["ppid"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.cpuPct = source["cpuPct"];
	        this.memBytes = source["memBytes"];
	        this.memPct = source["memPct"];
	        this.category = source["category"];
	    }
	}
	export class ThermalSnapshot {
	    available: boolean;
	    pressureState: string;
	    cpuTempC: number;
	    gpuTempC: number;
	    socTempC: number;
	    ssdTempC: number;
	
	    static createFrom(source: any = {}) {
	        return new ThermalSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.pressureState = source["pressureState"];
	        this.cpuTempC = source["cpuTempC"];
	        this.gpuTempC = source["gpuTempC"];
	        this.socTempC = source["socTempC"];
	        this.ssdTempC = source["ssdTempC"];
	    }
	}
	export class SystemInfo {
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
	
	    static createFrom(source: any = {}) {
	        return new SystemInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostname = source["hostname"];
	        this.osName = source["osName"];
	        this.arch = source["arch"];
	        this.chipModel = source["chipModel"];
	        this.logicalCores = source["logicalCores"];
	        this.perfCores = source["perfCores"];
	        this.effCores = source["effCores"];
	        this.uptimeSeconds = source["uptimeSeconds"];
	        this.load1 = source["load1"];
	        this.load5 = source["load5"];
	        this.load15 = source["load15"];
	        this.processCount = source["processCount"];
	    }
	}
	export class Snapshot {
	    timestampMs: number;
	    system: SystemInfo;
	    cpu: CPUSnapshot;
	    memory: MemorySnapshot;
	    gpu: GPUSnapshot;
	    network: NetworkSnapshot;
	    disk: DiskSnapshot;
	    battery: BatterySnapshot;
	    thermal: ThermalSnapshot;
	    processes: ProcessInfo[];
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestampMs = source["timestampMs"];
	        this.system = this.convertValues(source["system"], SystemInfo);
	        this.cpu = this.convertValues(source["cpu"], CPUSnapshot);
	        this.memory = this.convertValues(source["memory"], MemorySnapshot);
	        this.gpu = this.convertValues(source["gpu"], GPUSnapshot);
	        this.network = this.convertValues(source["network"], NetworkSnapshot);
	        this.disk = this.convertValues(source["disk"], DiskSnapshot);
	        this.battery = this.convertValues(source["battery"], BatterySnapshot);
	        this.thermal = this.convertValues(source["thermal"], ThermalSnapshot);
	        this.processes = this.convertValues(source["processes"], ProcessInfo);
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

export namespace main {
	
	export class AppInfo {
	    version: string;
	    commit?: string;
	    dataDir: string;
	    releases: string;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.commit = source["commit"];
	        this.dataDir = source["dataDir"];
	        this.releases = source["releases"];
	    }
	}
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
	    keyRef?: string;
	
	    static createFrom(source: any = {}) {
	        return new HostSecretInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.password = source["password"];
	        this.privateKeyPem = source["privateKeyPem"];
	        this.passphrase = source["passphrase"];
	        this.keyRef = source["keyRef"];
	    }
	}
	export class LocalNodeSetupResult {
	    config: node.NodeConfig;
	    status: node.AgentStatus;
	
	    static createFrom(source: any = {}) {
	        return new LocalNodeSetupResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.config = this.convertValues(source["config"], node.NodeConfig);
	        this.status = this.convertValues(source["status"], node.AgentStatus);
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
	export class LocalSSHGuide {
	    osFamily: string;
	    port: number;
	    ready: boolean;
	    title: string;
	    description: string;
	    commandHint?: string;
	
	    static createFrom(source: any = {}) {
	        return new LocalSSHGuide(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.osFamily = source["osFamily"];
	        this.port = source["port"];
	        this.ready = source["ready"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.commandHint = source["commandHint"];
	    }
	}
	export class RelayProfileInput {
	    id: string;
	    name: string;
	    kind: string;
	    endpoint: string;
	    certFingerprint?: string;
	    managedHostId?: string;
	    listenPort?: number;
	    bypassTun: boolean;
	    enabled: boolean;
	    masterToken?: string;
	
	    static createFrom(source: any = {}) {
	        return new RelayProfileInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.endpoint = source["endpoint"];
	        this.certFingerprint = source["certFingerprint"];
	        this.managedHostId = source["managedHostId"];
	        this.listenPort = source["listenPort"];
	        this.bypassTun = source["bypassTun"];
	        this.enabled = source["enabled"];
	        this.masterToken = source["masterToken"];
	    }
	}
	export class SSHImportCandidate {
	    alias: string;
	    importAlias: string;
	    hostName: string;
	    user: string;
	    port: number;
	    keyPath?: string;
	    keyStatus: string;
	    keyFingerprint?: string;
	    proxyJump?: string;
	    jumpAlias?: string;
	    exists: boolean;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new SSHImportCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias = source["alias"];
	        this.importAlias = source["importAlias"];
	        this.hostName = source["hostName"];
	        this.user = source["user"];
	        this.port = source["port"];
	        this.keyPath = source["keyPath"];
	        this.keyStatus = source["keyStatus"];
	        this.keyFingerprint = source["keyFingerprint"];
	        this.proxyJump = source["proxyJump"];
	        this.jumpAlias = source["jumpAlias"];
	        this.exists = source["exists"];
	        this.source = source["source"];
	    }
	}
	export class SSHImportItem {
	    alias: string;
	    importAlias: string;
	    name?: string;
	
	    static createFrom(source: any = {}) {
	        return new SSHImportItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias = source["alias"];
	        this.importAlias = source["importAlias"];
	        this.name = source["name"];
	    }
	}
	export class SSHImportRequest {
	    items: SSHImportItem[];
	    passphrases: Record<string, string>;
	    groupId?: string;
	
	    static createFrom(source: any = {}) {
	        return new SSHImportRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], SSHImportItem);
	        this.passphrases = source["passphrases"];
	        this.groupId = source["groupId"];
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
	export class SSHImportResult {
	    imported: number;
	    keysAdded: number;
	    keysReused: number;
	    needSecret: string[];
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new SSHImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.imported = source["imported"];
	        this.keysAdded = source["keysAdded"];
	        this.keysReused = source["keysReused"];
	        this.needSecret = source["needSecret"];
	        this.warnings = source["warnings"];
	    }
	}
	export class SSHImportScan {
	    configPath: string;
	    found: boolean;
	    candidates: SSHImportCandidate[];
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new SSHImportScan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.configPath = source["configPath"];
	        this.found = source["found"];
	        this.candidates = this.convertValues(source["candidates"], SSHImportCandidate);
	        this.warnings = source["warnings"];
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
	export class StreamBufferSnapshot {
	    lines: string[];
	    done: boolean;
	    errMsg?: string;
	
	    static createFrom(source: any = {}) {
	        return new StreamBufferSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lines = source["lines"];
	        this.done = source["done"];
	        this.errMsg = source["errMsg"];
	    }
	}
	export class TerminalBufferSnapshot {
	    chunks: string[];
	    exited: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TerminalBufferSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.chunks = source["chunks"];
	        this.exited = source["exited"];
	    }
	}
	export class UpdateCheckResult {
	    current: string;
	    latest: string;
	    hasUpdate: boolean;
	    url: string;
	    notes?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateCheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.hasUpdate = source["hasUpdate"];
	        this.url = source["url"];
	        this.notes = source["notes"];
	    }
	}
	export class VaultRestoreResult {
	    keptPath?: string;
	
	    static createFrom(source: any = {}) {
	        return new VaultRestoreResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.keptPath = source["keptPath"];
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

export namespace node {
	
	export class AgentStatus {
	    running: boolean;
	    state: string;
	    nodeId: string;
	    namespaceId: string;
	    nodeName: string;
	    relayEndpoint: string;
	    localSshPort: number;
	    localSshReady: boolean;
	    activeStreams: number;
	    lastError?: string;
	    lastErrorInfo?: apperr.Payload;
	    connectedSince?: number;
	    externalOwner?: string;
	    externalPid?: number;
	    osFamily: string;
	
	    static createFrom(source: any = {}) {
	        return new AgentStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.state = source["state"];
	        this.nodeId = source["nodeId"];
	        this.namespaceId = source["namespaceId"];
	        this.nodeName = source["nodeName"];
	        this.relayEndpoint = source["relayEndpoint"];
	        this.localSshPort = source["localSshPort"];
	        this.localSshReady = source["localSshReady"];
	        this.activeStreams = source["activeStreams"];
	        this.lastError = source["lastError"];
	        this.lastErrorInfo = this.convertValues(source["lastErrorInfo"], apperr.Payload);
	        this.connectedSince = source["connectedSince"];
	        this.externalOwner = source["externalOwner"];
	        this.externalPid = source["externalPid"];
	        this.osFamily = source["osFamily"];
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
	export class NodeConfig {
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
	
	    static createFrom(source: any = {}) {
	        return new NodeConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.autoStart = source["autoStart"];
	        this.nodeId = source["nodeId"];
	        this.namespaceId = source["namespaceId"];
	        this.nodeName = source["nodeName"];
	        this.relayName = source["relayName"];
	        this.relayEndpoint = source["relayEndpoint"];
	        this.certFingerprint = source["certFingerprint"];
	        this.nodeToken = source["nodeToken"];
	        this.localSshPort = source["localSshPort"];
	        this.mode = source["mode"];
	        this.bypassTun = source["bypassTun"];
	    }
	}

}

export namespace proto {
	
	export class NodeInfo {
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
	    mode: string;
	    online: boolean;
	    remoteIp?: string;
	    lastSeenUnix: number;
	    connectedUnix?: number;
	    activeStreams: number;
	
	    static createFrom(source: any = {}) {
	        return new NodeInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nodeId = source["nodeId"];
	        this.namespaceId = source["namespaceId"];
	        this.name = source["name"];
	        this.hostname = source["hostname"];
	        this.osFamily = source["osFamily"];
	        this.arch = source["arch"];
	        this.sshPort = source["sshPort"];
	        this.sshReady = source["sshReady"];
	        this.sshHostKeyPub = source["sshHostKeyPub"];
	        this.appVersion = source["appVersion"];
	        this.mode = source["mode"];
	        this.online = source["online"];
	        this.remoteIp = source["remoteIp"];
	        this.lastSeenUnix = source["lastSeenUnix"];
	        this.connectedUnix = source["connectedUnix"];
	        this.activeStreams = source["activeStreams"];
	    }
	}
	export class ServerStatusResponse {
	    ok: boolean;
	    version: string;
	    namespaceId: string;
	    onlineNodes: number;
	    totalNodes: number;
	    activeStreams: number;
	    uptimeSeconds: number;
	    certFingerprint?: string;
	    certPubKeyPin?: string;
	
	    static createFrom(source: any = {}) {
	        return new ServerStatusResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.version = source["version"];
	        this.namespaceId = source["namespaceId"];
	        this.onlineNodes = source["onlineNodes"];
	        this.totalNodes = source["totalNodes"];
	        this.activeStreams = source["activeStreams"];
	        this.uptimeSeconds = source["uptimeSeconds"];
	        this.certFingerprint = source["certFingerprint"];
	        this.certPubKeyPin = source["certPubKeyPin"];
	    }
	}

}

export namespace services {
	
	export class CaddySiteBlock {
	    id: string;
	    addresses: string[];
	    upstreams?: string[];
	    root?: string;
	    fileServer?: boolean;
	    encode?: string;
	    rawDirectives: string[];
	
	    static createFrom(source: any = {}) {
	        return new CaddySiteBlock(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.addresses = source["addresses"];
	        this.upstreams = source["upstreams"];
	        this.root = source["root"];
	        this.fileServer = source["fileServer"];
	        this.encode = source["encode"];
	        this.rawDirectives = source["rawDirectives"];
	    }
	}
	export class CaddyDoc {
	    path: string;
	    raw: string;
	    blocks: CaddySiteBlock[];
	    canStruct: boolean;
	    reason?: string;
	    installed: boolean;
	    running: boolean;
	    version?: string;
	
	    static createFrom(source: any = {}) {
	        return new CaddyDoc(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.raw = source["raw"];
	        this.blocks = this.convertValues(source["blocks"], CaddySiteBlock);
	        this.canStruct = source["canStruct"];
	        this.reason = source["reason"];
	        this.installed = source["installed"];
	        this.running = source["running"];
	        this.version = source["version"];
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
	export class ComposeFileReadResult {
	    content: string;
	    exists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ComposeFileReadResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.content = source["content"];
	        this.exists = source["exists"];
	    }
	}
	export class ComposeProject {
	    id: string;
	    name: string;
	    status: string;
	    workDir: string;
	    configFile: string;
	    running: number;
	    total: number;
	    source: string;
	    savedId?: string;
	    composeCmd?: string;
	
	    static createFrom(source: any = {}) {
	        return new ComposeProject(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.status = source["status"];
	        this.workDir = source["workDir"];
	        this.configFile = source["configFile"];
	        this.running = source["running"];
	        this.total = source["total"];
	        this.source = source["source"];
	        this.savedId = source["savedId"];
	        this.composeCmd = source["composeCmd"];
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
	    newHash?: string;
	    restarted: boolean;
	    restartAttempt: boolean;
	    backupPath?: string;
	    writeCommand: string;
	    restartCommand?: string;
	    restartOutput?: string;
	    warning?: string;
	    error?: string;
	    errorInfo?: apperr.Payload;
	
	    static createFrom(source: any = {}) {
	        return new ConfigApplyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.conflict = source["conflict"];
	        this.written = source["written"];
	        this.newHash = source["newHash"];
	        this.restarted = source["restarted"];
	        this.restartAttempt = source["restartAttempt"];
	        this.backupPath = source["backupPath"];
	        this.writeCommand = source["writeCommand"];
	        this.restartCommand = source["restartCommand"];
	        this.restartOutput = source["restartOutput"];
	        this.warning = source["warning"];
	        this.error = source["error"];
	        this.errorInfo = this.convertValues(source["errorInfo"], apperr.Payload);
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
	    fallbackReasonInfo?: apperr.Payload;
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
	        this.fallbackReasonInfo = this.convertValues(source["fallbackReasonInfo"], apperr.Payload);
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
	export class CronJob {
	    id: string;
	    schedule: string;
	    command: string;
	    comment: string;
	    enabled: boolean;
	    nextRuns?: string[];
	    lineNo: number;
	
	    static createFrom(source: any = {}) {
	        return new CronJob(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.schedule = source["schedule"];
	        this.command = source["command"];
	        this.comment = source["comment"];
	        this.enabled = source["enabled"];
	        this.nextRuns = source["nextRuns"];
	        this.lineNo = source["lineNo"];
	    }
	}
	export class CronTabDoc {
	    scope: string;
	    envLines: string[];
	    jobs: CronJob[];
	    raw: string;
	    otherLines?: string[];
	    useRaw?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CronTabDoc(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scope = source["scope"];
	        this.envLines = source["envLines"];
	        this.jobs = this.convertValues(source["jobs"], CronJob);
	        this.raw = source["raw"];
	        this.otherLines = source["otherLines"];
	        this.useRaw = source["useRaw"];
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
	export class DockerPortMapping {
	    hostIp: string;
	    hostPort: number;
	    containerPort: string;
	    protocol: string;
	
	    static createFrom(source: any = {}) {
	        return new DockerPortMapping(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostIp = source["hostIp"];
	        this.hostPort = source["hostPort"];
	        this.containerPort = source["containerPort"];
	        this.protocol = source["protocol"];
	    }
	}
	export class DockerContainer {
	    id: string;
	    name: string;
	    image: string;
	    state: string;
	    status: string;
	    ports: string;
	    portMappings: DockerPortMapping[];
	    composeProject?: string;
	    composeService?: string;
	    composeWorkDir?: string;
	    composeConfig?: string;
	    createdAt: string;
	    networks: string;
	
	    static createFrom(source: any = {}) {
	        return new DockerContainer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.image = source["image"];
	        this.state = source["state"];
	        this.status = source["status"];
	        this.ports = source["ports"];
	        this.portMappings = this.convertValues(source["portMappings"], DockerPortMapping);
	        this.composeProject = source["composeProject"];
	        this.composeService = source["composeService"];
	        this.composeWorkDir = source["composeWorkDir"];
	        this.composeConfig = source["composeConfig"];
	        this.createdAt = source["createdAt"];
	        this.networks = source["networks"];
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
	export class DockerContainerStats {
	    id: string;
	    name: string;
	    cpuPerc: string;
	    memUsage: string;
	    memPerc: string;
	    netIo: string;
	    blockIo: string;
	    pids: string;
	
	    static createFrom(source: any = {}) {
	        return new DockerContainerStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.cpuPerc = source["cpuPerc"];
	        this.memUsage = source["memUsage"];
	        this.memPerc = source["memPerc"];
	        this.netIo = source["netIo"];
	        this.blockIo = source["blockIo"];
	        this.pids = source["pids"];
	    }
	}
	export class DockerDiskUsage {
	    imagesSize: string;
	    containersSize: string;
	    volumesSize: string;
	    buildCacheSize: string;
	
	    static createFrom(source: any = {}) {
	        return new DockerDiskUsage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.imagesSize = source["imagesSize"];
	        this.containersSize = source["containersSize"];
	        this.volumesSize = source["volumesSize"];
	        this.buildCacheSize = source["buildCacheSize"];
	    }
	}
	export class DockerEnvVar {
	    key: string;
	    value: string;
	    sensitive: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DockerEnvVar(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.value = source["value"];
	        this.sensitive = source["sensitive"];
	    }
	}
	export class DockerImage {
	    id: string;
	    repository: string;
	    tag: string;
	    size: string;
	    createdSince: string;
	    inUse: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DockerImage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.repository = source["repository"];
	        this.tag = source["tag"];
	        this.size = source["size"];
	        this.createdSince = source["createdSince"];
	        this.inUse = source["inUse"];
	    }
	}
	export class DockerMount {
	    type: string;
	    source: string;
	    destination: string;
	    mode: string;
	    rw: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DockerMount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.source = source["source"];
	        this.destination = source["destination"];
	        this.mode = source["mode"];
	        this.rw = source["rw"];
	    }
	}
	export class DockerInspectInfo {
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
	
	    static createFrom(source: any = {}) {
	        return new DockerInspectInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.image = source["image"];
	        this.state = source["state"];
	        this.restartPolicy = source["restartPolicy"];
	        this.command = source["command"];
	        this.created = source["created"];
	        this.ipAddress = source["ipAddress"];
	        this.networks = source["networks"];
	        this.ports = source["ports"];
	        this.mounts = this.convertValues(source["mounts"], DockerMount);
	        this.env = this.convertValues(source["env"], DockerEnvVar);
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
	
	
	export class FirewallRule {
	    id: string;
	    port: string;
	    proto: string;
	    action: string;
	    from: string;
	    comment?: string;
	    iface?: string;
	    v6?: boolean;
	    protected?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FirewallRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.port = source["port"];
	        this.proto = source["proto"];
	        this.action = source["action"];
	        this.from = source["from"];
	        this.comment = source["comment"];
	        this.iface = source["iface"];
	        this.v6 = source["v6"];
	        this.protected = source["protected"];
	    }
	}
	export class FirewallRuleInput {
	    backend: string;
	    port: string;
	    proto: string;
	    action: string;
	    from: string;
	    comment: string;
	
	    static createFrom(source: any = {}) {
	        return new FirewallRuleInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.backend = source["backend"];
	        this.port = source["port"];
	        this.proto = source["proto"];
	        this.action = source["action"];
	        this.from = source["from"];
	        this.comment = source["comment"];
	    }
	}
	export class ListeningPort {
	    proto: string;
	    addr: string;
	    port: number;
	    process: string;
	    publicBind: boolean;
	    firewallHas: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ListeningPort(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.proto = source["proto"];
	        this.addr = source["addr"];
	        this.port = source["port"];
	        this.process = source["process"];
	        this.publicBind = source["publicBind"];
	        this.firewallHas = source["firewallHas"];
	    }
	}
	export class FirewallStatus {
	    backend: string;
	    enabled: boolean;
	    defaultIn?: string;
	    defaultOut?: string;
	    zone?: string;
	    protectedPorts: number[];
	    rules: FirewallRule[];
	    listeningPorts: ListeningPort[];
	    rawOutput?: string;
	
	    static createFrom(source: any = {}) {
	        return new FirewallStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.backend = source["backend"];
	        this.enabled = source["enabled"];
	        this.defaultIn = source["defaultIn"];
	        this.defaultOut = source["defaultOut"];
	        this.zone = source["zone"];
	        this.protectedPorts = source["protectedPorts"];
	        this.rules = this.convertValues(source["rules"], FirewallRule);
	        this.listeningPorts = this.convertValues(source["listeningPorts"], ListeningPort);
	        this.rawOutput = source["rawOutput"];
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
	    errorInfo?: apperr.Payload;
	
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
	        this.errorInfo = this.convertValues(source["errorInfo"], apperr.Payload);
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
	export class GitRepoStatus {
	    binding: store.GitRepoBinding;
	    branch: string;
	    branches: string[];
	    remote: string;
	    clean: boolean;
	    behind: number;
	    commits: GitCommit[];
	    error?: string;
	    errorInfo?: apperr.Payload;
	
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
	        this.errorInfo = this.convertValues(source["errorInfo"], apperr.Payload);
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
	    rawBody?: string;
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
	        this.rawBody = source["rawBody"];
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
	    fallbackReasonInfo?: apperr.Payload;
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
	        this.fallbackReasonInfo = this.convertValues(source["fallbackReasonInfo"], apperr.Payload);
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
	
	
	export class SupervisorConfFile {
	    name: string;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new SupervisorConfFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	    }
	}
	export class SupervisorProc {
	    name: string;
	    state: string;
	    pid: number;
	    uptime: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new SupervisorProc(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.state = source["state"];
	        this.pid = source["pid"];
	        this.uptime = source["uptime"];
	        this.detail = source["detail"];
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
	export class TmuxSession {
	    distro: string;
	    name: string;
	    windows: number;
	    attached: boolean;
	    created: string;
	
	    static createFrom(source: any = {}) {
	        return new TmuxSession(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.distro = source["distro"];
	        this.name = source["name"];
	        this.windows = source["windows"];
	        this.attached = source["attached"];
	        this.created = source["created"];
	    }
	}
	export class WSLDistro {
	    name: string;
	    state: string;
	    version: string;
	    isDefault: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WSLDistro(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.state = source["state"];
	        this.version = source["version"];
	        this.isDefault = source["isDefault"];
	    }
	}
	export class WindowsService {
	    name: string;
	    displayName: string;
	    status: string;
	    startType: string;
	
	    static createFrom(source: any = {}) {
	        return new WindowsService(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.status = source["status"];
	        this.startType = source["startType"];
	    }
	}

}

export namespace sshpool {
	
	export class DownloadBatchResult {
	    destDir: string;
	    fileCount: number;
	    dirCount: number;
	
	    static createFrom(source: any = {}) {
	        return new DownloadBatchResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.destDir = source["destDir"];
	        this.fileCount = source["fileCount"];
	        this.dirCount = source["dirCount"];
	    }
	}
	export class DriveInfo {
	    name: string;
	    path: string;
	    totalGb: number;
	    freeGb: number;
	    usedPct: number;
	
	    static createFrom(source: any = {}) {
	        return new DriveInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.totalGb = source["totalGb"];
	        this.freeGb = source["freeGb"];
	        this.usedPct = source["usedPct"];
	    }
	}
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
	export class GPUMetric {
	    index: number;
	    name: string;
	    utilPct: number;
	    memUsedMb: number;
	    memTotalMb: number;
	    memPct: number;
	    tempC: number;
	
	    static createFrom(source: any = {}) {
	        return new GPUMetric(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.name = source["name"];
	        this.utilPct = source["utilPct"];
	        this.memUsedMb = source["memUsedMb"];
	        this.memTotalMb = source["memTotalMb"];
	        this.memPct = source["memPct"];
	        this.tempC = source["tempC"];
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
	    osFamily?: string;
	    gpus?: GPUMetric[];
	    load?: number[];
	    uptimeSec?: number;
	    netRxBps: number;
	    netTxBps: number;
	    netSampled?: boolean;
	    monthRx?: number;
	    monthTx?: number;
	    monthLabel?: string;
	    error?: string;
	    errorInfo?: apperr.Payload;
	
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
	        this.osFamily = source["osFamily"];
	        this.gpus = this.convertValues(source["gpus"], GPUMetric);
	        this.load = source["load"];
	        this.uptimeSec = source["uptimeSec"];
	        this.netRxBps = source["netRxBps"];
	        this.netTxBps = source["netTxBps"];
	        this.netSampled = source["netSampled"];
	        this.monthRx = source["monthRx"];
	        this.monthTx = source["monthTx"];
	        this.monthLabel = source["monthLabel"];
	        this.error = source["error"];
	        this.errorInfo = this.convertValues(source["errorInfo"], apperr.Payload);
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
	export class TestConnectResult {
	    hostKeyPub: string;
	    osName: string;
	    osFamily: string;
	    shellType: string;
	    wslDistros?: string[];
	    latencyMs: number;
	
	    static createFrom(source: any = {}) {
	        return new TestConnectResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostKeyPub = source["hostKeyPub"];
	        this.osName = source["osName"];
	        this.osFamily = source["osFamily"];
	        this.shellType = source["shellType"];
	        this.wslDistros = source["wslDistros"];
	        this.latencyMs = source["latencyMs"];
	    }
	}
	export class TunnelInfo {
	    id: string;
	    hostId: string;
	    label: string;
	    localAddr: string;
	    localPort: number;
	    remoteAddr: string;
	    activeConns: number;
	
	    static createFrom(source: any = {}) {
	        return new TunnelInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.hostId = source["hostId"];
	        this.label = source["label"];
	        this.localAddr = source["localAddr"];
	        this.localPort = source["localPort"];
	        this.remoteAddr = source["remoteAddr"];
	        this.activeConns = source["activeConns"];
	    }
	}

}

export namespace store {
	
	export class ComposeProjectMeta {
	    id: string;
	    hostId: string;
	    name: string;
	    configPath: string;
	    workdir: string;
	
	    static createFrom(source: any = {}) {
	        return new ComposeProjectMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.hostId = source["hostId"];
	        this.name = source["name"];
	        this.configPath = source["configPath"];
	        this.workdir = source["workdir"];
	    }
	}
	export class CustomCmds {
	    statusCmd: string;
	    startCmd: string;
	    stopCmd: string;
	    restartCmd: string;
	    logPath: string;
	    execEnv?: string;
	    wslDistro?: string;
	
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
	        this.execEnv = source["execEnv"];
	        this.wslDistro = source["wslDistro"];
	    }
	}
	export class DBConnMeta {
	    id: string;
	    hostId: string;
	    engine: string;
	    name: string;
	    addr: string;
	    port: number;
	    username: string;
	    defaultDb: string;
	    source: string;
	    containerName?: string;
	    tlsMode?: string;
	
	    static createFrom(source: any = {}) {
	        return new DBConnMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.hostId = source["hostId"];
	        this.engine = source["engine"];
	        this.name = source["name"];
	        this.addr = source["addr"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.defaultDb = source["defaultDb"];
	        this.source = source["source"];
	        this.containerName = source["containerName"];
	        this.tlsMode = source["tlsMode"];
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
	    wslDistro?: string;
	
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
	        this.wslDistro = source["wslDistro"];
	    }
	}
	export class HostGroup {
	    id: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new HostGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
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
	    isLocal?: boolean;
	    bypassTun: boolean;
	    allowAgent: boolean;
	    hue: string;
	    bookmarks: string[];
	    hostKeyPub: string;
	    osName: string;
	    osFamily?: string;
	    shellType?: string;
	    defaultWslDistro?: string;
	    nginxDir: string;
	    connMode?: string;
	    relayId?: string;
	    relayNodeId?: string;
	    jumpHostId?: string;
	    cloudProvider?: string;
	    groupId?: string;
	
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
	        this.isLocal = source["isLocal"];
	        this.bypassTun = source["bypassTun"];
	        this.allowAgent = source["allowAgent"];
	        this.hue = source["hue"];
	        this.bookmarks = source["bookmarks"];
	        this.hostKeyPub = source["hostKeyPub"];
	        this.osName = source["osName"];
	        this.osFamily = source["osFamily"];
	        this.shellType = source["shellType"];
	        this.defaultWslDistro = source["defaultWslDistro"];
	        this.nginxDir = source["nginxDir"];
	        this.connMode = source["connMode"];
	        this.relayId = source["relayId"];
	        this.relayNodeId = source["relayNodeId"];
	        this.jumpHostId = source["jumpHostId"];
	        this.cloudProvider = source["cloudProvider"];
	        this.groupId = source["groupId"];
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
	export class RecentItem {
	    kind: string;
	    id: string;
	    at: number;
	
	    static createFrom(source: any = {}) {
	        return new RecentItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.id = source["id"];
	        this.at = source["at"];
	    }
	}
	export class RelayProfile {
	    id: string;
	    name: string;
	    kind: string;
	    endpoint: string;
	    certFingerprint?: string;
	    managedHostId?: string;
	    listenPort?: number;
	    bypassTun: boolean;
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RelayProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.endpoint = source["endpoint"];
	        this.certFingerprint = source["certFingerprint"];
	        this.managedHostId = source["managedHostId"];
	        this.listenPort = source["listenPort"];
	        this.bypassTun = source["bypassTun"];
	        this.enabled = source["enabled"];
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
	    terminalFontSize?: number;
	    terminalScrollback?: number;
	    closeToTray?: boolean;
	    patrolMinutes: number;
	    theme: string;
	    language?: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentGlobalEnabled = source["agentGlobalEnabled"];
	        this.autoLockMinutes = source["autoLockMinutes"];
	        this.terminalFontSize = source["terminalFontSize"];
	        this.terminalScrollback = source["terminalScrollback"];
	        this.closeToTray = source["closeToTray"];
	        this.patrolMinutes = source["patrolMinutes"];
	        this.theme = source["theme"];
	        this.language = source["language"];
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

export namespace vault {
	
	export class AutoBackupEntry {
	    name: string;
	    path: string;
	    kind: string;
	    size: number;
	    modTime: number;
	
	    static createFrom(source: any = {}) {
	        return new AutoBackupEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.kind = source["kind"];
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	    }
	}
	export class SSHKeyMeta {
	    id: string;
	    name: string;
	    publicKey: string;
	    fingerprint: string;
	    encrypted: boolean;
	    createdAt: number;
	    hostIds: string[];
	
	    static createFrom(source: any = {}) {
	        return new SSHKeyMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.publicKey = source["publicKey"];
	        this.fingerprint = source["fingerprint"];
	        this.encrypted = source["encrypted"];
	        this.createdAt = source["createdAt"];
	        this.hostIds = source["hostIds"];
	    }
	}

}

