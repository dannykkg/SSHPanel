package dbclient

import (
	"fmt"
	"strings"
)

type DiscoveredDB struct {
	Engine        string `json:"engine"` // "mysql" | "redis" | "postgres" | "mongo"
	Name          string `json:"name"`
	Addr          string `json:"addr"`
	Port          int    `json:"port"`
	Source        string `json:"source"` // "host" | "docker"
	ContainerName string `json:"containerName,omitempty"`
	Detail        string `json:"detail"`
	AlreadySaved  bool   `json:"alreadySaved"`
}

type DBDatabaseSummary struct {
	Name       string `json:"name"`
	Tables     int    `json:"tables"`
	SizeBytes  int64  `json:"sizeBytes"`
	SizeHuman  string `json:"sizeHuman"`
	Collation  string `json:"collation,omitempty"`
}

type DBProcess struct {
	ID      string `json:"id"`
	User    string `json:"user"`
	Host    string `json:"host"`
	DB      string `json:"db"`
	Command string `json:"command"`
	TimeSec int64  `json:"timeSec"`
	State   string `json:"state"`
	Info    string `json:"info"`
}

type SQLOverview struct {
	Engine        string              `json:"engine"`
	Version       string              `json:"version"`
	UptimeSec     int64               `json:"uptimeSec"`
	Connections   int                 `json:"connections"`
	MaxConns      int                 `json:"maxConns"`
	QPS           float64             `json:"qps"`
	Databases     []DBDatabaseSummary `json:"databases"`
	Processes     []DBProcess         `json:"processes"`
}

type TableSummary struct {
	Schema    string `json:"schema,omitempty"`
	Name      string `json:"name"`
	Engine    string `json:"engine,omitempty"`
	Rows      int64  `json:"rows"`
	SizeBytes int64  `json:"sizeBytes"`
	SizeHuman string `json:"sizeHuman"`
	Comment   string `json:"comment,omitempty"`
}

type TableColumn struct {
	Name          string  `json:"name"`
	Type          string  `json:"type"`
	Nullable      bool    `json:"nullable"`
	Key           string  `json:"key"` // "PRI" | "UNI" | "MUL" | ""
	Default       *string `json:"default"`
	Extra         string  `json:"extra"` // e.g. "auto_increment"
	Comment       string  `json:"comment"`
}

type TableIndex struct {
	Name    string   `json:"name"`
	Unique  bool     `json:"unique"`
	Primary bool     `json:"primary"`
	Columns []string `json:"columns"`
	Type    string   `json:"type,omitempty"`
}

type TableSchema struct {
	Database    string        `json:"database"`
	Schema      string        `json:"schema,omitempty"`
	Table       string        `json:"table"`
	Columns     []TableColumn `json:"columns"`
	Indexes     []TableIndex  `json:"indexes"`
	PrimaryKeys []string      `json:"primaryKeys"`
	DDL         string        `json:"ddl"`
}

type DDLColumnSpec struct {
	OriginalName  string  `json:"originalName,omitempty"`
	Name          string  `json:"name"`
	Type          string  `json:"type"`
	Nullable      bool    `json:"nullable"`
	PrimaryKey    bool    `json:"primaryKey"`
	AutoIncrement bool    `json:"autoIncrement"`
	Default       *string `json:"default"`
	DropDefault   bool    `json:"dropDefault,omitempty"`
	Comment       string  `json:"comment"`
	Drop          bool    `json:"drop,omitempty"`
	Unchanged     bool    `json:"unchanged,omitempty"`
}

type DDLIndexSpec struct {
	OriginalName string   `json:"originalName,omitempty"`
	Name         string   `json:"name"`
	Unique       bool     `json:"unique"`
	Columns      []string `json:"columns"`
	Drop         bool     `json:"drop,omitempty"`
	Unchanged    bool     `json:"unchanged,omitempty"`
}

type DDLTableSpec struct {
	Database string          `json:"database"`
	Schema   string          `json:"schema,omitempty"`
	Table    string          `json:"table"`
	Engine   string          `json:"engine,omitempty"`
	Charset  string          `json:"charset,omitempty"`
	Comment  string          `json:"comment,omitempty"`
	Columns  []DDLColumnSpec `json:"columns"`
	Indexes  []DDLIndexSpec  `json:"indexes,omitempty"`
}

type QueryColumn struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	IsBlob bool   `json:"isBlob,omitempty"`
}

// QueryCell represents a single SQL cell while distinguishing NULL from empty string
// and preserving exact precision for BIGINT/DECIMAL values.
type QueryCell struct {
	Null   bool   `json:"null,omitempty"`
	Value  string `json:"value"`
	IsBlob bool   `json:"isBlob,omitempty"`
}

type QueryResult struct {
	Columns      []QueryColumn `json:"columns"`
	Rows         [][]QueryCell `json:"rows"`
	TotalCount   int64         `json:"totalCount,omitempty"`
	AffectedRows int64         `json:"affectedRows"`
	DurationMs   int64         `json:"durationMs"`
	Truncated    bool          `json:"truncated,omitempty"`
	Message      string        `json:"message,omitempty"`
}

type RowMutation struct {
	Op      string             `json:"op"` // "insert" | "update" | "delete"
	Keys    map[string]*string `json:"keys,omitempty"`
	Values  map[string]*string `json:"values,omitempty"`
}

type BackupProgress struct {
	TaskID      string `json:"taskId"`
	ConnID      string `json:"connId"`
	Database    string `json:"database"`
	Bytes       int64  `json:"bytes"`
	Done        bool   `json:"done"`
	LocalPath   string `json:"localPath,omitempty"`
	Error       string `json:"error,omitempty"`
}

// --- Redis ---

type RedisDBInfo struct {
	Index   int   `json:"index"`
	Keys    int64 `json:"keys"`
	Expires int64 `json:"expires"`
}

type RedisOverview struct {
	Version         string        `json:"version"`
	Mode            string        `json:"mode"`
	UptimeSec       int64         `json:"uptimeSec"`
	ConnectedClients int          `json:"connectedClients"`
	UsedMemory      int64         `json:"usedMemory"`
	UsedMemoryHuman string        `json:"usedMemoryHuman"`
	MaxMemory       int64         `json:"maxMemory"`
	MaxMemoryHuman  string        `json:"maxMemoryHuman"`
	MemPct          int           `json:"memPct"`
	HitRate         float64       `json:"hitRate"`
	OpsPerSec       int64         `json:"opsPerSec"`
	TotalKeys       int64         `json:"totalKeys"`
	DBs             []RedisDBInfo `json:"dbs"`
}

type RedisKeyMeta struct {
	Key    string `json:"key"`
	Type   string `json:"type"`
	TTLSec int64  `json:"ttlSec"` // -1 no expire, -2 missing
}

type RedisScanResult struct {
	Cursor uint64         `json:"cursor"`
	Done   bool           `json:"done"`
	Keys   []RedisKeyMeta `json:"keys"`
}

type RedisZSetItem struct {
	Member string  `json:"member"`
	Score  float64 `json:"score"`
}

type RedisKeyValue struct {
	Key        string            `json:"key"`
	Type       string            `json:"type"`
	TTLSec     int64             `json:"ttlSec"`
	Size       int64             `json:"size"`
	Truncated  bool              `json:"truncated,omitempty"`
	StringVal  string            `json:"stringVal,omitempty"`
	HashVal    map[string]string `json:"hashVal,omitempty"`
	ListVal    []string          `json:"listVal,omitempty"`
	SetVal     []string          `json:"setVal,omitempty"`
	ZSetVal    []RedisZSetItem   `json:"zsetVal,omitempty"`
}

type RedisCollectionOp struct {
	Key      string  `json:"key"`
	Type     string  `json:"type"`   // "hash" | "list" | "set" | "zset"
	Action   string  `json:"action"` // "set" | "add" | "remove" | "set_index"
	Field    string  `json:"field,omitempty"`
	Value    string  `json:"value,omitempty"`
	Index    int64   `json:"index,omitempty"`
	Score    float64 `json:"score,omitempty"`
}

type RedisCmdResult struct {
	Output     string `json:"output"`
	DurationMs int64  `json:"durationMs"`
}

// --- MongoDB ---

type MongoCollectionSummary struct {
	Name      string `json:"name"`
	Count     int64  `json:"count"`
	SizeBytes int64  `json:"sizeBytes"`
	SizeHuman string `json:"sizeHuman"`
}

type MongoDBSummary struct {
	Name        string `json:"name"`
	SizeBytes   int64  `json:"sizeBytes"`
	SizeHuman   string `json:"sizeHuman"`
	Collections int    `json:"collections"`
}

type MongoOverview struct {
	Version     string           `json:"version"`
	UptimeSec   int64            `json:"uptimeSec"`
	Connections int              `json:"connections"`
	StorageEng  string           `json:"storageEngine"`
	Databases   []MongoDBSummary `json:"databases"`
}

type MongoQueryResult struct {
	Documents  []string `json:"documents"` // Relaxed Extended JSON strings
	TotalCount int64    `json:"totalCount"`
	DurationMs int64    `json:"durationMs"`
}

type MongoIndexInfo struct {
	Name   string `json:"name"`
	Keys   string `json:"keys"`
	Unique bool   `json:"unique"`
}

func humanBytes(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.2f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

const (
	defaultTablePageSize = 50
	maxTablePageSize     = 200
)

// normalizeTablePagination converts 1-based (page, pageSize) into bounded SQL (limit, offset)
// so table browsing never loads an unbounded number of rows in one request.
func normalizeTablePagination(page, pageSize int) (limit, offset int) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = defaultTablePageSize
	} else if pageSize > maxTablePageSize {
		pageSize = maxTablePageSize
	}
	return pageSize, (page - 1) * pageSize
}

func quoteMySQLIdent(ident string) string {
	return "`" + strings.ReplaceAll(ident, "`", "``") + "`"
}

func quotePGIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}
