package dbclient

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

func strPtr(s string) *string { return &s }

func TestSplitSQLStatements(t *testing.T) {
	sql := `
-- comment with ; inside
SELECT 'a;b' AS x, "c;d" AS y;
/* multi
   line ; comment */
UPDATE users SET name = 'O''Brien;1' WHERE id = 1;
DELETE FROM logs WHERE id = 2
`
	stmts := splitSQLStatements(sql)
	if len(stmts) != 3 {
		t.Fatalf("expected 3 statements, got %d: %#v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[0], "SELECT 'a;b'") {
		t.Fatalf("stmt[0] unexpected: %q", stmts[0])
	}
	if !strings.Contains(stmts[1], "O''Brien;1") {
		t.Fatalf("stmt[1] lost escaped quote: %q", stmts[1])
	}
	if !strings.HasPrefix(stmts[2], "DELETE") {
		t.Fatalf("stmt[2] unexpected: %q", stmts[2])
	}
}

func TestLooksLikeQuery(t *testing.T) {
	cases := []struct {
		sql  string
		want bool
	}{
		{"SELECT * FROM users", true},
		{"-- header comment\nSELECT 1", true},
		{"/* c */ SHOW TABLES", true},
		{"  with cte as (select 1) select * from cte", true},
		{"SHOW TABLES", true},
		{"EXPLAIN SELECT 1", true},
		{"INSERT INTO a VALUES (1)", false},
		{"UPDATE a SET x=1", false},
		{"CREATE TABLE t (id int)", false},
	}
	for _, tc := range cases {
		if got := looksLikeQuery(tc.sql); got != tc.want {
			t.Errorf("looksLikeQuery(%q) = %v, want %v", tc.sql, got, tc.want)
		}
	}
}

func TestBuildMySQLDDL(t *testing.T) {
	spec := DDLTableSpec{
		Database: "app",
		Table:    "users",
		Comment:  "用户表",
		Columns: []DDLColumnSpec{
			{Name: "id", Type: "BIGINT UNSIGNED", PrimaryKey: true, AutoIncrement: true},
			{Name: "email", Type: "VARCHAR(128)", Nullable: false, Comment: "邮箱"},
			{Name: "status", Type: "TINYINT", Nullable: false, Default: strPtr("1")},
		},
		Indexes: []DDLIndexSpec{
			{Name: "uniq_email", Unique: true, Columns: []string{"email"}},
		},
	}
	ddl, err := BuildMySQLCreateTableDDL(spec)
	if err != nil {
		t.Fatalf("BuildMySQLCreateTableDDL err: %v", err)
	}
	for _, want := range []string{"CREATE TABLE `app`.`users`", "`id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT", "PRIMARY KEY (`id`)", "UNIQUE INDEX `uniq_email` (`email`)", "COMMENT='用户表'"} {
		if !strings.Contains(ddl, want) {
			t.Errorf("DDL missing %q:\n%s", want, ddl)
		}
	}

	alterSpec := DDLTableSpec{
		Database: "app",
		Table:    "users",
		Columns: []DDLColumnSpec{
			{OriginalName: "email", Name: "user_email", Type: "VARCHAR(255)", Nullable: false},
			{Name: "bio", Type: "TEXT", Nullable: true},
			{OriginalName: "old_col", Drop: true},
		},
		Indexes: []DDLIndexSpec{
			{Name: "idx_old", Drop: true},
			{Name: "idx_status", Columns: []string{"status"}},
		},
	}
	alterDDL, err := BuildMySQLAlterTableDDL(alterSpec)
	if err != nil {
		t.Fatalf("BuildMySQLAlterTableDDL err: %v", err)
	}
	for _, want := range []string{"CHANGE COLUMN `email` `user_email` VARCHAR(255) NOT NULL", "ADD COLUMN `bio` TEXT NULL", "DROP COLUMN `old_col`", "DROP INDEX `idx_old`", "ADD INDEX `idx_status` (`status`)"} {
		if !strings.Contains(alterDDL, want) {
			t.Errorf("Alter DDL missing %q:\n%s", want, alterDDL)
		}
	}
}

func TestBuildPGDDL(t *testing.T) {
	spec := DDLTableSpec{
		Schema:  "public",
		Table:   "orders",
		Comment: "订单",
		Columns: []DDLColumnSpec{
			{Name: "id", Type: "BIGINT", PrimaryKey: true, AutoIncrement: true},
			{Name: "amount", Type: "NUMERIC(12,2)", Nullable: false, Default: strPtr("0")},
		},
		Indexes: []DDLIndexSpec{
			{Name: "idx_orders_amount", Columns: []string{"amount"}},
		},
	}
	ddl, err := BuildPGCreateTableDDL(spec)
	if err != nil {
		t.Fatalf("BuildPGCreateTableDDL err: %v", err)
	}
	for _, want := range []string{`CREATE TABLE "public"."orders"`, `"id" BIGSERIAL NOT NULL`, `PRIMARY KEY ("id")`, `COMMENT ON TABLE "public"."orders"`, `CREATE INDEX "idx_orders_amount"`} {
		if !strings.Contains(ddl, want) {
			t.Errorf("PG DDL missing %q:\n%s", want, ddl)
		}
	}

	alterDDL, err := BuildPGAlterTableDDL(DDLTableSpec{
		Schema: "public",
		Table:  "orders",
		Columns: []DDLColumnSpec{
			{Name: "note", Type: "TEXT", Nullable: true},
			{OriginalName: "legacy", Drop: true},
		},
	})
	if err != nil {
		t.Fatalf("BuildPGAlterTableDDL err: %v", err)
	}
	if !strings.Contains(alterDDL, `ADD COLUMN "note" TEXT`) || !strings.Contains(alterDDL, `DROP COLUMN "legacy"`) {
		t.Fatalf("unexpected PG alter DDL: %s", alterDDL)
	}
}

func TestSplitShellArgs(t *testing.T) {
	args, err := splitShellArgs(`SET "my key" 'hello world' EX 60`)
	if err != nil {
		t.Fatalf("splitShellArgs err: %v", err)
	}
	want := []string{"SET", "my key", "hello world", "EX", "60"}
	if len(args) != len(want) {
		t.Fatalf("got %v, want %v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("arg[%d] = %q, want %q", i, args[i], want[i])
		}
	}
}

func TestExportQueryResult(t *testing.T) {
	dir := t.TempDir()
	res := QueryResult{
		Columns: []QueryColumn{{Name: "id"}, {Name: "name"}},
		Rows: [][]QueryCell{
			{{Value: "1"}, {Value: "Alice"}},
			{{Value: "2"}, {Null: true}},
		},
	}
	csvPath := filepath.Join(dir, "out.csv")
	if err := ExportQueryResult(res, "csv", csvPath); err != nil {
		t.Fatalf("ExportQueryResult csv: %v", err)
	}
	data, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "\xef\xbb\xbfid,name") || !strings.Contains(string(data), "1,Alice") {
		t.Fatalf("unexpected csv: %q", string(data))
	}

	jsonPath := filepath.Join(dir, "out.json")
	if err := ExportQueryResult(res, "json", jsonPath); err != nil {
		t.Fatalf("ExportQueryResult json: %v", err)
	}
	jdata, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(jdata), `"name": null`) {
		t.Fatalf("unexpected json: %s", string(jdata))
	}
}

func TestManagerEvictIdleAndActiveConns(t *testing.T) {
	now := time.Now()
	m := &Manager{
		idleTTL:    45 * time.Minute,
		stopCh:     make(chan struct{}),
		mysqlConns: map[string]*cachedMySQL{
			"db-stale": {hostID: "h1", lastUsed: now.Add(-46 * time.Minute)},
			"db-fresh": {hostID: "h1", lastUsed: now.Add(-10 * time.Minute)},
		},
		pgConns: map[string]*cachedPG{
			"pg-1:app": {hostID: "h1", dbName: "app", lastUsed: now.Add(-50 * time.Minute)},
		},
		redisConns: map[string]*cachedRedis{
			"rd-1:0": {hostID: "h1", dbIndex: 0, lastUsed: now.Add(-5 * time.Minute)},
			"rd-1:1": {hostID: "h1", dbIndex: 1, lastUsed: now.Add(-60 * time.Minute)},
		},
		mongoConns: map[string]*cachedMongo{
			"mg-other": {hostID: "h2", lastUsed: now.Add(-1 * time.Minute)},
		},
	}

	m.evictIdle(now)

	activeH1 := m.ListActiveConns("h1")
	if len(activeH1) != 2 {
		t.Fatalf("expected 2 active conns on h1 after eviction, got %v", activeH1)
	}
	activeAll := m.ListActiveConns("")
	if len(activeAll) != 3 {
		t.Fatalf("expected 3 active conns total after eviction, got %v", activeAll)
	}
	if _, ok := m.mysqlConns["db-stale"]; ok {
		t.Fatalf("db-stale should have been evicted")
	}
	if _, ok := m.pgConns["pg-1:app"]; ok {
		t.Fatalf("pg-1:app should have been evicted")
	}
	if _, ok := m.redisConns["rd-1:1"]; ok {
		t.Fatalf("rd-1:1 should have been evicted")
	}
	if _, ok := m.redisConns["rd-1:0"]; !ok {
		t.Fatalf("rd-1:0 should still be active")
	}
}

func TestParseDiscoveredDBsMacOSLsofAndDocker(t *testing.T) {
	sample := `===SS===
===LSOF===
COMMAND     PID  USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
mysqld     1021 danny   24u  IPv4 0x1111111111111111      0t0  TCP 127.0.0.1:3306 (LISTEN)
mysqld     1021 danny   25u  IPv4 0x1111111111111112      0t0  TCP 127.0.0.1:33060 (LISTEN)
redis-ser  2042 danny    6u  IPv6 0x2222222222222222      0t0  TCP [::1]:6379 (LISTEN)
postgres   3088 danny    7u  IPv4 0x3333333333333333      0t0  TCP *:5432 (LISTEN)
com.docke  4099 danny   18u  IPv6 0x4444444444444444      0t0  TCP *:27017 (LISTEN)
node       5011 danny   21u  IPv4 0x5555555555555555      0t0  TCP 127.0.0.1:3000 (LISTEN)
===DOCKER===
local-mongo	mongo:7	0.0.0.0:27017->27017/tcp	172.17.0.2
`
	res := parseDiscoveredDBs(sample, map[string]bool{})
	if len(res) != 4 {
		t.Fatalf("expected 4 discovered DBs, got %d: %+v", len(res), res)
	}
	byEngine := map[string]DiscoveredDB{}
	for _, d := range res {
		byEngine[d.Engine] = d
	}
	if byEngine["mongo"].Source != "docker" || byEngine["mongo"].Port != 27017 {
		t.Fatalf("mongo discovery mismatch: %+v", byEngine["mongo"])
	}
	if byEngine["mysql"].Source != "host" || byEngine["mysql"].Port != 3306 {
		t.Fatalf("mysql discovery mismatch: %+v", byEngine["mysql"])
	}
	if byEngine["redis"].Source != "host" || byEngine["redis"].Port != 6379 {
		t.Fatalf("redis discovery mismatch: %+v", byEngine["redis"])
	}
	if byEngine["postgres"].Source != "host" || byEngine["postgres"].Port != 5432 {
		t.Fatalf("postgres discovery mismatch: %+v", byEngine["postgres"])
	}
}

func TestLocalMySQLTestConnCharset(t *testing.T) {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:3306", 300*time.Millisecond)
	if err != nil {
		t.Skip("no local MySQL listening on 127.0.0.1:3306")
	}
	_ = conn.Close()

	dir := t.TempDir()
	st, err := store.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	v := vault.NewVault(dir, 0)
	if err := v.Init([]byte("test-pass")); err != nil {
		t.Fatalf("Init: %v", err)
	}
	st.BindSecureBackend(v)
	if _, err := st.EnsureLocalHost(); err != nil {
		t.Fatalf("EnsureLocalHost: %v", err)
	}

	pool := sshpool.NewPool(st, v)
	mgr := NewManager(st, v, pool)
	defer mgr.Shutdown()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ver, err := mgr.TestConn(ctx, store.DBConnMeta{
		HostID:   store.LocalHostID,
		Engine:   "mysql",
		Addr:     "127.0.0.1",
		Port:     3306,
		Username: "root",
	}, "")
	if err != nil {
		if strings.Contains(err.Error(), "1045") {
			t.Skipf("local MySQL requires root password: %v", err)
		}
		t.Fatalf("TestConn failed: %v", err)
	}
	if !strings.Contains(ver, "MySQL") {
		t.Fatalf("unexpected version string: %q", ver)
	}
	t.Logf("connected cleanly: %s", ver)
}

func TestNormalizeTablePagination(t *testing.T) {
	cases := []struct {
		name       string
		page       int
		pageSize   int
		wantLimit  int
		wantOffset int
	}{
		{"first page default size", 1, 50, 50, 0},
		{"second page", 2, 50, 50, 50},
		{"third page custom size", 3, 20, 20, 40},
		{"zero page clamped to 1", 0, 50, 50, 0},
		{"negative page clamped to 1", -5, 25, 25, 0},
		{"zero pageSize uses default", 1, 0, defaultTablePageSize, 0},
		{"negative pageSize uses default", 2, -10, defaultTablePageSize, defaultTablePageSize},
		{"excessive pageSize capped at max", 1, 10000, maxTablePageSize, 0},
		{"second page with capped pageSize", 2, 999, maxTablePageSize, maxTablePageSize},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotLimit, gotOffset := normalizeTablePagination(tc.page, tc.pageSize)
			if gotLimit != tc.wantLimit || gotOffset != tc.wantOffset {
				t.Fatalf("normalizeTablePagination(%d, %d) = (%d, %d), want (%d, %d)",
					tc.page, tc.pageSize, gotLimit, gotOffset, tc.wantLimit, tc.wantOffset)
			}
		})
	}
}

func TestAlterDDLUnchangedIndexesAndPGDefaults(t *testing.T) {
	// MySQL: unchanged column & index are skipped; modified index is dropped & recreated
	mySQLDDL, err := BuildMySQLAlterTableDDL(DDLTableSpec{
		Database: "app",
		Table:    "users",
		Columns: []DDLColumnSpec{
			{OriginalName: "id", Name: "id", Type: "BIGINT", Unchanged: true},
			{OriginalName: "name", Name: "name", Type: "VARCHAR(255)", Nullable: false},
		},
		Indexes: []DDLIndexSpec{
			{OriginalName: "idx_keep", Name: "idx_keep", Columns: []string{"id"}, Unchanged: true},
			{OriginalName: "idx_old", Name: "idx_new", Unique: true, Columns: []string{"name"}},
		},
	})
	if err != nil {
		t.Fatalf("BuildMySQLAlterTableDDL: %v", err)
	}
	if strings.Contains(mySQLDDL, "idx_keep") || strings.Contains(mySQLDDL, "`id`") {
		t.Fatalf("unchanged column/index should be omitted:\n%s", mySQLDDL)
	}
	if !strings.Contains(mySQLDDL, "DROP INDEX `idx_old`") || !strings.Contains(mySQLDDL, "ADD UNIQUE INDEX `idx_new`") {
		t.Fatalf("expected modified index drop+add:\n%s", mySQLDDL)
	}

	// Postgres: DropDefault emits DROP DEFAULT; pg_get_expr defaults are not double-quoted
	pgDDL, err := BuildPGAlterTableDDL(DDLTableSpec{
		Schema: "public",
		Table:  "orders",
		Columns: []DDLColumnSpec{
			{OriginalName: "id", Name: "id", Type: "BIGINT", Unchanged: true},
			{OriginalName: "status", Name: "status", Type: "VARCHAR(32)", Nullable: true, Default: strPtr("'active'::character varying")},
			{OriginalName: "note", Name: "note", Type: "TEXT", Nullable: true, Default: nil, DropDefault: true},
		},
		Indexes: []DDLIndexSpec{
			{OriginalName: "idx_keep", Name: "idx_keep", Columns: []string{"id"}, Unchanged: true},
		},
	})
	if err != nil {
		t.Fatalf("BuildPGAlterTableDDL: %v", err)
	}
	if strings.Contains(pgDDL, "idx_keep") {
		t.Fatalf("unchanged PG index should be skipped:\n%s", pgDDL)
	}
	if !strings.Contains(pgDDL, `SET DEFAULT 'active'::character varying`) {
		t.Fatalf("PG expression default should not be re-quoted:\n%s", pgDDL)
	}
	if !strings.Contains(pgDDL, `ALTER COLUMN "note" DROP DEFAULT`) {
		t.Fatalf("PG DropDefault should emit DROP DEFAULT:\n%s", pgDDL)
	}
}

func TestSQLDialectSplitAndMongoBigIntAndRedisGlob(t *testing.T) {
	// PG dollar-quoted function body with semicolons stays one statement
	pgSQL := `CREATE FUNCTION f() RETURNS int AS $$ BEGIN RETURN 1; END; $$ LANGUAGE plpgsql; INSERT INTO t VALUES (1) RETURNING id;`
	pgStmts := splitSQLStatementsDialect(pgSQL, true)
	if len(pgStmts) != 2 {
		t.Fatalf("expected 2 PG statements, got %d: %#v", len(pgStmts), pgStmts)
	}
	if !looksLikeQuery(pgStmts[1]) {
		t.Fatalf("expected INSERT ... RETURNING to look like query")
	}

	// MySQL # line comments ignore semicolons
	myStmts := splitSQLStatementsDialect("# comment; still comment\nSELECT 1;", false)
	if len(myStmts) != 1 {
		t.Fatalf("expected 1 MySQL statement, got %d: %#v", len(myStmts), myStmts)
	}

	// MongoDB unsafe int64 (> 2^53-1) preserved via $numberLong and round-trips losslessly
	doc := bson.D{{Key: "_id", Value: int64(1844674407370955161)}, {Key: "small", Value: int64(42)}}
	rawJSON, err := marshalMongoDocSafeExtJSON(doc)
	if err != nil {
		t.Fatalf("marshalMongoDocSafeExtJSON: %v", err)
	}
	if !strings.Contains(rawJSON, `"$numberLong":"1844674407370955161"`) {
		t.Fatalf("expected unsafe int64 encoded as $numberLong, got: %s", rawJSON)
	}
	var decoded bson.D
	if err := bson.UnmarshalExtJSON([]byte(rawJSON), false, &decoded); err != nil {
		t.Fatalf("UnmarshalExtJSON roundtrip: %v", err)
	}
	if len(decoded) < 1 || decoded[0].Value != int64(1844674407370955161) {
		t.Fatalf("expected lossless int64 roundtrip, got: %#v", decoded)
	}

	// Redis glob escaping
	if got := escapeRedisGlob("user:[1]*?"); got != `user:\[1\]\*\?` {
		t.Fatalf("escapeRedisGlob unexpected: %q", got)
	}
}
